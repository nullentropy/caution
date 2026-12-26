package video

import (
	"maps"
	"math"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func init() {
	caps := []string{wire.CapVideo}
	if sendsHeaders {
		caps = append(caps, wire.CapVideoHeaders)
	}
	proto.Register(wire.Video, func(h proto.Host) proto.Custom { return newView(h) }, caps...)
}

type player interface {
	play()
	pause()
	seek(seconds float64)
	setMuted(on bool)
	setVolume(v float64)
	setLoop(on bool)
	setSize(w, h int)
	state() state
	frame(dev gpu.Device) (tex gpu.Texture, w, h int)
	close()
}

type state struct {
	ready         bool
	duration      float64
	width, height int
	time          float64
	playing       bool
	ended         bool
	refused       bool
	fresh         bool
	shown         bool
	err           string
}

var events = []wire.Event{wire.EvReady, wire.EvTime, wire.EvEnded, wire.EvError, wire.EvPlaying, wire.EvMuted}

type View struct {
	ui.Core
	host proto.Host
	id   int

	src, proxy, poster string
	headers            map[string]string
	want, muted, loop  bool
	controls           bool
	volume, start      float64
	fit                gfx.Fit
	radius             gfx.Corners
	subs               map[wire.Event]bool

	p              player
	st             state
	failed         string
	stale, wantSet bool
	released       bool
	told           struct {
		ready bool
		time  float64
		at    time.Time
	}

	hovered, overBar, scrubbing bool
	scrubTo                     float64
}

func newView(h proto.Host) *View {
	v := &View{host: h, volume: 1, controls: true, fit: gfx.FitContain}
	v.Bind(v)
	return v
}

func (v *View) Apply(id int, p map[string]any) {
	v.id = id
	if val, ok := p[wire.PropSrc]; ok {
		s, _ := val.(string)
		v.stale = v.stale || s != v.src
		v.src = s
	}
	if val, ok := p[wire.PropProxy]; ok {
		s, _ := val.(string)
		v.stale = v.stale || s != v.proxy && !sendsHeaders
		v.proxy = s
	}
	if val, ok := p[wire.PropHeaders]; ok {
		h := map[string]string{}
		m, _ := val.(map[string]any)
		for k, x := range m {
			if s, ok := x.(string); ok {
				h[k] = s
			}
		}
		v.stale = v.stale || !maps.Equal(h, v.headers)
		v.headers = h
	}
	if val, ok := p[wire.PropPoster]; ok {
		v.poster, _ = val.(string)
	}
	if val, ok := p[wire.PropMuted]; ok {
		v.muted, _ = val.(bool)
		if v.p != nil {
			v.p.setMuted(v.muted)
		}
	}
	if val, ok := p[wire.PropVolume]; ok {
		f, ok := val.(float64)
		if !ok {
			f = 1
		}
		v.volume = min(max(f, 0), 1)
		if v.p != nil {
			v.p.setVolume(v.volume)
		}
	}
	if val, ok := p[wire.PropLoop]; ok {
		v.loop, _ = val.(bool)
		if v.p != nil {
			v.p.setLoop(v.loop)
		}
	}
	if val, ok := p[wire.PropFit]; ok {
		s, _ := val.(string)
		v.fit = gfx.FitContain
		if s == "cover" || s == "fill" {
			v.fit = gfx.Fit(s)
		}
	}
	if val, ok := p[wire.PropRadius]; ok {
		v.radius = proto.Radius(val)
	}
	if val, ok := p[wire.PropControls]; ok {
		on, isBool := val.(bool)
		v.controls = on || !isBool
	}
	if val, ok := p[wire.PropStart]; ok {
		v.start, _ = val.(float64)
	}
	if _, ok := p[wire.PropOn]; ok {
		v.subs = map[wire.Event]bool{}
		for _, ev := range events {
			v.subs[ev] = proto.Subscribed(p, ev)
		}
	}
	if val, ok := p[wire.PropPlaying]; ok {
		v.want, _ = val.(bool)
		v.wantSet = true
	}
	v.Repaint()
}

func (v *View) Settle() {
	if v.released {
		return
	}
	if v.stale {
		v.stale = false
		v.reload()
	}
	if v.wantSet {
		v.wantSet = false
		v.setWant(v.want)
	}
}

func (v *View) Command(cmd wire.Cmd, value string) {
	if cmd != wire.CmdSeek {
		return
	}
	t, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return
	}
	v.seek(t)
}

func (v *View) Release() {
	v.released = true
	v.stop()
}

func (v *View) stop() {
	if v.p != nil {
		v.p.close()
		v.p = nil
	}
}

