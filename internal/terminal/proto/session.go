package proto

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type serverMsg struct {
	T         wire.Msg           `json:"t"`
	Seq       int                `json:"seq"`
	Root      *nodeJSON          `json:"-"`
	SID       string             `json:"sid"`
	Focus     int                `json:"focus"`
	Theme     map[string]string  `json:"theme"`
	Sounds    map[string]string  `json:"sounds"`
	Loops     []string           `json:"loops"`
	Metrics   map[string]float64 `json:"metrics"`
	Menu      []MenuSpec         `json:"menu"`
	Status    *StatusSpec        `json:"status"`
	Intercept bool               `json:"closeIntercept"`
	Title     string             `json:"title"`
	Shortcuts []shortcutSpec     `json:"shortcuts"`
	Resources *resourceSpec      `json:"resources"`
	Fonts     *fontDefaults      `json:"fonts"`
	Motion    wire.Motion        `json:"motion"`
	Badge     string             `json:"badge"`
	Idle      int64              `json:"idle"`
	Cookies   []string           `json:"cookies"`
	FileCap   int64              `json:"fileCap"`
	Bundle    string             `json:"bundle"`
	Zoom      float64            `json:"zoom"`
	TextScale []float64          `json:"textScale"`
	Capture   int                `json:"capture"`
	Window    wire.Window        `json:"window"`
	Frame     []int              `json:"frame"`
	Effect    props              `json:"effect"`
	Ops       []patchOp          `json:"-"`
}

type resourceSpec struct {
	Images []string   `json:"images"`
	Sounds []string   `json:"sounds"`
	Fonts  []fontSpec `json:"fonts"`
}

type fontSpec struct {
	Family string   `json:"family"`
	Srcs   []string `json:"srcs"`
}

type fontDefaults struct {
	UI       string   `json:"ui"`
	Mono     string   `json:"mono"`
	Fallback []string `json:"fallback"`
}

type shortcutSpec struct {
	ID       int    `json:"id"`
	Shortcut string `json:"shortcut"`
}

type MenuSpec struct {
	Title string     `json:"title"`
	Items []MenuItem `json:"items"`
	App   bool       `json:"app"`
}

type StatusSpec struct {
	Title    string       `json:"title"`
	Spans    []StatusSpan `json:"spans"`
	Size     float64      `json:"size"`
	Items    []MenuItem   `json:"items"`
	Image    []byte       `json:"image"`
	Template bool         `json:"template"`
}

type StatusSpan struct {
	Text string `json:"text"`
	Tone string `json:"tone"`
}

type MenuItem struct {
	ID       int        `json:"id"`
	Title    string     `json:"title"`
	Shortcut string     `json:"shortcut"`
	Sep      bool       `json:"sep"`
	Items    []MenuItem `json:"items"`
	Checked  bool       `json:"checked"`
	Disabled bool       `json:"disabled"`
}

type patchOp struct {
	Op     wire.Op
	ID     int
	Parent int
	Index  int
	Start  int
	Reset  bool
	Node   *nodeJSON
	P      props
	*rareOp
}

type rareOp struct {
	Rows      [][]string          `json:"rows"`
	Tokens    map[string]string   `json:"tokens"`
	Metrics   map[string]float64  `json:"metrics"`
	Menu      []MenuSpec          `json:"menu"`
	Status    *StatusSpec         `json:"status"`
	Title     string              `json:"title"`
	Shortcuts []shortcutSpec      `json:"shortcuts"`
	Images    []string            `json:"images"`
	Sounds    []string            `json:"sounds"`
	Fonts     []fontSpec          `json:"fonts"`
	UI        string              `json:"ui"`
	Mono      string              `json:"mono"`
	Fallback  []string            `json:"fallback"`
	Src       string              `json:"src"`
	Loop      bool                `json:"loop"`
	Meta      []metaSpec          `json:"meta"`
	Cmd       wire.Cmd            `json:"cmd"`
	Value     string              `json:"value"`
	Motion    wire.Motion         `json:"motion"`
	After     int64               `json:"after"`
	Cookie    string              `json:"cookie"`
	Text      string              `json:"text"`
	Name      string              `json:"name"`
	Data      string              `json:"data"`
	Req       *wire.ClientRequest `json:"req"`
	Spans     []any               `json:"spans"`
	Zoom      float64             `json:"zoom"`
	Scale     []float64           `json:"scale"`
	Token     string              `json:"token"`
	Frame     []int               `json:"frame"`
}

type metaSpec struct {
	Key string `json:"key"`
	D   int    `json:"d"`
	K   bool   `json:"k"`
	X   bool   `json:"x"`
}

func rowMeta(in []metaSpec) []ui.RowMeta {
	if in == nil {
		return nil
	}
	out := make([]ui.RowMeta, len(in))
	for i, m := range in {
		out[i] = ui.RowMeta{Key: m.Key, Depth: m.D, Expandable: m.K, Expanded: m.X}
	}
	return out
}

type clientEvent struct {
	T     wire.Msg   `json:"t"`
	ID    int        `json:"id"`
	Ev    wire.Event `json:"ev"`
	Value any        `json:"value,omitempty"`
	Seq   int        `json:"seq"`
	Row   *int       `json:"row,omitempty"`
	Key   string     `json:"key,omitempty"`
}

type rowPick struct {
	ID, Row int
	Key     string
}

type Conn interface {
	ReadMessage() ([]byte, error)
	WriteMessage(data []byte) error
	Close() error
}

