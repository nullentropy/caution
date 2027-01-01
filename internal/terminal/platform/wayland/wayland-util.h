#ifndef CAUTION_WAYLAND_UTIL_H
#define CAUTION_WAYLAND_UTIL_H

#include <stddef.h>
#include <stdint.h>

struct wl_message {
	const char *name;
	const char *signature;
	const struct wl_interface **types;
};

struct wl_interface {
	const char *name;
	int version;
	int method_count;
	const struct wl_message *methods;
	int event_count;
	const struct wl_message *events;
};

struct wl_array {
	size_t size;
	size_t alloc;
	void *data;
};

typedef int32_t wl_fixed_t;

static inline double wl_fixed_to_double(wl_fixed_t f) { return f / 256.0; }

#endif