func (v *View) Frame(dev gpu.Device) (gpu.Texture, int, int) {
	if v.p == nil {
		return nil, 0, 0
	}
	return v.p.frame(dev)
}

func (v *View) source() (string, map[string]string) {
	if v.proxy != "" && !sendsHeaders {
		return v.proxy, nil
	}
	return v.src, v.headers
}

func (v *View) reload() {
	v.stop()
	v.st, v.failed = state{}, ""
	v.told.ready, v.told.time = false, 0
	if v.want {
		v.open()
	}
}

func (v *View) open() {
	src, headers := v.source()
	if src == "" {
		v.fail("no source")
		return
	}
	var pl player
	var pending atomic.Bool
	notify := func() {
		if pending.CompareAndSwap(false, true) {
			// players also call this on the render thread and that thread drains the queue Post fills
			go v.host.Post(func() {
				pending.Store(false)
				if pl != nil && v.p == pl {
					v.sync()
				}
			})
		}
	}
	src, err := resolve(v.host.Server(), src)
	if err == nil {
		pl, err = open(src, headers, notify)
	}
	if err != nil {
		v.fail(err.Error())
		return
	}
	v.p = pl
	pl.setMuted(v.muted)
	pl.setVolume(v.volume)
	pl.setLoop(v.loop)
	if v.start > 0 {
		pl.seek(v.start)
	}
	if v.want {
		pl.play()
	}
}

func (v *View) sync() {
	st := v.p.state()
	was := v.st
	v.st = st
	if st.err != "" {
		v.fail(st.err)
		return
	}
	if st.ready && !v.told.ready {
		v.told.ready = true
		v.emit(wire.EvReady, map[string]any{"duration": st.duration, "width": st.width, "height": st.height})
	}
	if st.refused && v.want {
		v.want = false
		v.emit(wire.EvPlaying, false)
	}
	if st.ended && !was.ended && !v.loop {
		v.emit(wire.EvEnded, nil)
		if v.want {
			v.want = false
			v.emit(wire.EvPlaying, false)
		}
	}
	if st.time != v.told.time && (!st.playing || time.Since(v.told.at) >= 250*time.Millisecond) {
		v.told.time, v.told.at = st.time, time.Now()
		v.emit(wire.EvTime, st.time)
	}
	v.Repaint()
}

func (v *View) fail(msg string) {
	v.stop()
	v.failed = msg
	if v.want {
		v.want = false
		v.emit(wire.EvPlaying, false)
	}
	v.emit(wire.EvError, msg)
	v.Repaint()
}

func (v *View) emit(ev wire.Event, value any) {
	if v.subs[ev] {
		v.host.Event(v.id, ev, value)
	}
}

func (v *View) setWant(on bool) {
	v.want = on
	switch {
	case on && v.failed != "":
		v.reload()
	case on && v.p == nil:
		v.open()
	case on:
		if v.st.ended {
			v.p.seek(0)
		}
		v.p.play()
	case v.p != nil:
		v.p.pause()
	}
}

func (v *View) seek(t float64) {
	t = max(t, 0)
	if v.st.duration > 0 {
		t = min(t, v.st.duration)
	}
	if v.p == nil {
		v.start = t
		return
	}
	v.st.time, v.st.ended = t, false
	v.p.seek(t)
	v.Repaint()
}

func (v *View) toggle() {
	v.setWant(!v.want)
	v.emit(wire.EvPlaying, v.want)
	v.Repaint()
}

func (v *View) toggleMute() {
	v.muted = !v.muted
	if v.p != nil {
		v.p.setMuted(v.muted)
	}
	v.emit(wire.EvMuted, v.muted)
	v.Repaint()
}

func (v *View) PaintSelf(dl *gfx.DisplayList) {
	b := v.Bounds
	if b.W <= 0 || b.H <= 0 {
		return
	}
	if v.p == nil && v.failed == "" && v.poster == "" && !v.released {
		v.open()
	}
	dl.Fill(b, gfx.Black, v.radius)
	if v.failed != "" {
		v.paintFailure(dl, b)
		return
	}
	if v.p != nil {
		dpr := float32(1)
		if v.UI != nil {
			dpr = v.UI.DPR()
		}
		v.p.setSize(int(b.W*dpr), int(b.H*dpr))
	}
	if v.poster != "" && !v.st.shown {
		dl.Image(b, v.poster, v.fit, v.radius)
	}
	if v.p != nil {
		dl.LiveImage(b, v, v.fit, v.radius, v.st.playing || v.st.fresh)
	}
	if v.controls {
		v.paintControls(dl, b)
	}
	if v.UI != nil && v.UI.ShowFocusRing(v) {
		ui.PaintFocusRing(dl, b, v.radius.TL)
	}
}

