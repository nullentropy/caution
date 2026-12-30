//go:build linux && (amd64 || arm64)

package video

import (
	"errors"
	"math"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/nullentropy/caution/internal/terminal/gpu"
)

const sendsHeaders = true

const (
	mpvFormatString = 1
	mpvFormatFlag   = 3
	mpvFormatInt64  = 4
	mpvFormatDouble = 5

	mpvEventShutdown        = 1
	mpvEventEndFile         = 7
	mpvEventFileLoaded      = 8
	mpvEventPlaybackRestart = 21
	mpvEventPropertyChange  = 22

	mpvEndError = 4

	renderAPIType  = 1
	renderSWSize   = 17
	renderSWFormat = 18
	renderSWStride = 19
	renderSWBuffer = 20
	renderUpdate   = 1
)

type mpvEvent struct {
	id    int32
	err   int32
	reply uint64
	data  unsafe.Pointer
}

type mpvProperty struct {
	name   *byte
	format int32
	data   unsafe.Pointer
}

type mpvEndFile struct {
	reason int32
	err    int32
}

type renderParam struct {
	kind int32
	data unsafe.Pointer
}

type libmpv struct {
	create           func() uintptr
	initialize       func(h uintptr) int32
	setOptionString  func(h uintptr, name, value string) int32
	setPropertyAsync func(h uintptr, reply uint64, name string, format int32, data unsafe.Pointer) int32
	getProperty      func(h uintptr, name string, format int32, data *int64) int32
	command          func(h uintptr, args **byte) int32
	commandAsync     func(h uintptr, reply uint64, args **byte) int32
	observe          func(h uintptr, reply uint64, name string, format int32) int32
	waitEvent        func(h uintptr, timeout float64) *mpvEvent
	wakeup           func(h uintptr)
	destroy          func(h uintptr)
	errorString      func(code int32) string
	renderCreate     func(ctx *uintptr, h uintptr, params *renderParam) int32
	renderOnUpdate   func(ctx uintptr, cb uintptr, id uintptr)
	renderUpdate     func(ctx uintptr) uint64
	render           func(ctx uintptr, params *renderParam) int32
	renderFree       func(ctx uintptr)
	updated          uintptr
}

var (
	mpvPlayers sync.Map
	mpvIDs     atomic.Uintptr
)

var loadMPV = sync.OnceValues(func() (*libmpv, error) {
	var lib uintptr
	var err error
	for _, name := range []string{"libmpv.so.2", "libmpv.so.1"} {
		if lib, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			break
		}
	}
	if err != nil {
		return nil, errors.New("libmpv is not installed (looked for libmpv.so.2 and libmpv.so.1)")
	}
	m := &libmpv{}
	purego.RegisterLibFunc(&m.create, lib, "mpv_create")
	purego.RegisterLibFunc(&m.initialize, lib, "mpv_initialize")
	purego.RegisterLibFunc(&m.setOptionString, lib, "mpv_set_option_string")
	purego.RegisterLibFunc(&m.setPropertyAsync, lib, "mpv_set_property_async")
	purego.RegisterLibFunc(&m.getProperty, lib, "mpv_get_property")
	purego.RegisterLibFunc(&m.command, lib, "mpv_command")
	purego.RegisterLibFunc(&m.commandAsync, lib, "mpv_command_async")
	purego.RegisterLibFunc(&m.observe, lib, "mpv_observe_property")
	purego.RegisterLibFunc(&m.waitEvent, lib, "mpv_wait_event")
	purego.RegisterLibFunc(&m.wakeup, lib, "mpv_wakeup")
	purego.RegisterLibFunc(&m.destroy, lib, "mpv_terminate_destroy")
	purego.RegisterLibFunc(&m.errorString, lib, "mpv_error_string")
	purego.RegisterLibFunc(&m.renderCreate, lib, "mpv_render_context_create")
	purego.RegisterLibFunc(&m.renderOnUpdate, lib, "mpv_render_context_set_update_callback")
	purego.RegisterLibFunc(&m.renderUpdate, lib, "mpv_render_context_update")
	purego.RegisterLibFunc(&m.render, lib, "mpv_render_context_render")
	purego.RegisterLibFunc(&m.renderFree, lib, "mpv_render_context_free")
	m.updated = purego.NewCallback(func(id uintptr) {
		if p, ok := mpvPlayers.Load(id); ok {
			p.(*mpvPlayer).poke()
		}
	})
	return m, nil
})

