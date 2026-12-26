#pragma once
#include <stdint.h>

typedef struct {
	int ready, playing, ended, fresh;
	int width, height;
	double duration, time;
	char err[256];
} mf_status;

typedef struct mf_player mf_player;

mf_player *mf_new(const char *url, uintptr_t id);
void mf_play(mf_player *p);
void mf_pause(mf_player *p);
void mf_seek(mf_player *p, double t);
void mf_set_muted(mf_player *p, int on);
void mf_set_volume(mf_player *p, double vol);
void mf_set_loop(mf_player *p, int on);
void mf_state(mf_player *p, mf_status *s);
int mf_frame(mf_player *p, void *device, void **tex, int *w, int *h);
void mf_close(mf_player *p);
