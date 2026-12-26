//go:build js && wasm

package main

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"syscall/js"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/glx"
	"github.com/nullentropy/caution/internal/terminal/gpu/glgpu"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	_ "github.com/nullentropy/caution/internal/terminal/video"
	"github.com/nullentropy/caution/wire"
)

var (
	u    *ui.UI
	r    *render.Renderer
	sess *proto.Session

	dpr          float32 = 1
	zoom         float32 = 1
	lastW, lastH float32
	dirty        = true
	posted       bool
	animating    bool
)

func host() js.Value { return js.Global().Get("__cautionHost") }

func fetchBytes(src string) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	onResp := js.FuncOf(func(_ js.Value, args []js.Value) any {
		resp := args[0]
		if !resp.Get("ok").Bool() {
			return js.Global().Get("Promise").Call("reject", "GET "+src+": "+strconv.Itoa(resp.Get("status").Int()))
		}
		return resp.Call("arrayBuffer")
	})
	onBuf := js.FuncOf(func(_ js.Value, args []js.Value) any {
		u8 := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, u8.Length())
		js.CopyBytesToGo(data, u8)
		ch <- result{data: data}
		return nil
	})
	onErr := js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "fetch failed"
		if len(args) > 0 {
			if args[0].Type() == js.TypeObject {
				msg = args[0].Get("message").String()
			} else {
				msg = args[0].String()
			}
		}
		ch <- result{err: errors.New(msg)}
		return nil
	})
	defer onResp.Release()
	defer onBuf.Release()
	defer onErr.Release()
	js.Global().Call("fetch", src).Call("then", onResp).Call("then", onBuf).Call("catch", onErr)
	r := <-ch
	return r.data, r.err
}

func call(method string, args ...any) js.Value { return host().Call(method, args...) }

var (
	pumpPort   js.Value
	pumpPosted bool
)

func pumpHidden() {
	if pumpPosted || !js.Global().Get("document").Get("hidden").Truthy() {
		return
	}
	if pumpPort.IsUndefined() {
		mc := js.Global().Get("MessageChannel").New()
		mc.Get("port1").Set("onmessage", js.FuncOf(func(js.Value, []js.Value) any {
			pumpPosted = false
			if js.Global().Get("document").Get("hidden").Truthy() {
				sess.Pump()
			}
			return nil
		}))
		pumpPort = mc.Get("port2")
	}
	pumpPosted = true
	pumpPort.Call("postMessage", 0)
}

