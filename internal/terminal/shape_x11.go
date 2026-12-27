//go:build linux && !wayland

package terminal

/*
#cgo LDFLAGS: -ldl
#include <X11/Xlib.h>
#include <dlfcn.h>

typedef void (*combineFn)(Display *, Window, int, int, int, XRectangle *, int, int, int);

// 0 = ShapeBounding, 2 = ShapeInput, then ShapeSet and Unsorted
static int caution_x11_shape(void *dpy, unsigned long win, XRectangle *rects, int n) {
	static combineFn combine;
	if (!combine) {
		void *h = dlopen("libXext.so.6", RTLD_LAZY | RTLD_LOCAL);
		if (!h)
			h = dlopen("libXext.so", RTLD_LAZY | RTLD_LOCAL);
		if (h)
			combine = (combineFn)dlsym(h, "XShapeCombineRectangles");
		if (!combine)
			return 0;
	}
	combine(dpy, win, 0, 0, 0, rects, n, 0, 0);
	combine(dpy, win, 2, 0, 0, rects, n, 0, 0);
	XFlush(dpy);
	return 1;
}
*/
import "C"

import (
	"image"
	"log"
	"sync"
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

// GLFW 3.3 gives a no-API window a visual without alpha, so the shape is cut with XShape
func setShape(win *glfw.Window, shape []image.Rectangle) {
	rects := make([]C.XRectangle, len(shape))
	for i, r := range shape {
		rects[i] = C.XRectangle{x: C.short(r.Min.X), y: C.short(r.Min.Y), width: C.ushort(r.Dx()), height: C.ushort(r.Dy())}
	}
	var p *C.XRectangle
	if len(rects) > 0 {
		p = &rects[0]
	}
	if C.caution_x11_shape(unsafe.Pointer(glfw.GetX11Display()), C.ulong(win.GetX11Window()), p, C.int(len(rects))) == 0 {
		noXShape.Do(func() { log.Print("caution: libXext not found, the window keeps its rectangle") })
	}
}

var noXShape sync.Once

func trackShape(*glfw.Window, func(x, y int) bool) {}
