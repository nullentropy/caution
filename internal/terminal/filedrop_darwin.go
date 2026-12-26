//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_watch_file_drag(void *nswindow);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

var onFileDrag = map[unsafe.Pointer]func(bool){}

//export cautionFileDrag
func cautionFileDrag(win unsafe.Pointer, over C.int) {
	if fn := onFileDrag[win]; fn != nil {
		fn(over != 0)
	}
}

func watchFileDrag(win *glfw.Window, fn func(over bool)) {
	p := win.GetCocoaWindow()
	onFileDrag[p] = fn
	C.caution_watch_file_drag(p)
}