type mpvPlayer struct {
	m      *libmpv
	h, ctx uintptr
	id     uintptr
	notify func()
	kick   chan struct{}
	done   chan struct{}
	quit   atomic.Bool
	redraw atomic.Bool
	want   atomic.Uint64
	drawn  sync.WaitGroup

	mu                 sync.Mutex
	loaded, restarted  bool
	paused, eof        bool
	loop, fresh, shown bool
	duration, time     float64
	vw, vh             int
	err                string
	front, back        []byte
	fw, fh             int
	told               time.Time
	dev                gpu.Device
	tex                gpu.Texture
	tw, th             int
}

func cstrings(args []string, pin *runtime.Pinner) **byte {
	ptrs := make([]*byte, len(args)+1)
	for i, a := range args {
		b := append([]byte(a), 0)
		pin.Pin(&b[0])
		ptrs[i] = &b[0]
	}
	pin.Pin(&ptrs[0])
	return &ptrs[0]
}

func open(src string, headers map[string]string, notify func()) (player, error) {
	m, err := loadMPV()
	if err != nil {
		return nil, err
	}
	h := m.create()
	if h == 0 {
		return nil, errors.New("libmpv could not start")
	}
	for _, o := range [][2]string{
		{"vo", "libmpv"}, {"keep-open", "yes"}, {"pause", "yes"}, {"idle", "yes"},
		{"ytdl", "no"}, {"load-scripts", "no"}, {"osc", "no"}, {"sid", "no"}, {"audio-display", "no"},
	} {
		m.setOptionString(h, o[0], o[1])
	}
	if rc := m.initialize(h); rc < 0 {
		m.destroy(h)
		return nil, errors.New("libmpv: " + m.errorString(rc))
	}
	p := &mpvPlayer{m: m, h: h, id: mpvIDs.Add(1), notify: notify, kick: make(chan struct{}, 1), done: make(chan struct{}), paused: true}
	api := []byte("sw\x00")
	params := [2]renderParam{{renderAPIType, unsafe.Pointer(&api[0])}}
	var pin runtime.Pinner
	pin.Pin(&api[0])
	pin.Pin(&params[0])
	rc := m.renderCreate(&p.ctx, h, &params[0])
	pin.Unpin()
	if rc < 0 {
		m.destroy(h)
		return nil, errors.New("libmpv: " + m.errorString(rc))
	}
	mpvPlayers.Store(p.id, p)
	m.renderOnUpdate(p.ctx, m.updated, p.id)
	for k, v := range headers {
		p.run(false, "change-list", "http-header-fields", "append", k+": "+v)
	}
	for _, o := range []struct {
		name   string
		format int32
	}{
		{"time-pos", mpvFormatDouble}, {"duration", mpvFormatDouble}, {"pause", mpvFormatFlag},
		{"eof-reached", mpvFormatFlag}, {"dwidth", mpvFormatInt64}, {"dheight", mpvFormatInt64},
	} {
		m.observe(h, 0, o.name, o.format)
	}
	p.drawn.Add(1)
	go p.draw()
	go p.events()
	p.run(true, "loadfile", src)
	return p, nil
}

func (p *mpvPlayer) run(async bool, args ...string) {
	var pin runtime.Pinner
	defer pin.Unpin()
	if async {
		p.m.commandAsync(p.h, 0, cstrings(args, &pin))
	} else {
		p.m.command(p.h, cstrings(args, &pin))
	}
}

func (p *mpvPlayer) set(name, value string) {
	var pin runtime.Pinner
	defer pin.Unpin()
	b := append([]byte(value), 0)
	pin.Pin(&b[0])
	ptr := &b[0]
	pin.Pin(&ptr)
	p.m.setPropertyAsync(p.h, 0, name, mpvFormatString, unsafe.Pointer(&ptr))
}