func main() {
	glx.SetContext(host().Get("gl"))
	if err := glx.Init(); err != nil {
		println("caution:", err.Error())
		return
	}
	var err error
	if r, err = render.New(glgpu.New()); err != nil {
		println("caution: renderer:", err.Error())
		return
	}

	u = ui.New()
	u.HostText = true
	u.Measure = func(f gfx.Font, s string) *text.Run { return r.Shaper.Shape(f, dpr, s) }
	u.Join = func(f gfx.Font, s string, head *text.Run, glyphs int, tail *text.Run, x float32) {
		r.Shaper.Join(f, dpr, s, head, glyphs, tail, x)
	}
	u.TextSize = r.Shaper.Size
	u.OnInvalidate = func() {
		dirty = true
		if !posted {
			posted = true
			call("invalidate")
		}
	}
	cursor := ""
	u.SetCursor = func(name string) {
		if name != cursor {
			cursor = name
			call("setCursor", name)
		}
	}
	u.WriteClipboard = func(s string) { call("writeClipboard", s) }
	u.SaveFile = func(name string, data []byte) {
		b := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(b, data)
		call("saveFile", name, b)
	}
	r.Images.OnLoad = func() { call("invalidate") }

	sid := ""
	if v := host().Get("sid"); v.Type() == js.TypeString {
		sid = v.String()
	}
	child = host().Get("child").Truthy()
	cfg := proto.Config{
		URL:  host().Get("url").String(),
		Dial: dial,
		SID:  sid,
		Wake: func() {
			call("invalidate")
			pumpHidden()
		},
		ViewSize: func() (int, int) {
			if lastW == 0 {
				v := call("viewSize")
				return int(float32(v.Index(0).Float()) / zoom), int(float32(v.Index(1).Float()) / zoom)
			}
			return int(lastW), int(lastH)
		},
		DPR: startDPR(),
		SetMenu: func(menus []proto.MenuSpec) {
			u.SetMenubar(proto.MenubarSpec(menus), func(id int) { sess.Event(0, wire.EvMenu, id) })
		},
		SetTitle:     setTitle,
		Window:       window,
		SetCookie:    func(raw string) { call("setCookie", raw) },
		Preload:      r.Images.Preload,
		PreloadSound: func(src string) { call("preloadSound", src) },
		Play:         func(src string, loop bool) { call("play", src, loop) },
		Stop:         func(src string) { call("stop", src) },
		OnMount:      func(sid string) { call("mounted", sid) },
		OnBundle:     func(hash string) { call("bundle", hash) },
		Fonts:        r.Fonts,
		Fetch:        fetchBytes,
		Request:      clientRequest,
		System:       watchSystem(),
		SetZoom: func(z float32) {
			if z != zoom {
				zoom = z
				u.InvalidateAll()
			}
		},
		SetTextScale: func(ui, mono float32) {
			if r.Shaper.SetScale(ui, mono) {
				u.Remeasure()
			}
		},
		OpenWindow: func(token, title string, f [4]int) { call("openWindow", token, title, f[0], f[1], f[2], f[3]) },
		Child:      child,
	}
	if child {
		cfg.SetFrame = func(f [4]int) { call("setFrame", f[0], f[1], f[2], f[3]) }
		cfg.Frame = func() [4]int {
			v := call("frame")
			return [4]int{v.Index(0).Int(), v.Index(1).Int(), v.Index(2).Int(), v.Index(3).Int()}
		}
	}
	sess = proto.NewSession(u, cfg)

	js.Global().Set("__cautionTerm", map[string]any{
		"paint":        js.FuncOf(paint),
		"tickIn":       js.FuncOf(tickIn),
		"tick":         js.FuncOf(tick),
		"pointerDown":  js.FuncOf(pointerDown),
		"pointerMove":  js.FuncOf(pointerMove),
		"pointerUp":    js.FuncOf(pointerUp),
		"rightDown":    js.FuncOf(rightDown),
		"rightUp":      js.FuncOf(rightUp),
		"contextClick": js.FuncOf(contextClick),
		"aux":          js.FuncOf(aux),
		"wheel":        js.FuncOf(wheel),
		"keyDown":      js.FuncOf(keyDown),
		"capturing":    js.FuncOf(capturing),
		"textSync":     js.FuncOf(textSync),
		"textState":    js.FuncOf(textState),
		"blur":         js.FuncOf(blur),
		"semantics":    js.FuncOf(semantics),
		"activate":     js.FuncOf(activate),
		"fullscreen":   js.FuncOf(fullscreen),
		"reduceMotion": js.FuncOf(reduceMotion),
		"focus":        js.FuncOf(focus),
		"visible":      js.FuncOf(visible),
		"fileDrag":     js.FuncOf(fileDrag),
		"fileDropCap":  js.FuncOf(fileDropCap),
		"fileDrop":     js.FuncOf(fileDrop),
		"windowClosed": js.FuncOf(windowClosed),
		"frameChanged": js.FuncOf(frameChanged),
	})
	select {}
}

const (
	frameSkipped = iota
	frameFull
	frameDamage
	framePartial
)

// the canvas rounds to whole device pixels, so paint ends up with this ratio and not devicePixelRatio
func startDPR() float32 {
	ratio := js.Global().Get("devicePixelRatio")
	if ratio.Type() != js.TypeNumber {
		return 1
	}
	lw := call("viewSize").Index(0).Float()
	if lw <= 0 {
		return float32(ratio.Float())
	}
	return float32(max(1, math.Round(lw*ratio.Float()))) / float32(lw)
}

