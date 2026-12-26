package terminal

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-gl/glfw/v3.3/glfw"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/pacer"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

type frameLoop struct {
	win  *glfw.Window
	dev  gpu.Device
	r    *render.Renderer
	u    *ui.UI
	sess *proto.Session
	out  presenter

	dirty     bool
	posted    bool
	animating bool
	hidden    bool
	live      bool

	lastDraw time.Time
	nextTick time.Time
	minFrame time.Duration

	dpr          float32
	toView       float32
	viewW, viewH float32
	devW, devH   int32
	viewSize     atomic.Uint64
	zoom         float32

	lists        [3]gfx.DisplayList
	built, shown *gfx.DisplayList
}

func (f *frameLoop) zoomed() float32 {
	if f.zoom > 0 {
		return f.zoom
	}
	return 1
}

// off macOS window coordinates can be pixels, so the view divides by the content scale
func (f *frameLoop) noteMetrics() {
	w, h := f.win.GetSize()
	fw, fh := f.win.GetFramebufferSize()
	z := f.zoomed()
	if w == 0 || fw == 0 {
		if f.dpr == 0 {
			f.dpr, f.toView = z, 1/z
		}
		return
	}
	f.dpr, f.toView = float32(fw)/float32(w), 1
	if runtime.GOOS != "darwin" {
		if sx, _ := f.win.GetContentScale(); sx > 0 {
			f.dpr = sx
			f.toView = float32(fw) / (sx * float32(w))
		}
	}
	f.dpr *= z
	f.toView /= z
	f.viewW, f.viewH = float32(w)*f.toView, float32(h)*f.toView
	f.devW, f.devH = int32(fw), int32(fh)
	f.viewSize.Store(uint64(uint32(f.viewW))<<32 | uint64(uint32(f.viewH)))
}

// the session reads this off the main thread
func (f *frameLoop) view() (int, int) {
	v := f.viewSize.Load()
	return int(v >> 32), int(uint32(v))
}

func (f *frameLoop) windowSize() (int, int) {
	z := f.zoomed()
	return int(f.viewW*z + 0.5), int(f.viewH*z + 0.5)
}

// u.prev and the renderer's retained list can differ after a frame the
// renderer skips, so three lists always leave one free
func (f *frameLoop) build(w, h float32) *gfx.DisplayList {
	var dl *gfx.DisplayList
	for i := range f.lists {
		if l := &f.lists[i]; l != f.built && l != f.shown {
			dl = l
			break
		}
	}
	dl.Cmds = dl.Cmds[:0]
	dl.GeomAnimation = false
	f.built = dl
	f.u.NoteDPR(f.dpr)
	f.u.BuildFrame(dl, w, h)
	return dl
}

func (f *frameLoop) render(dl *gfx.DisplayList, fr render.Frame) render.FrameResult {
	res := f.r.Render(dl, *ui.Tok("bg"), fr)
	if !res.Empty && !res.Oversized && !res.Stopped {
		f.shown = dl
	}
	return res
}

func (f *frameLoop) windowFrame() render.Frame {
	return render.Frame{
		ViewW: f.viewW, ViewH: f.viewH,
		DevW: f.devW, DevH: f.devH,
		Time: float32(glfw.GetTime()),
	}
}

func (f *frameLoop) fullDraw() {
	f.noteMetrics()
	fr := f.windowFrame()
	dl := f.build(fr.ViewW, fr.ViewH)
	fr.SkipUnpainted = !f.out.unshown
	res := f.render(dl, fr)
	f.animating = dl.WantsAnimation() && !res.Oversized && !res.Stopped && !res.Empty
	f.out.frame(res)
	f.lastDraw = time.Now()
	if tick := f.u.TickIn(); tick > 0 {
		f.nextTick = f.lastDraw.Add(tick)
	} else {
		f.nextTick = time.Time{}
	}
}

// during a live resize macOS runs a modal loop and the window loop sits in
// WaitEvents, so marking dirty alone would show the last frame stretched
func (f *frameLoop) liveDraw() {
	if !f.live {
		return
	}
	f.dirty = false
	f.fullDraw()
}

