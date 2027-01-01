#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#define _WIN32_WINNT 0x0A00
#include <windows.h>
#include <windowsx.h>
#include <dwmapi.h>
#include <imm.h>
#include <ole2.h>
#include <shellapi.h>
#include <shellscalingapi.h>
#include <math.h>
#include <stdlib.h>
#include <string.h>

#include "win32_windows.h"

extern void cautionPfEvent(uintptr_t id, pf_event *e);

struct pf_win;

typedef struct {
	IDropTarget iface;
	struct pf_win *w;
	int files;
} dropper;

struct pf_win {
	HWND hwnd;
	uintptr_t id;
	int shaped, blur, chrome, hideCursor;
	HCURSOR cursor;
	int full;
	WINDOWPLACEMENT placement;
	LONG_PTR savedStyle;
	int iconified, maximized, composing, leftDown, showMax;
	WCHAR high;
	int *rects, nrects;
	uint8_t down[512];
	dropper drop;
	int oleDrop;
};

static const WCHAR *className = L"caution";
static HANDLE wakeEv;
static HWND helper;
static ATOM atom;
static HWINEVENTHOOK cloakHook;
static int background, inited;

// Wake may come from any goroutine before Init
__attribute__((constructor)) static void initWake(void) { wakeEv = CreateEventW(NULL, FALSE, FALSE, NULL); }

static void emit(pf_win *w, pf_event e) { cautionPfEvent(w->id, &e); }

static void emitOn(pf_win *w, int kind, int on) { emit(w, (pf_event){.kind = kind, .on = on}); }

static int mods(void) {
	int m = 0;
	if (GetKeyState(VK_SHIFT) & 0x8000)
		m |= 1;
	if (GetKeyState(VK_CONTROL) & 0x8000)
		m |= 2;
	if (GetKeyState(VK_MENU) & 0x8000)
		m |= 4;
	if ((GetKeyState(VK_LWIN) | GetKeyState(VK_RWIN)) & 0x8000)
		m |= 8;
	return m;
}

static char *utf8(const WCHAR *s, int n) {
	int len = WideCharToMultiByte(CP_UTF8, 0, s, n, NULL, 0, NULL, NULL);
	char *out = malloc(len + 1);
	WideCharToMultiByte(CP_UTF8, 0, s, n, out, len, NULL, NULL);
	out[len] = 0;
	return out;
}

static WCHAR *wide(const char *s) {
	int n = MultiByteToWideChar(CP_UTF8, 0, s, -1, NULL, 0);
	WCHAR *out = malloc(n * sizeof *out);
	MultiByteToWideChar(CP_UTF8, 0, s, -1, out, n);
	return out;
}

static float scaleOf(HWND h) { return GetDpiForWindow(h) / 96.0f; }

static int frameThickness(HWND h) {
	UINT dpi = GetDpiForWindow(h);
	return GetSystemMetricsForDpi(SM_CYFRAME, dpi) + GetSystemMetricsForDpi(SM_CXPADDEDBORDER, dpi);
}

static int titleHeight(pf_win *w) {
	UINT dpi = GetDpiForWindow(w->hwnd);
	int h = GetSystemMetricsForDpi(SM_CYCAPTION, dpi) + frameThickness(w->hwnd);
	int want = w->chrome == 2 ? 40 : w->chrome == 3 ? 66 : 0;
	want = (int)(want * dpi / 96.0f);
	return want > h ? want : h;
}

static int systemDark(void) {
	DWORD v = 1, n = sizeof v;
	if (RegGetValueW(HKEY_CURRENT_USER, L"Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize",
	                 L"AppsUseLightTheme", RRF_RT_REG_DWORD, NULL, &v, &n) != ERROR_SUCCESS)
		return 0;
	return v == 0;
}

static void applyFrame(pf_win *w) {
	BOOL dark = systemDark();
	DwmSetWindowAttribute(w->hwnd, DWMWA_USE_IMMERSIVE_DARK_MODE, &dark, sizeof dark);
	MARGINS m = {0};
	if (w->full)
		;
	else if (w->blur)
		m = (MARGINS){-1, -1, -1, -1};
	else if (w->chrome)
		m.cyTopHeight = titleHeight(w);
	DwmExtendFrameIntoClientArea(w->hwnd, &m);
	// 22621 and later: acrylic for blur, mica under the system caption buttons
	int backdrop = w->blur ? DWMSBT_TRANSIENTWINDOW : w->chrome ? DWMSBT_MAINWINDOW : 0;
	if (backdrop)
		DwmSetWindowAttribute(w->hwnd, DWMWA_SYSTEMBACKDROP_TYPE, &backdrop, sizeof backdrop);
}

