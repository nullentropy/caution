package caution

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type Options struct {
	Authorize       func(r *http.Request) (any, error)
	AllowedOrigins  []string
	TLSCert, TLSKey string
	Instance        string
	ResumeGrace     time.Duration
	MaxDropBytes    int64
}

type clientCaps struct {
	clear, arrays, menuRow, clock bool
	names                         map[string]bool
}

func (c clientCaps) has(name string) bool { return c.names[name] }

func queryCaps(r *http.Request) clientCaps {
	c := clientCaps{names: map[string]bool{}}
	for name := range strings.SplitSeq(r.URL.Query().Get("caps"), ",") {
		c.names[name] = true
		switch name {
		case wire.CapClear:
			c.clear = true
		case wire.CapArrays:
			c.arrays = true
		case wire.CapMenuRow:
			c.menuRow = true
		case wire.CapClock:
			c.clock = true
		}
	}
	return c
}

type adoptedConn struct {
	conn   *websocket.Conn
	vw, vh float64
	dpr    float64
	seq    int
	system map[string]any
	caps   clientCaps
	why    string
	sess   *Session
	req    *http.Request
}

type clientMsg struct {
	T     wire.Msg   `json:"t"`
	ID    int        `json:"id"`
	Ev    wire.Event `json:"ev"`
	Value any        `json:"value"`
	Seq   int        `json:"seq"`
	Err   string     `json:"err"`
	Row   *int       `json:"row"`
	Key   string     `json:"key"`
	from  *websocket.Conn
	to    *Session
}

var (
	sessionCounter atomic.Int64
	registry       sync.Map
)

func newToken(instance string) string {
	if instance == "" {
		return randToken()
	}
	return instance + "." + randToken()
}

func ResumeInstance(r *http.Request) string {
	q := r.URL.Query()
	token := q.Get("resume")
	if token == "" {
		token = q.Get("window")
	}
	return tokenInstance(token)
}

func tokenInstance(token string) string {
	instance, _, ok := strings.Cut(token, ".")
	if !ok {
		return ""
	}
	return instance
}

func randToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func Serve(addr string, mount MountFunc) error {
	return ServeOpts(addr, mount, Options{})
}

func ServeListener(l net.Listener, mount MountFunc, opts Options) error {
	return http.Serve(l, defaultHandler(mount, opts))
}