var (
	labelFont = gfx.NewFont(12, gfx.FontOpts{Mono: true})
	noteFont  = gfx.NewFont(13, gfx.FontOpts{})
	shade     = gfx.RGBA(0, 0, 0, 0.55)
	none      gfx.Corners
)

const barH = 32

type bar struct {
	area, play, track, mute gfx.Rect
	label                   string
	labelX                  float32
}

func (v *View) bar() bar {
	b := v.Bounds
	r := gfx.R(b.X, b.Y+b.H-barH, b.W, barH)
	c := bar{area: r, play: gfx.R(r.X, r.Y, barH, barH), mute: gfx.R(r.X+r.W-barH, r.Y, barH, barH)}
	x := c.play.X + c.play.W
	if b.W >= 220 && v.UI != nil && v.UI.Measure != nil {
		c.label = clock(v.at()) + " / " + clock(v.st.duration)
		c.labelX = x
		x += v.UI.Measure(labelFont, c.label).Width + 12
	}
	c.track = gfx.R(x, r.Y+8, max(c.mute.X-8-x, 0), barH-16)
	return c
}

func (v *View) at() float64 {
	if v.scrubbing {
		return v.scrubTo
	}
	return v.st.time
}

func (v *View) barShown() bool {
	return v.controls && v.failed == "" && (v.hovered || v.scrubbing || !v.st.playing)
}

func (v *View) paintControls(dl *gfx.DisplayList, b gfx.Rect) {
	if !v.want && b.H >= 3*barH && b.W >= 2*barH {
		d := float32(48)
		c := gfx.R(b.X+(b.W-d)/2, b.Y+(b.H-barH-d)/2, d, d)
		dl.Fill(c, shade, gfx.CornerRadius(d/2))
		paintPlay(dl, c, 18, gfx.White)
	}
	if !v.barShown() {
		return
	}
	c := v.bar()
	dl.Fill(c.area, shade, gfx.Corners{BL: v.radius.BL, BR: v.radius.BR})
	if v.want {
		paintPause(dl, c.play, gfx.White)
	} else {
		paintPlay(dl, c.play, 12, gfx.White)
	}
	if c.label != "" && v.UI != nil {
		m := v.UI.Measure(labelFont, c.label)
		dl.Text(c.label, c.labelX, c.area.Y+(barH-(m.Ascent+m.Descent))/2, labelFont, gfx.WithAlpha(gfx.White, 0.9))
	}
	if t := c.track; t.W > 0 {
		cy := t.Y + t.H/2
		dl.Fill(gfx.R(t.X, cy-2, t.W, 4), gfx.WithAlpha(gfx.White, 0.25), gfx.CornerRadius(2))
		f := v.progress()
		dl.Fill(gfx.R(t.X, cy-2, t.W*f, 4), *ui.Theme["accent"], gfx.CornerRadius(2))
		if v.overBar || v.scrubbing {
			dl.Fill(gfx.R(t.X+t.W*f-6, cy-6, 12, 12), gfx.White, gfx.CornerRadius(6))
		}
	}
	paintSpeaker(dl, c.mute, v.muted, gfx.White)
}

func (v *View) progress() float32 {
	if v.st.duration <= 0 {
		return 0
	}
	return float32(min(max(v.at()/v.st.duration, 0), 1))
}

func (v *View) paintFailure(dl *gfx.DisplayList, b gfx.Rect) {
	if v.UI == nil || v.UI.Measure == nil {
		return
	}
	dl.PushRoundClip(b, v.radius.TL)
	title := "video unavailable"
	m := v.UI.Measure(noteFont, title)
	sub := v.UI.Measure(labelFont, v.failed)
	h := m.Ascent + m.Descent + 6 + sub.Ascent + sub.Descent
	y := b.Y + (b.H-h)/2
	dl.Text(title, b.X+(b.W-m.Width)/2, y, noteFont, *ui.Theme["ink"])
	dl.Text(v.failed, b.X+max((b.W-sub.Width)/2, 8), y+m.Ascent+m.Descent+6, labelFont, *ui.Theme["inkDim"])
	dl.PopClip()
}

func paintPlay(dl *gfx.DisplayList, in gfx.Rect, size float32, c gfx.Color) {
	w := float32(math.Round(float64(size * 0.88)))
	x0 := float32(math.Floor(float64(in.X + (in.W-w)/2 + size*0.08)))
	cy := in.Y + in.H/2
	for i := float32(0); i < w; i++ {
		h := size * (1 - (i+0.5)/w)
		dl.Fill(gfx.R(x0+i, cy-h/2, 1, h), c, none)
	}
}