static int inShape(pf_win *w, int x, int y) {
	for (int i = 0; i < w->nrects; i++) {
		int *r = w->rects + 4 * i;
		if (x >= r[0] && y >= r[1] && x < r[2] && y < r[3])
			return 1;
	}
	return 0;
}

// click-through needs layered + transparent, and other apps' windows
// never see HTTRANSPARENT
static void shapeTick(pf_win *w) {
	if ((GetAsyncKeyState(VK_LBUTTON) | GetAsyncKeyState(VK_RBUTTON)) & 0x8000)
		return;
	POINT p;
	GetCursorPos(&p);
	ScreenToClient(w->hwnd, &p);
	int hit = inShape(w, p.x, p.y);
	LONG_PTR ex = GetWindowLongPtrW(w->hwnd, GWL_EXSTYLE);
	int passing = (ex & WS_EX_TRANSPARENT) != 0;
	if (hit && passing) {
		SetWindowLongPtrW(w->hwnd, GWL_EXSTYLE, ex & ~(WS_EX_TRANSPARENT | WS_EX_LAYERED));
	} else if (!hit && !passing) {
		SetWindowLongPtrW(w->hwnd, GWL_EXSTYLE, ex | WS_EX_TRANSPARENT | WS_EX_LAYERED);
		SetLayeredWindowAttributes(w->hwnd, 0, 255, LWA_ALPHA);
	}
}

static void keyName(UINT vk, UINT sc, char *out, int n) {
	out[0] = 0;
	BYTE state[256] = {0};
	WCHAR buf[8];
	// 4: leave dead key state alone
	int r = ToUnicode(vk, sc & 0xff, state, buf, 8, 4);
	if (r < 0)
		r = 1;
	if (r == 0 || buf[0] < 0x20 || buf[0] == 0x7f)
		return;
	int len = WideCharToMultiByte(CP_UTF8, 0, buf, r, out, n - 1, NULL, NULL);
	out[len > 0 ? len : 0] = 0;
}

static void releaseKeys(pf_win *w) {
	for (int sc = 0; sc < 512; sc++)
		if (w->down[sc]) {
			w->down[sc] = 0;
			emit(w, (pf_event){.kind = CP_KEY, .key = sc, .action = CP_RELEASE, .mods = mods()});
		}
}

// altgr arrives as a fake left ctrl just before right alt
static int fakeCtrl(WPARAM wp, LPARAM lp) {
	if (wp != VK_CONTROL || (lp & 0x01000000))
		return 0;
	MSG next;
	DWORD t = GetMessageTime();
	if (!PeekMessageW(&next, NULL, 0, 0, PM_NOREMOVE))
		return 0;
	int kind = next.message == WM_KEYDOWN || next.message == WM_SYSKEYDOWN || next.message == WM_KEYUP || next.message == WM_SYSKEYUP;
	return kind && next.wParam == VK_MENU && (next.lParam & 0x01000000) && next.time == t;
}

static void key(pf_win *w, WPARAM wp, LPARAM lp, int up) {
	if (fakeCtrl(wp, lp))
		return;
	UINT sc = (lp >> 16) & 0x1ff;
	if (sc == 0)
		sc = MapVirtualKeyW((UINT)wp, MAPVK_VK_TO_VSC);
	if (up) {
		w->down[sc] = 0;
		emit(w, (pf_event){.kind = CP_KEY, .key = sc, .action = CP_RELEASE, .mods = mods()});
		return;
	}
	if (w->composing || wp == VK_PROCESSKEY)
		return;
	int action = (lp & 0x40000000) && w->down[sc] ? CP_REPEAT : CP_PRESS;
	w->down[sc] = 1;
	char name[32];
	keyName((UINT)wp, sc, name, sizeof name);
	emit(w, (pf_event){.kind = CP_KEY, .key = sc, .action = action, .mods = mods(), .name = name});
}

static void character(pf_win *w, uint32_t c) {
	if (c < 32 || (c > 126 && c < 160))
		return;
	if ((GetKeyState(VK_LWIN) | GetKeyState(VK_RWIN)) & 0x8000)
		return;
	emit(w, (pf_event){.kind = CP_CHAR, .ch = c});
}