func paint(_ js.Value, a []js.Value) any {
	posted = false
	z := zoom
	w, h := float32(a[0].Float())/z, float32(a[1].Float())/z
	devW, devH := int32(a[2].Int()), int32(a[3].Int())
	now := float32(a[4].Float())
	if w == 0 || h == 0 {
		return []any{0, frameSkipped, 0}
	}
	if d := float32(devW) / w; d != dpr {
		dpr = d
		u.NoteDPR(d)
		sess.NoteDPR(d)
	}
	if w != lastW || h != lastH {
		if lastW != 0 {
			sess.NoteResize(int(w), int(h))
		}
		lastW, lastH = w, h
	}
	if r.Restore() {
		u.InvalidateAll()
	}
	if r.Lost() {
		sess.Pump()
		return []any{0, frameSkipped, 0}
	}
	if r.Images.Upload() {
		u.ImagesChanged()
	}
	sess.Pump()
	if zoom != z {
		return []any{0, frameSkipped, 0}
	}
	fr := render.Frame{ViewW: w, ViewH: h, DevW: devW, DevH: devH, Time: now}
	kind := frameSkipped
	full := func() {
		dl := nextList()
		u.BuildFrame(dl, w, h)
		animating = dl.WantsAnimation()
		before := r.Frames.Damage
		if res := r.Render(dl, *ui.Tok("bg"), fr); !res.Empty && !res.Oversized && !res.Stopped {
			shown = dl
		}
		kind = frameFull
		if r.Frames.Damage != before {
			kind = frameDamage
		}
	}
	if dirty {
		dirty = false
		full()
	} else if animating && !r.AnimationIsInvisible() {
		if r.RenderPartial(*ui.Tok("bg"), fr) {
			kind = framePartial
		} else {
			full()
		}
	}
	on := 0
	if animating {
		on = 1
	}
	if kind != frameSkipped && r.Held() > 0 {
		if trim == nil {
			trim = time.AfterFunc(render.TrimAfter, r.Trim)
		} else {
			trim.Reset(render.TrimAfter)
		}
	}
	return []any{on, kind, float64(r.AnimationEvery()) / float64(time.Millisecond)}
}

var trim *time.Timer

var (
	lists        [3]gfx.DisplayList
	built, shown *gfx.DisplayList
)

func nextList() *gfx.DisplayList {
	var dl *gfx.DisplayList
	for i := range lists {
		if l := &lists[i]; l != built && l != shown {
			dl = l
			break
		}
	}
	dl.Cmds = dl.Cmds[:0]
	dl.GeomAnimation = false
	built = dl
	return dl
}

func focus(_ js.Value, a []js.Value) any {
	sess.NoteFocus(a[0].Bool())
	return nil
}

func visible(_ js.Value, a []js.Value) any {
	sess.NoteVisible(a[0].Bool())
	return nil
}

func fileDrag(_ js.Value, a []js.Value) any {
	sess.NoteFileDrag(a[0].Bool())
	return nil
}

func fileDropCap(js.Value, []js.Value) any { return float64(sess.FileDropCap()) }

func fileDrop(_ js.Value, a []js.Value) any {
	list := a[2]
	files := make([]proto.DropFile, list.Length())
	for i := range files {
		f := list.Index(i)
		data := make([]byte, f.Get("data").Get("length").Int())
		js.CopyBytesToGo(data, f.Get("data"))
		files[i] = proto.DropFile{Name: f.Get("name").String(), Type: f.Get("type").String(), Data: data}
	}
	x, y := xy(a)
	go sess.NoteFileDrop(files, float64(x), float64(y))
	return nil
}

func reduceMotion(_ js.Value, a []js.Value) any {
	u.SetSystemReducedMotion(a[0].Bool())
	return nil
}

func tickIn(js.Value, []js.Value) any {
	d := u.TickIn()
	if r := sess.ResizeIn(); r > 0 && (d == 0 || r < d) {
		d = r
	}
	return float64(d / time.Millisecond)
}

func tick(js.Value, []js.Value) any {
	u.NoteTick()
	dirty = true
	return nil
}

func xy(a []js.Value) (float32, float32) {
	return float32(a[0].Float()) / zoom, float32(a[1].Float()) / zoom
}

