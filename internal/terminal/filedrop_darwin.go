//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_watch_file_drag(void *nsview);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"
)

var onFileDrag = map[unsafe.Pointer]func(bool){}

//export cautionFileDrag
func cautionFileDrag(win unsafe.Pointer, over C.int) {
	if fn := onFileDrag[win]; fn != nil {
		fn(over != 0)
	}
}

func watchFileDrag(win *glfw.Window, fn func(over bool)) {
	onFileDrag[win.GetCocoaWindow()] = fn
	C.caution_watch_file_drag(win.GetCocoaView())
}