static void utf16(pf_win *w, WCHAR c) {
	if (c >= 0xd800 && c <= 0xdbff) {
		w->high = c;
		return;
	}
	uint32_t cp = c;
	if (c >= 0xdc00 && c <= 0xdfff) {
		if (!w->high)
			return;
		cp = 0x10000 + ((uint32_t)(w->high - 0xd800) << 10) + (c - 0xdc00);
	}
	w->high = 0;
	character(w, cp);
}

static void committed(pf_win *w) {
	HIMC imc = ImmGetContext(w->hwnd);
	if (!imc)
		return;
	LONG n = ImmGetCompositionStringW(imc, GCS_RESULTSTR, NULL, 0);
	if (n > 0) {
		WCHAR *s = malloc(n);
		ImmGetCompositionStringW(imc, GCS_RESULTSTR, s, n);
		for (LONG i = 0; i < n / 2; i++)
			utf16(w, s[i]);
		free(s);
	}
	ImmReleaseContext(w->hwnd, imc);
}

static void button(pf_win *w, int b, int action, WPARAM wp) {
	if (action == CP_PRESS)
		SetCapture(w->hwnd);
	else if (!(wp & (MK_LBUTTON | MK_RBUTTON | MK_MBUTTON | MK_XBUTTON1 | MK_XBUTTON2)))
		ReleaseCapture();
	w->leftDown = b == 1 && action == CP_PRESS;
	emit(w, (pf_event){.kind = CP_BUTTON, .button = b, .action = action, .mods = mods()});
	w->leftDown = 0;
}

static void dropPaths(pf_win *w, HDROP h, POINT p) {
	UINT n = DragQueryFileW(h, 0xffffffff, NULL, 0);
	const char **paths = calloc(n ? n : 1, sizeof *paths);
	for (UINT i = 0; i < n; i++) {
		UINT len = DragQueryFileW(h, i, NULL, 0);
		WCHAR *s = malloc((len + 1) * sizeof *s);
		DragQueryFileW(h, i, s, len + 1);
		paths[i] = utf8(s, (int)len);
		free(s);
	}
	if (n)
		emit(w, (pf_event){.kind = CP_DROP, .x = p.x, .y = p.y, .paths = paths, .npaths = (int)n});
	for (UINT i = 0; i < n; i++)
		free((void *)paths[i]);
	free(paths);
}

static HRESULT STDMETHODCALLTYPE dtQuery(IDropTarget *t, REFIID iid, void **out) {
	if (IsEqualIID(iid, &IID_IUnknown) || IsEqualIID(iid, &IID_IDropTarget)) {
		*out = t;
		return S_OK;
	}
	*out = NULL;
	return E_NOINTERFACE;
}

// owned by the window, which revokes it before freeing
static ULONG STDMETHODCALLTYPE dtRef(IDropTarget *t) { return 1; }

static FORMATETC hdropFormat = {CF_HDROP, NULL, DVASPECT_CONTENT, -1, TYMED_HGLOBAL};

static HRESULT STDMETHODCALLTYPE dtEnter(IDropTarget *t, IDataObject *obj, DWORD keys, POINTL pt, DWORD *effect) {
	dropper *d = (dropper *)t;
	d->files = IDataObject_QueryGetData(obj, &hdropFormat) == S_OK;
	*effect = d->files ? DROPEFFECT_COPY : DROPEFFECT_NONE;
	if (d->files)
		emitOn(d->w, CP_DRAGOVER, 1);
	return S_OK;
}

static HRESULT STDMETHODCALLTYPE dtOver(IDropTarget *t, DWORD keys, POINTL pt, DWORD *effect) {
	*effect = ((dropper *)t)->files ? DROPEFFECT_COPY : DROPEFFECT_NONE;
	return S_OK;
}

static HRESULT STDMETHODCALLTYPE dtLeave(IDropTarget *t) {
	dropper *d = (dropper *)t;
	if (d->files)
		emitOn(d->w, CP_DRAGOVER, 0);
	d->files = 0;
	return S_OK;
}

static HRESULT STDMETHODCALLTYPE dtDrop(IDropTarget *t, IDataObject *obj, DWORD keys, POINTL pt, DWORD *effect) {
	dropper *d = (dropper *)t;
	*effect = DROPEFFECT_NONE;
	if (!d->files)
		return S_OK;
	d->files = 0;
	emitOn(d->w, CP_DRAGOVER, 0);
	STGMEDIUM m;
	if (IDataObject_GetData(obj, &hdropFormat, &m) != S_OK)
		return S_OK;
	HDROP h = GlobalLock(m.hGlobal);
	if (h) {
		POINT p = {pt.x, pt.y};
		ScreenToClient(d->w->hwnd, &p);
		dropPaths(d->w, h, p);
		GlobalUnlock(m.hGlobal);
		*effect = DROPEFFECT_COPY;
	}
	ReleaseStgMedium(&m);
	return S_OK;
}

