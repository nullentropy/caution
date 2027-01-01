#define _GNU_SOURCE
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <poll.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/eventfd.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

#include "wayland/wayland-client.h"
#include "wayland/cursor-shape.h"
#include "wayland/fractional-scale.h"
#include "wayland/text-input.h"
#include "wayland/viewporter.h"
#include "wayland/xdg-decoration.h"
#include "wayland/xdg-shell.h"
#include "wayland_linux.h"

extern void cautionPfEvent(uintptr_t id, pf_event *e);

struct wl_proxy *(*wl_proxy_marshal_flags)(struct wl_proxy *, uint32_t, const struct wl_interface *, uint32_t, uint32_t, ...);
int (*wl_proxy_add_listener)(struct wl_proxy *, void (**)(void), void *);
void (*wl_proxy_destroy)(struct wl_proxy *);
uint32_t (*wl_proxy_get_version)(struct wl_proxy *);
void (*wl_proxy_set_user_data)(struct wl_proxy *, void *);
void *(*wl_proxy_get_user_data)(struct wl_proxy *);
struct wl_display *(*wl_display_connect)(const char *);
void (*wl_display_disconnect)(struct wl_display *);
int (*wl_display_get_fd)(struct wl_display *);
int (*wl_display_dispatch_pending)(struct wl_display *);
int (*wl_display_prepare_read)(struct wl_display *);
int (*wl_display_read_events)(struct wl_display *);
void (*wl_display_cancel_read)(struct wl_display *);
int (*wl_display_flush)(struct wl_display *);
int (*wl_display_roundtrip)(struct wl_display *);
int (*wl_display_get_error)(struct wl_display *);
uint32_t (*wl_display_get_protocol_error)(struct wl_display *, const struct wl_interface **, uint32_t *);

struct xkb_context;
struct xkb_keymap;
struct xkb_state;
struct xkb_compose_table;
struct xkb_compose_state;
typedef uint32_t xkb_keysym_t;
enum { XKB_STATE_MODS_EFFECTIVE = 1 << 3 };
enum { COMPOSE_NOTHING, COMPOSE_COMPOSING, COMPOSE_COMPOSED, COMPOSE_CANCELLED };

static struct {
	struct xkb_context *(*context_new)(int);
	struct xkb_keymap *(*keymap_new_from_string)(struct xkb_context *, const char *, int, int);
	void (*keymap_unref)(struct xkb_keymap *);
	int (*keymap_key_repeats)(struct xkb_keymap *, uint32_t);
	int (*keymap_key_get_syms_by_level)(struct xkb_keymap *, uint32_t, uint32_t, uint32_t, const xkb_keysym_t **);
	struct xkb_state *(*state_new)(struct xkb_keymap *);
	void (*state_unref)(struct xkb_state *);
	int (*state_update_mask)(struct xkb_state *, uint32_t, uint32_t, uint32_t, uint32_t, uint32_t, uint32_t);
	xkb_keysym_t (*state_key_get_one_sym)(struct xkb_state *, uint32_t);
	uint32_t (*state_key_get_utf32)(struct xkb_state *, uint32_t);
	uint32_t (*state_key_get_layout)(struct xkb_state *, uint32_t);
	int (*state_mod_name_is_active)(struct xkb_state *, const char *, int);
	uint32_t (*keysym_to_utf32)(xkb_keysym_t);
	struct xkb_compose_table *(*compose_table_new_from_locale)(struct xkb_context *, const char *, int);
	struct xkb_compose_state *(*compose_state_new)(struct xkb_compose_table *, int);
	int (*compose_state_feed)(struct xkb_compose_state *, xkb_keysym_t);
	int (*compose_state_get_status)(struct xkb_compose_state *);
	int (*compose_state_get_utf8)(struct xkb_compose_state *, char *, size_t);
	void (*compose_state_reset)(struct xkb_compose_state *);
} xkb;

struct wl_cursor_image {
	uint32_t width, height, hotspot_x, hotspot_y, delay;
};
struct wl_cursor {
	unsigned int image_count;
	struct wl_cursor_image **images;
	char *name;
};
struct wl_cursor_theme;

static struct {
	struct wl_cursor_theme *(*theme_load)(const char *, int, struct wl_shm *);
	void (*theme_destroy)(struct wl_cursor_theme *);
	struct wl_cursor *(*theme_get_cursor)(struct wl_cursor_theme *, const char *);
	struct wl_buffer *(*image_get_buffer)(struct wl_cursor_image *);
} wlc;

struct libdecor;
struct libdecor_frame;
struct libdecor_configuration;
struct libdecor_state;
enum { DECOR_ACTIVE = 1 << 0, DECOR_MAXIMIZED = 1 << 1, DECOR_FULLSCREEN = 1 << 2, DECOR_TILED = 0xf << 3, DECOR_SUSPENDED = 1 << 7 };
struct libdecor_interface {
	void (*error)(struct libdecor *, int, const char *);
	void (*reserved[10])(void);
};
struct libdecor_frame_interface {
	void (*configure)(struct libdecor_frame *, struct libdecor_configuration *, void *);
	void (*close)(struct libdecor_frame *, void *);
	void (*commit)(struct libdecor_frame *, void *);
	void (*dismiss_popup)(struct libdecor_frame *, const char *, void *);
	void (*reserved[10])(void);
};

static struct {
	struct libdecor *(*new)(struct wl_display *, struct libdecor_interface *);
	int (*dispatch)(struct libdecor *, int);
	struct libdecor_frame *(*decorate)(struct libdecor *, struct wl_surface *, struct libdecor_frame_interface *, void *);
	void (*frame_unref)(struct libdecor_frame *);
	void (*frame_set_title)(struct libdecor_frame *, const char *);
	void (*frame_set_app_id)(struct libdecor_frame *, const char *);
	void (*frame_map)(struct libdecor_frame *);
	void (*frame_commit)(struct libdecor_frame *, struct libdecor_state *, struct libdecor_configuration *);
	void (*frame_move)(struct libdecor_frame *, struct wl_seat *, uint32_t);
	void (*frame_resize)(struct libdecor_frame *, struct wl_seat *, uint32_t, int);
	void (*frame_set_fullscreen)(struct libdecor_frame *, struct wl_output *);
	void (*frame_unset_fullscreen)(struct libdecor_frame *);
	void (*frame_set_maximized)(struct libdecor_frame *);
	void (*frame_unset_maximized)(struct libdecor_frame *);
	struct libdecor_state *(*state_new)(int, int);
	void (*state_free)(struct libdecor_state *);
	int (*configuration_get_content_size)(struct libdecor_configuration *, struct libdecor_frame *, int *, int *);
	int (*configuration_get_window_state)(struct libdecor_configuration *, int *);
} decor;

// not generated: kde's xml is lgpl and ext-background-effect isn't packaged yet
static const struct wl_interface bgEffectInterface, kdeBlurInterface;
static const struct wl_interface *blurTypes[] = {
    NULL, &bgEffectInterface, &wl_surface_interface, &wl_region_interface, &kdeBlurInterface, &wl_surface_interface, &wl_surface_interface,
};
static const struct wl_message bgManagerRequests[] = {{"destroy", "", blurTypes}, {"get_background_effect", "no", blurTypes + 1}};
static const struct wl_message bgManagerEvents[] = {{"capabilities", "u", blurTypes}};
static const struct wl_interface bgManagerInterface = {"ext_background_effect_manager_v1", 1, 2, bgManagerRequests, 1, bgManagerEvents};
static const struct wl_message bgEffectRequests[] = {{"destroy", "", blurTypes}, {"set_blur_region", "?o", blurTypes + 3}};
static const struct wl_interface bgEffectInterface = {"ext_background_effect_surface_v1", 1, 2, bgEffectRequests, 0, NULL};
static const struct wl_message kdeManagerRequests[] = {{"create", "no", blurTypes + 4}, {"unset", "o", blurTypes + 6}};
static const struct wl_interface kdeManagerInterface = {"org_kde_kwin_blur_manager", 1, 2, kdeManagerRequests, 0, NULL};
static const struct wl_message kdeBlurRequests[] = {{"commit", "", blurTypes}, {"set_region", "?o", blurTypes + 3}, {"release", "", blurTypes}};
static const struct wl_interface kdeBlurInterface = {"org_kde_kwin_blur", 1, 3, kdeBlurRequests, 0, NULL};

typedef struct pfout {
	struct wl_output *o;
	uint32_t name;
	int scale;
	struct pfout *next;
} pfout;

enum { MAXOUT = 8 };

