package terminal

import (
	"log"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/pacer"
	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type app struct {
	o     Options
	appID string
	jar   *cookieJar
	wsURL string

	dialer *websocket.Dialer
	fetch  func(string) ([]byte, error)
	srv    *proto.Server

	playSound    func(string, bool)
	stopSound    func(string)
	preloadSound func(string)

	main    *window
	windows []*window
	spare   []*window
}

type window struct {
	a      *app
	win    platform.Window
	dev    gpu.Device
	r      *render.Renderer
	fl     *frameLoop
	u      *ui.UI
	sess   *proto.Session
	in     *input
	opener *window
	token  string

	interceptClose      bool
	cursorSet           string
	iconified, occluded bool
	systemFullscreen    bool
}

var cursors = map[string]platform.Cursor{
	"":           platform.CursorArrow,
	"pointer":    platform.CursorPointer,
	"text":       platform.CursorText,
	"col-resize": platform.CursorColResize,
	"row-resize": platform.CursorRowResize,
}

func (a *app) newWindow(win platform.Window, dev gpu.Device, r *render.Renderer, opener *window, token, title string) *window {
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
			wake()
		}
	}
	u.Measure = func(f gfx.Font, s string) *text.Run {
		return r.Shaper.Shape(f, fl.dpr, s)
	}
	u.Join = func(f gfx.Font, s string, head *text.Run, glyphs int, tail *text.Run, x float32) {
		r.Shaper.Join(f, fl.dpr, s, head, glyphs, tail, x)
	}
	u.TextSize = r.Shaper.Size
	u.WriteClipboard = platform.SetClipboard
	u.SaveFile = saveToDownloads
	u.ReadClipboard = platform.Clipboard
	u.Beep = beep
	u.CaptureKeys = func(on bool) { captureKeys(win, on) }
	u.SetCursor = w.setCursor

	r.Images.Fetch = a.fetch
	r.Images.OnLoad = wake
	u.ImageReady = r.Images.Ready

	addr := a.wsURL
	if child {
		addr = withQuery(addr, "window", token)
	}
	cfg := proto.Config{
		URL:          addr,
		Server:       a.srv,
		Title:        title,
		Local:        o.NetDial != nil || strings.HasPrefix(o.URL, "unix:"),
		Dialer:       a.dialer,
		Wake:         wake,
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
				w.resized()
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

	u.PasteImage = func(x, y float32) bool {
		data := clipboardImage()
		if data == nil {
			return false
		}
		sess.PasteImage(data, float64(x), float64(y))
		return true
	}
	w.in = newInput(win, u, o.ExitOnInput && !child, func() float32 { return fl.toView })
	win.SetHandler(w.event)
	w.occluded = win.Occluded()
	w.noteVisible()
	if a.main == nil {
		a.main = w
	}
	a.windows = append(a.windows, w)
	return w
}

func (w *window) event(e platform.Event) {
	sess, fl, u := w.sess, w.fl, w.u
	switch e.Kind {
	case platform.EvKey, platform.EvChar, platform.EvButton, platform.EvMove, platform.EvScroll:
		w.in.event(e)
	case platform.EvMaximize:
		w.noteWindow()
	case platform.EvClose:
		if !w.interceptClose || quitting() || w.opener != nil && !sess.Connected() {
			wake()
			return
		}
		w.win.SetShouldClose(false)
		sess.Event(0, wire.EvClose, nil)
	case platform.EvFullscreen:
		w.fullscreenChanged(e.On)
	case platform.EvDragOver:
		sess.NoteFileDrag(e.On)
	case platform.EvDrop:
		k := fl.toView
		sendDroppedFiles(sess, e.Paths, e.X*float64(k), e.Y*float64(k))
	case platform.EvIconify:
		w.iconified = e.On
		w.noteVisible()
	case platform.EvVisible:
		w.occluded = !e.On
		w.noteVisible()
	case platform.EvResize:
		w.resized()
	case platform.EvPos:
		sess.NoteFrame()
	case platform.EvFocus:
		sess.NoteFocus(e.On)
		if e.On {
			w.noteSystem()
		} else {
			u.HideMenubar()
		}
	case platform.EvRefresh:
		fl.dirty = true
		fl.liveDraw()
	}
}

func (w *window) resized() {
	fl, sess := w.fl, w.sess
	fl.noteMetrics()
	sess.NoteDPR(fl.dpr)
	sess.NoteResize(fl.view())
	w.noteWindow()
	sess.NoteFrame()
	fl.dirty = true
	fl.liveDraw()
}

func (w *window) noteVisible() {
	fl := w.fl
	if h := (w.iconified || w.occluded) && w.a.o.Shot == ""; h != fl.hidden {
		fl.hidden = h
		w.sess.NoteVisible(!h)
		wake()
	}
}

func (w *window) setCursor(name string) {
	c, ok := cursors[name]
	if !ok {
		name = ""
	}
	if name == w.cursorSet {
		return
	}
	w.win.SetCursor(c)
	w.cursorSet = name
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
		wake()
	case wire.WindowInterceptClose:
		w.interceptClose = canHideToStatus || child
	case wire.WindowFullscreen, wire.WindowWindowed:
		if o.Shot == "" {
			win.SetFullscreen(cmd == wire.WindowFullscreen)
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
	o.OnWindow(width, height, w.win.Maximized())
}

func (w *window) frame() [4]int {
	x, y := w.win.Pos()
	width, height := w.win.Size()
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
		width, height = opener.win.Size()
	}
	var w *window
	if n := len(a.spare); n > 0 {
		w, a.spare = a.spare[n-1], a.spare[:n-1]
		w.win.SetTitle(title)
		w.win.SetSize(width, height)
	} else {
		var err error
		w = &window{}
		if w.win, err = platform.NewWindow(platform.Options{Title: title, W: width, H: height, AppID: a.appID, Hidden: true}); err == nil {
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
	w.win.SetHandler(nil)
	captureKeys(w.win, false)
	w.sess.Close()
	w.win.SetShouldClose(false)
	w.win.Hide()
	w.r.Release()
	a.spare = append(a.spare, &window{win: w.win, dev: w.dev, r: w.r})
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
			platform.Wait(-1)
		case d > 0:
			platform.Wait(d)
		default:
			platform.Poll()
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