type Config struct {
	URL          string
	Title        string
	Local        bool
	Dialer       *Dialer
	Dial         func(url string) (Conn, error)
	SID          string
	OnMount      func(sid string)
	OnBundle     func(hash string)
	Wake         func()
	ViewSize     func() (int, int)
	DPR          float32
	SetMenu      func(menus []MenuSpec)
	SetStatus    func(status *StatusSpec)
	Window       func(cmd wire.Window)
	SetTitle     func(title string)
	Preload      func(src string)
	PreloadSound func(src string)
	Play         func(src string, loop bool)
	Stop         func(src string)
	SetCookie    func(raw string)
	Fonts        *text.Registry
	Fetch        func(src string) ([]byte, error)
	Request      func(req wire.ClientRequest, reply func(value any, err string))
	System       System
	Server       *Server
	SetZoom      func(zoom float32)
	SetTextScale func(ui, mono float32)
	OpenWindow   func(token, title string, frame [4]int)
	SetFrame     func(frame [4]int)
	Frame        func() [4]int
	Child        bool
}

type System struct {
	ReducedMotion bool
	ColorScheme   wire.ColorScheme
}

const (
	fontWait  = 3 * time.Second
	startWait = 2 * time.Second
)

type Session struct {
	ui           *ui.UI
	url          string
	title        string
	local        bool
	dial         func(url string) (Conn, error)
	Wake         func()
	ViewSize     func() (int, int)
	setMenu      func(menus []MenuSpec)
	setStatus    func(status *StatusSpec)
	window       func(cmd wire.Window)
	setTitle     func(title string)
	preload      func(src string)
	preloadSound func(src string)
	play         func(src string, loop bool)
	stop         func(src string)
	setCookie    func(raw string)
	onMount      func(sid string)
	onBundle     func(hash string)
	fonts        *text.Registry
	fetch        func(src string) ([]byte, error)
	request      func(req wire.ClientRequest, reply func(value any, err string))
	server       *Server
	setZoom      func(zoom float32)
	setTextScale func(ui, mono float32)
	openWindow   func(token, title string, frame [4]int)
	setFrame     func(frame [4]int)
	frame        func() [4]int
	child        bool

	queue chan func()

	fontSrcs     map[string]bool
	fontsLoading int
	held         []*serverMsg
	holdTimer    *time.Timer
	waited       bool

	mu      sync.Mutex
	conn    Conn
	out     *outbox
	desync  bool
	why     string
	resyncs int
	lastSeq int
	sid     string
	system  System
	dpr     float32
	sentDPR float32

	fullscreen bool
	unfocused  bool
	hidden     bool
	fileCap    int64
	idleAfter  time.Duration
	idleTimer  *time.Timer
	idle       bool
	lastInput  time.Time
	pending    []*pendingEvent
	dropMu     sync.Mutex

	mounted     bool
	denied      bool
	closed      bool
	everMounted bool
	retry       time.Duration
	startTimer  *time.Timer
	startDone   bool
	slowStart   bool
	dialErr     string

	resizeAt  time.Time
	resizeW   int
	resizeH   int
	hasResize bool
	barH      float32

	store *NodeStore
}

func NewSession(u *ui.UI, cfg Config) *Session {
	dial := cfg.Dial
	if dial == nil {
		dial = defaultDial(cfg.Dialer)
	}
	s := &Session{
		ui:           u,
		url:          cfg.URL,
		title:        cfg.Title,
		local:        cfg.Local,
		dial:         dial,
		Wake:         cfg.Wake,
		ViewSize:     cfg.ViewSize,
		setMenu:      cfg.SetMenu,
		setStatus:    cfg.SetStatus,
		window:       cfg.Window,
		setTitle:     cfg.SetTitle,
		preload:      cfg.Preload,
		preloadSound: cfg.PreloadSound,
		play:         cfg.Play,
		stop:         cfg.Stop,
		setCookie:    cfg.SetCookie,
		onMount:      cfg.OnMount,
		onBundle:     cfg.OnBundle,
		fonts:        cfg.Fonts,
		fetch:        cfg.Fetch,
		request:      cfg.Request,
		server:       cfg.Server,
		setZoom:      cfg.SetZoom,
		setTextScale: cfg.SetTextScale,
		openWindow:   cfg.OpenWindow,
		setFrame:     cfg.SetFrame,
		frame:        cfg.Frame,
		child:        cfg.Child,
		system:       cfg.System,
		dpr:          cfg.DPR,
		sid:          cfg.SID,
		queue:        make(chan func(), 256),
		retry:        500 * time.Millisecond,
	}
	s.store = NewNodeStore(s)
	if s.fetch != nil && s.fonts != nil {
		text.WantEmoji(func() { go s.loadEmoji() })
	}
	if !cfg.Local && !cfg.Child {
		ui.ForwardWarnings(func(msg string) { s.Event(0, wire.EvWarn, msg) })
	}
	u.OnAux = func(button int) { s.Event(0, wire.EvAux, button) }
	u.OnInput = s.noteInput
	if cfg.Play != nil {
		u.PlaySound = func(src string) { cfg.Play(src, false) }
	}
	s.startTimer = time.AfterFunc(startWait, func() {
		s.post(func() {
			if s.startDone {
				return
			}
			s.slowStart = true
			s.showStatus(s.startLine())
		})
	})
	go s.connect()
	return s
}

func (s *Session) Pump() {
	for {
		select {
		case fn := <-s.queue:
			fn()
		default:
			s.flushResize()
			return
		}
	}
}

func (s *Session) Mounted() bool { return s.everMounted }

func (s *Session) Connected() bool { return s.mounted }

func (s *Session) Close() {
	s.mu.Lock()
	s.closed = true
	conn := s.conn
	s.conn = nil
	if s.out != nil {
		s.out.stop()
		s.out = nil
	}
	for _, p := range s.pending {
		p.timer.Stop()
	}
	s.pending = nil
	s.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
	s.store.Reset()
}

