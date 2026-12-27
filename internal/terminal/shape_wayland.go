//go:build linux && wayland

package terminal

/*
#cgo LDFLAGS: -lwayland-client
#include <string.h>
#include <wayland-client.h>

static struct wl_compositor *compositor;

static void global(void *data, struct wl_registry *reg, uint32_t name, const char *iface, uint32_t version) {
	if (strcmp(iface, wl_compositor_interface.name) == 0)
		compositor = wl_registry_bind(reg, name, &wl_compositor_interface, 1);
}

static void globalRemove(void *data, struct wl_registry *reg, uint32_t name) {}

static const struct wl_registry_listener listener = {global, globalRemove};

// GLFW's wl_compositor is private, so bind another on a separate queue
static void caution_wayland_shape(void *display, void *surface, const int *rects, int n) {
	struct wl_display *d = display;
	if (!compositor) {
		struct wl_event_queue *q = wl_display_create_queue(d);
		struct wl_registry *reg = wl_display_get_registry(d);
		wl_proxy_set_queue((struct wl_proxy *)reg, q);
		wl_registry_add_listener(reg, &listener, NULL);
		wl_display_roundtrip_queue(d, q);
		wl_registry_destroy(reg);
		if (!compositor)
			return;
	}
	struct wl_region *region = wl_compositor_create_region(compositor);
	for (int i = 0; i < n; i++)
		wl_region_add(region, rects[4 * i], rects[4 * i + 1], rects[4 * i + 2], rects[4 * i + 3]);
	wl_surface_set_input_region(surface, region);
	wl_region_destroy(region);
}
*/
import "C"

import (
	"image"
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func setShape(win *glfw.Window, shape []image.Rectangle) {
	rects := make([]C.int, 0, 4*len(shape)+4)
	for _, r := range shape {
		rects = append(rects, C.int(r.Min.X), C.int(r.Min.Y), C.int(r.Dx()), C.int(r.Dy()))
	}
	rects = append(rects, 0)
	C.caution_wayland_shape(unsafe.Pointer(glfw.GetWaylandDisplay()), unsafe.Pointer(win.GetWaylandWindow()), &rects[0], C.int(len(shape)))
}

func trackShape(*glfw.Window, func(x, y int) bool) {}