typedef struct pfwin {
	uintptr_t id;
	struct pfwin *next;
	struct wl_surface *surface;
	struct xdg_surface *xsurf;
	struct xdg_toplevel *top;
	struct zxdg_toplevel_decoration_v1 *deco;
	struct libdecor_frame *frame;
	struct wp_viewport *viewport;
	struct wp_fractional_scale_v1 *fscale;
	struct wl_proxy *blur;
	char *title, *appid;
	int w, h, floatW, floatH, fbW, fbH, bufScale, appliedScale, scale120, preferredScale;
	int shown, configured, maximized, fullscreen, suspended;
	int wantMax, wantFull;
	int pendW, pendH, pendMax, pendFull, pendSusp, pendTiled;
	int shaped, translucent, decorate, hideCursor, cursor;
	struct wl_output *outputs[MAXOUT];
	int nout;
} pfwin;

typedef struct {
	int text, uri;
	const char *textMime;
} offerInfo;

static struct wl_display *dpy;
static struct wl_registry *registry;
static struct wl_compositor *compositor;
static struct wl_shm *shm;
static struct xdg_wm_base *wm;
static struct wl_seat *seat;
static struct wl_keyboard *keyboard;
static struct wl_pointer *pointer;
static struct wl_data_device_manager *ddm;
static struct wl_data_device *ddev;
static struct wp_cursor_shape_manager_v1 *shapeManager;
static struct wp_cursor_shape_device_v1 *shapeDevice;
static struct zxdg_decoration_manager_v1 *decoManager;
static struct wp_fractional_scale_manager_v1 *fscaleManager;
static struct wp_viewporter *viewporter;
static struct zwp_text_input_manager_v3 *tiManager;
static struct zwp_text_input_v3 *ti;
static struct wl_proxy *bgManager, *kdeManager;
static uint32_t bgCaps;
static struct libdecor *decorCtx;
static int decorTried;
static pfout *outputs;
static pfwin *windows;
static int wakeFd = -1;
static int lost;

static struct xkb_context *xctx;
static struct xkb_keymap *keymap;
static struct xkb_state *xstate;
static struct xkb_compose_state *compose;

static pfwin *kbFocus, *ptrFocus;
static uint32_t inputSerial, enterSerial, pressSerial;
static int inLeftPress;
static double ptrX, ptrY;

static int repeatRate = 25, repeatDelay = 600;
static uint32_t repeatKey;
static uintptr_t repeatWin;
static int64_t repeatAt;

static struct {
	int axisSource;
	double smooth[2];
	int discrete[2], v120[2], hasDiscrete[2], has120[2];
} axis;

static int composing;
static char *tiPreedit, *tiCommit;

static struct wl_data_offer *selOffer, *dndOffer;
static uint32_t dndSerial;
static uintptr_t dndWin;
static double dndX, dndY;
static struct wl_data_source *ownSource;
static char *ownText;

static struct wl_cursor_theme *cursorTheme;
static int cursorThemeScale;
static struct wl_surface *cursorSurface;

static void emit(pfwin *w, pf_event e) { cautionPfEvent(w->id, &e); }
static void emitOn(pfwin *w, int kind, int on) { emit(w, (pf_event){.kind = kind, .on = on}); }

static int64_t nowMs(void) {
	struct timespec t;
	clock_gettime(CLOCK_MONOTONIC, &t);
	return (int64_t)t.tv_sec * 1000 + t.tv_nsec / 1000000;
}

static pfwin *winFor(struct wl_surface *s) {
	if (!s)
		return NULL;
	for (pfwin *w = windows; w; w = w->next)
		if (w->surface == s)
			return w;
	return NULL;
}

static pfwin *winByID(uintptr_t id) {
	for (pfwin *w = windows; w; w = w->next)
		if (w->id == id)
			return w;
	return NULL;
}

static uint32_t bindVersion(uint32_t have, const struct wl_interface *i) { return have < (uint32_t)i->version ? have : (uint32_t)i->version; }

static void *sym(void *h, const char *name, int *ok) {
	void *p = dlsym(h, name);
	if (!p)
		*ok = 0;
	return p;
}

#define LOAD(h, dst, name) (*(void **)&(dst) = sym(h, name, &ok))