func (s *Session) Post(fn func()) { s.post(fn) }

func (s *Session) Server() *Server { return s.server }

func (s *Session) post(fn func()) {
	s.queue <- fn
	if s.Wake != nil {
		s.Wake()
	}
}

func (s *Session) connect() {
	u, err := url.Parse(s.url)
	if err != nil {
		s.post(func() {
			s.endStart()
			s.showStatus("bad url: " + s.url)
		})
		return
	}
	q := u.Query()
	if s.ViewSize != nil {
		s.mu.Lock()
		bar := s.barH
		s.mu.Unlock()
		w, h := s.ViewSize()
		w, h = viewport(w, h, bar)
		q.Set("vw", fmt.Sprint(w))
		q.Set("vh", fmt.Sprint(h))
	}
	s.mu.Lock()
	if s.dpr > 0 {
		q.Set("dpr", fmt.Sprint(s.dpr))
		s.sentDPR = s.dpr
	}
	if s.sid != "" {
		q.Set("resume", s.sid)
		q.Set("seq", fmt.Sprint(s.resumeSeqLocked()))
	}
	if s.desync && s.why != "" {
		q.Set("why", s.why)
	}
	q.Set("caps", strings.Join(Caps(), ","))
	sys := s.system
	s.mu.Unlock()
	if sys.ColorScheme != "" {
		q.Set("scheme", string(sys.ColorScheme))
		q.Set("rm", "0")
		if sys.ReducedMotion {
			q.Set("rm", "1")
		}
	}
	u.RawQuery = q.Encode()

	conn, err := s.dial(u.String())
	if err != nil {
		s.scheduleRetry()
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		conn.Close()
		return
	}
	s.conn = conn
	s.retry = 500 * time.Millisecond
	s.mu.Unlock()

	go s.readLoop(conn)
}

func (s *Session) scheduleRetry() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	d := s.retry
	s.retry = min(s.retry*8/5, 8*time.Second)
	s.mu.Unlock()
	s.post(func() {
		s.mounted = false
		if s.everMounted {
			s.showBanner("Connection lost. Reconnecting…")
		} else {
			s.dialErr = fmt.Sprintf("server unreachable at %s - retrying", s.url)
			if s.slowStart {
				s.showStatus(s.startLine())
			}
		}
	})
	time.AfterFunc(d, s.connect)
}

func (s *Session) readLoop(conn Conn) {
	dec := newDecoder()
	for {
		data, err := conn.ReadMessage()
		if err != nil {
			s.mu.Lock()
			current := s.conn == conn
			if current {
				s.conn = nil
			}
			if s.out != nil && s.out.conn == conn {
				s.out.stop()
				s.out = nil
			}
			retry := current && !s.denied
			s.mu.Unlock()
			if retry {
				s.scheduleRetry()
			}
			return
		}
		var msg serverMsg
		if err := dec.decode(data, &msg); err != nil {
			s.resync(fmt.Sprintf("bad server message: %v", err))
			continue
		}
		if msg.T == wire.MsgDenied {
			s.mu.Lock()
			s.denied = true
			s.mu.Unlock()
			s.post(func() {
				s.endStart()
				s.mounted = false
				s.hideBanner()
				if s.child && s.window != nil {
					s.window(wire.WindowQuit)
					return
				}
				s.showStatus("access denied")
			})
			continue
		}
		s.post(func() { s.handle(&msg) })
	}
}

const resyncLimit = 3

func (s *Session) resync(why string) {
	s.mu.Lock()
	if s.resyncs >= resyncLimit {
		s.mu.Unlock()
		clog.L.Error().Msgf("caution: %s, skipped after %d remounts", why, resyncLimit)
		return
	}
	clog.L.Warn().Msgf("caution: %s, remounting", why)
	s.resyncs++
	s.retry = max(s.retry, min(500*time.Millisecond<<s.resyncs, 8*time.Second))
	s.desync = true
	s.why = why
	c := s.conn
	s.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

func (s *Session) resumeSeq() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumeSeqLocked()
}

func (s *Session) resumeSeqLocked() int {
	if s.desync {
		return -1
	}
	return s.lastSeq
}