func yesNo(on bool) string {
	if on {
		return "yes"
	}
	return "no"
}

func (p *mpvPlayer) play() {
	p.mu.Lock()
	eof := p.eof
	p.mu.Unlock()
	if eof {
		p.run(true, "seek", "0", "absolute")
	}
	p.set("pause", "no")
}

func (p *mpvPlayer) pause()              { p.set("pause", "yes") }
func (p *mpvPlayer) setMuted(on bool)    { p.set("mute", yesNo(on)) }
func (p *mpvPlayer) setVolume(v float64) { p.set("volume", strconv.FormatFloat(v*100, 'f', 1, 64)) }

func (p *mpvPlayer) seek(t float64) {
	p.run(true, "seek", strconv.FormatFloat(t, 'f', 3, 64), "absolute")
}

func (p *mpvPlayer) setLoop(on bool) {
	p.mu.Lock()
	p.loop = on
	p.mu.Unlock()
	if on {
		p.set("loop-file", "inf")
	} else {
		p.set("loop-file", "no")
	}
}

func (p *mpvPlayer) setSize(w, h int) {
	if p.want.Swap(uint64(w)<<32|uint64(uint32(h))) != uint64(w)<<32|uint64(uint32(h)) {
		p.again()
	}
}

func (p *mpvPlayer) again() {
	p.redraw.Store(true)
	p.poke()
}

func (p *mpvPlayer) poke() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

func (p *mpvPlayer) state() state {
	p.mu.Lock()
	defer p.mu.Unlock()
	return state{
		ready: p.loaded && (p.vw > 0 || p.restarted), duration: p.duration, width: p.vw, height: p.vh, time: p.time,
		playing: p.loaded && !p.paused && !p.eof, ended: p.eof && !p.loop,
		fresh: p.fresh, shown: p.shown, err: p.err,
	}
}

func (p *mpvPlayer) events() {
	for {
		ev := p.m.waitEvent(p.h, -1)
		if p.quit.Load() || ev.id == mpvEventShutdown {
			break
		}
		switch ev.id {
		case mpvEventFileLoaded:
			p.mu.Lock()
			p.loaded = true
			p.mu.Unlock()
			p.notify()
		case mpvEventPlaybackRestart:
			// the size only shows up as a property change after this event
			w, h := p.size()
			p.mu.Lock()
			if w > 0 && h > 0 {
				p.vw, p.vh = w, h
			}
			p.loaded, p.restarted = true, true
			p.mu.Unlock()
			p.notify()
		case mpvEventEndFile:
			if e := (*mpvEndFile)(ev.data); e.reason == mpvEndError {
				p.mu.Lock()
				p.err = p.m.errorString(e.err)
				p.mu.Unlock()
				p.notify()
			}
		case mpvEventPropertyChange:
			p.changed((*mpvProperty)(ev.data))
		}
	}
	close(p.done)
	p.drawn.Wait()
	p.m.renderFree(p.ctx)
	p.m.destroy(p.h)
}

func (p *mpvPlayer) size() (int, int) {
	var w, h int64
	if p.m.getProperty(p.h, "dwidth", mpvFormatInt64, &w) < 0 || p.m.getProperty(p.h, "dheight", mpvFormatInt64, &h) < 0 {
		return 0, 0
	}
	return int(w), int(h)
}

func (p *mpvPlayer) changed(prop *mpvProperty) {
	name := unsafe.String(prop.name, cstrlen(prop.name))
	if prop.data == nil {
		return
	}
	p.mu.Lock()
	tick := true
	switch name {
	case "time-pos":
		p.time = *(*float64)(prop.data)
		tick = time.Since(p.told) >= 250*time.Millisecond || p.paused
	case "duration":
		p.duration = *(*float64)(prop.data)
	case "pause":
		p.paused = *(*int32)(prop.data) != 0
	case "eof-reached":
		p.eof = *(*int32)(prop.data) != 0
	case "dwidth":
		p.vw = int(*(*int64)(prop.data))
		defer p.again()
	case "dheight":
		p.vh = int(*(*int64)(prop.data))
		defer p.again()
	}
	if tick {
		p.told = time.Now()
	}
	p.mu.Unlock()
	if tick {
		p.notify()
	}
}