static IDropTargetVtbl dropVtbl = {dtQuery, dtRef, dtRef, dtEnter, dtOver, dtLeave, dtDrop};

static void enterFull(pf_win *w) {
	HWND h = w->hwnd;
	MONITORINFO mi = {sizeof mi};
	GetMonitorInfoW(MonitorFromWindow(h, MONITOR_DEFAULTTONEAREST), &mi);
	w->placement.length = sizeof w->placement;
	GetWindowPlacement(h, &w->placement);
	w->savedStyle = GetWindowLongPtrW(h, GWL_STYLE);
	w->full = 1;
	applyFrame(w);
	SetWindowLongPtrW(h, GWL_STYLE, (w->savedStyle & ~WS_OVERLAPPEDWINDOW) | WS_POPUP);
	RECT r = mi.rcMonitor;
	SetWindowPos(h, HWND_TOP, r.left, r.top, r.right - r.left, r.bottom - r.top, SWP_FRAMECHANGED | SWP_NOOWNERZORDER);
	emitOn(w, CP_FULLSCREEN, 1);
}

static void exitFull(pf_win *w) {
	HWND h = w->hwnd;
	LONG_PTR visible = GetWindowLongPtrW(h, GWL_STYLE) & WS_VISIBLE;
	SetWindowLongPtrW(h, GWL_STYLE, (w->savedStyle & ~WS_VISIBLE) | visible);
	w->full = 0;
	if (!visible)
		w->placement.showCmd = SW_HIDE;
	SetWindowPlacement(h, &w->placement);
	SetWindowPos(h, NULL, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_NOOWNERZORDER | SWP_FRAMECHANGED);
	applyFrame(w);
	emitOn(w, CP_FULLSCREEN, 0);
}

static int captioned(pf_win *w) { return w->chrome && (GetWindowLongPtrW(w->hwnd, GWL_STYLE) & WS_CAPTION) == WS_CAPTION; }

static LRESULT hitTest(pf_win *w, UINT msg, WPARAM wp, LPARAM lp) {
	HWND h = w->hwnd;
	POINT p = {GET_X_LPARAM(lp), GET_Y_LPARAM(lp)};
	ScreenToClient(h, &p);
	if (w->shaped)
		return inShape(w, p.x, p.y) ? HTCLIENT : HTTRANSPARENT;
	LRESULT r = DefWindowProcW(h, msg, wp, lp);
	if (r != HTCLIENT || !captioned(w) || IsZoomed(h))
		return r;
	// the client covers the top resize border
	int b = frameThickness(h);
	if (p.y >= b)
		return HTCLIENT;
	RECT c;
	GetClientRect(h, &c);
	if (p.x < 2 * b)
		return HTTOPLEFT;
	if (p.x >= c.right - 2 * b)
		return HTTOPRIGHT;
	return HTTOP;
}

