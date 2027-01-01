package caution

import (
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nullentropy/caution/wire"

	"github.com/gorilla/websocket"
	"github.com/nullentropy/caution/internal/clog"
)

type MountFunc func(s *Session) Node

type Session struct {
	sid        int
	token      string
	conn       *websocket.Conn
	conns      chan adoptedConn
	nodes      map[int]*Base
	root       *Base
	nextID     int
	seq        int
	ops        []any
	sets       []setOp
	mergedSlab props
	patch      patchWriter
	upMu       sync.Mutex
	updates    []func()
	wake       chan struct{}
	done       chan struct{}
	closing    chan struct{}
	closed     sync.Once
	grace      time.Duration
	mounted    bool
	theme      map[string]string
	metrics    map[string]float64
	title      string
	motion     Motion
	effect     map[string]any

	menu         []any
	menuHandlers map[int]func()

	status         map[string]any
	statusHandlers map[int]func()
	onClose        func() bool

	shortcuts        []any
	shortcutHandlers map[int]func()
	shortcutID       int
	onAux            func(button int)
	onFullscreen     func(on bool)
	fullscreen       bool
	onFocus          func(focused bool)
	unfocused        bool
	onVisible        func(visible bool)
	hidden           bool
	idleAfter        time.Duration
	onIdle           func(idle bool)
	onFileDrop       func(files []File, x, y float64)
	onFileDrag       func(over bool)
	drop             dropAssembly
	paste            pasteAssembly
	maxDropBytes     int64

	preloads      []string
	soundPreloads []string
	fonts         []fontFamily
	fontUI        string
	fontMono      string
	fontFallback  []string
	sounds        map[string]string
	loops         []string

	cookies []string

	waiting     atomic.Bool
	clientWarns int

	reqID         int
	pending       map[int]pendingRequest
	ended         bool
	failingLate   bool
	badge         string
	reducedMotion bool
	scheme        ColorScheme
	onScheme      func(scheme ColorScheme)

	focus        *Base
	focusPending bool

	vw, vh   float64
	dpr      float64
	onResize func(w, h float64)

	events  eventBucket
	pointer eventBucket

	identity any
	req      *http.Request
	caps     clientCaps
	rowsSent map[int]rowSpan
	mountLen int

	warnedArrays bool
	warnedCaps   map[wire.Type]bool
	warnedNamed  map[string]bool

	zoom             float64
	textUI, textMono float64

	capture   func(chord string)
	captureID int

	fullscreenAsk wire.Window

	host    *Session
	win     *Window
	windows []*Window
	group   []*Session
	msgs    chan clientMsg
	dead    chan *websocket.Conn
}

func (s *Session) Identity() any          { return s.identity }
func (s *Session) Request() *http.Request { return s.req }

func (s *Session) Update(fn func()) {
	select {
	case <-s.done:
		return
	default:
	}
	if s.host != nil {
		s.host.Update(func() {
			if !s.ended {
				s.safely("update", fn)
			}
		})
		return
	}
	s.upMu.Lock()
	s.updates = append(s.updates, fn)
	s.upMu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Session) takeUpdates() []func() {
	s.upMu.Lock()
	defer s.upMu.Unlock()
	fns := s.updates
	s.updates = nil
	return fns
}

func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) Close() {
	if s.win != nil {
		s.Update(s.win.end)
		return
	}
	s.closed.Do(func() { close(s.closing) })
}

func (s *Session) Viewport() (w, h float64)       { return s.vw, s.vh }
func (s *Session) OnResize(fn func(w, h float64)) { s.onResize = fn }

func (s *Session) SetTheme(tokens map[string]string) {
	if s.theme == nil {
		s.theme = map[string]string{}
	}
	maps.Copy(s.theme, tokens)
	if s.mounted {
		s.ops = append(s.ops, tokensOp{Op: wire.OpTheme, Tokens: tokens})
	}
}

func (s *Session) SetMetrics(tokens map[string]float64) {
	if s.metrics == nil {
		s.metrics = map[string]float64{}
	}
	maps.Copy(s.metrics, tokens)
	if s.mounted {
		s.ops = append(s.ops, metricsOp{Op: wire.OpMetrics, Metrics: tokens})
	}
}

func (s *Session) SetTitle(title string) {
	s.title = title
	if s.mounted {
		s.ops = append(s.ops, titleOp{Op: wire.OpTitle, Title: title})
	}
}

type Motion = wire.Motion

const (
	MotionSystem  = wire.MotionSystem
	MotionFull    = wire.MotionFull
	MotionReduced = wire.MotionReduced
)

func (s *Session) SetMotion(m Motion) {
	s.motion = m
	if s.mounted {
		s.ops = append(s.ops, motionOp{Op: wire.OpMotion, Motion: m})
	}
}

