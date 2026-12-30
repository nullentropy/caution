package terminal

import (
	"log"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/pacer"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type app struct {
	o     Options
	appID string
	gate  *wakeGate
	jar   *cookieJar
	wsURL string

	dialer *websocket.Dialer
	fetch  func(string) ([]byte, error)
	srv    *proto.Server

	playSound    func(string, bool)
	stopSound    func(string)
	preloadSound func(string)
	cursors      map[string]*glfw.Cursor

	main    *window
	windows []*window
	spare   []*window
}

type window struct {
	a      *app
	win    *glfw.Window
	dev    gpu.Device
	r      *render.Renderer
	fl     *frameLoop
	u      *ui.UI
	sess   *proto.Session
	ptr    *pointer
	opener *window
	token  string

	interceptClose      bool
	cursorSet           string
	cursorOK            bool
	iconified, occluded bool
	systemFullscreen    bool
}

func (a *app) newWindow(win *glfw.Window, dev gpu.Device, r *render.Renderer, opener *window, token, title string) *window {
	o := a.o
	child := opener != nil
	w := &window{a: a, win: win, dev: dev, r: r, opener: opener, token: token}
	u := ui.New()
	fl := &frameLoop{win: win, dev: dev, out: presenter{dev: dev}, r: r, u: u, dirty: true, live: child}
	w.u, w.fl = u, fl
	fl.noteMetrics()
	if o.MaxFPS > 0 {
		fl.minFrame = time.Second / time.Duration(o.MaxFPS)
	}
	u.SetSystemReducedMotion(systemReducedMotion())
	u.OnInvalidate = func() {
		fl.dirty = true
		if !fl.posted {
			fl.posted = true
			a.gate.wake()
		}
	}
	u.Measure = func(f gfx.Font, s string) *text.Run {
		return r.Shaper.Shape(f, fl.dpr, s)
	}
	u.Join = func(f gfx.Font, s string, head *text.Run, glyphs int, tail *text.Run, x float32) {
		r.Shaper.Join(f, fl.dpr, s, head, glyphs, tail, x)
	}
	u.TextSize = r.Shaper.Size
	u.WriteClipboard = func(s string) { glfw.SetClipboardString(s) }
	u.SaveFile = saveToDownloads
	u.ReadClipboard = glfw.GetClipboardString
	u.Beep = beep
	u.CaptureKeys = func(on bool) { captureKeys(win, on) }
	u.SetCursor = w.setCursor

	r.Images.Fetch = a.fetch
	r.Images.OnLoad = a.gate.wake
	u.ImageReady = r.Images.Ready

	addr := a.wsURL
	if child {
		addr = withQuery(addr, "window", token)
	}
	var resized func()
	cfg := proto.Config{
		URL:          addr,
		Server:       a.srv,
		Title:        title,
		Local:        o.NetDial != nil || strings.HasPrefix(o.URL, "unix:"),
		Dialer:       a.dialer,
		Wake:         a.gate.wake,
		ViewSize:     fl.view,
		DPR:          fl.dpr,
		SetMenu:      w.setMenu,
		Window:       w.command,
		SetTitle:     win.SetTitle,
		SetCookie:    a.jar.set,
		Preload:      r.Images.Preload,
		PreloadSound: a.preloadSound,
		Play:         a.playSound,
		Stop:         a.stopSound,
		Fonts:        r.Fonts,
		Fetch:        a.fetch,
		Request:      clientRequest(win),
		System:       systemState(),
		SetZoom: func(z float32) {
			if z != fl.zoomed() {
				fl.zoom = z
				resized()
			}
		},
		SetTextScale: func(ui, mono float32) {
			if r.Shaper.SetScale(ui, mono) {
				u.Remeasure()
			}
		},
		OpenWindow: func(token, title string, frame [4]int) { a.openWindow(w, token, title, frame) },
		Child:      child,
	}
	if child {
		cfg.SetFrame, cfg.Frame = w.setFrame, w.frame
	} else {
		cfg.SetStatus = func(st *proto.StatusSpec) {
			installStatus(st, func(id int) { noteGesture(); w.sess.Event(0, wire.EvStatus, id) })
		}
	}
	sess := proto.NewSession(u, cfg)
	w.sess, fl.sess = sess, sess

	win.SetMaximizeCallback(func(*glfw.Window, bool) { w.noteWindow() })
	win.SetCloseCallback(func(gw *glfw.Window) {
		if !w.interceptClose || quitting() || child && !sess.Connected() {
			a.gate.wake()
			return
		}
		gw.SetShouldClose(false)
		sess.Event(0, wire.EvClose, nil)
	})
	watchFullscreen(win, w.fullscreenChanged)
	watchFileDrag(win, sess.NoteFileDrag)
	u.PasteImage = func(x, y float32) bool {
		data := clipboardImage()
		if data == nil {
			return false
		}
		sess.PasteImage(data, float64(x), float64(y))
		return true
	}
	noteVisible := func() {
		if h := (w.iconified || w.occluded) && o.Shot == ""; h != fl.hidden {
			fl.hidden = h
			sess.NoteVisible(!h)
			a.gate.wake()
		}
	}
	win.SetIconifyCallback(func(_ *glfw.Window, on bool) {
		w.iconified = on
		noteVisible()
	})
	w.occluded = !watchOcclusion(win, func(visible bool) {
		w.occluded = !visible
		noteVisible()
	})
	noteVisible()

	w.ptr = installInput(win, u, o.ExitOnInput && !child, func() float32 { return fl.toView })
	resized = func() {
		fl.noteMetrics()
		sess.NoteDPR(fl.dpr)
		sess.NoteResize(fl.view())
		w.noteWindow()
		sess.NoteFrame()
		fl.dirty = true
		fl.liveDraw()
	}
	win.SetSizeCallback(func(*glfw.Window, int, int) { resized() })
	win.SetFramebufferSizeCallback(func(*glfw.Window, int, int) { fl.dirty = true })
	if runtime.GOOS != "darwin" {
		win.SetContentScaleCallback(func(*glfw.Window, float32, float32) { resized() })
	}
	win.SetPosCallback(func(*glfw.Window, int, int) { sess.NoteFrame() })
	win.SetFocusCallback(func(_ *glfw.Window, focused bool) {
		w.cursorOK = false
		sess.NoteFocus(focused)
		if !focused {
			u.HideMenubar()
		}
		if focused {
			w.noteSystem()
			if runtime.GOOS == "darwin" {
				// cocoa sends no moves while unfocused, so the last pointer position is stale
				x, y := win.GetCursorPos()
				k := fl.toView
				w.ptr.x, w.ptr.y = float32(x)*k, float32(y)*k
				u.PointerMove(w.ptr.x, w.ptr.y)
			}
		}
	})
	win.SetDropCallback(func(_ *glfw.Window, paths []string) {
		// glfw reports the drop point through the cursor callback first. ptr is
		// used because on macOS the polled cursor position is the pointer's, not the drag's
		sendDroppedFiles(sess, paths, float64(w.ptr.x), float64(w.ptr.y))
	})
	win.SetRefreshCallback(func(*glfw.Window) {
		fl.dirty = true
		fl.liveDraw()
	})
	if a.main == nil {
		a.main = w
	}
	a.windows = append(a.windows, w)
	return w
}