static LRESULT CALLBACK wndProc(HWND h, UINT msg, WPARAM wp, LPARAM lp) {
	if (msg == WM_NCCREATE) {
		pf_win *w = ((CREATESTRUCTW *)lp)->lpCreateParams;
		w->hwnd = h;
		SetWindowLongPtrW(h, GWLP_USERDATA, (LONG_PTR)w);
		return DefWindowProcW(h, msg, wp, lp);
	}
	pf_win *w = (pf_win *)GetWindowLongPtrW(h, GWLP_USERDATA);
	if (!w)
		return DefWindowProcW(h, msg, wp, lp);
	if (captioned(w)) {
		LRESULT r;
		if (DwmDefWindowProc(h, msg, wp, lp, &r))
			return r;
	}
	switch (msg) {
	case WM_NCCALCSIZE:
		if (wp && captioned(w)) {
			NCCALCSIZE_PARAMS *p = (NCCALCSIZE_PARAMS *)lp;
			LONG top = p->rgrc[0].top;
			DefWindowProcW(h, msg, wp, lp);
			p->rgrc[0].top = top + (IsZoomed(h) ? frameThickness(h) : 0);
			return 0;
		}
		break;
	case WM_NCHITTEST:
		return hitTest(w, msg, wp, lp);
	case WM_KEYDOWN:
	case WM_SYSKEYDOWN:
		key(w, wp, lp, 0);
		break;
	case WM_KEYUP:
	case WM_SYSKEYUP:
		key(w, wp, lp, 1);
		break;
	case WM_CHAR:
		utf16(w, (WCHAR)wp);
		return 0;
	case WM_SYSCHAR:
		// alt+letter is a shortcut, not text. alt+space opens the system menu
		if (wp == ' ')
			break;
		return 0;
	case WM_UNICHAR:
		if (wp == UNICODE_NOCHAR)
			return TRUE;
		character(w, (uint32_t)wp);
		return 0;
	case WM_SYSCOMMAND:
		// a bare alt or f10 would park keyboard focus in the absent menu
		if ((wp & 0xfff0) == SC_KEYMENU && lp != ' ')
			return 0;
		break;
	case WM_IME_STARTCOMPOSITION:
		w->composing = 1;
		break;
	case WM_IME_ENDCOMPOSITION:
		w->composing = 0;
		break;
	case WM_IME_COMPOSITION:
		if (lp & GCS_RESULTSTR) {
			committed(w);
			lp &= ~(GCS_RESULTSTR | GCS_RESULTREADSTR | GCS_RESULTCLAUSE | GCS_RESULTREADCLAUSE);
			if (!lp)
				return 0;
		}
		break;
	case WM_MOUSEMOVE:
		emit(w, (pf_event){.kind = CP_MOVE, .x = GET_X_LPARAM(lp), .y = GET_Y_LPARAM(lp)});
		return 0;
	case WM_LBUTTONDOWN:
	case WM_LBUTTONUP:
		button(w, 1, msg == WM_LBUTTONDOWN, wp);
		return 0;
	case WM_MBUTTONDOWN:
	case WM_MBUTTONUP:
		button(w, 2, msg == WM_MBUTTONDOWN, wp);
		return 0;
	case WM_RBUTTONDOWN:
	case WM_RBUTTONUP:
		button(w, 3, msg == WM_RBUTTONDOWN, wp);
		return 0;
	case WM_XBUTTONDOWN:
	case WM_XBUTTONUP:
		button(w, HIWORD(wp) == XBUTTON1 ? 4 : 5, msg == WM_XBUTTONDOWN, wp);
		return TRUE;
	case WM_MOUSEWHEEL:
		emit(w, (pf_event){.kind = CP_SCROLL, .y = -GET_WHEEL_DELTA_WPARAM(wp) / 120.0 * 12});
		return 0;
	case WM_MOUSEHWHEEL:
		emit(w, (pf_event){.kind = CP_SCROLL, .x = GET_WHEEL_DELTA_WPARAM(wp) / 120.0 * 12});
		return 0;
	case WM_SETFOCUS:
		emitOn(w, CP_FOCUS, 1);
		return 0;
	case WM_KILLFOCUS:
		w->composing = 0;
		w->high = 0;
		releaseKeys(w);
		emitOn(w, CP_FOCUS, 0);
		return 0;
	case WM_SIZE: {
		int min = wp == SIZE_MINIMIZED, max = wp == SIZE_MAXIMIZED;
		if (min != w->iconified) {
			w->iconified = min;
			emitOn(w, CP_ICONIFY, min);
		}
		if (min)
			return 0;
		if (max != w->maximized) {
			w->maximized = max;
			emitOn(w, CP_MAXIMIZE, max);
		}
		emit(w, (pf_event){.kind = CP_RESIZE});
		return 0;
	}
	case WM_DPICHANGED: {
		RECT *r = (RECT *)lp;
		if (!w->full)
			SetWindowPos(h, NULL, r->left, r->top, r->right - r->left, r->bottom - r->top, SWP_NOZORDER | SWP_NOACTIVATE);
		applyFrame(w);
		emit(w, (pf_event){.kind = CP_RESIZE});
		return 0;
	}
	case WM_MOVE:
		emit(w, (pf_event){.kind = CP_POS});
		return 0;
	case WM_PAINT: {
		PAINTSTRUCT ps;
		BeginPaint(h, &ps);
		EndPaint(h, &ps);
		emit(w, (pf_event){.kind = CP_REFRESH});
		return 0;
	}
	case WM_ERASEBKGND:
		return 1;
	case WM_CLOSE:
		emit(w, (pf_event){.kind = CP_CLOSE});
		return 0;
	case WM_SHOWWINDOW:
		emitOn(w, CP_VISIBLE, wp != 0);
		break;
	case WM_SETCURSOR:
		if (LOWORD(lp) == HTCLIENT) {
			SetCursor(w->hideCursor ? NULL : w->cursor);
			return TRUE;
		}
		break;
	case WM_SETTINGCHANGE:
		if (lp && wcscmp((const WCHAR *)lp, L"ImmersiveColorSet") == 0)
			applyFrame(w);
		break;
	case WM_TIMER:
		if (w->shaped)
			shapeTick(w);
		return 0;
	case WM_DROPFILES: {
		POINT p = {0};
		DragQueryPoint((HDROP)wp, &p);
		dropPaths(w, (HDROP)wp, p);
		DragFinish((HDROP)wp);
		return 0;
	}
	}
	return DefWindowProcW(h, msg, wp, lp);
}