func cstrlen(s *byte) int {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(s), n)) != 0 {
		n++
	}
	return n
}

// drawing has to run here and not the render thread cuz that'll skip views
// that are off screen, which will make mpv stall when a frame it announced
// isn't rendered
func (p *mpvPlayer) draw() {
	defer p.drawn.Done()
	for {
		select {
		case <-p.done:
			return
		case <-p.kick:
		}
		if p.m.renderUpdate(p.ctx)&renderUpdate == 0 && !p.redraw.Swap(false) {
			continue
		}
		p.mu.Lock()
		vw, vh := p.vw, p.vh
		p.mu.Unlock()
		w, h := fitSize(vw, vh, p.want.Load())
		if w == 0 {
			continue
		}
		if len(p.back) < w*h*4 {
			p.back = make([]byte, w*h*4)
		}
		buf := p.back[:w*h*4]
		size := [2]int32{int32(w), int32(h)}
		stride := uintptr(w * 4)
		format := []byte("rgb0\x00")
		params := [5]renderParam{
			{renderSWSize, unsafe.Pointer(&size)},
			{renderSWFormat, unsafe.Pointer(&format[0])},
			{renderSWStride, unsafe.Pointer(&stride)},
			{renderSWBuffer, unsafe.Pointer(&buf[0])},
		}
		var pin runtime.Pinner
		pin.Pin(&size)
		pin.Pin(&format[0])
		pin.Pin(&stride)
		pin.Pin(&buf[0])
		pin.Pin(&params[0])
		rc := p.m.render(p.ctx, &params[0])
		pin.Unpin()
		if rc < 0 {
			continue
		}
		px := unsafe.Slice((*uint32)(unsafe.Pointer(&buf[0])), w*h)
		for i := range px {
			px[i] |= 0xff000000
		}
		p.mu.Lock()
		p.front, p.back = p.back, p.front
		p.fw, p.fh, p.fresh = w, h, true
		paused := p.paused || p.eof
		p.mu.Unlock()
		if paused {
			p.notify()
		}
	}
}

func fitSize(vw, vh int, want uint64) (int, int) {
	if vw <= 0 || vh <= 0 {
		return 0, 0
	}
	tw, th := float64(want>>32), float64(uint32(want))
	scale := 1.0
	if tw > 0 && th > 0 {
		scale = math.Min(1, math.Max(tw/float64(vw), th/float64(vh)))
	}
	return max(int(math.Round(float64(vw)*scale)), 1), max(int(math.Round(float64(vh)*scale)), 1)
}

func (p *mpvPlayer) frame(dev gpu.Device) (gpu.Texture, int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.fresh {
		return p.tex, p.tw, p.th
	}
	p.fresh = false
	if p.tex == nil || p.tw != p.fw || p.th != p.fh {
		if p.tex != nil {
			p.dev.DeleteTexture(p.tex)
			p.tex = nil
		}
		t, err := dev.NewTexture(p.fw, p.fh, gpu.Linear, gpu.RGBA8)
		if err != nil {
			return nil, 0, 0
		}
		p.dev, p.tex, p.tw, p.th = dev, t, p.fw, p.fh
	}
	if dev.WriteTexture(p.tex, 0, p.front[:p.fw*p.fh*4]) == nil {
		p.shown = true
	}
	if p.paused || p.eof {
		p.notify()
	}
	return p.tex, p.tw, p.th
}

func (p *mpvPlayer) close() {
	mpvPlayers.Delete(p.id)
	p.quit.Store(true)
	p.m.wakeup(p.h)
	p.mu.Lock()
	if p.tex != nil {
		p.dev.DeleteTexture(p.tex)
		p.tex = nil
	}
	p.mu.Unlock()
}
