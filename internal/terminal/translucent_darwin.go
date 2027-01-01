//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_translucent(void *nswindow, int blur);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"
)

func canTranslucent() bool { return true }

func makeTranslucent(win *glfw.Window, blur bool) {
	b := 0
	if blur {
		b = 1
	}
	C.caution_translucent(unsafe.Pointer(win.GetCocoaWindow()), C.int(b))
}