func ServeOpts(addr string, mount MountFunc, opts Options) error {
	h := defaultHandler(mount, opts)
	if path, ok := strings.CutPrefix(addr, "unix:"); ok {
		if opts.TLSCert != "" || opts.TLSKey != "" {
			return errors.New("caution: TLS over a unix socket is unsupported (the filesystem is the access control)")
		}
		// a stale socket file from a previous run blocks Listen
		_ = os.Remove(path)
		l, err := net.Listen("unix", path)
		if err != nil {
			return err
		}
		clog.L.Info().Msgf("caution: listening on unix socket %s", path)
		return http.Serve(l, h)
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	secure := opts.TLSCert != "" && opts.TLSKey != ""
	clog.L.Info().Msgf("caution: listening on %s, open %s", l.Addr(), pageURL(l.Addr(), secure))
	if secure {
		return http.ServeTLS(l, h, opts.TLSCert, opts.TLSKey)
	}
	return http.Serve(l, h)
}

func pageURL(a net.Addr, secure bool) string {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	host, port, err := net.SplitHostPort(a.String())
	if err != nil {
		return scheme + "://" + a.String() + "/"
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/"
}

func wsHandler(mount MountFunc, opts Options) http.HandlerFunc {
	up := websocket.Upgrader{CheckOrigin: originChecker(opts.AllowedOrigins)}
	deflating := up
	deflating.EnableCompression = true
	return func(w http.ResponseWriter, r *http.Request) {
		grace := opts.ResumeGrace
		if grace == 0 {
			grace = 60 * time.Second
		}
		maxDrop := opts.MaxDropBytes
		if maxDrop == 0 {
			maxDrop = defaultMaxDropBytes
		}
		var identity any
		if opts.Authorize != nil {
			id, err := opts.Authorize(r)
			if err != nil {
				clog.L.Info().Msgf("caution: connection rejected (%s): %v", r.RemoteAddr, err)
				deny(w, r, up)
				return
			}
			identity = id
		}
		upgrader := &deflating
		if sameMachine(r) {
			upgrader = &up
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			clog.L.Info().Msgf("caution: upgrade failed: %v", err)
			return
		}
		conn.SetCompressionLevel(6)
		vw := queryFloat(r, "vw")
		vh := queryFloat(r, "vh")
		dpr := queryFloat(r, "dpr")
		system := querySystem(r)
		caps := queryCaps(r)
		why := r.URL.Query().Get("why")
		a := adoptedConn{conn: conn, vw: vw, vh: vh, dpr: dpr, seq: -1, system: system, caps: caps, why: why, req: r}
		if tryResume(r, identity, a) {
			return
		}
		if token := r.URL.Query().Get("window"); token != "" {
			if !claimWindow(token, identity, a) {
				refuse(conn)
			}
			return
		}
		s := &Session{
			sid:          int(sessionCounter.Add(1)),
			token:        newToken(opts.Instance),
			conns:        make(chan adoptedConn, 1),
			nodes:        map[int]*Base{},
			wake:         make(chan struct{}, 1),
			done:         make(chan struct{}),
			closing:      make(chan struct{}),
			grace:        grace,
			maxDropBytes: maxDrop,
			vw:           vw,
			vh:           vh,
			dpr:          dpr,
			identity:     identity,
			req:          r,
			caps:         caps,
		}
		if system != nil {
			s.noteSystem(system)
		}
		registry.Store(s.token, s)
		clog.L.Info().Msgf("caution: session %d connected (%s)", s.sid, r.RemoteAddr)
		if why != "" {
			clog.L.Warn().Msgf("caution: session %d replaces one the client gave up on: %.200q", s.sid, why)
		}
		go s.run(mount, conn)
	}
}

// a browser can't see the status of a failed upgrade
func deny(w http.ResponseWriter, r *http.Request, up websocket.Upgrader) {
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	refuse(conn)
}

func refuse(conn *websocket.Conn) {
	_ = conn.WriteJSON(map[string]any{"t": wire.MsgDenied})
	_ = conn.Close()
}

func tryResume(r *http.Request, identity any, a adoptedConn) bool {
	v, ok := registry.Load(r.URL.Query().Get("resume"))
	if !ok {
		return false
	}
	s := v.(*Session)
	if !reflect.DeepEqual(s.identity, identity) {
		clog.L.Info().Msgf("caution: session %d resume denied - identity mismatch", s.sid)
		return false
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("seq")); err == nil {
		a.seq = n
	}
	a.sess = s
	select {
	case s.conns <- a:
		return true
	case <-s.done:
		return false
	}
}

func originChecker(allowed []string) func(*http.Request) bool {
	if len(allowed) == 0 {
		return nil
	}
	set := map[string]bool{}
	for _, a := range allowed {
		if a == "*" {
			return func(*http.Request) bool { return true }
		}
		set[a] = true
	}
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		return origin == "" || set[origin]
	}
}

var writeTimeout = 10 * time.Second

const maxClientMsg = 1 << 20

func readClientMsg(c *websocket.Conn, m *clientMsg) error {
	_, r, err := c.NextReader()
	if err != nil {
		return err
	}
	limited := io.LimitedReader{R: r, N: maxClientMsg + 1}
	err = json.NewDecoder(&limited).Decode(m)
	switch {
	case limited.N <= 0:
		return websocket.ErrReadLimit
	case err == io.EOF:
		return io.ErrUnexpectedEOF
	}
	return err
}

func writeJSON(c *websocket.Conn, v any) error {
	msg, err := json.Marshal(v)
	if err != nil {
		_ = c.Close()
		return err
	}
	return send(c, msg)
}

func send(c *websocket.Conn, msg []byte) error {
	if n := c.RemoteAddr().Network(); n != "pipe" && n != "unix" {
		_ = c.SetWriteDeadline(time.Now().Add(writeTimeout))
	}
	c.EnableWriteCompression(len(msg) >= wire.DeflateFrom)
	err := c.WriteMessage(websocket.TextMessage, msg)
	if err != nil {
		_ = c.Close()
	}
	return err
}

func sameMachine(r *http.Request) bool {
	for _, h := range [...]string{"Forwarded", "X-Forwarded-For", "X-Real-Ip", "Via"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func querySystem(r *http.Request) map[string]any {
	q := r.URL.Query()
	if !q.Has("scheme") {
		return nil
	}
	return map[string]any{"rm": q.Get("rm") == "1", "scheme": q.Get("scheme")}
}

func queryFloat(r *http.Request, key string) float64 {
	f, _ := strconv.ParseFloat(r.URL.Query().Get(key), 64)
	return f
}