// another virtual desktop cloaks the window, and nothing else says so
static void CALLBACK cloaked(HWINEVENTHOOK hook, DWORD ev, HWND h, LONG obj, LONG child, DWORD thread, DWORD ms) {
	if (obj != OBJID_WINDOW || !h || GetClassWord(h, GCW_ATOM) != atom)
		return;
	pf_win *w = (pf_win *)GetWindowLongPtrW(h, GWLP_USERDATA);
	if (w)
		emitOn(w, CP_VISIBLE, ev == EVENT_OBJECT_UNCLOAKED);
}

int pf_init(int bg) {
	background = bg;
	if (inited)
		return 1;
	// the manifest may have set it already
	SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
	OleInitialize(NULL);
	HINSTANCE inst = GetModuleHandleW(NULL);
	// cmd/winapp puts the app icon at group 1
	HICON big = LoadImageW(inst, MAKEINTRESOURCEW(1), IMAGE_ICON, GetSystemMetrics(SM_CXICON), GetSystemMetrics(SM_CYICON), LR_SHARED);
	HICON small = LoadImageW(inst, MAKEINTRESOURCEW(1), IMAGE_ICON, GetSystemMetrics(SM_CXSMICON), GetSystemMetrics(SM_CYSMICON), LR_SHARED);
	WNDCLASSEXW wc = {sizeof wc};
	wc.lpfnWndProc = wndProc;
	wc.hInstance = inst;
	wc.hIcon = big ? big : LoadIconW(NULL, (LPCWSTR)IDI_APPLICATION);
	wc.hIconSm = small;
	wc.hCursor = LoadCursorW(NULL, (LPCWSTR)IDC_ARROW);
	wc.lpszClassName = className;
	atom = RegisterClassExW(&wc);
	if (!atom)
		return 0;
	cloakHook = SetWinEventHook(EVENT_OBJECT_CLOAKED, EVENT_OBJECT_UNCLOAKED, NULL, cloaked, GetCurrentProcessId(), 0, WINEVENT_OUTOFCONTEXT);
	helper = CreateWindowExW(0, L"STATIC", L"", 0, 0, 0, 0, 0, HWND_MESSAGE, NULL, inst, NULL);
	inited = 1;
	return 1;
}

void pf_terminate(void) {
	if (helper)
		DestroyWindow(helper);
	helper = NULL;
	if (cloakHook)
		UnhookWinEvent(cloakHook);
	cloakHook = NULL;
	if (inited) {
		UnregisterClassW(className, GetModuleHandleW(NULL));
		OleUninitialize();
	}
	inited = 0;
}

void pf_poll(void) {
	MSG m;
	while (PeekMessageW(&m, NULL, 0, 0, PM_REMOVE)) {
		TranslateMessage(&m);
		DispatchMessageW(&m);
	}
}

void pf_wait(double timeout) {
	DWORD ms = timeout < 0 ? INFINITE : (DWORD)ceil(timeout * 1000);
	MsgWaitForMultipleObjectsEx(1, &wakeEv, ms, QS_ALLINPUT, MWMO_INPUTAVAILABLE);
	pf_poll();
}

void pf_wake(void) { SetEvent(wakeEv); }

static int openClipboard(void) {
	for (int i = 0; i < 10; i++) {
		if (OpenClipboard(helper))
			return 1;
		Sleep(5);
	}
	return 0;
}

char *pf_clipboard(void) {
	if (!openClipboard())
		return NULL;
	char *out = NULL;
	HANDLE g = GetClipboardData(CF_UNICODETEXT);
	const WCHAR *s = g ? GlobalLock(g) : NULL;
	if (s) {
		out = utf8(s, -1);
		GlobalUnlock(g);
	}
	CloseClipboard();
	return out;
}