func (s *Session) handle(msg *serverMsg) {
	s.mu.Lock()
	desync := s.desync
	if desync && msg.T == wire.MsgMount {
		s.desync = false
	}
	s.mu.Unlock()
	if desync && msg.T != wire.MsgMount {
		return
	}
	if s.held != nil {
		s.held = append(s.held, msg)
		return
	}
	if msg.T == wire.MsgMount && msg.Resources != nil {
		s.loadFonts(msg.Resources.Fonts)
		if !s.waited && s.fontsLoading > 0 {
			s.waited = true
			s.held = []*serverMsg{msg}
			s.holdTimer = time.AfterFunc(fontWait, func() { s.post(s.release) })
			return
		}
	}
	s.mu.Lock()
	s.lastSeq = msg.Seq
	s.mu.Unlock()
	switch msg.T {
	case wire.MsgMount:
		s.mu.Lock()
		same := msg.SID != "" && msg.SID == s.sid
		if msg.SID != "" {
			s.sid = msg.SID
		}
		s.mu.Unlock()
		if msg.Theme != nil {
			ui.ApplyTheme(msg.Theme)
		}
		if msg.Metrics != nil {
			s.ui.ApplyMetrics(msg.Metrics)
		}
		s.mu.Lock()
		s.fileCap = msg.FileCap
		s.mu.Unlock()
		s.applySounds(msg.Sounds)
		if s.stop != nil {
			s.stop("")
		}
		if s.play != nil {
			for _, src := range msg.Loops {
				s.play(src, true)
			}
		}
		if msg.Menu != nil && s.setMenu != nil {
			s.applyMenu(msg.Menu)
		}
		if s.setStatus != nil {
			s.setStatus(msg.Status)
		}
		if msg.Intercept && s.window != nil {
			s.window(wire.WindowInterceptClose)
		}
		if msg.Window != "" && s.window != nil {
			s.window(msg.Window)
		}
		s.applyFrame(msg.Frame)
		if msg.Title != "" && s.setTitle != nil {
			s.setTitle(msg.Title)
		}
		if msg.Shortcuts != nil {
			s.applyShortcuts(msg.Shortcuts)
		}
		s.ui.SetMotion(motion(msg.Motion))
		s.ui.SetEffect(effectSpec(nil, msg.Effect))
		s.applyRequest(&wire.ClientRequest{Kind: wire.ReqBadge, Text: msg.Badge})
		s.setIdle(time.Duration(msg.Idle) * time.Millisecond)
		if s.setCookie != nil {
			for _, c := range msg.Cookies {
				s.setCookie(c)
			}
		}
		if msg.Resources != nil {
			s.applyResources(msg.Resources)
		}
		defaults := fontDefaults{}
		if msg.Fonts != nil {
			defaults = *msg.Fonts
		}
		s.setFonts(defaults)
		s.applyZoom(msg.Zoom)
		s.applyTextScale(msg.TextScale)
		s.applyCapture(msg.Capture)
		s.store.Reset()
		if msg.Root != nil {
			root := s.store.Build(*msg.Root)
			s.store.Settle()
			s.mounted = true
			s.everMounted = true
			s.endStart()
			s.ui.SetRoot(root)
			if w, ok := s.store.ByID[msg.Focus]; ok {
				w.Base().RequestFocus()
			}
			s.hideBanner()
			if s.onMount != nil {
				s.onMount(msg.SID)
			}
			if s.onBundle != nil && msg.Bundle != "" {
				s.onBundle(msg.Bundle)
			}
		}
		s.reportWindow(same)
	case wire.MsgResume:
		s.mounted = true
		s.everMounted = true
		s.endStart()
		s.hideBanner()
		s.reportWindow(true)
	case wire.MsgPatch:
		if !s.mounted {
			return
		}
		full := false
		for i := range msg.Ops {
			if s.applyOp(&msg.Ops[i]) {
				full = true
			}
			if s.desynced() {
				return
			}
		}
		s.store.Settle()
		s.mu.Lock()
		if s.resyncs < resyncLimit {
			s.resyncs = 0
		}
		s.mu.Unlock()
		if full {
			s.ui.InvalidateAll()
		}
	}
}

var paintProps = map[string]bool{
	wire.PropBg: true, wire.PropBorder: true, wire.PropColor: true, wire.PropFg: true,
	wire.PropCursor: true, wire.PropMouseCursor: true, wire.PropDebounce: true, wire.PropOn: true,
	wire.PropTip: true, wire.PropSound: true, wire.PropUniforms: true, wire.PropArrays: true, wire.PropHoverFill: true,
	wire.PropShadow: true, wire.PropDisabled: true, wire.PropContext: true, wire.PropPopMenu: true,
	wire.PropSelectionContext: true, wire.PropWindowDrag: true, wire.PropNoFade: true,
	wire.PropEnterSends: true, wire.PropNavKeys: true, wire.PropAlt: true, wire.PropAnimate: true,
	wire.PropChecked: true, wire.PropSecret: true, wire.PropEffectUniforms: true, wire.PropBackdropBlur: true,
}

func paintOnly(w ui.Widget, p props) bool {
	for k := range p {
		if paintProps[k] {
			continue
		}
		if k == wire.PropValue {
			switch w.(type) {
			case *ui.Progress, *ui.Slider:
				continue
			}
		}
		return false
	}
	return true
}

func (s *Session) desynced() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.desync
}

func (s *Session) unknown(op *patchOp, id int) {
	s.resync(fmt.Sprintf("%s op for unknown node %d", op.Op, id))
}

