//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_custom_titlebar(void *nswindow, int style, double width, double height);
void caution_watch_fullscreen(void *nswindow);
void caution_set_fullscreen(void *nswindow, int on);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func applyCustomTitlebar(win *glfw.Window, style string, w, h int) {
	s := 0
	switch style {
	case "compact":
		s = 1
	case "tall":
		s = 2
	}
	C.caution_custom_titlebar(unsafe.Pointer(win.GetCocoaWindow()), C.int(s), C.double(w), C.double(h))
}

var onFullscreen = map[unsafe.Pointer]func(bool){}

//export cautionFullscreenChanged
func cautionFullscreenChanged(win unsafe.Pointer, on C.int) {
	if fn := onFullscreen[win]; fn != nil {
		fn(on != 0)
	}
}

func watchFullscreen(win *glfw.Window, fn func(on bool)) {
	p := win.GetCocoaWindow()
	_, again := onFullscreen[p]
	onFullscreen[p] = fn
	if !again {
		C.caution_watch_fullscreen(p)
	}
}

func setFullscreen(win *glfw.Window, on bool, w, h int, report func(bool)) {
	if win.GetMonitor() != nil {
		monitorFullscreen(win, on, w, h, report)
		return
	}
	C.caution_set_fullscreen(unsafe.Pointer(win.GetCocoaWindow()), cbool(on))
}
