//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_track_shape(void *nswindow);
void caution_shape_changed(void *nswindow, double top);
*/
import "C"

import (
	"image"
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

var shapeHits = map[unsafe.Pointer]func(x, y int) bool{}

//export cautionShapeHit
func cautionShapeHit(win unsafe.Pointer, x, y C.double) C.int {
	if hit := shapeHits[win]; hit != nil && hit(int(x), int(y)) {
		return 1
	}
	return 0
}

func trackShape(win *glfw.Window, hit func(x, y int) bool) {
	p := unsafe.Pointer(win.GetCocoaWindow())
	shapeHits[p] = hit
	C.caution_track_shape(p)
}

func setShape(win *glfw.Window, shape []image.Rectangle) {
	top := 0
	if len(shape) > 0 {
		top = shape[0].Min.Y
	}
	C.caution_shape_changed(unsafe.Pointer(win.GetCocoaWindow()), C.double(top))
}