func paintPause(dl *gfx.DisplayList, in gfx.Rect, c gfx.Color) {
	x := float32(math.Floor(float64(in.X + in.W/2)))
	y := float32(math.Floor(float64(in.Y + (in.H-12)/2)))
	dl.Fill(gfx.R(x-5, y, 3.5, 12), c, gfx.CornerRadius(1))
	dl.Fill(gfx.R(x+1.5, y, 3.5, 12), c, gfx.CornerRadius(1))
}

func paintSpeaker(dl *gfx.DisplayList, in gfx.Rect, muted bool, c gfx.Color) {
	x := float32(math.Floor(float64(in.X + in.W/2 - 7)))
	cy := float32(math.Floor(float64(in.Y + in.H/2)))
	dl.Fill(gfx.R(x, cy-3, 3, 6), c, gfx.CornerRadius(0.5))
	for i := float32(0); i < 5; i++ {
		h := 6 + 1.6*(i+1)
		dl.Fill(gfx.R(x+3+i, cy-h/2, 1, h), c, none)
	}
	if muted {
		for i := float32(0); i < 6; i++ {
			dl.Fill(gfx.R(x+10+i, cy-3+i-0.5, 1.4, 1.4), c, none)
			dl.Fill(gfx.R(x+10+i, cy+2-i-0.5, 1.4, 1.4), c, none)
		}
		return
	}
	dl.Fill(gfx.R(x+10, cy-2.5, 1.5, 5), c, gfx.CornerRadius(0.75))
	dl.Fill(gfx.R(x+13, cy-4.5, 1.5, 9), c, gfx.CornerRadius(0.75))
}

func clock(s float64) string {
	if math.IsNaN(s) || math.IsInf(s, 0) || s < 0 {
		s = 0
	}
	t := int(s)
	h, m, sec := t/3600, t/60%60, t%60
	two := func(n int) string {
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	if h > 0 {
		return strconv.Itoa(h) + ":" + two(m) + ":" + two(sec)
	}
	return strconv.Itoa(m) + ":" + two(sec)
}

func (v *View) Interactive() bool { return true }
func (v *View) Focusable() bool   { return true }
func (v *View) Cursor() string    { return "pointer" }

func (v *View) Semantics() *ui.Semantic {
	label := "Play video"
	if v.want {
		label = "Pause video"
	}
	return &ui.Semantic{Role: ui.RoleButton, Label: label}
}

func (v *View) OnHoverChange(on bool) {
	v.hovered = on
	if !on {
		v.overBar = false
	}
	v.Repaint()
}

func (v *View) OnPointerHover(x, y float32) {
	over := v.barShown() && ui.Contains(gfx.Inflate(v.bar().track, 6), x, y)
	if over != v.overBar {
		v.overBar = over
		v.Repaint()
	}
}

func (v *View) OnPointerDown(x, y float32, _ int) {
	if v.UI != nil {
		v.UI.FocusWidget(v)
	}
	if !v.barShown() || !ui.Contains(v.bar().area, x, y) {
		v.toggle()
		return
	}
	c := v.bar()
	switch {
	case ui.Contains(c.play, x, y):
		v.toggle()
	case ui.Contains(c.mute, x, y):
		v.toggleMute()
	case c.track.W > 0 && ui.Contains(gfx.Inflate(c.track, 6), x, y) && v.st.duration > 0:
		v.scrubbing = true
		v.scrubAt(x)
	}
}

func (v *View) OnPointerDrag(x, _ float32) {
	if v.scrubbing {
		v.scrubAt(x)
	}
}

func (v *View) OnPointerUp(x, _ float32) {
	if v.scrubbing {
		v.scrubAt(x)
		v.scrubbing = false
		v.Repaint()
	}
}

func (v *View) scrubAt(x float32) {
	t := v.bar().track
	f := float64(min(max((x-t.X)/max(t.W, 1), 0), 1))
	v.scrubTo = f * v.st.duration
	v.seek(v.scrubTo)
}

func (v *View) OnKey(k ui.Key) bool {
	if k.Meta || k.Ctrl || k.Alt {
		return false
	}
	switch k.Name {
	case " ", "Enter", "k":
		v.toggle()
	case "m":
		v.toggleMute()
	case "Left":
		v.seek(v.st.time - 5)
	case "Right":
		v.seek(v.st.time + 5)
	default:
		return false
	}
	return true
}