func (s *Session) applyOp(op *patchOp) bool {
	if op.rareOp == nil {
		op.rareOp = &noRare
	}
	switch op.Op {
	case wire.OpSet:
		w, ok := s.store.ByID[op.ID]
		if !ok {
			s.unknown(op, op.ID)
			return false
		}
		s.store.Apply(w, op.ID, op.P)
		if _, ok := op.P[wire.PropHidden]; ok {
			s.rehide(w)
		}
		if paintOnly(w, op.P) {
			s.ui.Repaint(w)
		} else {
			s.ui.Damage(w)
		}
	case wire.OpAppend:
		w, ok := s.store.ByID[op.ID]
		if !ok {
			s.unknown(op, op.ID)
			return false
		}
		switch t := w.(type) {
		case *ui.Label:
			t.Append(op.Text)
			s.ui.Damage(t)
		case *ui.RichText:
			sp := spans(op.Spans)
			if op.Text != "" {
				sp = append(sp, ui.Span{Text: op.Text})
			}
			t.AppendSpans(sp)
		default:
			clog.L.Warn().Msgf("caution: append op for node %d, which is not a label or richtext", op.ID)
		}
	case wire.OpCmd:
		if _, ok := s.store.ByID[op.ID]; !ok {
			s.unknown(op, op.ID)
			return false
		}
		if w, ok := s.store.ByID[op.ID]; ok {
			if op.Cmd == wire.CmdBounds {
				b := ui.ScreenBounds(w)
				s.Event(op.ID, wire.EvBounds, map[string]any{"x": b.X, "y": b.Y, "w": b.W, "h": b.H})
				break
			}
			if pane, ok := w.(*ui.ShaderPane); ok && op.Cmd == wire.CmdClock {
				if seconds, err := strconv.ParseFloat(op.Value, 64); err == nil {
					pane.SetClock(seconds)
					s.ui.Repaint(pane)
				} else {
					s.Event(op.ID, wire.EvClock, pane.Clock())
				}
				break
			}
			s.command(w, op.Cmd, op.Value)
		}
	case wire.OpInsert:
		parent, ok := s.store.ByID[op.Parent]
		if !ok || op.Node == nil {
			s.unknown(op, op.Parent)
			return false
		}
		s.ui.NoteStructural()
		s.store.insertKid(parent, s.store.Build(*op.Node), op.Index)
		s.ui.Damage(parent)
	case wire.OpRemove:
		s.ui.NoteStructural()
		w, ok := s.store.ByID[op.ID]
		if !ok {
			s.unknown(op, op.ID)
			return false
		}
		parent, parked := w.Base().Parent, s.store.isParked(w)
		s.ui.Detached(w)
		s.store.Remove(op.ID)
		if parent == nil {
			return !parked
		}
		s.ui.Damage(parent)
	case wire.OpClear:
		w, ok := s.store.ByID[op.ID]
		if !ok {
			s.unknown(op, op.ID)
			return false
		}
		s.ui.NoteStructural()
		s.ui.DetachedKids(w)
		s.store.Clear(w)
		s.ui.Damage(w)
	case wire.OpRows:
		if _, ok := s.store.ByID[op.ID]; !ok {
			s.unknown(op, op.ID)
			return false
		}
		if w, ok := s.store.ByID[op.ID].(*ui.TableView); ok {
			w.ApplyRows(op.Start, op.Rows, rowMeta(op.Meta), op.Reset)
		}
	case wire.OpTheme:
		s.ui.AnimateTheme(op.Tokens)
	case wire.OpMetrics:
		s.ui.ApplyMetrics(op.Metrics)
	case wire.OpMenu:
		if s.setMenu != nil {
			s.applyMenu(op.Menu)
		}
		return false
	case wire.OpStatus:
		if s.setStatus != nil {
			s.setStatus(op.Status)
		}
	case wire.OpWindow:
		if s.window != nil {
			s.window(wire.Window(op.Value))
		}
	case wire.OpTitle:
		if s.setTitle != nil {
			s.setTitle(op.Title)
		}
	case wire.OpShortcuts:
		s.applyShortcuts(op.Shortcuts)
	case wire.OpMotion:
		s.ui.SetMotion(motion(op.Motion))
	case wire.OpIdle:
		s.setIdle(time.Duration(op.After) * time.Millisecond)
	case wire.OpCookie:
		if s.setCookie != nil {
			s.setCookie(op.Cookie)
		}
	case wire.OpClip:
		if s.ui.WriteClipboard != nil {
			s.ui.WriteClipboard(op.Text)
		}
	case wire.OpSave:
		data, err := base64.StdEncoding.DecodeString(op.Data)
		if err != nil {
			clog.L.Warn().Err(err).Msgf("caution: save of %q has a bad payload", op.Name)
		} else if s.ui.SaveFile != nil {
			s.ui.SaveFile(op.Name, data)
		}
	case wire.OpRequest:
		if op.Req != nil {
			s.applyRequest(op.Req)
		}
	case wire.OpResource:
		s.applyResources(&resourceSpec{Images: op.Images, Sounds: op.Sounds, Fonts: op.Fonts})
	case wire.OpFonts:
		s.setFonts(fontDefaults{UI: op.UI, Mono: op.Mono, Fallback: op.Fallback})
	case wire.OpZoom:
		s.applyZoom(op.Zoom)
	case wire.OpTextScale:
		s.applyTextScale(op.Scale)
	case wire.OpCapture:
		s.applyCapture(op.ID)
	case wire.OpOpenWindow:
		frame, _ := frameOf(op.Frame)
		if s.openWindow == nil {
			s.Event(0, wire.EvWindowClosed, op.Token)
		} else {
			s.openWindow(op.Token, op.Title, frame)
		}
	case wire.OpFrame:
		s.applyFrame(op.Frame)
	case wire.OpPlay:
		if s.play != nil {
			s.play(op.Src, op.Loop)
		}
	case wire.OpStop:
		if s.stop != nil {
			s.stop(op.Src)
		}
	case wire.OpSounds:
		s.applySounds(op.Tokens)
	case wire.OpEffect:
		s.ui.SetEffect(effectSpec(s.ui.Effect, op.P))
	case wire.OpEffectUniforms:
		if fx := s.ui.Effect; fx != nil && fx.SetUniforms(floatMap(op.P)) {
			s.ui.SetEffect(fx)
		}
	case wire.OpMove:
		w, okW := s.store.ByID[op.ID]
		parent, okP := s.store.ByID[op.Parent]
		if !okW {
			s.unknown(op, op.ID)
			return false
		}
		if !okP {
			s.unknown(op, op.Parent)
			return false
		}
		if s.store.isAncestor(w, parent) {
			return true
		}
		s.ui.NoteStructural()
		if old := s.store.parentOf(w); old != nil {
			s.store.dropKid(old, w)
			s.ui.Damage(old)
		}
		s.store.insertKid(parent, w, op.Index)
		s.ui.Moved(w)
		s.ui.Damage(parent)
	}
	return false
}

func (s *Session) rehide(w ui.Widget) {
	if w.Base().Hidden {
		s.ui.Detached(w)
	}
	parent, moved := s.store.Rehide(w)
	if !moved {
		return
	}
	s.ui.NoteStructural()
	s.ui.Damage(parent)
	if !w.Base().Hidden {
		s.ui.InvalidateAll()
	}
}

