package platform

/*
#cgo LDFLAGS: -framework Cocoa -framework Carbon -framework QuartzCore
#include <stdlib.h>
#include "cocoa_darwin.h"
*/
import "C"

import (
	"errors"
	"image"
	"sync/atomic"
	"time"
	"unsafe"
)

const Translucency = true

func Init(background bool) error {
	if C.pf_init(cbool(background)) == 0 {
		return errors.New("platform: cocoa init failed")
	}
	return nil
}

func Terminate() { C.pf_terminate() }

func Poll() { C.pf_poll() }

func Wait(d time.Duration) {
	if d < 0 {
		C.pf_wait(-1)
		return
	}
	C.pf_wait(C.double(d.Seconds()))
}

func Wake() { C.pf_wake() }

func Clipboard() string {
	p := C.pf_clipboard()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func SetClipboard(s string) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pf_set_clipboard(cs)
}

type window struct {
	id      uintptr
	ns      unsafe.Pointer
	view    unsafe.Pointer
	handler func(Event)
	closing atomic.Bool
}

var (
	windows = map[uintptr]*window{}
	lastID  uintptr
)

func NewWindow(o Options) (Window, error) {
	lastID++
	w := &window{id: lastID}
	title := C.CString(o.Title)
	defer C.free(unsafe.Pointer(title))
	co := C.pf_options{
		title: title, w: C.int(o.W), h: C.int(o.H),
		hidden: cbool(o.Hidden), fullscreen: cbool(o.Fullscreen), shaped: cbool(o.Shaped),
		translucent: cbool(o.Translucent), blur: cbool(o.Translucent && o.Blur),
		titlebar: C.int(o.Titlebar), hideCursor: cbool(o.HideCursor),
	}
	windows[w.id] = w
	w.ns = C.pf_window_new(C.uintptr_t(w.id), &co, &w.view)
	if w.ns == nil {
		delete(windows, w.id)
		return nil, errors.New("platform: no window")
	}
	return w, nil
}

//export cautionPfEvent
func cautionPfEvent(id C.uintptr_t, e *C.pf_event) {
	w := windows[uintptr(id)]
	if w == nil || w.handler == nil {
		return
	}
	ev := Event{Kind: Kind(e.kind), Action: Action(e.action), Mods: mods(e.flags), On: e.on != 0, X: float64(e.x), Y: float64(e.y)}
	switch ev.Kind {
	case EvKey:
		if e.key < C.ushort(len(macKeys)) {
			ev.Key = macKeys[e.key]
		}
		if e.name != nil {
			ev.Name = C.GoString(e.name)
		}
	case EvChar:
		ev.Char = rune(e.ch)
	case EvButton:
		ev.Button = Button(e.button)
	case EvDrop:
		for _, p := range unsafe.Slice(e.paths, e.npaths) {
			ev.Paths = append(ev.Paths, C.GoString(p))
		}
	case EvClose:
		w.closing.Store(true)
	}
	w.handler(ev)
}

// NSEventModifierFlags
func mods(f C.ulong) Mods {
	var m Mods
	if f&(1<<17) != 0 {
		m |= ModShift
	}
	if f&(1<<18) != 0 {
		m |= ModCtrl
	}
	if f&(1<<19) != 0 {
		m |= ModAlt
	}
	if f&(1<<20) != 0 {
		m |= ModSuper
	}
	return m
}

// kVK codes
var macKeys = func() (t [128]Key) {
	for i, c := range [26]uint8{0x00, 0x0b, 0x08, 0x02, 0x0e, 0x03, 0x05, 0x04, 0x22, 0x26, 0x28, 0x25, 0x2e,
		0x2d, 0x1f, 0x23, 0x0c, 0x0f, 0x01, 0x11, 0x20, 0x09, 0x0d, 0x07, 0x10, 0x06} {
		t[c] = KeyA + Key(i)
	}
	for i, c := range [10]uint8{0x1d, 0x12, 0x13, 0x14, 0x15, 0x17, 0x16, 0x1a, 0x1c, 0x19} {
		t[c] = Key0 + Key(i)
	}
	for i, c := range [12]uint8{0x7a, 0x78, 0x63, 0x76, 0x60, 0x61, 0x62, 0x64, 0x65, 0x6d, 0x67, 0x6f} {
		t[c] = KeyF1 + Key(i)
	}
	for c, k := range map[uint8]Key{
		0x30: KeyTab, 0x24: KeyEnter, 0x4c: KeyEnter, 0x31: KeySpace, 0x35: KeyEscape,
		0x33: KeyBackspace, 0x75: KeyDelete, 0x7b: KeyLeft, 0x7c: KeyRight, 0x7e: KeyUp,
		0x7d: KeyDown, 0x73: KeyHome, 0x77: KeyEnd, 0x74: KeyPageUp, 0x79: KeyPageDown,
		0x72: KeyInsert, 0x3a: KeyLeftAlt, 0x3d: KeyRightAlt,
	} {
		t[c] = k
	}
	return t
}()

func (w *window) SetHandler(fn func(Event)) { w.handler = fn }

func (w *window) Native() Native { return Native{Window: w.ns, View: w.view} }

func (w *window) Size() (int, int) {
	var x, y C.int
	C.pf_size(w.ns, &x, &y)
	return int(x), int(y)
}

func (w *window) Framebuffer() (int, int) {
	var x, y C.int
	C.pf_framebuffer(w.ns, &x, &y)
	return int(x), int(y)
}

func (w *window) Scale() float32 { return float32(C.pf_scale(w.ns)) }

func (w *window) Pos() (int, int) {
	var x, y C.int
	C.pf_pos(w.ns, &x, &y)
	return int(x), int(y)
}

func (w *window) SetPos(x, y int) { C.pf_set_pos(w.ns, C.int(x), C.int(y)) }

func (w *window) SetSize(width, height int) { C.pf_set_size(w.ns, C.int(width), C.int(height)) }

func (w *window) SetTitle(s string) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pf_set_title(w.ns, cs)
}

func (w *window) Show() { C.pf_show(w.ns) }

func (w *window) Hide() { C.pf_hide(w.ns) }

func (w *window) Maximize() { C.pf_maximize(w.ns) }

func (w *window) Restore() { C.pf_restore(w.ns) }

func (w *window) Maximized() bool { return C.pf_maximized(w.ns) != 0 }

func (w *window) Occluded() bool { return C.pf_occluded(w.ns) != 0 }

func (w *window) SetFullscreen(on bool) { C.pf_set_fullscreen(w.ns, cbool(on)) }

func (w *window) SetCursor(c Cursor) { C.pf_set_cursor(w.ns, C.int(c)) }

func (w *window) SetShape(rects []image.Rectangle) {
	flat := make([]C.int, 0, 4*len(rects))
	for _, r := range rects {
		flat = append(flat, C.int(r.Min.X), C.int(r.Min.Y), C.int(r.Max.X), C.int(r.Max.Y))
	}
	var p *C.int
	if len(flat) > 0 {
		p = &flat[0]
	}
	C.pf_set_shape(w.ns, p, C.int(len(rects)))
}

func (w *window) StartMove() { C.pf_start_move(w.ns) }

func (w *window) StartResize(e Edge) { C.pf_start_resize(w.ns, C.int(e)) }

func (w *window) ShouldClose() bool { return w.closing.Load() }

func (w *window) SetShouldClose(on bool) { w.closing.Store(on) }

func (w *window) Destroy() {
	delete(windows, w.id)
	C.pf_window_destroy(w.ns)
	w.ns, w.view = nil, nil
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