func (s *Session) SetCookie(c *http.Cookie) {
	cc := *c
	cc.HttpOnly = false
	if cc.Path == "" {
		cc.Path = "/"
	}
	raw := cc.String()
	if raw == "" {
		clog.L.Warn().Msgf("caution: session %d dropped invalid cookie %q", s.sid, c.Name)
		return
	}
	s.cookies = append(s.cookies, raw)
}

func (s *Session) Preload(srcs ...string) {
	var fresh []string
	for _, src := range srcs {
		if !slices.Contains(s.preloads, src) {
			s.preloads = append(s.preloads, src)
			fresh = append(fresh, src)
		}
	}
	if s.mounted && len(fresh) > 0 {
		s.ops = append(s.ops, resourceOp{Op: wire.OpResource, Images: fresh})
	}
}

func (s *Session) OnShortcut(combo string, fn func()) (remove func()) {
	if s.shortcutHandlers == nil {
		s.shortcutHandlers = map[int]func(){}
	}
	s.shortcutID++
	id := s.shortcutID
	s.shortcuts = append(s.shortcuts, map[string]any{"id": id, "shortcut": normalizeCombo(combo)})
	s.shortcutHandlers[id] = fn
	s.sendShortcuts()
	return func() {
		if _, ok := s.shortcutHandlers[id]; !ok {
			return
		}
		delete(s.shortcutHandlers, id)
		s.shortcuts = slices.DeleteFunc(s.shortcuts, func(k any) bool { return k.(map[string]any)["id"] == id })
		s.sendShortcuts()
	}
}

func (s *Session) sendShortcuts() {
	if s.mounted {
		s.ops = append(s.ops, shortcutsOp{Op: wire.OpShortcuts, Shortcuts: s.shortcuts})
	}
}

func (s *Session) OnAux(fn func(button int))       { s.onAux = fn }
func (s *Session) OnFullscreen(fn func(on bool))   { s.onFullscreen = fn }
func (s *Session) Fullscreen() bool                { return s.fullscreen }
func (s *Session) OnFocus(fn func(focused bool))   { s.onFocus = fn }
func (s *Session) Focused() bool                   { return !s.unfocused }
func (s *Session) OnVisible(fn func(visible bool)) { s.onVisible = fn }
func (s *Session) Visible() bool                   { return !s.hidden }

func (s *Session) OnIdle(after time.Duration, fn func(idle bool)) {
	s.idleAfter, s.onIdle = after, fn
	if fn == nil {
		s.idleAfter = 0
	}
	if s.mounted {
		s.ops = append(s.ops, idleOp{Op: wire.OpIdle, After: s.idleAfter.Milliseconds()})
	}
}

func ValidShortcut(combo string) error {
	_, err := wire.Combo(combo)
	return err
}

func normalizeCombo(combo string) string {
	out, err := wire.Combo(combo)
	if err != nil {
		panic("caution: " + err.Error())
	}
	return out
}

func (s *Session) run(mount MountFunc, first *websocket.Conn) {
	defer func() {
		if s.conn != nil {
			_ = s.conn.Close()
		}
	}()
	defer close(s.done)
	defer registry.Delete(s.token)
	defer clog.L.Info().Msgf("caution: session %d closed", s.sid)
	defer func() {
		s.waiting.Store(false)
		s.ended = true
		s.dropPending()
	}()
	defer s.closeWindows()

	s.msgs = make(chan clientMsg, 16)
	s.dead = make(chan *websocket.Conn, 4)
	s.start(mount, first)
	s.flush()
	var expire <-chan time.Time
	for {
		s.waiting.Store(true)
		select {
		case m := <-s.msgs:
			s.waiting.Store(false)
			if t := m.to; !t.ended {
				t.safely("event handler", func() { t.dispatch(m) })
			}
			s.flushAll()
		case <-s.wake:
			s.waiting.Store(false)
			for _, fn := range s.takeUpdates() {
				s.safely("update", fn)
			}
			s.flushAll()
		case a := <-s.conns:
			s.waiting.Store(false)
			t := a.sess
			switch {
			case t.ended:
				refuse(a.conn)
				continue
			case t == s:
				expire = nil
				t.resume(a)
			case t.mounted:
				t.resume(a)
			default:
				t.openWith(a)
			}
			s.flushAll()
		case c := <-s.dead:
			s.waiting.Store(false)
			t := s.connOwner(c)
			if t == nil {
				continue
			}
			_ = t.conn.Close()
			t.conn = nil
			t.drop.reset()
			t.dropPending()
			s.flushAll()
			if t.win != nil {
				t.win.expire()
			} else {
				expire = time.After(s.grace)
			}
			clog.L.Info().Msgf("caution: session %d disconnected - resumable for %s", t.sid, t.grace)
		case <-expire:
			return
		case <-s.closing:
			return
		}
	}
}