func kidAt(kids []ui.Widget, w ui.Widget) int {
	for i, j := 0, len(kids)-1; i <= j; i, j = i+1, j-1 {
		if kids[i] == w {
			return i
		}
		if kids[j] == w {
			return j
		}
	}
	return -1
}

func (ns *NodeStore) isAncestor(a, n ui.Widget) bool {
	for ; n != nil; n = ns.parentOf(n) {
		if n == a {
			return true
		}
	}
	return false
}

func (s *Session) command(w ui.Widget, cmd wire.Cmd, value string) {
	switch cmd {
	case wire.CmdFocus:
		w.Base().RequestFocus()
	case wire.CmdReveal:
		w.Base().RequestReveal()
	case wire.CmdClear:
		switch t := w.(type) {
		case *ui.TextField:
			t.ForceClear()
		case *ui.TextArea:
			t.ForceClear()
		}
	case wire.CmdTabOut:
		dir := 1
		if value == "-1" {
			dir = -1
		}
		s.ui.TabOut(w, dir)
	case wire.CmdInsert:
		switch t := w.(type) {
		case *ui.TextField:
			t.Insert(value)
		case *ui.TextArea:
			t.Insert(value)
		}
	case wire.CmdValue:
		switch t := w.(type) {
		case *ui.TextField:
			t.ForceValue(value)
		case *ui.TextArea:
			t.ForceValue(value)
		}
	default:
		if c, ok := w.(Custom); ok {
			c.Command(cmd, value)
		}
	}
}

func (s *Session) applyShortcuts(shortcuts []shortcutSpec) {
	m := make(map[string]int, len(shortcuts))
	for _, k := range shortcuts {
		m[k.Shortcut] = k.ID
	}
	s.ui.KeyCombos = m
	s.ui.OnKeyCombo = func(id int) { s.Event(0, wire.EvShortcut, id) }
}

func (s *Session) applySounds(tokens map[string]string) {
	s.ui.SetSounds(tokens)
	if s.preloadSound != nil {
		for _, src := range tokens {
			s.preloadSound(src)
		}
	}
}

func (s *Session) applyResources(res *resourceSpec) {
	if s.preload != nil {
		for _, src := range res.Images {
			s.preload(src)
		}
	}
	if s.preloadSound != nil {
		for _, src := range res.Sounds {
			s.preloadSound(src)
		}
	}
	s.loadFonts(res.Fonts)
}

func (s *Session) setFonts(d fontDefaults) {
	if s.fonts == nil {
		return
	}
	gen := s.fonts.Gen()
	s.fonts.SetDefaults(d.UI, d.Mono, d.Fallback)
	if s.fonts.Gen() != gen {
		s.ui.Remeasure()
	}
}

func (s *Session) applyZoom(z float64) {
	if s.setZoom == nil {
		return
	}
	if !(z > 0) {
		z = 1
	}
	s.setZoom(float32(z))
}

func (s *Session) applyFrame(f []int) {
	if frame, ok := frameOf(f); ok && s.setFrame != nil {
		s.setFrame(frame)
	}
}

func frameOf(f []int) ([4]int, bool) {
	var out [4]int
	if len(f) != 4 {
		return out, false
	}
	copy(out[:], f)
	return out, true
}

func (s *Session) NoteFrame() {
	if s.frame == nil {
		return
	}
	f := s.frame()
	s.Debounce(0, wire.EvFrame, map[string]int{"x": f[0], "y": f[1], "w": f[2], "h": f[3]}, 100*time.Millisecond)
}

func (s *Session) applyCapture(id int) {
	if id <= 0 {
		s.ui.Capture(nil)
		return
	}
	s.ui.Capture(func(chord string) {
		s.Event(0, wire.EvCapture, map[string]any{"id": id, "chord": chord})
	})
}

func (s *Session) applyTextScale(scale []float64) {
	if s.setTextScale == nil {
		return
	}
	ui, mono := 1.0, 1.0
	if len(scale) == 2 && scale[0] > 0 && scale[1] > 0 {
		ui, mono = scale[0], scale[1]
	}
	s.setTextScale(float32(ui), float32(mono))
}

func (s *Session) loadFonts(specs []fontSpec) {
	for _, spec := range specs {
		faces := map[string][]int{}
		var files []string
		for _, src := range spec.Srcs {
			key := spec.Family + "\x00" + src
			if s.fonts == nil || s.fontSrcs[key] {
				continue
			}
			if s.fontSrcs == nil {
				s.fontSrcs = map[string]bool{}
			}
			s.fontSrcs[key] = true
			file, face := wire.FontFace(src)
			if _, ok := faces[file]; !ok {
				files = append(files, file)
			}
			faces[file] = append(faces[file], face)
		}
		for _, file := range files {
			s.loadFont(spec.Family, file, faces[file])
		}
	}
}

func (s *Session) loadFont(family, src string, faces []int) {
	s.fontsLoading++
	go func() {
		data, err := s.fontBytes(src)
		var files []*text.FontFile
		for _, face := range faces {
			if err != nil {
				break
			}
			var file *text.FontFile
			if file, err = text.ParseFont(data, face); err == nil {
				files = append(files, file)
			}
		}
		s.post(func() {
			s.fontsLoading--
			if err != nil {
				log.Printf("caution: font %q failed: %v", src, err)
			}
			for _, file := range files {
				s.fonts.Add(family, file)
			}
			if len(files) > 0 {
				s.ui.Remeasure()
			}
			if s.fontsLoading == 0 {
				s.release()
			}
		})
	}()
}

