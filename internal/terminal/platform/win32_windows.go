package platform

/*
#cgo LDFLAGS: -luser32 -lgdi32 -ldwmapi -lshcore -limm32 -lole32 -lshell32 -luuid -ladvapi32
#include <stdlib.h>
#include "win32_windows.h"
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
		return errors.New("platform: win32 init failed")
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
	w       *C.pf_win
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
	w.w = C.pf_window_new(C.uintptr_t(w.id), &co)
	if w.w == nil {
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
	ev := Event{Kind: Kind(e.kind), Action: Action(e.action), Mods: Mods(e.mods), On: e.on != 0, X: float64(e.x), Y: float64(e.y)}
	switch ev.Kind {
	case EvKey:
		if e.key < C.ushort(len(winKeys)) {
			ev.Key = winKeys[e.key]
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

// set 1 scancodes, 0x100 for the e0 prefix
var winKeys = func() (t [512]Key) {
	for i, c := range [26]uint16{0x1e, 0x30, 0x2e, 0x20, 0x12, 0x21, 0x22, 0x23, 0x17, 0x24, 0x25, 0x26, 0x32,
		0x31, 0x18, 0x19, 0x10, 0x13, 0x1f, 0x14, 0x16, 0x2f, 0x11, 0x2d, 0x15, 0x2c} {
		t[c] = KeyA + Key(i)
	}
	for i, c := range [10]uint16{0x0b, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a} {
		t[c] = Key0 + Key(i)
	}
	for i, c := range [12]uint16{0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58} {
		t[c] = KeyF1 + Key(i)
	}
	for c, k := range map[uint16]Key{
		0x0f: KeyTab, 0x1c: KeyEnter, 0x11c: KeyEnter, 0x39: KeySpace, 0x01: KeyEscape,
		0x0e: KeyBackspace, 0x153: KeyDelete, 0x14b: KeyLeft, 0x14d: KeyRight, 0x148: KeyUp,
		0x150: KeyDown, 0x147: KeyHome, 0x14f: KeyEnd, 0x149: KeyPageUp, 0x151: KeyPageDown,
		0x152: KeyInsert, 0x38: KeyLeftAlt, 0x138: KeyRightAlt,
	} {
		t[c] = k
	}
	return t
}()

func (w *window) SetHandler(fn func(Event)) { w.handler = fn }

func (w *window) Native() Native { return Native{Window: C.pf_hwnd(w.w)} }

func (w *window) Size() (int, int) {
	var x, y C.int
	C.pf_size(w.w, &x, &y)
	return int(x), int(y)
}

// win32 window units are pixels
func (w *window) Framebuffer() (int, int) { return w.Size() }

func (w *window) Scale() float32 { return float32(C.pf_scale(w.w)) }

func (w *window) Pos() (int, int) {
	var x, y C.int
	C.pf_pos(w.w, &x, &y)
	return int(x), int(y)
}

func (w *window) SetPos(x, y int) { C.pf_set_pos(w.w, C.int(x), C.int(y)) }

func (w *window) SetSize(width, height int) { C.pf_set_size(w.w, C.int(width), C.int(height)) }

func (w *window) SetTitle(s string) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pf_set_title(w.w, cs)
}

func (w *window) Show() { C.pf_show(w.w) }

func (w *window) Hide() { C.pf_hide(w.w) }

func (w *window) Maximize() { C.pf_maximize(w.w) }

func (w *window) Restore() { C.pf_restore(w.w) }

func (w *window) Maximized() bool { return C.pf_maximized(w.w) != 0 }

func (w *window) Occluded() bool { return C.pf_occluded(w.w) != 0 }

func (w *window) SetFullscreen(on bool) { C.pf_set_fullscreen(w.w, cbool(on)) }

func (w *window) SetCursor(c Cursor) { C.pf_set_cursor(w.w, C.int(c)) }

func (w *window) SetShape(rects []image.Rectangle) {
	flat := make([]C.int, 0, 4*len(rects))
	for _, r := range rects {
		flat = append(flat, C.int(r.Min.X), C.int(r.Min.Y), C.int(r.Max.X), C.int(r.Max.Y))
	}
	var p *C.int
	if len(flat) > 0 {
		p = &flat[0]
	}
	C.pf_set_shape(w.w, p, C.int(len(rects)))
}

func (w *window) StartMove() { C.pf_start_move(w.w) }

func (w *window) StartResize(e Edge) { C.pf_start_resize(w.w, C.int(e)) }

func (w *window) ShouldClose() bool { return w.closing.Load() }

func (w *window) SetShouldClose(on bool) { w.closing.Store(on) }

func (w *window) Destroy() {
	delete(windows, w.id)
	C.pf_window_destroy(w.w)
	w.w = nil
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