func pointerDown(_ js.Value, a []js.Value) any { u.PointerDown(xy(a)); return nil }
func pointerMove(_ js.Value, a []js.Value) any { u.PointerMove(xy(a)); return nil }
func pointerUp(_ js.Value, a []js.Value) any   { u.PointerUp(xy(a)); return nil }
func rightUp(_ js.Value, a []js.Value) any     { u.RightUp(xy(a)); return nil }
func contextClick(_ js.Value, a []js.Value) any {
	u.ContextClick(xy(a))
	return nil
}

func rightDown(_ js.Value, a []js.Value) any {
	x, y := xy(a)
	return u.RightDown(x, y)
}

func aux(_ js.Value, a []js.Value) any {
	u.AuxDown(a[0].Int())
	return nil
}

func wheel(_ js.Value, a []js.Value) any {
	x, y := xy(a)
	u.Wheel(x, y, float32(a[2].Float()), float32(a[3].Float()))
	return nil
}

func keyDown(_ js.Value, a []js.Value) any {
	k := ui.Key{Name: a[0].String(), Meta: a[1].Bool(), Ctrl: a[2].Bool(), Shift: a[3].Bool(), Alt: a[4].Bool()}
	if len(a) > 5 && a[5].Type() == js.TypeString {
		k.Text = a[5].String()
	}
	return u.KeyDown(k)
}

func capturing(js.Value, []js.Value) any { return u.Capturing() }

func textSync(_ js.Value, a []js.Value) any {
	u.SyncText(a[0].String(), a[1].Int(), a[2].Int(), a[3].Bool())
	return nil
}

func textState(js.Value, []js.Value) any {
	st, ok := u.FocusedText()
	if !ok {
		return nil
	}
	b := st.Bounds
	return []any{
		st.Value, st.SelStart, st.SelEnd, st.Multiline, st.Placeholder,
		b.X * zoom, b.Y * zoom, b.W * zoom, b.H * zoom,
	}
}

func blur(js.Value, []js.Value) any {
	u.FocusWidget(nil)
	return nil
}

func fullscreen(_ js.Value, a []js.Value) any {
	sess.NoteFullscreen(a[0].Bool())
	return nil
}

type semJSON struct {
	ID       int          `json:"id"`
	Role     string       `json:"role"`
	Label    string       `json:"label"`
	Checked  bool         `json:"checked,omitempty"`
	Disabled bool         `json:"disabled,omitempty"`
	Value    string       `json:"value,omitempty"`
	RowCount int          `json:"rowCount,omitempty"`
	Focused  bool         `json:"focused,omitempty"`
	Bounds   [4]float32   `json:"bounds"`
	Rows     []semRowJSON `json:"rows,omitempty"`
}

type semRowJSON struct {
	Index    int        `json:"index"`
	Label    string     `json:"label"`
	Selected bool       `json:"selected"`
	Bounds   [4]float32 `json:"bounds"`
}

func rectJSON(r gfx.Rect) [4]float32 {
	return [4]float32{r.X * zoom, r.Y * zoom, r.W * zoom, r.H * zoom}
}

type semDiffJSON struct {
	Set   []semJSON `json:"set"`
	Gone  []int     `json:"gone,omitempty"`
	Focus int       `json:"focus,omitempty"`
}

func semantics(js.Value, []js.Value) any {
	d, changed := u.SemanticChanges()
	if !changed {
		return ""
	}
	out := semDiffJSON{Set: make([]semJSON, 0, len(d.Set)), Gone: d.Gone, Focus: d.Focus}
	for _, n := range d.Set {
		j := semJSON{
			ID: n.ID, Role: string(n.Role), Label: n.Label, Checked: n.Checked, Disabled: n.Disabled, Value: n.Value,
			RowCount: n.RowCount, Focused: n.Focused, Bounds: rectJSON(n.Bounds),
		}
		for _, r := range n.Rows {
			j.Rows = append(j.Rows, semRowJSON{Index: r.Index, Label: r.Label, Selected: r.Selected, Bounds: rectJSON(r.Bounds)})
		}
		out.Set = append(out.Set, j)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func activate(_ js.Value, a []js.Value) any {
	if w := u.SemanticWidget(a[0].Int()); w != nil {
		u.Activate(w, a[1].Int())
	}
	return nil
}