func (s *Session) loadEmoji() {
	data, err := s.fetch(text.EmojiSrc)
	if err == nil {
		err = text.SetEmoji(data)
	}
	s.post(func() {
		if err != nil {
			log.Printf("caution: emoji font failed: %v", err)
			return
		}
		s.fonts.Touch()
		s.ui.Remeasure()
	})
}

func (s *Session) fontBytes(src string) ([]byte, error) {
	if strings.HasPrefix(src, "data:") {
		return wire.DataURI(src)
	}
	if s.fetch == nil {
		return nil, errors.New("no fetcher configured")
	}
	return s.fetch(src)
}

func (s *Session) release() {
	if s.held == nil {
		return
	}
	s.holdTimer.Stop()
	held := s.held
	s.held = nil
	for _, m := range held {
		s.handle(m)
	}
}

func (s *Session) Event(id int, ev wire.Event, value any) { s.send(id, ev, value) }

type pendingEvent struct {
	id    int
	ev    wire.Event
	value any
	timer *time.Timer
}

func (s *Session) Debounce(id int, ev wire.Event, value any, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.pending {
		if p.id == id && p.ev == ev {
			p.value = value
			p.timer.Reset(d)
			return
		}
	}
	p := &pendingEvent{id: id, ev: ev, value: value}
	p.timer = time.AfterFunc(d, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if i := slices.Index(s.pending, p); i >= 0 {
			s.pending = slices.Delete(s.pending, i, i+1)
			s.writeLocked(p.id, p.ev, p.value)
		}
	})
	s.pending = append(s.pending, p)
}

func (s *Session) send(id int, ev wire.Event, value any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flushPendingLocked()
	return s.writeLocked(id, ev, value)
}

func (s *Session) sendWait(id int, ev wire.Event, value any) bool {
	s.mu.Lock()
	s.flushPendingLocked()
	o := s.outboxLocked()
	data := s.encodeLocked(id, ev, value)
	s.mu.Unlock()
	return o != nil && data != nil && o.putWait(data)
}

func (s *Session) flushPendingLocked() {
	for _, p := range s.pending {
		p.timer.Stop()
		s.writeLocked(p.id, p.ev, p.value)
	}
	s.pending = nil
}

func (s *Session) outboxLocked() *outbox {
	if s.conn == nil {
		return nil
	}
	if s.out == nil || s.out.conn != s.conn {
		if s.out != nil {
			s.out.stop()
		}
		s.out = newOutbox(s.conn, !s.local)
	}
	return s.out
}

func (s *Session) encodeLocked(id int, ev wire.Event, value any) []byte {
	e := clientEvent{T: wire.MsgEvent, ID: id, Ev: ev, Value: value, Seq: s.lastSeq}
	if p, ok := value.(rowPick); ok {
		e.Value, e.Row, e.Key = p.ID, &p.Row, p.Key
	}
	data, err := json.Marshal(e)
	if err != nil {
		clog.L.Warn().Err(err).Msgf("caution: event %s for node %d not sent", ev, id)
		return nil
	}
	return data
}

func (s *Session) writeLocked(id int, ev wire.Event, value any) bool {
	o := s.outboxLocked()
	if o == nil {
		return false
	}
	data := s.encodeLocked(id, ev, value)
	return data != nil && o.put(data)
}

func MenubarSpec(menus []MenuSpec) []ui.MenuSpec {
	var conv func(items []MenuItem) []ui.MenuItemSpec
	conv = func(items []MenuItem) []ui.MenuItemSpec {
		out := make([]ui.MenuItemSpec, 0, len(items))
		for _, it := range items {
			out = append(out, ui.MenuItemSpec{
				ID: it.ID, Title: it.Title, Key: it.Shortcut, Sep: it.Sep,
				Checked: it.Checked, Disabled: it.Disabled, Items: conv(it.Items),
			})
		}
		return out
	}
	out := make([]ui.MenuSpec, 0, len(menus))
	for _, app := range []bool{true, false} {
		for _, m := range menus {
			if m.App == app {
				out = append(out, ui.MenuSpec{Title: m.Title, Items: conv(m.Items)})
			}
		}
	}
	return out
}

func (s *Session) reportWindow(resumed bool) {
	s.mu.Lock()
	fs, unfocused, hidden := s.fullscreen, s.unfocused, s.hidden
	s.mu.Unlock()
	if fs || resumed {
		s.Event(0, wire.EvFullscreen, fs)
	}
	if unfocused || resumed {
		s.Event(0, wire.EvFocus, !unfocused)
	}
	if hidden || resumed {
		s.Event(0, wire.EvVisible, !hidden)
	}
	s.NoteFrame()
}

func (s *Session) NoteFullscreen(on bool) {
	s.mu.Lock()
	s.fullscreen = on
	s.mu.Unlock()
	s.Event(0, wire.EvFullscreen, on)
}

func (s *Session) NoteFocus(focused bool) {
	s.ui.SetWindowActive(focused)
	s.mu.Lock()
	changed := s.unfocused == focused
	s.unfocused = !focused
	s.mu.Unlock()
	if changed {
		s.Event(0, wire.EvFocus, focused)
	}
}

func (s *Session) NoteVisible(visible bool) {
	s.mu.Lock()
	changed := s.hidden == visible
	s.hidden = !visible
	s.mu.Unlock()
	if changed {
		s.Event(0, wire.EvVisible, visible)
	}
}

func (s *Session) NoteResize(w, h int) {
	s.resizeW, s.resizeH = w, h
	s.resizeAt = time.Now().Add(250 * time.Millisecond)
	s.hasResize = true
}

