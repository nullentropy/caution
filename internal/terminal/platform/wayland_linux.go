package platform

/*
#cgo LDFLAGS: -ldl -lm
#include <stdlib.h>
#include "wayland_linux.h"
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

func Init(bool) error {
	if err := C.pf_init(); err != nil {
		return errors.New(C.GoString(err))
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
	c       unsafe.Pointer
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
	title, appID := C.CString(o.Title), C.CString(o.AppID)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(appID))
	co := C.pf_options{
		title: title, appid: appID, w: C.int(o.W), h: C.int(o.H),
		hidden: cbool(o.Hidden), fullscreen: cbool(o.Fullscreen), shaped: cbool(o.Shaped),
		translucent: cbool(o.Translucent), blur: cbool(o.Translucent && o.Blur),
		titlebar: C.int(o.Titlebar), hideCursor: cbool(o.HideCursor),
	}
	windows[w.id] = w
	w.c = C.pf_window_new(C.uintptr_t(w.id), &co)
	return w, nil
}

//export cautionPfEvent
func cautionPfEvent(id C.uintptr_t, e *C.pf_event) {
	w := windows[uintptr(id)]
	if w == nil {
		return
	}
	ev := Event{Kind: Kind(e.kind), Action: Action(e.action), Mods: Mods(e.mods), On: e.on != 0, X: float64(e.x), Y: float64(e.y)}
	switch ev.Kind {
	case EvKey:
		if e.key < C.uint32_t(len(evdevKeys)) {
			ev.Key = evdevKeys[e.key]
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
	if w.handler != nil {
		w.handler(ev)
	}
}

// linux/input-event-codes.h
var evdevKeys = func() (t [128]Key) {
	for i, c := range [26]uint8{30, 48, 46, 32, 18, 33, 34, 35, 23, 36, 37, 38, 50, 49, 24, 25, 16, 19, 31, 20, 22, 47, 17, 45, 21, 44} {
		t[c] = KeyA + Key(i)
	}
	for i, c := range [10]uint8{11, 2, 3, 4, 5, 6, 7, 8, 9, 10} {
		t[c] = Key0 + Key(i)
	}
	for i, c := range [12]uint8{59, 60, 61, 62, 63, 64, 65, 66, 67, 68, 87, 88} {
		t[c] = KeyF1 + Key(i)
	}
	for c, k := range map[uint8]Key{
		15: KeyTab, 28: KeyEnter, 96: KeyEnter, 57: KeySpace, 1: KeyEscape,
		14: KeyBackspace, 111: KeyDelete, 105: KeyLeft, 106: KeyRight, 103: KeyUp,
		108: KeyDown, 102: KeyHome, 107: KeyEnd, 104: KeyPageUp, 109: KeyPageDown,
		110: KeyInsert, 56: KeyLeftAlt, 100: KeyRightAlt,
	} {
		t[c] = k
	}
	return t
}()

func (w *window) SetHandler(fn func(Event)) { w.handler = fn }

func (w *window) Native() Native {
	return Native{Display: C.pf_display(), View: C.pf_surface(w.c)}
}

func (w *window) Size() (int, int) {
	var x, y C.int
	C.pf_size(w.c, &x, &y)
	return int(x), int(y)
}

func (w *window) Framebuffer() (int, int) {
	var x, y C.int
	C.pf_framebuffer(w.c, &x, &y)
	return int(x), int(y)
}

func (w *window) Scale() float32 { return float32(C.pf_scale(w.c)) }

func (w *window) Pos() (int, int) { return 0, 0 }

func (w *window) SetPos(int, int) {}

func (w *window) SetSize(width, height int) { C.pf_set_size(w.c, C.int(width), C.int(height)) }

func (w *window) SetTitle(s string) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pf_set_title(w.c, cs)
}

func (w *window) Show() { C.pf_show(w.c) }

func (w *window) Hide() { C.pf_hide(w.c) }

func (w *window) Maximize() { C.pf_maximize(w.c) }

func (w *window) Restore() { C.pf_restore(w.c) }

func (w *window) Maximized() bool { return C.pf_maximized(w.c) != 0 }

func (w *window) Occluded() bool { return C.pf_occluded(w.c) != 0 }

func (w *window) SetFullscreen(on bool) { C.pf_set_fullscreen(w.c, cbool(on)) }

func (w *window) SetCursor(c Cursor) { C.pf_set_cursor(w.c, C.int(c)) }

func (w *window) SetShape(rects []image.Rectangle) {
	flat := make([]C.int, 0, 4*len(rects))
	for _, r := range rects {
		flat = append(flat, C.int(r.Min.X), C.int(r.Min.Y), C.int(r.Max.X), C.int(r.Max.Y))
	}
	var p *C.int
	if len(flat) > 0 {
		p = &flat[0]
	}
	C.pf_set_shape(w.c, p, C.int(len(rects)))
}

func (w *window) StartMove() { C.pf_start_move(w.c) }

func (w *window) StartResize(e Edge) { C.pf_start_resize(w.c, C.int(e)) }

func (w *window) ShouldClose() bool { return w.closing.Load() }

func (w *window) SetShouldClose(on bool) { w.closing.Store(on) }

func (w *window) Destroy() {
	delete(windows, w.id)
	C.pf_window_destroy(w.c)
	w.c = nil
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