func (s *Session) loop() *Session {
	if s.host != nil {
		return s.host
	}
	return s
}

func (s *Session) start(mount MountFunc, first *websocket.Conn) {
	// requests made in mount go to the first connection
	s.conn = first
	s.safely("mount", func() { s.root = baseOf(mount(s)) })
	if s.root == nil {
		s.root = crashTree("the app's mount function panicked - see the server log").Base()
	}
	s.attach(s.root)
	s.mounted = true
	s.adopt(first, -1)
}

func (s *Session) pump(c *websocket.Conn) {
	h := s.loop()
	go func() {
		for {
			var m clientMsg
			if err := readClientMsg(c, &m); err != nil {
				select {
				case h.dead <- c:
				case <-h.done:
				}
				return
			}
			m.from, m.to = c, s
			select {
			case h.msgs <- m:
			case <-h.done:
				return
			}
		}
	}()
}

func (s *Session) adopt(c *websocket.Conn, resumeSeq int) {
	old := s.conn
	if old != nil && old != c {
		_ = old.Close()
	}
	c.SetReadLimit(maxClientMsg)
	// a callback that retries from dropPending has to land on the new connection
	s.conn = c
	if old != c {
		s.dropPending()
	}
	s.drop.reset()
	clear(s.rowsSent)
	if resumeSeq >= 0 && resumeSeq == s.seq {
		if err := writeJSON(c, map[string]any{"t": wire.MsgResume, "seq": s.seq}); err != nil {
			clog.L.Info().Msgf("caution: session %d resume ack failed: %v", s.sid, err)
		}
		s.queueAsks()
	} else {
		s.sendMount()
	}
	s.pump(c)
}

func (s *Session) resume(a adoptedConn) {
	clog.L.Info().Msgf("caution: session %d resumed", s.sid)
	if a.why != "" {
		clog.L.Warn().Msgf("caution: session %d client asked for a remount: %.200q", s.sid, a.why)
	}
	s.caps = a.caps
	s.adopt(a.conn, a.seq)
	if a.system != nil {
		s.safely("color scheme handler", func() { s.noteSystem(a.system) })
	}
	s.flush()
	if a.vw > 0 && (a.vw != s.vw || a.vh != s.vh || a.dpr > 0 && a.dpr != s.dpr) {
		s.vw, s.vh = a.vw, a.vh
		if a.dpr > 0 {
			s.dpr = a.dpr
		}
		if s.onResize != nil {
			s.onResize(s.vw, s.vh)
			s.flush()
		}
	}
}

func (s *Session) connOwner(c *websocket.Conn) *Session {
	if s.conn == c {
		return s
	}
	for _, t := range s.group {
		if t.conn == c {
			return t
		}
	}
	return nil
}

func (s *Session) flushAll() {
	s.flush()
	for _, t := range s.group {
		t.flush()
	}
}

func (s *Session) queueAsks() {
	if s.fullscreenAsk != "" {
		if s.clientHas(wire.CapFullscreen, "SetFullscreen") {
			s.window(s.fullscreenAsk)
		}
		s.fullscreenAsk = ""
	}
	if w := s.win; w != nil && w.frameAsk {
		w.frameAsk = false
		s.ops = append(s.ops, frameOp{Op: wire.OpFrame, Frame: w.frame})
	}
}

func (s *Session) sendMount() {
	once := oneShots(s.ops)
	s.dropOps()
	s.ops = append(s.ops, once...)
	clear(s.rowsSent)
	s.seq++
	if s.conn == nil {
		return
	}
	data, err := s.mountJSON()
	if err == nil {
		err = send(s.conn, data)
	} else {
		_ = s.conn.Close()
	}
	if err != nil {
		clog.L.Warn().Msgf("caution: session %d mount write failed: %v", s.sid, err)
		return
	}
	s.cookies = nil
}