// the server measures text at the client's scale, so a dpr change must resize too
func (s *Session) NoteDPR(d float32) {
	s.mu.Lock()
	s.dpr = d
	changed := d != s.sentDPR
	s.mu.Unlock()
	if changed && s.ViewSize != nil {
		s.NoteResize(s.ViewSize())
	}
}

func (s *Session) ResizeIn() time.Duration {
	if !s.hasResize {
		return 0
	}
	return max(time.Until(s.resizeAt), time.Millisecond)
}

func (s *Session) flushResize() {
	if s.hasResize && time.Now().After(s.resizeAt) {
		s.hasResize = false
		w, h := viewport(s.resizeW, s.resizeH, s.noteBar())
		ev := map[string]any{"w": w, "h": h}
		s.mu.Lock()
		if s.dpr > 0 {
			ev["dpr"] = s.dpr
			s.sentDPR = s.dpr
		}
		s.mu.Unlock()
		s.Event(0, wire.EvResize, ev)
	}
}

func (s *Session) applyMenu(menus []MenuSpec) {
	had := s.ui.Menubar != nil
	s.setMenu(menus)
	if had != (s.ui.Menubar != nil) {
		s.noteBar()
		if s.ViewSize != nil {
			s.NoteResize(s.ViewSize())
		}
	}
}

// connect reads barH off the main thread
func (s *Session) noteBar() float32 {
	bar := float32(0)
	if s.ui.Menubar != nil {
		bar = ui.MenubarH()
	}
	s.mu.Lock()
	s.barH = bar
	s.mu.Unlock()
	return bar
}

func viewport(w, h int, bar float32) (int, int) {
	return w, max(int(float32(h)-bar), 0)
}

func (s *Session) showBanner(text string) {
	s.ui.Banner = s.pill(text)
	s.ui.Repaint(s.ui.Banner)
}

func (s *Session) notice(text string) {
	prev := s.ui.Banner
	n := s.pill(text)
	s.ui.Banner = n
	s.ui.Repaint(n)
	time.AfterFunc(4*time.Second, func() {
		s.post(func() {
			if s.ui.Banner == n {
				s.ui.Banner = prev
				s.ui.Repaint(prev)
			}
		})
	})
}

func (s *Session) pill(text string) ui.Widget {
	f := gfx.NewFont(12, gfx.FontOpts{Weight: 500})
	m := s.ui.Measure(f, text)
	const padL, dot, gap, padR = 12, 8, 8, 14
	root := ui.NewPanel()
	pill := ui.NewPanel()
	root.Add(pill)
	pill.Width = f32p(float32(math.Ceil(float64(padL + dot + gap + m.Width + padR))))
	pill.Height = f32p(30)
	pill.Anchors = &ui.Anchors{CenterX: f32p(0), Top: f32p(10)}
	pill.Bg = ui.Tok("panelAlt")
	pill.Radius = gfx.CornerRadius(15)
	pill.BorderColor = ui.Tok("edge")
	pill.DropShadow = &ui.Shadow{Blur: 14, Color: gfx.WithAlpha(gfx.Black, 0.4), Dy: 3}
	dotW := ui.NewPanel()
	pill.Add(dotW)
	dotW.Width = f32p(dot)
	dotW.Height = f32p(dot)
	dotW.Radius = gfx.CornerRadius(dot / 2)
	dotW.Bg = ui.Tok("accent")
	dotW.Anchors = &ui.Anchors{Left: f32p(padL), CenterY: f32p(0)}
	label := ui.NewLabel(text, f, ui.Tok("inkDim"))
	pill.Add(label)
	label.Anchors = &ui.Anchors{Left: f32p(padL + dot + gap), CenterY: f32p(0)}
	return root
}

func (s *Session) hideBanner() {
	if s.ui.Banner != nil {
		s.ui.Banner = nil
		s.ui.Repaint(nil)
	}
}

func (s *Session) endStart() {
	s.startDone = true
	if s.startTimer != nil {
		s.startTimer.Stop()
	}
}

func (s *Session) startLine() string {
	if s.dialErr != "" {
		return s.dialErr
	}
	if s.local {
		return "Starting…"
	}
	host := s.url
	if u, err := url.Parse(s.url); err == nil && u.Host != "" {
		host = u.Host
	}
	return "Connecting to " + host + "…"
}

func (s *Session) showStatus(text string) {
	root := ui.NewPanel()
	card := ui.NewPanel()
	root.Add(card)
	card.Anchors = &ui.Anchors{CenterX: f32p(0), CenterY: f32p(-40)}
	card.Width = f32p(560)
	card.Height = f32p(120)
	card.Bg = ui.Tok("panelAlt")
	card.BorderColor = ui.Tok("edgeSoft")
	card.Radius = gfx.CornerRadius(12)
	name := s.title
	if name == "" {
		name = "caution"
	}
	title := ui.NewLabel(name, gfx.NewFont(18, gfx.FontOpts{Weight: 600}), nil)
	title.Anchors = &ui.Anchors{Left: f32p(24), Top: f32p(24)}
	card.Add(title)
	detail := ui.NewLabel(text, gfx.NewFont(13, gfx.FontOpts{}), ui.Tok("inkDim"))
	detail.Anchors = &ui.Anchors{Left: f32p(24), Top: f32p(58)}
	detail.Selectable = true
	card.Add(detail)
	s.ui.SetRoot(root)
}

func f32p(v float32) *float32 { return &v }

func motion(m wire.Motion) ui.Motion {
	switch m {
	case wire.MotionFull:
		return ui.MotionFull
	case wire.MotionReduced:
		return ui.MotionReduced
	}
	return ui.MotionSystem
}