func (w *window) setCursor(name string) {
	if _, ok := w.a.cursors[name]; !ok {
		name = ""
	}
	if w.cursorOK && name == w.cursorSet {
		return
	}
	// glfw on macOS sets the global NSCursor whenever the pointer is inside
	// the content rect, even under another app's window
	if runtime.GOOS == "darwin" && w.win.GetAttrib(glfw.Focused) != glfw.True {
		w.cursorOK = false
		return
	}
	w.win.SetCursor(w.a.cursors[name])
	w.cursorSet, w.cursorOK = name, true
}

func (w *window) setMenu(menus []proto.MenuSpec) {
	o := w.a.o
	pick := func(id int) { w.sess.Event(0, wire.EvMenu, id) }
	if o.InWindowMenu || runtime.GOOS != "darwin" {
		w.u.MenuAutoHide = o.MenuAutoHide || runtime.GOOS == "linux" && !o.InWindowMenu
		w.u.SetMenubar(proto.MenubarSpec(menus), pick)
		return
	}
	if w.opener == nil {
		installMenu(menus, func(id int) { noteGesture(); w.u.Sound("select"); pick(id) })
	}
}

func (w *window) command(cmd wire.Window) {
	o, win, child := w.a.o, w.win, w.opener != nil
	switch cmd {
	case wire.WindowHide:
		switch {
		case o.Shot != "":
		case child:
			win.Hide()
		default:
			hideWindow(win)
		}
	case wire.WindowShow:
		switch {
		case o.Shot != "":
		case child:
			win.Show()
		default:
			showWindow(win)
		}
	case wire.WindowQuit:
		if !child {
			markQuitting()
		}
		win.SetShouldClose(true)
		w.a.gate.wake()
	case wire.WindowInterceptClose:
		w.interceptClose = canHideToStatus || child
	case wire.WindowFullscreen, wire.WindowWindowed:
		if o.Shot == "" {
			setFullscreen(win, cmd == wire.WindowFullscreen, o.W, o.H, w.fullscreenChanged)
		}
	}
}

func (w *window) fullscreenChanged(on bool) {
	w.systemFullscreen = on
	w.noteWindow()
	w.sess.NoteFullscreen(on)
}

func (w *window) noteWindow() {
	o := w.a.o
	if w.opener != nil || o.OnWindow == nil || o.Shot != "" || o.Fullscreen || w.systemFullscreen {
		return
	}
	w.fl.noteMetrics()
	width, height := w.fl.windowSize()
	o.OnWindow(width, height, w.win.GetAttrib(glfw.Maximized) == glfw.True)
}

