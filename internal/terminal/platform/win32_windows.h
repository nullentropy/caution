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
	int kind, action, button, on, npaths, mods;
	unsigned short key;
	uint32_t ch;
	double x, y;
	const char *name;
	const char **paths;
} pf_event;

typedef struct {
	const char *title;
	int w, h, hidden, fullscreen, shaped, translucent, blur, titlebar, hideCursor;
} pf_options;

typedef struct pf_win pf_win;

int pf_init(int background);
void pf_terminate(void);
void pf_poll(void);
void pf_wait(double timeout);
void pf_wake(void);
char *pf_clipboard(void);
void pf_set_clipboard(const char *s);

pf_win *pf_window_new(uintptr_t id, pf_options *o);
void pf_window_destroy(pf_win *w);
void *pf_hwnd(pf_win *w);
void pf_size(pf_win *w, int *width, int *height);
double pf_scale(pf_win *w);
void pf_pos(pf_win *w, int *x, int *y);
void pf_set_pos(pf_win *w, int x, int y);
void pf_set_size(pf_win *w, int width, int height);
void pf_set_title(pf_win *w, const char *title);
void pf_show(pf_win *w);
void pf_hide(pf_win *w);
void pf_maximize(pf_win *w);
void pf_restore(pf_win *w);
int pf_maximized(pf_win *w);
int pf_occluded(pf_win *w);
void pf_set_fullscreen(pf_win *w, int on);
void pf_set_cursor(pf_win *w, int cursor);
void pf_set_shape(pf_win *w, const int *rects, int n);
void pf_start_move(pf_win *w);
void pf_start_resize(pf_win *w, int edge);