void pf_set_clipboard(const char *s) {
	WCHAR *ws = wide(s);
	size_t n = (wcslen(ws) + 1) * sizeof *ws;
	HGLOBAL g = GlobalAlloc(GMEM_MOVEABLE, n);
	if (g) {
		memcpy(GlobalLock(g), ws, n);
		GlobalUnlock(g);
		if (!openClipboard() || !EmptyClipboard() || !SetClipboardData(CF_UNICODETEXT, g)) {
			GlobalFree(g);
		}
		CloseClipboard();
	}
	free(ws);
}

pf_win *pf_window_new(uintptr_t id, pf_options *o) {
	pf_win *w = calloc(1, sizeof *w);
	w->id = id;
	w->shaped = o->shaped;
	w->blur = o->translucent && o->blur;
	w->chrome = o->shaped ? 0 : o->titlebar;
	w->hideCursor = o->hideCursor;
	w->cursor = LoadCursorW(NULL, (LPCWSTR)IDC_ARROW);
	w->drop.iface.lpVtbl = &dropVtbl;
	w->drop.w = w;

	DWORD style = o->shaped ? WS_POPUP | WS_SYSMENU | WS_MINIMIZEBOX : WS_OVERLAPPEDWINDOW;
	DWORD ex = background ? WS_EX_TOOLWINDOW : WS_EX_APPWINDOW;
	// d3d11 composes these through directcomposition with alpha
	if (o->shaped || o->translucent || w->chrome)
		ex |= WS_EX_NOREDIRECTIONBITMAP;

	POINT cur;
	GetCursorPos(&cur);
	HMONITOR mon = MonitorFromPoint(cur, MONITOR_DEFAULTTOPRIMARY);
	UINT dpi = 96, dpiY;
	GetDpiForMonitor(mon, MDT_EFFECTIVE_DPI, &dpi, &dpiY);
	MONITORINFO mi = {sizeof mi};
	GetMonitorInfoW(mon, &mi);
	RECT r = {0, 0, (LONG)lround(o->w * dpi / 96.0), (LONG)lround(o->h * dpi / 96.0)};
	if (!o->shaped)
		AdjustWindowRectExForDpi(&r, style, FALSE, ex, dpi);
	if (w->chrome)
		r.top = 0;
	RECT work = mi.rcWork;
	int ww = r.right - r.left, wh = r.bottom - r.top;
	if (ww > work.right - work.left)
		ww = work.right - work.left;
	if (wh > work.bottom - work.top)
		wh = work.bottom - work.top;
	int x = work.left + (work.right - work.left - ww) / 2, y = work.top + (work.bottom - work.top - wh) / 2;

	WCHAR *title = wide(o->title);
	HWND h = CreateWindowExW(ex, className, title, style, x, y, ww, wh, NULL, NULL, GetModuleHandleW(NULL), w);
	free(title);
	if (!h) {
		free(w);
		return NULL;
	}
	if (o->shaped) {
		DWM_WINDOW_CORNER_PREFERENCE square = DWMWCP_DONOTROUND;
		DwmSetWindowAttribute(h, DWMWA_WINDOW_CORNER_PREFERENCE, &square, sizeof square);
		SetTimer(h, 1, 16, NULL);
	}
	applyFrame(w);
	if (w->chrome)
		SetWindowPos(h, NULL, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_NOACTIVATE | SWP_FRAMECHANGED);
	w->oleDrop = RegisterDragDrop(h, &w->drop.iface) == S_OK;
	if (!w->oleDrop)
		DragAcceptFiles(h, TRUE);
	if (o->fullscreen)
		enterFull(w);
	if (!o->hidden)
		pf_show(w);
	return w;
}

void pf_window_destroy(pf_win *w) {
	if (w->oleDrop)
		RevokeDragDrop(w->hwnd);
	SetWindowLongPtrW(w->hwnd, GWLP_USERDATA, 0);
	DestroyWindow(w->hwnd);
	free(w->rects);
	free(w);
}

void *pf_hwnd(pf_win *w) { return w->hwnd; }

void pf_size(pf_win *w, int *width, int *height) {
	RECT r;
	GetClientRect(w->hwnd, &r);
	*width = r.right;
	*height = r.bottom;
}

double pf_scale(pf_win *w) { return scaleOf(w->hwnd); }

void pf_pos(pf_win *w, int *x, int *y) {
	POINT p = {0, 0};
	ClientToScreen(w->hwnd, &p);
	*x = p.x;
	*y = p.y;
}

