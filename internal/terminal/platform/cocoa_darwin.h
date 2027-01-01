#include <stdint.h>

enum {
	CP_KEY,
	CP_CHAR,
	CP_BUTTON,
	CP_MOVE,
	CP_SCROLL,
	CP_FOCUS,
	CP_ICONIFY,
	CP_MAXIMIZE,
	CP_FULLSCREEN,
	CP_VISIBLE,
	CP_DRAGOVER,
	CP_DROP,
	CP_RESIZE,
	CP_POS,
	CP_REFRESH,
	CP_CLOSE,
};

enum { CP_RELEASE, CP_PRESS, CP_REPEAT };

typedef struct {
	int kind, action, button, on, npaths;
	unsigned short key;
	unsigned long flags;
	uint32_t ch;
	double x, y;
	const char *name;
	const char **paths;
} pf_event;

typedef struct {
	const char *title;
	int w, h, hidden, fullscreen, shaped, translucent, blur, titlebar, hideCursor;
} pf_options;

int pf_init(int background);
void pf_terminate(void);
void pf_poll(void);
void pf_wait(double timeout);
void pf_wake(void);
char *pf_clipboard(void);
void pf_set_clipboard(const char *s);

void *pf_window_new(uintptr_t id, pf_options *o, void **view);
void pf_window_destroy(void *w);
void pf_size(void *w, int *width, int *height);
void pf_framebuffer(void *w, int *width, int *height);
double pf_scale(void *w);
void pf_pos(void *w, int *x, int *y);
void pf_set_pos(void *w, int x, int y);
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
