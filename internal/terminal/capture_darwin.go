//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_capture_keys(void *nswindow, int on);
void caution_beep(void);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func captureKeys(win *glfw.Window, on bool) {
	C.caution_capture_keys(unsafe.Pointer(win.GetCocoaWindow()), cbool(on))
}

func beep() { C.caution_beep() }