void pf_set_pos(pf_win *w, int x, int y) {
	RECT r;
	GetWindowRect(w->hwnd, &r);
	POINT p = {0, 0};
	ClientToScreen(w->hwnd, &p);
	SetWindowPos(w->hwnd, NULL, x - (p.x - r.left), y - (p.y - r.top), 0, 0, SWP_NOSIZE | SWP_NOZORDER | SWP_NOACTIVATE);
}

void pf_set_size(pf_win *w, int width, int height) {
	if (IsZoomed(w->hwnd))
		ShowWindow(w->hwnd, SW_RESTORE);
	RECT r, c;
	GetWindowRect(w->hwnd, &r);
	GetClientRect(w->hwnd, &c);
	int dw = (r.right - r.left) - c.right, dh = (r.bottom - r.top) - c.bottom;
	SetWindowPos(w->hwnd, NULL, 0, 0, width + dw, height + dh, SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE);
}

void pf_set_title(pf_win *w, const char *title) {
	WCHAR *s = wide(title);
	SetWindowTextW(w->hwnd, s);
	free(s);
}

void pf_show(pf_win *w) {
	if (background) {
		ShowWindow(w->hwnd, SW_SHOWNOACTIVATE);
		return;
	}
	ShowWindow(w->hwnd, w->showMax ? SW_SHOWMAXIMIZED : SW_SHOW);
	w->showMax = 0;
	SetForegroundWindow(w->hwnd);
}

void pf_hide(pf_win *w) { ShowWindow(w->hwnd, SW_HIDE); }

void pf_maximize(pf_win *w) {
	if (IsWindowVisible(w->hwnd))
		ShowWindow(w->hwnd, SW_MAXIMIZE);
	else
		w->showMax = 1;
}

void pf_restore(pf_win *w) { ShowWindow(w->hwnd, SW_RESTORE); }

int pf_maximized(pf_win *w) { return IsZoomed(w->hwnd) != 0; }

int pf_occluded(pf_win *w) {
	BOOL cloaked = FALSE;
	DwmGetWindowAttribute(w->hwnd, DWMWA_CLOAKED, &cloaked, sizeof cloaked);
	return cloaked || IsIconic(w->hwnd) || !IsWindowVisible(w->hwnd);
}

void pf_set_fullscreen(pf_win *w, int on) {
	if (on && !w->full)
		enterFull(w);
	else if (!on && w->full)
		exitFull(w);
}

static int pointerIn(pf_win *w) {
	POINT p;
	if (!GetCursorPos(&p) || WindowFromPoint(p) != w->hwnd)
		return 0;
	ScreenToClient(w->hwnd, &p);
	RECT r;
	GetClientRect(w->hwnd, &r);
	return PtInRect(&r, p);
}

void pf_set_cursor(pf_win *w, int c) {
	LPCWSTR ids[] = {(LPCWSTR)IDC_ARROW, (LPCWSTR)IDC_HAND, (LPCWSTR)IDC_IBEAM, (LPCWSTR)IDC_SIZEWE, (LPCWSTR)IDC_SIZENS};
	w->cursor = LoadCursorW(NULL, ids[c >= 0 && c < 5 ? c : 0]);
	if (pointerIn(w))
		SetCursor(w->hideCursor ? NULL : w->cursor);
}

void pf_set_shape(pf_win *w, const int *r, int n) {
	free(w->rects);
	w->rects = NULL;
	w->nrects = n;
	if (n > 0) {
		w->rects = malloc(n * 4 * sizeof *r);
		memcpy(w->rects, r, n * 4 * sizeof *r);
	}
	if (w->shaped)
		shapeTick(w);
}

static void nclick(pf_win *w, WPARAM ht) {
	if (!w->leftDown)
		return;
	POINT p;
	GetCursorPos(&p);
	ReleaseCapture();
	SendMessageW(w->hwnd, WM_NCLBUTTONDOWN, ht, MAKELPARAM(p.x, p.y));
}

void pf_start_move(pf_win *w) { nclick(w, HTCAPTION); }

void pf_start_resize(pf_win *w, int edge) {
	WPARAM ht;
	switch (edge) {
	case 1:
		ht = HTTOP;
		break;
	case 2:
		ht = HTBOTTOM;
		break;
	case 4:
		ht = HTLEFT;
		break;
	case 8:
		ht = HTRIGHT;
		break;
	case 1 | 4:
		ht = HTTOPLEFT;
		break;
	case 1 | 8:
		ht = HTTOPRIGHT;
		break;
	case 2 | 4:
		ht = HTBOTTOMLEFT;
		break;
	case 2 | 8:
		ht = HTBOTTOMRIGHT;
		break;
	default:
		return;
	}
	nclick(w, ht);
}
