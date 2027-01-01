package terminal

/*
#cgo LDFLAGS: -ldl
#include <stdint.h>
#include <string.h>
#include <X11/Xlib.h>
#include <dlfcn.h>
#include <wayland-util.h>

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

struct wl_proxy;
struct wl_event_queue;

static struct wl_proxy *(*marshal)(struct wl_proxy *, uint32_t, const struct wl_interface *, uint32_t, uint32_t, ...);
static int (*addListener)(struct wl_proxy *, void (**)(void), void *);
static void (*setQueue)(struct wl_proxy *, struct wl_event_queue *);
static uint32_t (*proxyVersion)(struct wl_proxy *);
static void (*proxyDestroy)(struct wl_proxy *);
static struct wl_event_queue *(*createQueue)(struct wl_proxy *);
static int (*roundtripQueue)(struct wl_proxy *, struct wl_event_queue *);
static int (*displayFlush)(struct wl_proxy *);
static int (*dispatchPending)(struct wl_proxy *, struct wl_event_queue *);
static const struct wl_interface *registryIface, *compositorIface, *surfaceIface, *regionIface, *seatIface, *pointerIface;

// dlopen like glfw so x11-only hosts still start
static int loadWayland(void) {
	void *h = dlopen("libwayland-client.so.0", RTLD_LAZY | RTLD_LOCAL);
	if (!h)
		return 0;
	marshal = dlsym(h, "wl_proxy_marshal_flags");
	addListener = dlsym(h, "wl_proxy_add_listener");
	setQueue = dlsym(h, "wl_proxy_set_queue");
	proxyVersion = dlsym(h, "wl_proxy_get_version");
	proxyDestroy = dlsym(h, "wl_proxy_destroy");
	createQueue = dlsym(h, "wl_display_create_queue");
	roundtripQueue = dlsym(h, "wl_display_roundtrip_queue");
	displayFlush = dlsym(h, "wl_display_flush");
	dispatchPending = dlsym(h, "wl_display_dispatch_queue_pending");
	registryIface = dlsym(h, "wl_registry_interface");
	compositorIface = dlsym(h, "wl_compositor_interface");
	surfaceIface = dlsym(h, "wl_surface_interface");
	regionIface = dlsym(h, "wl_region_interface");
	seatIface = dlsym(h, "wl_seat_interface");
	pointerIface = dlsym(h, "wl_pointer_interface");
	return marshal && addListener && setQueue && proxyVersion && proxyDestroy && createQueue && roundtripQueue &&
	       displayFlush && dispatchPending && registryIface && compositorIface && surfaceIface && regionIface &&
	       seatIface && pointerIface;
}

static const struct wl_interface bgEffectInterface;
static const struct wl_interface kdeBlurInterface;

// libwayland's interfaces are filled in at load
static const struct wl_interface *wlTypes[] = {
	NULL, &bgEffectInterface, NULL, NULL,
	&kdeBlurInterface, NULL, NULL,
};

static const struct wl_message bgManagerRequests[] = {{"destroy", "", wlTypes}, {"get_background_effect", "no", wlTypes + 1}};
static const struct wl_message bgManagerEvents[] = {{"capabilities", "u", wlTypes}};
static const struct wl_interface bgManagerInterface = {"ext_background_effect_manager_v1", 1, 2, bgManagerRequests, 1, bgManagerEvents};
static const struct wl_message bgEffectRequests[] = {{"destroy", "", wlTypes}, {"set_blur_region", "?o", wlTypes + 3}};
static const struct wl_interface bgEffectInterface = {"ext_background_effect_surface_v1", 1, 2, bgEffectRequests, 0, NULL};

static const struct wl_message kdeManagerRequests[] = {{"create", "no", wlTypes + 4}, {"unset", "o", wlTypes + 5}};
static const struct wl_interface kdeManagerInterface = {"org_kde_kwin_blur_manager", 1, 2, kdeManagerRequests, 0, NULL};
static const struct wl_message kdeBlurRequests[] = {{"commit", "", wlTypes}, {"set_region", "?o", wlTypes + 3}, {"release", "", wlTypes}};
static const struct wl_interface kdeBlurInterface = {"org_kde_kwin_blur", 1, 3, kdeBlurRequests, 0, NULL};

static struct wl_proxy *compositor;
static struct wl_proxy *bgManager, *kdeManager;
static struct wl_proxy *seat, *pointer;
static struct wl_event_queue *queue;
static uint32_t bgCaps;
static uint32_t pressSerial;
static int pressFresh;
static int bound;

static void bgCapabilities(void *data, struct wl_proxy *mgr, uint32_t flags) { bgCaps = flags; }

static const struct { void (*capabilities)(void *, struct wl_proxy *, uint32_t); } bgListener = {bgCapabilities};

static void pointerEnter(void *d, struct wl_proxy *p, uint32_t serial, struct wl_proxy *s, int32_t x, int32_t y) {}
static void pointerLeave(void *d, struct wl_proxy *p, uint32_t serial, struct wl_proxy *s) {}
static void pointerMotion(void *d, struct wl_proxy *p, uint32_t time, int32_t x, int32_t y) {}
static void pointerAxis(void *d, struct wl_proxy *p, uint32_t time, uint32_t axis, int32_t value) {}

// BTN_LEFT, a release ends the grab the serial names
static void pointerButton(void *d, struct wl_proxy *p, uint32_t serial, uint32_t time, uint32_t button, uint32_t state) {
	if (button == 0x110) {
		pressSerial = serial;
		pressFresh = state == 1;
	}
}

static const struct {
	void (*enter)(void *, struct wl_proxy *, uint32_t, struct wl_proxy *, int32_t, int32_t);
	void (*leave)(void *, struct wl_proxy *, uint32_t, struct wl_proxy *);
	void (*motion)(void *, struct wl_proxy *, uint32_t, int32_t, int32_t);
	void (*button)(void *, struct wl_proxy *, uint32_t, uint32_t, uint32_t, uint32_t);
	void (*axis)(void *, struct wl_proxy *, uint32_t, uint32_t, int32_t);
} pointerListener = {pointerEnter, pointerLeave, pointerMotion, pointerButton, pointerAxis};

static void seatCapabilities(void *d, struct wl_proxy *s, uint32_t caps) {
	if ((caps & 1) && !pointer) {
		pointer = marshal(s, 0, pointerIface, 1, 0, NULL);
		addListener(pointer, (void (**)(void))&pointerListener, NULL);
	}
}

static const struct { void (*capabilities)(void *, struct wl_proxy *, uint32_t); } seatListener = {seatCapabilities};

static struct wl_proxy *bindGlobal(struct wl_proxy *reg, uint32_t name, const struct wl_interface *iface) {
	return marshal(reg, 0, iface, 1, 0, name, iface->name, 1, NULL);
}

static void global(void *data, struct wl_proxy *reg, uint32_t name, const char *iface, uint32_t version) {
	if (strcmp(iface, compositorIface->name) == 0)
		compositor = bindGlobal(reg, name, compositorIface);
	else if (strcmp(iface, bgManagerInterface.name) == 0) {
		bgManager = bindGlobal(reg, name, &bgManagerInterface);
		addListener(bgManager, (void (**)(void))&bgListener, NULL);
	} else if (strcmp(iface, kdeManagerInterface.name) == 0)
		kdeManager = bindGlobal(reg, name, &kdeManagerInterface);
	else if (!seat && strcmp(iface, seatIface->name) == 0) {
		seat = bindGlobal(reg, name, seatIface);
		addListener(seat, (void (**)(void))&seatListener, NULL);
	}
}

static void globalRemove(void *data, struct wl_proxy *reg, uint32_t name) {}

static const struct {
	void (*global)(void *, struct wl_proxy *, uint32_t, const char *, uint32_t);
	void (*globalRemove)(void *, struct wl_proxy *, uint32_t);
} listener = {global, globalRemove};

// GLFW's globals are private, so bind our own on a separate queue
static void bindGlobals(struct wl_proxy *d) {
	if (bound)
		return;
	bound = 1;
	if (!loadWayland())
		return;
	wlTypes[2] = wlTypes[5] = wlTypes[6] = surfaceIface;
	wlTypes[3] = regionIface;
	queue = createQueue(d);
	struct wl_proxy *reg = marshal(d, 1, registryIface, proxyVersion(d), 0, NULL);
	setQueue(reg, queue);
	addListener(reg, (void (**)(void))&listener, NULL);
	roundtripQueue(d, queue);
	roundtripQueue(d, queue);
	proxyDestroy(reg);
}

static struct wl_proxy *newRegion(void) { return marshal(compositor, 1, regionIface, proxyVersion(compositor), 0, NULL); }
static void regionAdd(struct wl_proxy *r, int x, int y, int w, int h) { marshal(r, 1, NULL, proxyVersion(r), 0, x, y, w, h); }
static void regionDestroy(struct wl_proxy *r) { marshal(r, 0, NULL, proxyVersion(r), 1); }

static void caution_wayland_shape(void *display, void *surface, const int *rects, int n) {
	bindGlobals(display);
	if (!compositor)
		return;
	struct wl_proxy *region = newRegion();
	for (int i = 0; i < n; i++)
		regionAdd(region, rects[4 * i], rects[4 * i + 1], rects[4 * i + 2], rects[4 * i + 3]);
	marshal(surface, 5, NULL, proxyVersion(surface), 0, region);
	regionDestroy(region);
}

// the compositor clips the region to the surface so it never needs resizing
static int caution_wayland_blur(void *display, void *surface) {
	bindGlobals(display);
	if (!compositor || !(bgManager && (bgCaps & 1)) && !kdeManager)
		return 0;
	struct wl_proxy *region = newRegion();
	regionAdd(region, 0, 0, 1 << 16, 1 << 16);
	if (bgManager && (bgCaps & 1)) {
		struct wl_proxy *fx = marshal(bgManager, 1, &bgEffectInterface, 1, 0, NULL, surface);
		marshal(fx, 1, NULL, 1, 0, region);
	} else {
		struct wl_proxy *b = marshal(kdeManager, 0, &kdeBlurInterface, 1, 0, NULL, surface);
		marshal(b, 1, NULL, 1, 0, region);
		marshal(b, 0, NULL, 1, 0);
	}
	regionDestroy(region);
	displayFlush(display);
	return 1;
}

// a second wl_pointer sees the same presses with the same serials as glfw's
static void caution_wayland_pointer(void *display) {
	bindGlobals(display);
	if (queue)
		dispatchPending(display, queue);
}

// prefix of glfw 3.4's _GLFWwindowWayland
struct glfwWindowWL {
	int width, height, fbWidth, fbHeight;
	int visible, maximized, activated, fullscreen, hovered, transparent, scaleFramebuffer;
	struct wl_proxy *surface, *callback, *eglWindow;
	int pending[6];
	struct wl_proxy *xdgSurface, *toplevel, *decoration;
	uint32_t decorationMode;
	void *libdecorFrame;
	void *currentCursor;
	double cursorX, cursorY;
	char *appId;
	int32_t bufferScale;
	struct {
		struct wl_proxy *output;
		int32_t factor;
	} *outputScales;
	size_t outputScaleCount;
};

// glfw keeps it private, so find it by the surface and size it holds.
// its offset in _GLFWwindow moves with the build's platforms
static struct glfwWindowWL *glfwWL(void *window, void *surface, int w, int h) {
	static long off = -1;
	if (off < 0)
		for (long o = 0; o <= 1024; o += 8) {
			struct glfwWindowWL *c = (struct glfwWindowWL *)((char *)window + o);
			if (c->surface == surface && c->width == w && c->height == h) {
				off = o;
				break;
			}
		}
	if (off < 0)
		return NULL;
	struct glfwWindowWL *c = (struct glfwWindowWL *)((char *)window + off);
	return c->surface == surface ? c : NULL;
}

typedef void (*frameMoveFn)(void *, struct wl_proxy *, uint32_t);

static int caution_wayland_move(void *display, void *window, void *surface, int w, int h) {
	bindGlobals(display);
	if (!seat || !queue)
		return 0;
	dispatchPending(display, queue);
	if (!pressFresh)
		roundtripQueue(display, queue);
	if (!pressFresh)
		return 0;
	pressFresh = 0;
	struct glfwWindowWL *c = glfwWL(window, surface, w, h);
	if (!c)
		return 0;
	if (c->libdecorFrame) {
		static frameMoveFn frameMove;
		if (!frameMove) {
			void *h = dlopen("libdecor-0.so.0", RTLD_LAZY | RTLD_NOLOAD);
			if (h)
				frameMove = (frameMoveFn)dlsym(h, "libdecor_frame_move");
		}
		if (!frameMove)
			return 0;
		frameMove(c->libdecorFrame, seat, pressSerial);
	} else if (c->toplevel)
		marshal(c->toplevel, 5, NULL, proxyVersion(c->toplevel), 0, seat, pressSerial);
	else
		return 0;
	displayFlush(display);
	return 1;
}

static void *caution_wayland_output(void *window, void *surface, int w, int h) {
	struct glfwWindowWL *c = glfwWL(window, surface, w, h);
	return c && c->outputScaleCount ? c->outputScales[0].output : NULL;
}
*/
import "C"

