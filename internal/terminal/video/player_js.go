//go:build js

package video

import (
	"math"
	"syscall/js"

	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/proto"
)

const sendsHeaders = false

type frameWriter interface {
	WriteFrame(t gpu.Texture, frame any) error
}

type jsPlayer struct {
	el     js.Value
	funcs  []js.Func
	notify func()

	fresh, refused, shown bool
	err                   string

	dev  gpu.Device
	tex  gpu.Texture
	w, h int
}

func resolve(_ *proto.Server, src string) (string, error) { return src, nil }

var shelf = js.Undefined()

// browsers stop decoding a video if it isn't in the document
func hidden() js.Value {
	if shelf.IsUndefined() {
		doc := js.Global().Get("document")
		shelf = doc.Call("createElement", "div")
		shelf.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:1px;height:1px;overflow:hidden;opacity:0;pointer-events:none")
		doc.Get("body").Call("appendChild", shelf)
	}
	return shelf
}

func open(src string, _ map[string]string, notify func()) (player, error) {
	el := js.Global().Get("document").Call("createElement", "video")
	el.Set("crossOrigin", "anonymous")
	el.Set("playsInline", true)
	el.Set("preload", "auto")
	p := &jsPlayer{el: el, notify: notify}
	on := func(name string, fn func()) {
		f := js.FuncOf(func(js.Value, []js.Value) any { fn(); return nil })
		p.funcs = append(p.funcs, f)
		el.Call("addEventListener", name, f)
	}
	for _, name := range []string{"loadedmetadata", "durationchange", "timeupdate", "play", "playing", "pause", "ended"} {
		on(name, notify)
	}
	for _, name := range []string{"loadeddata", "seeked"} {
		on(name, func() { p.fresh = true; notify() })
	}
	on("error", func() {
		p.err = "the browser could not play this video"
		if e := el.Get("error"); e.Truthy() && e.Get("message").String() != "" {
			p.err = e.Get("message").String()
		}
		notify()
	})
	hidden().Call("appendChild", el)
	el.Set("src", src)
	return p, nil
}

func (p *jsPlayer) play() {
	p.refused = false
	if p.el.Get("ended").Bool() {
		p.el.Set("currentTime", 0)
	}
	promise := p.el.Call("play")
	if promise.Type() != js.TypeObject {
		return
	}
	var fail js.Func
	fail = js.FuncOf(func(_ js.Value, args []js.Value) any {
		fail.Release()
		if len(args) > 0 && args[0].Get("name").String() == "NotAllowedError" {
			p.refused = true
			p.notify()
		}
		return nil
	})
	promise.Call("catch", fail)
}

func (p *jsPlayer) pause()              { p.el.Call("pause") }
func (p *jsPlayer) seek(t float64)      { p.el.Set("currentTime", t) }
func (p *jsPlayer) setMuted(on bool)    { p.el.Set("muted", on) }
func (p *jsPlayer) setVolume(v float64) { p.el.Set("volume", v) }
func (p *jsPlayer) setLoop(on bool)     { p.el.Set("loop", on) }
func (p *jsPlayer) setSize(_, _ int)    {}

func seconds(v js.Value) float64 {
	f := v.Float()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func (p *jsPlayer) state() state {
	el := p.el
	ended := el.Get("ended").Bool()
	return state{
		ready:    el.Get("readyState").Int() >= 1,
		duration: seconds(el.Get("duration")),
		width:    el.Get("videoWidth").Int(),
		height:   el.Get("videoHeight").Int(),
		time:     seconds(el.Get("currentTime")),
		playing:  !el.Get("paused").Bool() && !ended,
		ended:    ended,
		refused:  p.refused,
		fresh:    p.fresh,
		shown:    p.shown,
		err:      p.err,
	}
}

func (p *jsPlayer) frame(dev gpu.Device) (gpu.Texture, int, int) {
	el := p.el
	if el.Get("readyState").Int() < 2 {
		return p.tex, p.w, p.h
	}
	if !p.fresh && el.Get("paused").Bool() {
		return p.tex, p.w, p.h
	}
	w, h := el.Get("videoWidth").Int(), el.Get("videoHeight").Int()
	fw, ok := dev.(frameWriter)
	if w == 0 || h == 0 || !ok {
		return p.tex, p.w, p.h
	}
	if p.tex == nil || p.w != w || p.h != h {
		if p.tex != nil {
			p.dev.DeleteTexture(p.tex)
			p.tex = nil
		}
		t, err := dev.NewTexture(w, h, gpu.Linear, gpu.RGBA8)
		if err != nil {
			return nil, 0, 0
		}
		p.dev, p.tex, p.w, p.h = dev, t, w, h
	}
	if fw.WriteFrame(p.tex, el) == nil {
		p.shown = true
	}
	if p.fresh {
		p.fresh = false
		p.notify()
	}
	return p.tex, p.w, p.h
}

func (p *jsPlayer) close() {
	p.el.Call("pause")
	p.el.Call("removeAttribute", "src")
	p.el.Call("load")
	p.el.Call("remove")
	for _, f := range p.funcs {
		f.Release()
	}
	p.funcs = nil
	if p.tex != nil {
		p.dev.DeleteTexture(p.tex)
		p.tex = nil
	}
}