func (f *frameLoop) partialDraw() bool {
	if !f.r.RenderPartial(*ui.Tok("bg"), f.windowFrame()) {
		return false
	}
	f.out.present()
	f.lastDraw = time.Now()
	return true
}

const (
	firstRetry = 50 * time.Millisecond
	maxRetry   = 2 * time.Second
)

type presenter struct {
	dev     gpu.Device
	unshown bool
	wait    time.Duration
	retryAt time.Time
}

func (p *presenter) frame(res render.FrameResult) {
	if res.Oversized || res.Stopped || res.Empty {
		p.shown()
		return
	}
	if res.Painted || p.unshown {
		p.present()
	}
}

func (p *presenter) present() {
	framePresented.Add(1)
	if p.dev.Present() {
		p.shown()
		return
	}
	p.unshown = true
	p.wait = min(max(p.wait*2, firstRetry), maxRetry)
	p.retryAt = time.Now().Add(p.wait)
}

func (p *presenter) shown() {
	p.unshown = false
	p.wait = 0
}

func (p *presenter) retryIn(now time.Time) (time.Duration, bool) {
	if !p.unshown {
		return 0, false
	}
	return max(p.retryAt.Sub(now), 0), true
}

func (f *frameLoop) animatingVisibly() bool {
	return f.animating && !f.hidden && !f.r.AnimationIsInvisible()
}

type loopWait struct {
	animating, hidden   bool
	minFrame, sinceDraw time.Duration
	tick                time.Duration
	retry               time.Duration
	retrying            bool
}

const (
	pacerFloor = time.Second / 60
	frameSlack = 2 * time.Millisecond
)

func nextStep(w loopWait) (d time.Duration, ok bool) {
	switch {
	case w.animating:
		return max(w.minFrame-w.sinceDraw, 0), true
	case w.retrying && !w.hidden && (w.tick <= 0 || w.retry < w.tick):
		return w.retry, true
	case w.tick > 0 && !w.hidden:
		return w.tick, true
	}
	return 0, false
}

func pacerDelay(w loopWait) (time.Duration, bool) {
	d, ok := nextStep(w)
	return max(d, pacerFloor), ok
}

func (f *frameLoop) animEvery() time.Duration {
	return max(f.minFrame, f.r.AnimationEvery())
}

func (f *frameLoop) animDue() bool {
	return time.Since(f.lastDraw)+frameSlack >= f.animEvery()
}

func (f *frameLoop) loopWait() loopWait {
	retry, retrying := f.out.retryIn(time.Now())
	return loopWait{
		animating: f.animatingVisibly(),
		hidden:    f.hidden,
		minFrame:  f.animEvery(),
		sinceDraw: time.Since(f.lastDraw),
		tick:      f.u.TickIn(),
		retry:     retry,
		retrying:  retrying,
	}
}

func armPacer(w loopWait) {
	if d, ok := pacerDelay(w); ok {
		pacer.Arm(d)
	} else {
		pacer.Idle()
	}
}

func (f *frameLoop) step() {
	frameSteps.Add(1)
	f.posted = false
	if f.r.Held() > 0 && time.Since(f.lastDraw) >= render.TrimAfter {
		f.r.Trim()
	}
	if f.r.Images.Upload() {
		f.u.ImagesChanged()
	}
	f.sess.Pump()
	if !f.nextTick.IsZero() && !time.Now().Before(f.nextTick) {
		f.u.NoteTick()
		f.dirty = true
	}
	retry, pending := f.out.retryIn(time.Now())
	if (f.dirty || pending && retry == 0) && !f.hidden {
		f.dirty = false
		f.fullDraw()
	} else if f.animatingVisibly() && f.animDue() && !f.partialDraw() {
		f.fullDraw()
	}
}

func (f *frameLoop) run() {
	f.live = true
	pacer.Install(func(nested bool) {
		if nested {
			drainPool(f.step)
		}
		armPacer(f.loopWait())
	})
	for !f.win.ShouldClose() {
		drainPool(f.step)
		w := f.loopWait()
		armPacer(w)
		switch d, ok := nextStep(w); {
		case !ok && f.r.Held() > 0:
			glfw.WaitEventsTimeout(max(render.TrimAfter-time.Since(f.lastDraw), time.Millisecond).Seconds())
		case !ok:
			glfw.WaitEvents()
		case d > 0:
			glfw.WaitEventsTimeout(d.Seconds())
		default:
			glfw.PollEvents()
		}
	}
}