import (
	"image"
	"log"
	"sync"
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"
)

func setShape(win *glfw.Window, shape []image.Rectangle) {
	if glfw.GetPlatform() == glfw.PlatformWayland {
		setShapeWayland(win, shape)
		return
	}
	setShapeX11(win, shape)
}

// GLFW gives a no-API window a visual without alpha, so the shape is cut with XShape
func setShapeX11(win *glfw.Window, shape []image.Rectangle) {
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

func setShapeWayland(win *glfw.Window, shape []image.Rectangle) {
	rects := make([]C.int, 0, 4*len(shape)+4)
	for _, r := range shape {
		rects = append(rects, C.int(r.Min.X), C.int(r.Min.Y), C.int(r.Dx()), C.int(r.Dy()))
	}
	rects = append(rects, 0)
	C.caution_wayland_shape(unsafe.Pointer(glfw.GetWaylandDisplay()), unsafe.Pointer(win.GetWaylandWindow()), &rects[0], C.int(len(shape)))
}

func setBlurWayland(win *glfw.Window) {
	if C.caution_wayland_blur(unsafe.Pointer(glfw.GetWaylandDisplay()), unsafe.Pointer(win.GetWaylandWindow())) == 0 {
		log.Print("caution: the compositor has no background blur, the window stays unblurred")
	}
}

func trackShape(*glfw.Window, func(x, y int) bool) {}

func waylandPointer() {
	if glfw.GetPlatform() == glfw.PlatformWayland {
		C.caution_wayland_pointer(unsafe.Pointer(glfw.GetWaylandDisplay()))
	}
}

// the compositor runs the move, glfwSetWindowPos does nothing on wayland
func compositorMove(win *glfw.Window) bool {
	if glfw.GetPlatform() != glfw.PlatformWayland {
		return false
	}
	w, h := win.GetSize()
	return C.caution_wayland_move(unsafe.Pointer(glfw.GetWaylandDisplay()), win.Handle(), unsafe.Pointer(win.GetWaylandWindow()), C.int(w), C.int(h)) != 0
}

// the monitor the surface entered first, wayland reports no window position
func surfaceMonitor(win *glfw.Window) *glfw.Monitor {
	w, h := win.GetSize()
	out := C.caution_wayland_output(win.Handle(), unsafe.Pointer(win.GetWaylandWindow()), C.int(w), C.int(h))
	if out == nil {
		return nil
	}
	for _, m := range glfw.GetMonitors() {
		if unsafe.Pointer(m.GetWaylandMonitor()) == out {
			return m
		}
	}
	return nil
}
