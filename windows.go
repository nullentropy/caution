package caution

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type WindowOptions struct {
	Title      string
	X, Y, W, H int
}

type Window struct {
	sess     *Session
	opener   *Session
	token    string
	mount    MountFunc
	frame    [4]int
	frameAsk bool
	onClose  func()
	onFrame  func(x, y, w, h int)
	lost     int
}

var ErrNoWindows = errors.New("caution: the client cannot open windows")

var pendingWindows sync.Map

func (s *Session) OpenWindow(o WindowOptions, mount MountFunc) (*Window, error) {
	if !s.caps.has(wire.CapWindows) {
		return nil, ErrNoWindows
	}
	if s.ended || s.conn == nil {
		return nil, ErrDisconnected
	}
	h := s.loop()
	instance := tokenInstance(s.token)
	c := &Session{
		sid:           int(sessionCounter.Add(1)),
		token:         newToken(instance),
		host:          h,
		conns:         h.conns,
		nodes:         map[int]*Base{},
		done:          make(chan struct{}),
		closing:       make(chan struct{}),
		grace:         s.grace,
		maxDropBytes:  s.maxDropBytes,
		identity:      s.identity,
		req:           s.req,
		vw:            s.vw,
		vh:            s.vh,
		dpr:           s.dpr,
		title:         o.Title,
		theme:         maps.Clone(s.theme),
		metrics:       maps.Clone(s.metrics),
		motion:        s.motion,
		zoom:          s.zoom,
		textUI:        s.textUI,
		textMono:      s.textMono,
		fontUI:        s.fontUI,
		fontMono:      s.fontMono,
		fontFallback:  slices.Clone(s.fontFallback),
		scheme:        s.scheme,
		reducedMotion: s.reducedMotion,
	}
	for _, f := range s.fonts {
		c.fonts = append(c.fonts, fontFamily{Family: f.Family, Srcs: slices.Clone(f.Srcs)})
	}
	w := &Window{sess: c, opener: s, token: newToken(instance), mount: mount, frame: [4]int{o.X, o.Y, o.W, o.H}}
	c.win = w
	s.windows = append(s.windows, w)
	h.group = append(h.group, c)
	registry.Store(c.token, c)
	pendingWindows.Store(w.token, w)
	s.ops = append(s.ops, openWindowOp{Op: wire.OpOpenWindow, Token: w.token, Title: o.Title, Frame: w.frame})
	w.expire()
	return w, nil
}

func (w *Window) Session() *Session               { return w.sess }
func (w *Window) Close()                          { w.sess.Close() }
func (w *Window) OnClose(fn func())               { w.onClose = fn }
func (w *Window) OnFrame(fn func(x, y, w, h int)) { w.onFrame = fn }
func (w *Window) Frame() (x, y, width, height int) {
	return w.frame[0], w.frame[1], w.frame[2], w.frame[3]
}

func (w *Window) SetFrame(x, y, width, height int) {
	w.frame = [4]int{x, y, width, height}
	c := w.sess
	if c.mounted && c.conn != nil {
		c.ops = append(c.ops, frameOp{Op: wire.OpFrame, Frame: w.frame})
		return
	}
	w.frameAsk = true
}

func (w *Window) noteFrame(v map[string]any) {
	f := [4]int{toInt(v["x"]), toInt(v["y"]), toInt(v["w"]), toInt(v["h"])}
	if f == w.frame {
		return
	}
	w.frame = f
	if w.onFrame != nil {
		w.onFrame(f[0], f[1], f[2], f[3])
	}
}

func claimWindow(token string, identity any, a adoptedConn) bool {
	v, ok := pendingWindows.LoadAndDelete(token)
	if !ok {
		return false
	}
	w := v.(*Window)
	c := w.sess
	if !reflect.DeepEqual(c.identity, identity) {
		clog.L.Info().Msgf("caution: session %d window denied - identity mismatch", w.opener.sid)
		c.Update(w.end)
		return false
	}
	a.sess = c
	select {
	case c.conns <- a:
		return true
	case <-c.done:
		return false
	}
}

func (s *Session) openWith(a adoptedConn) {
	s.caps, s.req = a.caps, a.req
	if a.vw > 0 {
		s.vw, s.vh = a.vw, a.vh
	}
	if a.dpr > 0 {
		s.dpr = a.dpr
	}
	if a.system != nil {
		s.noteSystem(a.system)
	}
	clog.L.Info().Msgf("caution: session %d connected as a window of session %d", s.sid, s.win.opener.sid)
	s.start(s.win.mount, a.conn)
}

func (w *Window) expire() {
	w.lost++
	n, c := w.lost, w.sess
	time.AfterFunc(c.grace, func() {
		c.Update(func() {
			if w.lost == n && c.conn == nil {
				w.end()
			}
		})
	})
}

func (w *Window) end() {
	c := w.sess
	if c.ended {
		return
	}
	c.closeWindows()
	if c.conn != nil {
		c.window(wire.WindowQuit)
		c.flush()
		_ = c.conn.Close()
		c.conn = nil
	}
	c.ended = true
	c.dropPending()
	pendingWindows.Delete(w.token)
	registry.Delete(c.token)
	close(c.done)
	o, h := w.opener, c.host
	o.windows = slices.DeleteFunc(o.windows, func(x *Window) bool { return x == w })
	h.group = slices.DeleteFunc(h.group, func(x *Session) bool { return x == c })
	clog.L.Info().Msgf("caution: session %d closed", c.sid)
	if w.onClose != nil {
		o.safely("window close handler", w.onClose)
	}
}

func (s *Session) closeWindows() {
	for len(s.windows) > 0 {
		s.windows[len(s.windows)-1].end()
	}
}

func (s *Session) windowClosed(token string) {
	for _, w := range s.windows {
		if w.token == token {
			w.end()
			return
		}
	}
}