func (f *frameLoop) shot(o Options) error {
	inputs, err := parseShotInputs(o.Clicks)
	if err != nil {
		return err
	}
	target, capture, err := shotTarget(f.dev, o.W, o.H)
	if err != nil {
		return err
	}
	defer f.dev.DeleteTexture(target)
	frame := func(t float32) render.Frame {
		z := f.zoomed()
		f.dpr = 2 * z
		return render.Frame{
			ViewW: float32(o.W) / z, ViewH: float32(o.H) / z,
			DevW: int32(o.W * 2), DevH: int32(o.H * 2),
			Target: target, Time: t,
		}
	}
	start := glfw.GetTime()
	frames := max(o.Frames, 1)
	for i := range frames {
		at := (o.SettleMs + float64(i)*o.FrameMs) / 1000
		for glfw.GetTime()-start < at || !f.sess.Mounted() {
			f.sess.Pump()
			for len(inputs) > 0 && (glfw.GetTime()-start)*1000 >= inputs[0].atMs {
				f.replay(inputs[0])
				inputs = inputs[1:]
			}
			if f.r.Images.Upload() {
				f.u.InvalidateAll()
			}
			fr := frame(float32(glfw.GetTime() - start))
			if err := shotFailed(f.render(f.build(fr.ViewW, fr.ViewH), fr)); err != nil {
				return err
			}
			f.dev.Present()
			glfw.WaitEventsTimeout(0.02)
		}
		f.sess.Pump()
		fr := frame(float32(at))
		if err := shotFailed(f.render(f.build(fr.ViewW, fr.ViewH), fr)); err != nil {
			return err
		}
		path := o.Shot
		if frames > 1 {
			ext := filepath.Ext(path)
			path = fmt.Sprintf("%s-%02d%s", strings.TrimSuffix(path, ext), i, ext)
		}
		if err := capture(path); err != nil {
			return err
		}
		fmt.Println("wrote", path)
	}
	return nil
}

func (f *frameLoop) replay(in shotInput) {
	u := f.u
	z := f.zoomed()
	in.x, in.y, in.x2, in.y2 = in.x/z, in.y/z, in.x2/z, in.y2/z
	if in.kind == inputWheel {
		in.x2, in.y2 = in.x2*z, in.y2*z
	}
	switch in.kind {
	case inputMenu:
		if !menuPerform(in.menu) && (u.Menubar == nil || !u.Menubar.Perform(in.menu)) {
			fmt.Printf("menu probe: no item with id %d\n", in.menu)
		}
	case inputAux:
		u.AuxDown(in.aux)
	case inputType:
		for _, r := range in.typ {
			u.CharInput(r)
		}
	case inputKey:
		if strings.EqualFold(in.key, "alt") {
			u.ToggleMenubar()
		} else {
			u.KeyDown(parseKeyChord(in.key))
		}
	case inputMove:
		u.PointerMove(in.x, in.y)
	case inputRightClick:
		u.PointerMove(in.x, in.y)
		u.ContextClick(in.x, in.y)
	case inputDrag:
		u.PointerMove(in.x, in.y)
		u.PointerDown(in.x, in.y)
		u.PointerMove((in.x+in.x2)/2, (in.y+in.y2)/2)
		u.PointerMove(in.x2, in.y2)
		u.PointerUp(in.x2, in.y2)
	case inputRightDrag:
		u.PointerMove(in.x, in.y)
		if !u.RightDown(in.x, in.y) {
			u.ContextClick(in.x, in.y)
		}
		u.PointerMove((in.x+in.x2)/2, (in.y+in.y2)/2)
		u.PointerMove(in.x2, in.y2)
		u.RightUp(in.x2, in.y2)
	case inputWheel:
		u.Wheel(in.x, in.y, in.x2, in.y2)
	default:
		u.PointerMove(in.x, in.y)
		u.PointerDown(in.x, in.y)
		u.PointerUp(in.x, in.y)
	}
}
