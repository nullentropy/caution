#pragma once
#include <stdint.h>

typedef struct {
	int ready, playing, ended, fresh;
	int width, height;
	double duration, time;
	char err[256];
} vp_status;

void *vp_open(const char *url, const char **keys, const char **vals, int n, uintptr_t id);
void vp_play(void *v);
void vp_pause(void *v);
void vp_seek(void *v, double t);
void vp_set_muted(void *v, int on);
void vp_set_volume(void *v, double vol);
void vp_set_loop(void *v, int on);
void vp_state(void *v, vp_status *s);
int vp_frame(void *v, void *device, void **tex, void **ct, void **pb, int *w, int *h);
void vp_close(void *v);