static const char *loadWayland(void) {
	void *h = dlopen("libwayland-client.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!h)
		return "platform: libwayland-client.so.0 not found";
	int ok = 1;
	LOAD(h, wl_proxy_marshal_flags, "wl_proxy_marshal_flags");
	LOAD(h, wl_proxy_add_listener, "wl_proxy_add_listener");
	LOAD(h, wl_proxy_destroy, "wl_proxy_destroy");
	LOAD(h, wl_proxy_get_version, "wl_proxy_get_version");
	LOAD(h, wl_proxy_set_user_data, "wl_proxy_set_user_data");
	LOAD(h, wl_proxy_get_user_data, "wl_proxy_get_user_data");
	LOAD(h, wl_display_connect, "wl_display_connect");
	LOAD(h, wl_display_disconnect, "wl_display_disconnect");
	LOAD(h, wl_display_get_fd, "wl_display_get_fd");
	LOAD(h, wl_display_dispatch_pending, "wl_display_dispatch_pending");
	LOAD(h, wl_display_prepare_read, "wl_display_prepare_read");
	LOAD(h, wl_display_read_events, "wl_display_read_events");
	LOAD(h, wl_display_cancel_read, "wl_display_cancel_read");
	LOAD(h, wl_display_flush, "wl_display_flush");
	LOAD(h, wl_display_roundtrip, "wl_display_roundtrip");
	LOAD(h, wl_display_get_error, "wl_display_get_error");
	LOAD(h, wl_display_get_protocol_error, "wl_display_get_protocol_error");
	return ok ? NULL : "platform: libwayland-client is too old";
}

static const char *loadXkb(void) {
	void *h = dlopen("libxkbcommon.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!h)
		return "platform: libxkbcommon.so.0 not found";
	int ok = 1;
	LOAD(h, xkb.context_new, "xkb_context_new");
	LOAD(h, xkb.keymap_new_from_string, "xkb_keymap_new_from_string");
	LOAD(h, xkb.keymap_unref, "xkb_keymap_unref");
	LOAD(h, xkb.keymap_key_repeats, "xkb_keymap_key_repeats");
	LOAD(h, xkb.keymap_key_get_syms_by_level, "xkb_keymap_key_get_syms_by_level");
	LOAD(h, xkb.state_new, "xkb_state_new");
	LOAD(h, xkb.state_unref, "xkb_state_unref");
	LOAD(h, xkb.state_update_mask, "xkb_state_update_mask");
	LOAD(h, xkb.state_key_get_one_sym, "xkb_state_key_get_one_sym");
	LOAD(h, xkb.state_key_get_utf32, "xkb_state_key_get_utf32");
	LOAD(h, xkb.state_key_get_layout, "xkb_state_key_get_layout");
	LOAD(h, xkb.state_mod_name_is_active, "xkb_state_mod_name_is_active");
	LOAD(h, xkb.keysym_to_utf32, "xkb_keysym_to_utf32");
	LOAD(h, xkb.compose_table_new_from_locale, "xkb_compose_table_new_from_locale");
	LOAD(h, xkb.compose_state_new, "xkb_compose_state_new");
	LOAD(h, xkb.compose_state_feed, "xkb_compose_state_feed");
	LOAD(h, xkb.compose_state_get_status, "xkb_compose_state_get_status");
	LOAD(h, xkb.compose_state_get_utf8, "xkb_compose_state_get_utf8");
	LOAD(h, xkb.compose_state_reset, "xkb_compose_state_reset");
	return ok ? NULL : "platform: libxkbcommon is too old";
}

static void loadCursor(void) {
	void *h = dlopen("libwayland-cursor.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!h)
		return;
	int ok = 1;
	LOAD(h, wlc.theme_load, "wl_cursor_theme_load");
	LOAD(h, wlc.theme_destroy, "wl_cursor_theme_destroy");
	LOAD(h, wlc.theme_get_cursor, "wl_cursor_theme_get_cursor");
	LOAD(h, wlc.image_get_buffer, "wl_cursor_image_get_buffer");
	if (!ok)
		wlc.theme_load = NULL;
}

static void decorError(struct libdecor *ctx, int err, const char *msg) { fprintf(stderr, "caution: libdecor: %s\n", msg); }
static struct libdecor_interface decorIface = {decorError};

static int loadDecor(void) {
	if (decorTried)
		return decorCtx != NULL;
	decorTried = 1;
	void *h = dlopen("libdecor-0.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!h)
		return 0;
	int ok = 1;
	LOAD(h, decor.new, "libdecor_new");
	LOAD(h, decor.dispatch, "libdecor_dispatch");
	LOAD(h, decor.decorate, "libdecor_decorate");
	LOAD(h, decor.frame_unref, "libdecor_frame_unref");
	LOAD(h, decor.frame_set_title, "libdecor_frame_set_title");
	LOAD(h, decor.frame_set_app_id, "libdecor_frame_set_app_id");
	LOAD(h, decor.frame_map, "libdecor_frame_map");
	LOAD(h, decor.frame_commit, "libdecor_frame_commit");
	LOAD(h, decor.frame_move, "libdecor_frame_move");
	LOAD(h, decor.frame_resize, "libdecor_frame_resize");
	LOAD(h, decor.frame_set_fullscreen, "libdecor_frame_set_fullscreen");
	LOAD(h, decor.frame_unset_fullscreen, "libdecor_frame_unset_fullscreen");
	LOAD(h, decor.frame_set_maximized, "libdecor_frame_set_maximized");
	LOAD(h, decor.frame_unset_maximized, "libdecor_frame_unset_maximized");
	LOAD(h, decor.state_new, "libdecor_state_new");
	LOAD(h, decor.state_free, "libdecor_state_free");
	LOAD(h, decor.configuration_get_content_size, "libdecor_configuration_get_content_size");
	LOAD(h, decor.configuration_get_window_state, "libdecor_configuration_get_window_state");
	if (ok)
		decorCtx = decor.new(dpy, &decorIface);
	return decorCtx != NULL;
}

static int outputScale(pfwin *w) {
	int s = 1;
	for (int i = 0; i < w->nout; i++)
		for (pfout *o = outputs; o; o = o->next)
			if (o->o == w->outputs[i] && o->scale > s)
				s = o->scale;
	return s;
}

static double winScale(pfwin *w) {
	if (w->scale120 > 0)
		return w->scale120 / 120.0;
	if (w->preferredScale > 0)
		return w->preferredScale;
	return outputScale(w);
}

// the new size and scale go out with the next commit
static int applyGeometry(pfwin *w) {
	double s = winScale(w);
	int fw, fh;
	if (viewporter) {
		fw = (int)lround(w->w * s), fh = (int)lround(w->h * s);
		if (w->w > 0 && w->h > 0)
			wp_viewport_set_destination(w->viewport, w->w, w->h);
	} else {
		int is = (int)s;
		fw = w->w * is, fh = w->h * is;
		if (is != w->bufScale) {
			w->bufScale = is;
			wl_surface_set_buffer_scale(w->surface, is);
		}
	}
	int changed = fw != w->fbW || fh != w->fbH || s != w->appliedScale / 120.0;
	w->fbW = fw, w->fbH = fh, w->appliedScale = (int)lround(s * 120);
	return changed;
}

static void rescaled(pfwin *w) {
	if (applyGeometry(w))
		emit(w, (pf_event){.kind = PF_RESIZE});
}

static const uint32_t cursorShapes[] = {
    WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_DEFAULT, WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_POINTER, WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_TEXT,
    WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_COL_RESIZE, WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_ROW_RESIZE,
};
static const char *cursorNames[][2] = {
    {"default", "left_ptr"}, {"pointer", "hand2"}, {"text", "xterm"}, {"col-resize", "sb_h_double_arrow"}, {"row-resize", "sb_v_double_arrow"},
};

static void themeCursor(pfwin *w) {
	int s = (int)ceil(winScale(w));
	if (!cursorTheme || cursorThemeScale != s) {
		if (cursorTheme)
			wlc.theme_destroy(cursorTheme);
		const char *size = getenv("XCURSOR_SIZE");
		int px = size && atoi(size) > 0 ? atoi(size) : 24;
		cursorTheme = wlc.theme_load(getenv("XCURSOR_THEME"), px * s, shm);
		cursorThemeScale = s;
	}
	if (!cursorTheme)
		return;
	struct wl_cursor *c = wlc.theme_get_cursor(cursorTheme, cursorNames[w->cursor][0]);
	if (!c)
		c = wlc.theme_get_cursor(cursorTheme, cursorNames[w->cursor][1]);
	if (!c && w->cursor)
		c = wlc.theme_get_cursor(cursorTheme, cursorNames[0][1]);
	if (!c || c->image_count == 0)
		return;
	struct wl_cursor_image *img = c->images[0];
	struct wl_buffer *b = wlc.image_get_buffer(img);
	if (!b)
		return;
	if (!cursorSurface)
		cursorSurface = wl_compositor_create_surface(compositor);
	wl_surface_set_buffer_scale(cursorSurface, s);
	wl_surface_attach(cursorSurface, b, 0, 0);
	wl_surface_damage(cursorSurface, 0, 0, INT32_MAX, INT32_MAX);
	wl_surface_commit(cursorSurface);
	wl_pointer_set_cursor(pointer, enterSerial, cursorSurface, (int32_t)img->hotspot_x / s, (int32_t)img->hotspot_y / s);
}

static void applyCursor(pfwin *w) {
	if (!pointer || ptrFocus != w)
		return;
	if (w->hideCursor)
		wl_pointer_set_cursor(pointer, enterSerial, NULL, 0, 0);
	else if (shapeDevice)
		wp_cursor_shape_device_v1_set_shape(shapeDevice, enterSerial, cursorShapes[w->cursor]);
	else if (wlc.theme_load && shm)
		themeCursor(w);
}

static int mods(void) {
	if (!xstate)
		return 0;
	int m = 0;
	if (xkb.state_mod_name_is_active(xstate, "Shift", XKB_STATE_MODS_EFFECTIVE) > 0)
		m |= 1;
	if (xkb.state_mod_name_is_active(xstate, "Control", XKB_STATE_MODS_EFFECTIVE) > 0)
		m |= 2;
	if (xkb.state_mod_name_is_active(xstate, "Mod1", XKB_STATE_MODS_EFFECTIVE) > 0)
		m |= 4;
	if (xkb.state_mod_name_is_active(xstate, "Mod4", XKB_STATE_MODS_EFFECTIVE) > 0)
		m |= 8;
	return m;
}

static int utf8(uint32_t c, char *out) {
	if (c < 0x80) {
		out[0] = (char)c;
		return 1;
	}
	if (c < 0x800) {
		out[0] = (char)(0xc0 | c >> 6), out[1] = (char)(0x80 | (c & 0x3f));
		return 2;
	}
	if (c < 0x10000) {
		out[0] = (char)(0xe0 | c >> 12), out[1] = (char)(0x80 | (c >> 6 & 0x3f)), out[2] = (char)(0x80 | (c & 0x3f));
		return 3;
	}
	out[0] = (char)(0xf0 | c >> 18), out[1] = (char)(0x80 | (c >> 12 & 0x3f)), out[2] = (char)(0x80 | (c >> 6 & 0x3f)),
	out[3] = (char)(0x80 | (c & 0x3f));
	return 4;
}

static int printable(uint32_t c) { return c >= 32 && (c < 127 || c >= 160); }

static void keyName(uint32_t kc, char *out) {
	out[0] = 0;
	const xkb_keysym_t *syms;
	uint32_t layout = xkb.state_key_get_layout(xstate, kc);
	if (xkb.keymap_key_get_syms_by_level(keymap, kc, layout, 0, &syms) != 1)
		return;
	uint32_t c = xkb.keysym_to_utf32(syms[0]);
	if (printable(c))
		out[utf8(c, out)] = 0;
}

static void emitChars(pfwin *w, const char *s) {
	while (*s) {
		const unsigned char *p = (const unsigned char *)s;
		uint32_t c;
		int n;
		if (p[0] < 0x80)
			c = p[0], n = 1;
		else if ((p[0] & 0xe0) == 0xc0 && p[1])
			c = (p[0] & 0x1fu) << 6 | (p[1] & 0x3fu), n = 2;
		else if ((p[0] & 0xf0) == 0xe0 && p[1] && p[2])
			c = (p[0] & 0x0fu) << 12 | (p[1] & 0x3fu) << 6 | (p[2] & 0x3fu), n = 3;
		else if ((p[0] & 0xf8) == 0xf0 && p[1] && p[2] && p[3])
			c = (p[0] & 0x07u) << 18 | (p[1] & 0x3fu) << 12 | (p[2] & 0x3fu) << 6 | (p[3] & 0x3fu), n = 4;
		else
			return;
		s += n;
		if (printable(c))
			emit(w, (pf_event){.kind = PF_CHAR, .ch = c});
	}
}

static void keyChars(pfwin *w, uint32_t kc, int fresh) {
	if (mods() & 8)
		return;
	if (fresh && compose) {
		xkb.compose_state_feed(compose, xkb.state_key_get_one_sym(xstate, kc));
		switch (xkb.compose_state_get_status(compose)) {
		case COMPOSE_COMPOSING:
			return;
		case COMPOSE_COMPOSED: {
			char buf[64];
			xkb.compose_state_get_utf8(compose, buf, sizeof buf);
			xkb.compose_state_reset(compose);
			emitChars(w, buf);
			return;
		}
		case COMPOSE_CANCELLED:
			xkb.compose_state_reset(compose);
			return;
		}
	}
	uint32_t c = xkb.state_key_get_utf32(xstate, kc);
	if (printable(c))
		emit(w, (pf_event){.kind = PF_CHAR, .ch = c});
}

static void emitKey(pfwin *w, uint32_t key, int action) {
	char name[16] = {0};
	if (action != PF_RELEASE)
		keyName(key + 8, name);
	emit(w, (pf_event){.kind = PF_KEY, .key = key, .action = action, .mods = mods(), .name = name});
}

static void kbKeymap(void *d, struct wl_keyboard *k, uint32_t format, int32_t fd, uint32_t size) {
	if (format != WL_KEYBOARD_KEYMAP_FORMAT_XKB_V1) {
		close(fd);
		return;
	}
	char *map = mmap(NULL, size, PROT_READ, MAP_PRIVATE, fd, 0);
	close(fd);
	if (map == MAP_FAILED)
		return;
	struct xkb_keymap *km = xkb.keymap_new_from_string(xctx, map, 1, 0);
	munmap(map, size);
	if (!km)
		return;
	if (xstate)
		xkb.state_unref(xstate);
	if (keymap)
		xkb.keymap_unref(keymap);
	keymap = km;
	xstate = xkb.state_new(km);
}

static void kbEnter(void *d, struct wl_keyboard *k, uint32_t serial, struct wl_surface *s, struct wl_array *keys) {
	inputSerial = serial;
	kbFocus = winFor(s);
	if (kbFocus)
		emitOn(kbFocus, PF_FOCUS, 1);
}

static void kbLeave(void *d, struct wl_keyboard *k, uint32_t serial, struct wl_surface *s) {
	pfwin *w = winFor(s);
	repeatKey = 0;
	if (kbFocus == w)
		kbFocus = NULL;
	if (w)
		emitOn(w, PF_FOCUS, 0);
}

static void kbKey(void *d, struct wl_keyboard *k, uint32_t serial, uint32_t time, uint32_t key, uint32_t state) {
	inputSerial = serial;
	pfwin *w = kbFocus;
	if (!w || !xstate)
		return;
	if (state != WL_KEYBOARD_KEY_STATE_PRESSED) {
		if (repeatKey == key)
			repeatKey = 0;
		emitKey(w, key, PF_RELEASE);
		return;
	}
	if (composing)
		return;
	uintptr_t id = w->id;
	emitKey(w, key, PF_PRESS);
	if (!(w = winByID(id)))
		return;
	keyChars(w, key + 8, 1);
	if (repeatRate > 0 && xkb.keymap_key_repeats(keymap, key + 8)) {
		repeatKey = key, repeatWin = id;
		repeatAt = nowMs() + repeatDelay;
	} else if (repeatKey == key)
		repeatKey = 0;
}

static void kbModifiers(void *d, struct wl_keyboard *k, uint32_t serial, uint32_t dep, uint32_t lat, uint32_t lock, uint32_t group) {
	if (xstate)
		xkb.state_update_mask(xstate, dep, lat, lock, 0, 0, group);
}

static void kbRepeat(void *d, struct wl_keyboard *k, int32_t rate, int32_t delay) {
	repeatRate = rate, repeatDelay = delay;
	if (rate <= 0)
		repeatKey = 0;
}

static const struct wl_keyboard_listener kbListener = {kbKeymap, kbEnter, kbLeave, kbKey, kbModifiers, kbRepeat};

static void repeatKeys(void) {
	if (!repeatKey || repeatRate <= 0)
		return;
	int64_t now = nowMs(), step = 1000 / repeatRate;
	if (step < 1)
		step = 1;
	if (now < repeatAt)
		return;
	if (now - repeatAt > 3 * step)
		repeatAt = now;
	for (int n = 0; now >= repeatAt && repeatKey && n < 3; n++) {
		repeatAt += step;
		pfwin *w = winByID(repeatWin);
		if (!w || w != kbFocus || composing) {
			repeatKey = 0;
			return;
		}
		uint32_t key = repeatKey;
		emitKey(w, key, PF_REPEAT);
		if ((w = winByID(repeatWin)) && repeatKey == key)
			keyChars(w, key + 8, 0);
	}
}

static void ptrEnter(void *d, struct wl_pointer *p, uint32_t serial, struct wl_surface *s, wl_fixed_t x, wl_fixed_t y) {
	enterSerial = serial;
	ptrFocus = winFor(s);
	ptrX = wl_fixed_to_double(x), ptrY = wl_fixed_to_double(y);
	if (!ptrFocus)
		return;
	applyCursor(ptrFocus);
	emit(ptrFocus, (pf_event){.kind = PF_MOVE, .x = ptrX, .y = ptrY});
}

static void ptrLeave(void *d, struct wl_pointer *p, uint32_t serial, struct wl_surface *s) {
	if (ptrFocus && ptrFocus->surface == s)
		ptrFocus = NULL;
}

static void ptrMotion(void *d, struct wl_pointer *p, uint32_t time, wl_fixed_t x, wl_fixed_t y) {
	ptrX = wl_fixed_to_double(x), ptrY = wl_fixed_to_double(y);
	if (ptrFocus)
		emit(ptrFocus, (pf_event){.kind = PF_MOVE, .x = ptrX, .y = ptrY});
}

// linux/input-event-codes.h
static void ptrButton(void *d, struct wl_pointer *p, uint32_t serial, uint32_t time, uint32_t button, uint32_t state) {
	inputSerial = serial;
	pfwin *w = ptrFocus;
	if (!w)
		return;
	int b;
	switch (button) {
	case 0x110:
		b = 1;
		break;
	case 0x111:
		b = 3;
		break;
	case 0x112:
		b = 2;
		break;
	case 0x113:
		b = 4;
		break;
	case 0x114:
		b = 5;
		break;
	default:
		return;
	}
	int press = state == WL_POINTER_BUTTON_STATE_PRESSED;
	if (b == 1 && press)
		pressSerial = serial;
	inLeftPress = b == 1 && press;
	emit(w, (pf_event){.kind = PF_BUTTON, .button = b, .action = press ? PF_PRESS : PF_RELEASE, .mods = mods()});
	inLeftPress = 0;
}

static void ptrFrame(void *d, struct wl_pointer *p) {
	double v[2];
	for (int i = 0; i < 2; i++) {
		if (axis.has120[i])
			v[i] = axis.v120[i] / 10.0;
		else if (axis.hasDiscrete[i])
			v[i] = axis.discrete[i] * 12.0;
		else
			v[i] = axis.smooth[i] * 1.2;
	}
	memset(&axis, 0, sizeof axis);
	if (ptrFocus && (v[0] != 0 || v[1] != 0))
		emit(ptrFocus, (pf_event){.kind = PF_SCROLL, .x = v[1], .y = v[0]});
}

static void ptrAxis(void *d, struct wl_pointer *p, uint32_t time, uint32_t a, wl_fixed_t value) {
	if (a > 1)
		return;
	axis.smooth[a] += wl_fixed_to_double(value);
	if (wl_pointer_get_version(p) < 5)
		ptrFrame(d, p);
}

static void ptrAxisSource(void *d, struct wl_pointer *p, uint32_t source) { axis.axisSource = (int)source; }
static void ptrAxisStop(void *d, struct wl_pointer *p, uint32_t time, uint32_t a) {}

static void ptrAxisDiscrete(void *d, struct wl_pointer *p, uint32_t a, int32_t discrete) {
	if (a > 1)
		return;
	axis.discrete[a] += discrete;
	axis.hasDiscrete[a] = 1;
}

static void ptrAxis120(void *d, struct wl_pointer *p, uint32_t a, int32_t v) {
	if (a > 1)
		return;
	axis.v120[a] += v;
	axis.has120[a] = 1;
}

static void ptrAxisDirection(void *d, struct wl_pointer *p, uint32_t a, uint32_t dir) {}

static const struct wl_pointer_listener ptrListener = {
    ptrEnter, ptrLeave, ptrMotion, ptrButton, ptrAxis, ptrFrame, ptrAxisSource, ptrAxisStop, ptrAxisDiscrete, ptrAxis120, ptrAxisDirection,
};

static void tiEnter(void *d, struct zwp_text_input_v3 *t, struct wl_surface *s) {
	zwp_text_input_v3_enable(t);
	zwp_text_input_v3_set_content_type(t, ZWP_TEXT_INPUT_V3_CONTENT_HINT_NONE, ZWP_TEXT_INPUT_V3_CONTENT_PURPOSE_NORMAL);
	zwp_text_input_v3_commit(t);
}

static void tiLeave(void *d, struct zwp_text_input_v3 *t, struct wl_surface *s) {
	zwp_text_input_v3_disable(t);
	zwp_text_input_v3_commit(t);
	composing = 0;
}

static void tiPreeditString(void *d, struct zwp_text_input_v3 *t, const char *text, int32_t begin, int32_t end) {
	free(tiPreedit);
	tiPreedit = text ? strdup(text) : NULL;
}

static void tiCommitString(void *d, struct zwp_text_input_v3 *t, const char *text) {
	free(tiCommit);
	tiCommit = text ? strdup(text) : NULL;
}

static void tiDelete(void *d, struct zwp_text_input_v3 *t, uint32_t before, uint32_t after) {}

static void tiDone(void *d, struct zwp_text_input_v3 *t, uint32_t serial) {
	composing = tiPreedit && *tiPreedit;
	if (composing)
		repeatKey = 0;
	if (tiCommit && kbFocus)
		emitChars(kbFocus, tiCommit);
	free(tiPreedit), free(tiCommit);
	tiPreedit = tiCommit = NULL;
}

static const struct zwp_text_input_v3_listener tiListener = {tiEnter, tiLeave, tiPreeditString, tiCommitString, tiDelete, tiDone};

static void offerOffer(void *d, struct wl_data_offer *o, const char *mime) {
	offerInfo *info = d;
	if (!strcmp(mime, "text/uri-list"))
		info->uri = 1;
	static const char *texts[] = {"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING", "TEXT"};
	for (int i = 0; i < 5; i++)
		if (!strcmp(mime, texts[i]) && (!info->text || i < info->text - 1)) {
			info->text = i + 1;
			info->textMime = texts[i];
		}
}

static void offerSourceActions(void *d, struct wl_data_offer *o, uint32_t a) {}
static void offerAction(void *d, struct wl_data_offer *o, uint32_t a) {}

static const struct wl_data_offer_listener offerListener = {offerOffer, offerSourceActions, offerAction};

static void dropOffer(struct wl_data_offer *o) {
	if (!o)
		return;
	free(wl_data_offer_get_user_data(o));
	wl_data_offer_destroy(o);
}

static char *readOffer(struct wl_data_offer *o, const char *mime) {
	int fds[2];
	if (pipe2(fds, O_CLOEXEC) < 0)
		return NULL;
	wl_data_offer_receive(o, mime, fds[1]);
	close(fds[1]);
	wl_display_flush(dpy);
	size_t n = 0, cap = 4096;
	char *buf = malloc(cap);
	for (;;) {
		struct pollfd p = {fds[0], POLLIN, 0};
		if (poll(&p, 1, 2000) <= 0)
			break;
		if (n + 4096 > cap)
			buf = realloc(buf, cap *= 2);
		ssize_t r = read(fds[0], buf + n, cap - n - 1);
		if (r < 0 && errno == EINTR)
			continue;
		if (r <= 0)
			break;
		n += (size_t)r;
	}
	close(fds[0]);
	buf[n] = 0;
	return buf;
}

static void ddDataOffer(void *d, struct wl_data_device *dd, struct wl_data_offer *o) {
	wl_data_offer_add_listener(o, &offerListener, calloc(1, sizeof(offerInfo)));
}

static void ddEnter(void *d, struct wl_data_device *dd, uint32_t serial, struct wl_surface *s, wl_fixed_t x, wl_fixed_t y,
                    struct wl_data_offer *o) {
	if (dndOffer && dndOffer != o)
		dropOffer(dndOffer);
	dndOffer = o, dndSerial = serial;
	dndX = wl_fixed_to_double(x), dndY = wl_fixed_to_double(y);
	pfwin *w = winFor(s);
	offerInfo *info = o ? wl_data_offer_get_user_data(o) : NULL;
	dndWin = 0;
	if (!w || !info || !info->uri) {
		if (o)
			wl_data_offer_accept(o, serial, NULL);
		return;
	}
	dndWin = w->id;
	wl_data_offer_accept(o, serial, "text/uri-list");
	if (wl_data_offer_get_version(o) >= 3)
		wl_data_offer_set_actions(o, WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY | WL_DATA_DEVICE_MANAGER_DND_ACTION_MOVE,
		                          WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY);
	emitOn(w, PF_DRAGOVER, 1);
}

static void ddLeave(void *d, struct wl_data_device *dd) {
	pfwin *w = winByID(dndWin);
	dropOffer(dndOffer);
	dndOffer = NULL, dndWin = 0;
	if (w)
		emitOn(w, PF_DRAGOVER, 0);
}

static void ddMotion(void *d, struct wl_data_device *dd, uint32_t time, wl_fixed_t x, wl_fixed_t y) {
	dndX = wl_fixed_to_double(x), dndY = wl_fixed_to_double(y);
}

static int hexval(char c) {
	if (c >= '0' && c <= '9')
		return c - '0';
	if (c >= 'a' && c <= 'f')
		return c - 'a' + 10;
	if (c >= 'A' && c <= 'F')
		return c - 'A' + 10;
	return -1;
}

static int uriPaths(char *list, const char **paths, int max) {
	int n = 0;
	for (char *line = strtok(list, "\r\n"); line && n < max; line = strtok(NULL, "\r\n")) {
		if (line[0] == '#' || strncmp(line, "file://", 7))
			continue;
		char *p = strchr(line + 7, '/');
		if (!p)
			continue;
		char *out = p;
		paths[n++] = p;
		for (char *in = p; *in; in++) {
			if (in[0] == '%' && hexval(in[1]) >= 0 && hexval(in[2]) >= 0) {
				*out++ = (char)(hexval(in[1]) << 4 | hexval(in[2]));
				in += 2;
			} else
				*out++ = *in;
		}
		*out = 0;
	}
	return n;
}

static void ddDrop(void *d, struct wl_data_device *dd) {
	pfwin *w = winByID(dndWin);
	struct wl_data_offer *o = dndOffer;
	dndOffer = NULL, dndWin = 0;
	if (!w || !o) {
		dropOffer(o);
		return;
	}
	char *list = readOffer(o, "text/uri-list");
	if (wl_data_offer_get_version(o) >= 3)
		wl_data_offer_finish(o);
	dropOffer(o);
	uintptr_t id = w->id;
	emitOn(w, PF_DRAGOVER, 0);
	if (!list || !(w = winByID(id))) {
		free(list);
		return;
	}
	const char *paths[256];
	int n = uriPaths(list, paths, 256);
	if (n > 0)
		emit(w, (pf_event){.kind = PF_DROP, .x = dndX, .y = dndY, .paths = paths, .npaths = n});
	free(list);
}

static void ddSelection(void *d, struct wl_data_device *dd, struct wl_data_offer *o) {
	if (selOffer && selOffer != o)
		dropOffer(selOffer);
	selOffer = o;
}

static const struct wl_data_device_listener ddListener = {ddDataOffer, ddEnter, ddLeave, ddMotion, ddDrop, ddSelection};

static void sourceTarget(void *d, struct wl_data_source *s, const char *mime) {}

static void sourceSend(void *d, struct wl_data_source *s, const char *mime, int32_t fd) {
	const char *p = ownText ? ownText : "";
	size_t n = strlen(p);
	while (n > 0) {
		ssize_t r = write(fd, p, n);
		if (r < 0 && errno == EINTR)
			continue;
		if (r <= 0)
			break;
		p += r, n -= (size_t)r;
	}
	close(fd);
}

static void sourceCancelled(void *d, struct wl_data_source *s) {
	wl_data_source_destroy(s);
	if (ownSource == s)
		ownSource = NULL;
}

static void sourceDropPerformed(void *d, struct wl_data_source *s) {}
static void sourceFinished(void *d, struct wl_data_source *s) {}
static void sourceAction(void *d, struct wl_data_source *s, uint32_t a) {}

static const struct wl_data_source_listener sourceListener = {sourceTarget, sourceSend, sourceCancelled, sourceDropPerformed,
                                                              sourceFinished, sourceAction};

static void seatCapabilities(void *d, struct wl_seat *s, uint32_t caps) {
	if ((caps & WL_SEAT_CAPABILITY_POINTER) && !pointer) {
		pointer = wl_seat_get_pointer(s);
		wl_pointer_add_listener(pointer, &ptrListener, NULL);
		if (shapeManager)
			shapeDevice = wp_cursor_shape_manager_v1_get_pointer(shapeManager, pointer);
	} else if (!(caps & WL_SEAT_CAPABILITY_POINTER) && pointer) {
		if (shapeDevice)
			wp_cursor_shape_device_v1_destroy(shapeDevice);
		shapeDevice = NULL;
		wl_pointer_destroy(pointer);
		pointer = NULL, ptrFocus = NULL;
	}
	if ((caps & WL_SEAT_CAPABILITY_KEYBOARD) && !keyboard) {
		keyboard = wl_seat_get_keyboard(s);
		wl_keyboard_add_listener(keyboard, &kbListener, NULL);
	} else if (!(caps & WL_SEAT_CAPABILITY_KEYBOARD) && keyboard) {
		wl_keyboard_destroy(keyboard);
		keyboard = NULL, kbFocus = NULL, repeatKey = 0;
	}
}

static void seatName(void *d, struct wl_seat *s, const char *name) {}

static const struct wl_seat_listener seatListener = {seatCapabilities, seatName};

static void outGeometry(void *d, struct wl_output *o, int32_t x, int32_t y, int32_t pw, int32_t ph, int32_t sub, const char *make,
                        const char *model, int32_t transform) {}
static void outMode(void *d, struct wl_output *o, uint32_t flags, int32_t w, int32_t h, int32_t refresh) {}

static void outDone(void *d, struct wl_output *o) {
	for (pfwin *w = windows; w; w = w->next)
		for (int i = 0; i < w->nout; i++)
			if (w->outputs[i] == o) {
				rescaled(w);
				break;
			}
}

static void outScale(void *d, struct wl_output *o, int32_t s) { ((pfout *)d)->scale = s; }
static void outName(void *d, struct wl_output *o, const char *name) {}
static void outDescription(void *d, struct wl_output *o, const char *desc) {}

static const struct wl_output_listener outListener = {outGeometry, outMode, outDone, outScale, outName, outDescription};

static void wmPing(void *d, struct xdg_wm_base *b, uint32_t serial) { xdg_wm_base_pong(b, serial); }

static const struct xdg_wm_base_listener wmListener = {wmPing};

static void bgCapabilities(void *d, struct wl_proxy *m, uint32_t flags) { bgCaps = flags; }

static const struct {
	void (*capabilities)(void *, struct wl_proxy *, uint32_t);
} bgListener = {bgCapabilities};

static void global(void *d, struct wl_registry *r, uint32_t name, const char *iface, uint32_t version) {
#define IS(i) !strcmp(iface, (i).name)
#define BIND(i) wl_registry_bind(r, name, &(i), bindVersion(version, &(i)))
	if (IS(wl_compositor_interface))
		compositor = BIND(wl_compositor_interface);
	else if (IS(wl_shm_interface))
		shm = wl_registry_bind(r, name, &wl_shm_interface, 1);
	else if (IS(xdg_wm_base_interface)) {
		wm = BIND(xdg_wm_base_interface);
		xdg_wm_base_add_listener(wm, &wmListener, NULL);
	} else if (IS(wl_seat_interface) && !seat) {
		seat = BIND(wl_seat_interface);
		wl_seat_add_listener(seat, &seatListener, NULL);
	} else if (IS(wl_data_device_manager_interface))
		ddm = BIND(wl_data_device_manager_interface);
	else if (IS(wp_cursor_shape_manager_v1_interface))
		shapeManager = BIND(wp_cursor_shape_manager_v1_interface);
	else if (IS(zxdg_decoration_manager_v1_interface))
		decoManager = BIND(zxdg_decoration_manager_v1_interface);
	else if (IS(wp_fractional_scale_manager_v1_interface))
		fscaleManager = BIND(wp_fractional_scale_manager_v1_interface);
	else if (IS(wp_viewporter_interface))
		viewporter = BIND(wp_viewporter_interface);
	else if (IS(zwp_text_input_manager_v3_interface))
		tiManager = BIND(zwp_text_input_manager_v3_interface);
	else if (IS(bgManagerInterface)) {
		bgManager = BIND(bgManagerInterface);
		wl_proxy_add_listener(bgManager, (void (**)(void))&bgListener, NULL);
	} else if (IS(kdeManagerInterface))
		kdeManager = BIND(kdeManagerInterface);
	else if (IS(wl_output_interface)) {
		pfout *o = calloc(1, sizeof *o);
		o->name = name, o->scale = 1;
		o->o = BIND(wl_output_interface);
		wl_output_add_listener(o->o, &outListener, o);
		o->next = outputs, outputs = o;
	}
#undef IS
#undef BIND
}

static void globalRemove(void *d, struct wl_registry *r, uint32_t name) {
	for (pfout **p = &outputs; *p; p = &(*p)->next) {
		pfout *o = *p;
		if (o->name != name)
			continue;
		*p = o->next;
		for (pfwin *w = windows; w; w = w->next)
			for (int i = 0; i < w->nout; i++)
				if (w->outputs[i] == o->o) {
					w->outputs[i] = w->outputs[--w->nout];
					rescaled(w);
					break;
				}
		if (wl_output_get_version(o->o) >= 3)
			wl_output_release(o->o);
		else
			wl_output_destroy(o->o);
		free(o);
		return;
	}
}

static const struct wl_registry_listener registryListener = {global, globalRemove};

static void connectionLost(void) {
	if (lost)
		return;
	lost = 1;
	const struct wl_interface *iface = NULL;
	uint32_t id = 0;
	int err = wl_display_get_error(dpy);
	if (err == EPROTO) {
		uint32_t code = wl_display_get_protocol_error(dpy, &iface, &id);
		fprintf(stderr, "caution: wayland protocol error %u on %s@%u\n", code, iface ? iface->name : "?", id);
	} else
		fprintf(stderr, "caution: wayland connection lost: %s\n", strerror(err ? err : EPIPE));
	for (pfwin *w = windows; w; w = w->next)
		emit(w, (pf_event){.kind = PF_CLOSE});
}

static void dispatch(int timeout) {
	if (lost)
		return;
	while (wl_display_prepare_read(dpy) != 0)
		if (wl_display_dispatch_pending(dpy) < 0) {
			connectionLost();
			return;
		}
	struct pollfd p[2] = {{wl_display_get_fd(dpy), POLLIN, 0}, {wakeFd, POLLIN, 0}};
	if (wl_display_flush(dpy) < 0 && errno == EAGAIN)
		p[0].events |= POLLOUT;
	if (poll(p, 2, timeout) > 0 && (p[0].revents & (POLLIN | POLLERR | POLLHUP))) {
		if (wl_display_read_events(dpy) < 0) {
			connectionLost();
			return;
		}
	} else
		wl_display_cancel_read(dpy);
	if (p[1].revents & POLLIN) {
		uint64_t v;
		(void)!read(wakeFd, &v, sizeof v);
	}
	if (wl_display_dispatch_pending(dpy) < 0) {
		connectionLost();
		return;
	}
	if (decorCtx)
		decor.dispatch(decorCtx, 0);
	repeatKeys();
	wl_display_flush(dpy);
}

const char *pf_init(void) {
	const char *err = loadWayland();
	if (!err)
		err = loadXkb();
	if (err)
		return err;
	loadCursor();
	dpy = wl_display_connect(NULL);
	if (!dpy)
		return "platform: no wayland display, is WAYLAND_DISPLAY set?";
	registry = wl_display_get_registry(dpy);
	wl_registry_add_listener(registry, &registryListener, NULL);
	wl_display_roundtrip(dpy);
	if (!compositor || !wm) {
		wl_display_disconnect(dpy);
		dpy = NULL;
		return "platform: the compositor has no xdg-shell";
	}
	if (ddm && seat) {
		ddev = wl_data_device_manager_get_data_device(ddm, seat);
		wl_data_device_add_listener(ddev, &ddListener, NULL);
	}
	if (tiManager && seat) {
		ti = zwp_text_input_manager_v3_get_text_input(tiManager, seat);
		zwp_text_input_v3_add_listener(ti, &tiListener, NULL);
	}
	if (!fscaleManager || !viewporter)
		fscaleManager = NULL;
	wl_display_roundtrip(dpy);
	xctx = xkb.context_new(0);
	const char *locale = getenv("LC_ALL");
	if (!locale || !*locale)
		locale = getenv("LC_CTYPE");
	if (!locale || !*locale)
		locale = getenv("LANG");
	if (!locale || !*locale)
		locale = "C";
	struct xkb_compose_table *table = xkb.compose_table_new_from_locale(xctx, locale, 0);
	if (table)
		compose = xkb.compose_state_new(table, 0);
	__atomic_store_n(&wakeFd, eventfd(0, EFD_CLOEXEC | EFD_NONBLOCK), __ATOMIC_RELEASE);
	return NULL;
}

void pf_terminate(void) {
	while (windows)
		pf_window_destroy(windows);
	if (dpy)
		wl_display_flush(dpy);
}

void pf_poll(void) { dispatch(0); }

void pf_wait(double timeout) {
	int ms = timeout < 0 ? -1 : (int)ceil(timeout * 1000);
	if (repeatKey && repeatRate > 0) {
		int64_t left = repeatAt - nowMs();
		if (left < 0)
			left = 0;
		if (ms < 0 || left < ms)
			ms = (int)left;
	}
	dispatch(ms);
}

void pf_wake(void) {
	int fd = __atomic_load_n(&wakeFd, __ATOMIC_ACQUIRE);
	uint64_t one = 1;
	if (fd >= 0)
		(void)!write(fd, &one, sizeof one);
}

char *pf_clipboard(void) {
	if (ownSource)
		return strdup(ownText ? ownText : "");
	if (!selOffer)
		return NULL;
	offerInfo *info = wl_data_offer_get_user_data(selOffer);
	return info && info->text ? readOffer(selOffer, info->textMime) : NULL;
}

void pf_set_clipboard(const char *s) {
	if (!ddm || !ddev)
		return;
	free(ownText);
	ownText = strdup(s);
	if (ownSource)
		wl_data_source_destroy(ownSource);
	ownSource = wl_data_device_manager_create_data_source(ddm);
	wl_data_source_add_listener(ownSource, &sourceListener, NULL);
	wl_data_source_offer(ownSource, "text/plain;charset=utf-8");
	wl_data_source_offer(ownSource, "text/plain");
	wl_data_source_offer(ownSource, "UTF8_STRING");
	wl_data_source_offer(ownSource, "STRING");
	wl_data_source_offer(ownSource, "TEXT");
	wl_data_device_set_selection(ddev, ownSource, inputSerial);
	wl_display_flush(dpy);
}

static void configured(pfwin *w, int width, int height, int max, int full, int susp, int tiled) {
	int floating = !max && !full && !tiled;
	if (width <= 0 || height <= 0)
		width = w->floatW, height = w->floatH;
	int first = !w->configured, sized = width != w->w || height != w->h;
	w->configured = 1;
	w->w = width, w->h = height;
	if (floating)
		w->floatW = width, w->floatH = height;
	int resized = applyGeometry(w) || sized;
	uintptr_t id = w->id;
	if (max != w->maximized) {
		w->maximized = max;
		emitOn(w, PF_MAXIMIZE, max);
	}
	if ((w = winByID(id)) && full != w->fullscreen) {
		w->fullscreen = full;
		emitOn(w, PF_FULLSCREEN, full);
	}
	if ((w = winByID(id)) && susp != w->suspended) {
		w->suspended = susp;
		emitOn(w, PF_VISIBLE, !susp);
	}
	if (!(w = winByID(id)))
		return;
	if (resized)
		emit(w, (pf_event){.kind = PF_RESIZE});
	else if (!first)
		wl_surface_commit(w->surface);
}

static void topConfigure(void *d, struct xdg_toplevel *t, int32_t width, int32_t height, struct wl_array *states) {
	pfwin *w = d;
	w->pendW = width, w->pendH = height;
	w->pendMax = w->pendFull = w->pendSusp = w->pendTiled = 0;
	for (uint32_t *s = states->data; (char *)s < (char *)states->data + states->size; s++)
		switch (*s) {
		case XDG_TOPLEVEL_STATE_MAXIMIZED:
			w->pendMax = 1;
			break;
		case XDG_TOPLEVEL_STATE_FULLSCREEN:
			w->pendFull = 1;
			break;
		case XDG_TOPLEVEL_STATE_SUSPENDED:
			w->pendSusp = 1;
			break;
		case XDG_TOPLEVEL_STATE_TILED_LEFT:
		case XDG_TOPLEVEL_STATE_TILED_RIGHT:
		case XDG_TOPLEVEL_STATE_TILED_TOP:
		case XDG_TOPLEVEL_STATE_TILED_BOTTOM:
			w->pendTiled = 1;
			break;
		}
}

static void topClose(void *d, struct xdg_toplevel *t) { emit(d, (pf_event){.kind = PF_CLOSE}); }
static void topBounds(void *d, struct xdg_toplevel *t, int32_t w, int32_t h) {}
static void topCapabilities(void *d, struct xdg_toplevel *t, struct wl_array *caps) {}

static const struct xdg_toplevel_listener topListener = {topConfigure, topClose, topBounds, topCapabilities};

static void xsurfConfigure(void *d, struct xdg_surface *s, uint32_t serial) {
	pfwin *w = d;
	xdg_surface_ack_configure(s, serial);
	configured(w, w->pendW, w->pendH, w->pendMax, w->pendFull, w->pendSusp, w->pendTiled);
}

static const struct xdg_surface_listener xsurfListener = {xsurfConfigure};

static void decoConfigure(void *d, struct zxdg_toplevel_decoration_v1 *deco, uint32_t mode) {}

static const struct zxdg_toplevel_decoration_v1_listener decoListener = {decoConfigure};

static void frameConfigure(struct libdecor_frame *f, struct libdecor_configuration *c, void *d) {
	pfwin *w = d;
	int width = 0, height = 0, st = 0;
	if (!decor.configuration_get_content_size(c, f, &width, &height))
		width = height = 0;
	decor.configuration_get_window_state(c, &st);
	int use = width > 0 && height > 0 ? width : w->floatW, useH = width > 0 && height > 0 ? height : w->floatH;
	struct libdecor_state *s = decor.state_new(use, useH);
	decor.frame_commit(f, s, c);
	decor.state_free(s);
	configured(w, width, height, (st & DECOR_MAXIMIZED) != 0, (st & DECOR_FULLSCREEN) != 0, (st & DECOR_SUSPENDED) != 0,
	           (st & DECOR_TILED) != 0);
}

static void frameClose(struct libdecor_frame *f, void *d) { emit(d, (pf_event){.kind = PF_CLOSE}); }
static void frameCommit(struct libdecor_frame *f, void *d) { wl_surface_commit(((pfwin *)d)->surface); }
static void frameDismiss(struct libdecor_frame *f, const char *seat, void *d) {}

static struct libdecor_frame_interface frameIface = {frameConfigure, frameClose, frameCommit, frameDismiss};

static void surfEnter(void *d, struct wl_surface *s, struct wl_output *o) {
	pfwin *w = d;
	if (w->nout < MAXOUT)
		w->outputs[w->nout++] = o;
	rescaled(w);
}

static void surfLeave(void *d, struct wl_surface *s, struct wl_output *o) {
	pfwin *w = d;
	for (int i = 0; i < w->nout; i++)
		if (w->outputs[i] == o) {
			w->outputs[i] = w->outputs[--w->nout];
			rescaled(w);
			return;
		}
}

static void surfPreferredScale(void *d, struct wl_surface *s, int32_t scale) {
	pfwin *w = d;
	w->preferredScale = scale;
	rescaled(w);
}

static void surfPreferredTransform(void *d, struct wl_surface *s, uint32_t t) {}

static const struct wl_surface_listener surfListener = {surfEnter, surfLeave, surfPreferredScale, surfPreferredTransform};

static void fscalePreferred(void *d, struct wp_fractional_scale_v1 *f, uint32_t scale) {
	pfwin *w = d;
	w->scale120 = (int)scale;
	rescaled(w);
}

static const struct wp_fractional_scale_v1_listener fscaleListener = {fscalePreferred};

static struct wl_region *bigRegion(void) {
	struct wl_region *r = wl_compositor_create_region(compositor);
	wl_region_add(r, 0, 0, 1 << 16, 1 << 16);
	return r;
}

// the compositor clips the region to the surface so it never needs resizing
static void blurBehind(pfwin *w) {
	struct wl_region *r = bigRegion();
	if (bgManager && (bgCaps & 1)) {
		w->blur = wl_proxy_marshal_flags(bgManager, 1, &bgEffectInterface, 1, 0, NULL, w->surface);
		wl_proxy_marshal_flags(w->blur, 1, NULL, 1, 0, r);
	} else if (kdeManager) {
		w->blur = wl_proxy_marshal_flags(kdeManager, 0, &kdeBlurInterface, 1, 0, NULL, w->surface);
		wl_proxy_marshal_flags(w->blur, 1, NULL, 1, 0, r);
		wl_proxy_marshal_flags(w->blur, 0, NULL, 1, 0);
	} else
		fprintf(stderr, "caution: the compositor has no background blur, the window stays unblurred\n");
	wl_region_destroy(r);
}

static void mapWindow(pfwin *w) {
	if (w->shown)
		return;
	wl_surface_attach(w->surface, NULL, 0, 0);
	wl_surface_commit(w->surface);
	w->shown = 1, w->configured = 0;
	if (w->decorate && !decoManager && loadDecor()) {
		w->frame = decor.decorate(decorCtx, w->surface, &frameIface, w);
		decor.frame_set_app_id(w->frame, w->appid);
		decor.frame_set_title(w->frame, w->title);
		if (w->wantFull)
			decor.frame_set_fullscreen(w->frame, NULL);
		if (w->wantMax)
			decor.frame_set_maximized(w->frame);
		decor.frame_map(w->frame);
	} else {
		w->xsurf = xdg_wm_base_get_xdg_surface(wm, w->surface);
		xdg_surface_add_listener(w->xsurf, &xsurfListener, w);
		w->top = xdg_surface_get_toplevel(w->xsurf);
		xdg_toplevel_add_listener(w->top, &topListener, w);
		xdg_toplevel_set_app_id(w->top, w->appid);
		xdg_toplevel_set_title(w->top, w->title);
		if (decoManager) {
			w->deco = zxdg_decoration_manager_v1_get_toplevel_decoration(decoManager, w->top);
			zxdg_toplevel_decoration_v1_add_listener(w->deco, &decoListener, w);
			zxdg_toplevel_decoration_v1_set_mode(w->deco, w->decorate ? ZXDG_TOPLEVEL_DECORATION_V1_MODE_SERVER_SIDE
			                                                          : ZXDG_TOPLEVEL_DECORATION_V1_MODE_CLIENT_SIDE);
		}
		if (w->wantFull)
			xdg_toplevel_set_fullscreen(w->top, NULL);
		if (w->wantMax)
			xdg_toplevel_set_maximized(w->top);
		wl_surface_commit(w->surface);
	}
	w->wantMax = w->wantFull = 0;
	uintptr_t id = w->id;
	while ((w = winByID(id)) && !w->configured && !lost)
		if (wl_display_roundtrip(dpy) < 0)
			connectionLost();
	if (!(w = winByID(id)))
		return;
	emitOn(w, PF_VISIBLE, !w->suspended);
	if ((w = winByID(id)))
		emit(w, (pf_event){.kind = PF_REFRESH});
}

static void unmapWindow(pfwin *w) {
	if (!w->shown)
		return;
	wl_surface_attach(w->surface, NULL, 0, 0);
	wl_surface_commit(w->surface);
	if (w->frame)
		decor.frame_unref(w->frame);
	if (w->deco)
		zxdg_toplevel_decoration_v1_destroy(w->deco);
	if (w->top)
		xdg_toplevel_destroy(w->top);
	if (w->xsurf)
		xdg_surface_destroy(w->xsurf);
	w->frame = NULL, w->deco = NULL, w->top = NULL, w->xsurf = NULL;
	w->shown = w->configured = 0;
	w->maximized = w->fullscreen = 0;
	if (kbFocus == w)
		kbFocus = NULL, repeatKey = 0;
	if (ptrFocus == w)
		ptrFocus = NULL;
	wl_display_flush(dpy);
}

void *pf_window_new(uintptr_t id, pf_options *o) {
	pfwin *w = calloc(1, sizeof *w);
	w->id = id;
	w->title = strdup(o->title);
	w->appid = strdup(o->appid);
	w->w = w->floatW = o->w > 0 ? o->w : 640;
	w->h = w->floatH = o->h > 0 ? o->h : 480;
	w->shaped = o->shaped, w->translucent = o->translucent, w->hideCursor = o->hideCursor;
	w->decorate = !o->shaped && !o->titlebar;
	w->wantFull = o->fullscreen;
	w->surface = wl_compositor_create_surface(compositor);
	wl_surface_add_listener(w->surface, &surfListener, w);
	if (viewporter)
		w->viewport = wp_viewporter_get_viewport(viewporter, w->surface);
	if (fscaleManager) {
		w->fscale = wp_fractional_scale_manager_v1_get_fractional_scale(fscaleManager, w->surface);
		wp_fractional_scale_v1_add_listener(w->fscale, &fscaleListener, w);
	}
	if (o->shaped) {
		struct wl_region *r = wl_compositor_create_region(compositor);
		wl_surface_set_input_region(w->surface, r);
		wl_region_destroy(r);
	} else if (!o->translucent) {
		struct wl_region *r = bigRegion();
		wl_surface_set_opaque_region(w->surface, r);
		wl_region_destroy(r);
	}
	if (o->translucent && o->blur)
		blurBehind(w);
	w->next = windows, windows = w;
	applyGeometry(w);
	if (!o->hidden)
		mapWindow(w);
	wl_display_flush(dpy);
	return w;
}

void pf_window_destroy(void *p) {
	pfwin *w = p;
	unmapWindow(w);
	for (pfwin **q = &windows; *q; q = &(*q)->next)
		if (*q == w) {
			*q = w->next;
			break;
		}
	if (w->blur)
		wl_proxy_destroy(w->blur);
	if (w->fscale)
		wp_fractional_scale_v1_destroy(w->fscale);
	if (w->viewport)
		wp_viewport_destroy(w->viewport);
	wl_surface_destroy(w->surface);
	if (repeatWin == w->id)
		repeatKey = 0;
	free(w->title), free(w->appid), free(w);
	wl_display_flush(dpy);
}

void *pf_display(void) { return dpy; }
void *pf_surface(void *p) { return ((pfwin *)p)->surface; }

void pf_size(void *p, int *width, int *height) {
	pfwin *w = p;
	*width = w->w, *height = w->h;
}

void pf_framebuffer(void *p, int *width, int *height) {
	pfwin *w = p;
	*width = w->fbW, *height = w->fbH;
}

double pf_scale(void *p) { return winScale(p); }

void pf_set_size(void *p, int width, int height) {
	pfwin *w = p;
	if (width <= 0 || height <= 0)
		return;
	w->floatW = width, w->floatH = height;
	if (w->maximized || w->fullscreen) {
		pf_restore(w);
		return;
	}
	if (width == w->w && height == w->h)
		return;
	w->w = width, w->h = height;
	applyGeometry(w);
	emit(w, (pf_event){.kind = PF_RESIZE});
}

void pf_set_title(void *p, const char *title) {
	pfwin *w = p;
	free(w->title);
	w->title = strdup(title);
	if (w->frame)
		decor.frame_set_title(w->frame, title);
	else if (w->top)
		xdg_toplevel_set_title(w->top, title);
}

void pf_show(void *p) { mapWindow(p); }
void pf_hide(void *p) {
	pfwin *w = p;
	if (!w->shown)
		return;
	unmapWindow(w);
	emitOn(w, PF_VISIBLE, 0);
}

void pf_maximize(void *p) {
	pfwin *w = p;
	if (w->frame)
		decor.frame_set_maximized(w->frame);
	else if (w->top)
		xdg_toplevel_set_maximized(w->top);
	else
		w->wantMax = 1;
}

void pf_restore(void *p) {
	pfwin *w = p;
	w->wantMax = 0;
	if (w->frame)
		decor.frame_unset_maximized(w->frame);
	else if (w->top)
		xdg_toplevel_unset_maximized(w->top);
}

int pf_maximized(void *p) { return ((pfwin *)p)->maximized; }
int pf_occluded(void *p) { return !((pfwin *)p)->shown || ((pfwin *)p)->suspended; }

void pf_set_fullscreen(void *p, int on) {
	pfwin *w = p;
	struct wl_output *o = w->nout ? w->outputs[w->nout - 1] : NULL;
	if (!w->top && !w->frame) {
		w->wantFull = on;
		return;
	}
	if (on && w->frame)
		decor.frame_set_fullscreen(w->frame, o);
	else if (on)
		xdg_toplevel_set_fullscreen(w->top, o);
	else if (w->frame)
		decor.frame_unset_fullscreen(w->frame);
	else
		xdg_toplevel_unset_fullscreen(w->top);
}

void pf_set_cursor(void *p, int c) {
	pfwin *w = p;
	w->cursor = c >= 0 && c < (int)(sizeof cursorShapes / sizeof *cursorShapes) ? c : 0;
	applyCursor(w);
}

void pf_set_shape(void *p, const int *r, int n) {
	pfwin *w = p;
	struct wl_region *region = wl_compositor_create_region(compositor);
	for (int i = 0; i < n; i++)
		wl_region_add(region, r[4 * i], r[4 * i + 1], r[4 * i + 2] - r[4 * i], r[4 * i + 3] - r[4 * i + 1]);
	wl_surface_set_input_region(w->surface, region);
	wl_region_destroy(region);
	wl_surface_commit(w->surface);
}

void pf_start_move(void *p) {
	pfwin *w = p;
	if (!inLeftPress || !seat)
		return;
	if (w->frame)
		decor.frame_move(w->frame, seat, pressSerial);
	else if (w->top)
		xdg_toplevel_move(w->top, seat, pressSerial);
}

// caution's edge bits match xdg_toplevel.resize_edge
void pf_start_resize(void *p, int edge) {
	pfwin *w = p;
	if (!inLeftPress || !seat)
		return;
	if (w->frame) {
		static const int decorEdge[11] = {0, 1, 2, 0, 3, 4, 5, 0, 6, 7, 8};
		decor.frame_resize(w->frame, seat, pressSerial, edge >= 0 && edge <= 10 ? decorEdge[edge] : 0);
	} else if (w->top)
		xdg_toplevel_resize(w->top, seat, pressSerial, (uint32_t)edge);
}
