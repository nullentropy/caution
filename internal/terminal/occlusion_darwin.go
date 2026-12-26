//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
int caution_watch_occlusion(void *nswindow, int observe);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

var onOcclusion = map[unsafe.Pointer]func(visible bool){}

//export cautionOcclusionChanged
func cautionOcclusionChanged(win unsafe.Pointer, visible C.int) {
	if fn := onOcclusion[win]; fn != nil {
		fn(visible != 0)
	}
}

func watchOcclusion(win *glfw.Window, fn func(visible bool)) bool {
	p := win.GetCocoaWindow()
	_, again := onOcclusion[p]
	onOcclusion[p] = fn
	return C.caution_watch_occlusion(p, cbool(!again)) != 0
}