func (w *window) frame() [4]int {
	x, y := w.win.GetPos()
	width, height := w.win.GetSize()
	return [4]int{x, y, width, height}
}

func (w *window) setFrame(f [4]int) {
	if f[2] > 0 && f[3] > 0 {
		w.win.SetSize(f[2], f[3])
	}
	w.win.SetPos(f[0], f[1])
}

func (w *window) noteSystem() {
	sys := systemState()
	w.u.SetSystemReducedMotion(sys.ReducedMotion)
	w.sess.NoteSystem(sys)
}

func (a *app) noteSystem() {
	for _, w := range a.windows {
		w.noteSystem()
	}
}

func (a *app) openWindow(opener *window, token, title string, frame [4]int) {
	if a.o.Shot != "" {
		opener.sess.Event(0, wire.EvWindowClosed, token)
		return
	}
	width, height := frame[2], frame[3]
	if width <= 0 || height <= 0 {
		width, height = opener.win.GetSize()
	}
	var w *window
	if n := len(a.spare); n > 0 {
		w, a.spare = a.spare[n-1], a.spare[:n-1]
		w.win.SetTitle(title)
		w.win.SetSize(width, height)
	} else {
		var err error
		w = &window{}
		windowHints(a.appID, false)
		glfw.WindowHint(glfw.Visible, glfw.False)
		if w.win, err = glfw.CreateWindow(width, height, title, nil, nil); err == nil {
			if w.dev, err = OpenDevice(w.win); err == nil {
				w.r, err = render.New(w.dev)
			}
		}
		if err != nil {
			log.Printf("caution: opening a window failed: %v", err)
			if w.win != nil {
				w.win.Destroy()
			}
			opener.sess.Event(0, wire.EvWindowClosed, token)
			return
		}
	}
	if frame[0] != 0 || frame[1] != 0 {
		w.win.SetPos(frame[0], frame[1])
	}
	a.newWindow(w.win, w.dev, w.r, opener, token, title)
	w.win.Show()
}

// a gpu device has no teardown, so a closed window is hidden and reused
func (a *app) closeWindow(w *window) {
	a.windows = slices.DeleteFunc(a.windows, func(x *window) bool { return x == w })
	if slices.Contains(a.windows, w.opener) {
		w.opener.sess.Event(0, wire.EvWindowClosed, w.token)
	}
	unhook(w.win)
	captureKeys(w.win, false)
	w.sess.Close()
	w.win.SetShouldClose(false)
	w.win.Hide()
	w.r.Release()
	a.spare = append(a.spare, &window{win: w.win, dev: w.dev, r: w.r})
}

func unhook(win *glfw.Window) {
	win.SetMaximizeCallback(nil)
	win.SetCloseCallback(nil)
	win.SetIconifyCallback(nil)
	win.SetSizeCallback(nil)
	win.SetPosCallback(nil)
	win.SetFramebufferSizeCallback(nil)
	win.SetContentScaleCallback(nil)
	win.SetFocusCallback(nil)
	win.SetDropCallback(nil)
	win.SetRefreshCallback(nil)
	win.SetCursorPosCallback(nil)
	win.SetMouseButtonCallback(nil)
	win.SetScrollCallback(nil)
	win.SetCharCallback(nil)
	win.SetKeyCallback(nil)
}

func (a *app) run() {
	a.main.fl.live = true
	pacer.Install(func(nested bool) {
		if nested {
			drainPool(a.step)
		}
		a.armPacer()
	})
	for !a.main.win.ShouldClose() {
		drainPool(a.step)
		a.armPacer()
		switch d, ok := a.wait(); {
		case !ok:
			glfw.WaitEvents()
		case d > 0:
			glfw.WaitEventsTimeout(d.Seconds())
		default:
			glfw.PollEvents()
		}
	}
}

func (a *app) step() {
	for _, w := range slices.Clone(a.windows) {
		if w != a.main && w.win.ShouldClose() {
			a.closeWindow(w)
			continue
		}
		w.fl.step()
	}
}

func (a *app) armPacer() {
	d, ok := soonest(a.windows, func(f *frameLoop) (time.Duration, bool) { return pacerDelay(f.loopWait()) })
	if ok {
		pacer.Arm(d)
	} else {
		pacer.Idle()
	}
}

func (a *app) wait() (time.Duration, bool) {
	return soonest(a.windows, (*frameLoop).wait)
}

func soonest(windows []*window, due func(*frameLoop) (time.Duration, bool)) (d time.Duration, ok bool) {
	for _, w := range windows {
		if wd, wok := due(w.fl); wok && (!ok || wd < d) {
			d, ok = wd, true
		}
	}
	return d, ok
}

func withQuery(raw, key, value string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}
