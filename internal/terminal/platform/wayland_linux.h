#include <stdint.h>

enum {
	PF_KEY,
	PF_CHAR,
	PF_BUTTON,
	PF_MOVE,
	PF_SCROLL,
	PF_FOCUS,
	PF_ICONIFY,
	PF_MAXIMIZE,
	PF_FULLSCREEN,
	PF_VISIBLE,
	PF_DRAGOVER,
	PF_DROP,
	PF_RESIZE,
	PF_POS,
	PF_REFRESH,
	PF_CLOSE,
};

enum { PF_RELEASE, PF_PRESS, PF_REPEAT };

typedef struct {
	int kind, action, button, on, mods, npaths;
	uint32_t key, ch;
	double x, y;
	const char *name;
	const char **paths;
} pf_event;

typedef struct {
	const char *title, *appid;
	int w, h, hidden, fullscreen, shaped, translucent, blur, titlebar, hideCursor;
} pf_options;

const char *pf_init(void);
void pf_terminate(void);
void pf_poll(void);
void pf_wait(double timeout);
void pf_wake(void);
char *pf_clipboard(void);
void pf_set_clipboard(const char *s);

void *pf_window_new(uintptr_t id, pf_options *o);
void pf_window_destroy(void *w);
void *pf_display(void);
void *pf_surface(void *w);
void pf_size(void *w, int *width, int *height);
void pf_framebuffer(void *w, int *width, int *height);
double pf_scale(void *w);
void pf_set_size(void *w, int width, int height);
void pf_set_title(void *w, const char *title);
void pf_show(void *w);
void pf_hide(void *w);
void pf_maximize(void *w);
void pf_restore(void *w);
int pf_maximized(void *w);
int pf_occluded(void *w);
void pf_set_fullscreen(void *w, int on);
void pf_set_cursor(void *w, int cursor);
void pf_set_shape(void *w, const int *rects, int n);
void pf_start_move(void *w);
void pf_start_resize(void *w, int edge);