func (s *Session) mountJSON() ([]byte, error) {
	msg := map[string]any{"t": wire.MsgMount, "seq": s.seq, "sid": s.token, "root": s.root, "fileCap": s.maxDropBytes, "bundle": bundleHash}
	if s.focus != nil && s.focus.sess == s {
		msg["focus"] = s.focus.id
	}
	if s.theme != nil {
		msg["theme"] = s.theme
	}
	if s.sounds != nil {
		msg["sounds"] = s.sounds
	}
	if len(s.loops) > 0 {
		msg["loops"] = s.loops
	}
	if s.metrics != nil {
		msg["metrics"] = s.metrics
	}
	if s.title != "" {
		msg["title"] = s.title
	}
	if s.motion != "" {
		msg["motion"] = s.motion
	}
	if s.effect != nil && s.clientHas(wire.CapEffect, "SetEffect") {
		msg["effect"] = s.effect
	}
	if s.zoom != 0 && s.zoom != 1 {
		msg["zoom"] = s.zoom
	}
	if ui, mono := s.TextScale(); ui != 1 || mono != 1 {
		msg["textScale"] = [2]float64{ui, mono}
	}
	if s.badge != "" {
		msg["badge"] = s.badge
	}
	if s.menu != nil {
		msg["menu"] = s.menu
	}
	if s.status != nil {
		msg["status"] = s.status
	}
	if s.onClose != nil {
		msg["closeIntercept"] = true
	}
	if s.shortcuts != nil {
		msg["shortcuts"] = s.shortcuts
	}
	s.mountCapture(msg)
	if s.fullscreenAsk != "" {
		if s.clientHas(wire.CapFullscreen, "SetFullscreen") {
			msg["window"] = s.fullscreenAsk
		}
		s.fullscreenAsk = ""
	}
	if w := s.win; w != nil && w.frameAsk {
		w.frameAsk = false
		msg["frame"] = w.frame
	}
	if s.idleAfter > 0 {
		msg["idle"] = s.idleAfter.Milliseconds()
	}
	if s.cookies != nil {
		msg["cookies"] = s.cookies
	}
	if s.fontUI != "" || s.fontMono != "" || len(s.fontFallback) > 0 {
		msg["fonts"] = map[string]any{"ui": s.fontUI, "mono": s.fontMono, "fallback": s.fontFallback}
	}
	if s.preloads != nil || s.soundPreloads != nil || s.fonts != nil {
		res := map[string]any{}
		if s.preloads != nil {
			res["images"] = s.preloads
		}
		if s.soundPreloads != nil {
			res["sounds"] = s.soundPreloads
		}
		if s.fonts != nil {
			res["fonts"] = s.fonts
		}
		msg["resources"] = res
	}
	b, err := appendMsg(make([]byte, 0, s.mountLen), msg)
	s.mountLen = len(b)
	return b, err
}

func appendMsg(b []byte, msg map[string]any) ([]byte, error) {
	var w patchWriter
	b = append(b, '{')
	var err error
	for i, k := range slices.Sorted(maps.Keys(msg)) {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendString(b, k)
		b = append(b, ':')
		if n, ok := msg[k].(*Base); ok {
			b, err = w.tree(b, n)
		} else {
			b, err = w.value(b, msg[k])
		}
		if err != nil {
			return nil, err
		}
	}
	return append(b, '}'), nil
}

func (s *Session) SetRoot(root Node) {
	if s.root != nil {
		s.detach(s.root)
	}
	s.nodes = map[int]*Base{}
	s.nextID = 0
	s.root = root.Base()
	unnumber(s.root)
	s.attach(s.root)
	s.sendMount()
}

func unnumber(n *Base) {
	n.id = 0
	for _, k := range n.kids {
		unnumber(k)
	}
}

func (s *Session) flush() {
	s.queuePendingFocus()
	if len(s.ops) == 0 && (len(s.cookies) == 0 || s.conn == nil) {
		return
	}
	s.seq++
	if s.conn == nil {
		s.dropOps()
		return
	}
	for _, c := range s.cookies {
		s.ops = append(s.ops, cookieOp{Op: wire.OpCookie, Cookie: c})
	}
	msg, err := s.patch.patch(s.seq, s.ops)
	s.dropOps()
	if err != nil {
		_ = s.conn.Close()
	} else {
		err = send(s.conn, msg)
	}
	if err != nil {
		clog.L.Warn().Msgf("caution: session %d write failed: %v", s.sid, err)
		return
	}
	s.cookies = nil
}

func (s *Session) attach(n *Base) {
	if n.id == 0 {
		s.nextID++
		n.id = s.nextID
	}
	n.born = s.seq + 1
	n.sess = s
	s.nodes[n.id] = n
	if n.kind.typ == wire.Shader && !s.caps.arrays && n.props.get(wire.PropArrays) != nil {
		s.warnNoArrays()
	}
	if n.kind.cap != "" && !s.caps.has(n.kind.cap) {
		s.warnNoCap(n.kind)
	}
	s.warnEffectCap(n.props.get(wire.PropEffect))
	s.warnBackdropCap(n.props.get(wire.PropBackdropBlur))
	if n.wantsFocus {
		n.wantsFocus = false
		s.focus = n
		s.focusPending = true
	}
	if n.onBounds != nil {
		s.queueCmd(n.id, wire.CmdBounds, nil)
	}
	for _, k := range n.kids {
		s.attach(k)
	}
}

func (s *Session) detach(n *Base) {
	delete(s.nodes, n.id)
	delete(s.rowsSent, n.id)
	n.sess = nil
	if len(n.clockAsks) > 0 {
		n.clockAsks = nil
	}
	if s.focus == n {
		s.focus = nil
	}
	for _, k := range n.kids {
		s.detach(k)
	}
}

func toInt(v any) int {
	f, _ := v.(float64)
	return int(f)
}
