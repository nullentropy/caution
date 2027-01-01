#ifndef CAUTION_WAYLAND_CLIENT_H
#define CAUTION_WAYLAND_CLIENT_H

#include "wayland-util.h"

// dlopened, set by pf_init
#define WL_MARSHAL_FLAG_DESTROY (1 << 0)
#define WLFN __attribute__((visibility("hidden"))) extern

struct wl_proxy;
struct wl_display;

#define wl_proxy_marshal_flags pfwl_proxy_marshal_flags
#define wl_proxy_add_listener pfwl_proxy_add_listener
#define wl_proxy_destroy pfwl_proxy_destroy
#define wl_proxy_get_version pfwl_proxy_get_version
#define wl_proxy_set_user_data pfwl_proxy_set_user_data
#define wl_proxy_get_user_data pfwl_proxy_get_user_data
#define wl_display_connect pfwl_display_connect
#define wl_display_disconnect pfwl_display_disconnect
#define wl_display_get_fd pfwl_display_get_fd
#define wl_display_dispatch_pending pfwl_display_dispatch_pending
#define wl_display_prepare_read pfwl_display_prepare_read
#define wl_display_read_events pfwl_display_read_events
#define wl_display_cancel_read pfwl_display_cancel_read
#define wl_display_flush pfwl_display_flush
#define wl_display_roundtrip pfwl_display_roundtrip
#define wl_display_get_error pfwl_display_get_error
#define wl_display_get_protocol_error pfwl_display_get_protocol_error

WLFN struct wl_proxy *(*wl_proxy_marshal_flags)(struct wl_proxy *, uint32_t, const struct wl_interface *, uint32_t, uint32_t, ...);
WLFN int (*wl_proxy_add_listener)(struct wl_proxy *, void (**)(void), void *);
WLFN void (*wl_proxy_destroy)(struct wl_proxy *);
WLFN uint32_t (*wl_proxy_get_version)(struct wl_proxy *);
WLFN void (*wl_proxy_set_user_data)(struct wl_proxy *, void *);
WLFN void *(*wl_proxy_get_user_data)(struct wl_proxy *);
WLFN struct wl_display *(*wl_display_connect)(const char *);
WLFN void (*wl_display_disconnect)(struct wl_display *);
WLFN int (*wl_display_get_fd)(struct wl_display *);
WLFN int (*wl_display_dispatch_pending)(struct wl_display *);
WLFN int (*wl_display_prepare_read)(struct wl_display *);
WLFN int (*wl_display_read_events)(struct wl_display *);
WLFN void (*wl_display_cancel_read)(struct wl_display *);
WLFN int (*wl_display_flush)(struct wl_display *);
WLFN int (*wl_display_roundtrip)(struct wl_display *);
WLFN int (*wl_display_get_error)(struct wl_display *);
WLFN uint32_t (*wl_display_get_protocol_error)(struct wl_display *, const struct wl_interface **, uint32_t *);

#include "wayland.h"

#endif
