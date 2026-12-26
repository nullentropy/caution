package video

import (
	"crypto/rand"
	"fmt"
	"maps"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/nullentropy/caution"
	"github.com/nullentropy/caution/internal/relay"
	_ "github.com/nullentropy/caution/internal/terminal/video"
	"github.com/nullentropy/caution/wire"
)

const proxyPath = "/caution/video/"

var kind = caution.Register(caution.Kind{
	Type: wire.Video,
	Props: []string{
		wire.PropSrc, wire.PropHeaders, wire.PropProxy, wire.PropPoster, wire.PropPlaying, wire.PropMuted,
		wire.PropVolume, wire.PropLoop, wire.PropFit, wire.PropRadius, wire.PropControls, wire.PropStart,
	},
	Events: []wire.Event{wire.EvReady, wire.EvTime, wire.EvEnded, wire.EvError, wire.EvPlaying, wire.EvMuted},
	Owned:  []string{wire.PropPlaying, wire.PropMuted},
	Gated:  map[string]string{wire.PropHeaders: wire.CapVideoHeaders},
	Cap:    wire.CapVideo,
})

func init() { http.HandleFunc(proxyPath, serveProxy) }

type Node struct {
	caution.Custom[*Node]
	src            string
	headers        map[string]string
	pass           *pass
	playing, muted bool
	onPlaying      func(playing bool)
}

func New(src string) *Node {
	n := &Node{}
	n.Init(kind, n)
	n.On(wire.EvPlaying, func(v any) {
		n.playing, _ = v.(bool)
		n.Echo(wire.PropPlaying, n.playing)
		if n.onPlaying != nil {
			n.onPlaying(n.playing)
		}
	})
	n.On(wire.EvMuted, func(v any) {
		n.muted, _ = v.(bool)
		n.Echo(wire.PropMuted, n.muted)
	})
	return n.SetSrc(src)
}

func (n *Node) SetSrc(src string) *Node {
	n.src = src
	n.route()
	return n.SetProp(wire.PropSrc, src)
}

func (n *Node) Header(key, value string) *Node {
	if n.headers == nil {
		n.headers = map[string]string{}
	}
	if value == "" {
		delete(n.headers, key)
	} else {
		n.headers[key] = value
	}
	n.route()
	return n.SetProp(wire.PropHeaders, maps.Clone(n.headers))
}

func (n *Node) Poster(src string) *Node { return n.SetProp(wire.PropPoster, src) }

func (n *Node) Play() *Node {
	n.playing = true
	return n.SetProp(wire.PropPlaying, true)
}

func (n *Node) Pause() *Node {
	n.playing = false
	return n.SetProp(wire.PropPlaying, false)
}

func (n *Node) Playing() bool { return n.playing }

func (n *Node) Seek(seconds float64) *Node {
	if !n.Command(wire.CmdSeek, strconv.FormatFloat(seconds, 'f', -1, 64)) {
		n.SetProp(wire.PropStart, seconds)
	}
	return n
}

func (n *Node) Mute(on ...bool) *Node {
	n.muted = flag(on)
	return n.SetProp(wire.PropMuted, n.muted)
}

func (n *Node) Muted() bool { return n.muted }

func (n *Node) Volume(v float64) *Node { return n.SetProp(wire.PropVolume, min(max(v, 0), 1)) }

func (n *Node) Loop(on ...bool) *Node { return n.SetProp(wire.PropLoop, flag(on)) }

func (n *Node) Controls(on ...bool) *Node { return n.SetProp(wire.PropControls, flag(on)) }

func (n *Node) Radius(r float64) *Node { return n.SetProp(wire.PropRadius, r) }

func (n *Node) Fit(mode caution.Fit) *Node {
	if mode != caution.FitContain && mode != caution.FitCover && mode != caution.FitFill {
		panic(fmt.Sprintf("caution: fit %q is not one of %q", mode, []caution.Fit{caution.FitContain, caution.FitCover, caution.FitFill}))
	}
	return n.SetProp(wire.PropFit, string(mode))
}

func (n *Node) OnReady(fn func(duration float64, width, height int)) *Node {
	return n.On(wire.EvReady, func(v any) {
		m, _ := v.(map[string]any)
		d, _ := m["duration"].(float64)
		w, _ := m["width"].(float64)
		h, _ := m["height"].(float64)
		fn(d, int(w), int(h))
	})
}

func (n *Node) OnTime(fn func(seconds float64)) *Node {
	return n.On(wire.EvTime, func(v any) {
		t, _ := v.(float64)
		fn(t)
	})
}

func (n *Node) OnEnded(fn func()) *Node { return n.On(wire.EvEnded, func(any) { fn() }) }

func (n *Node) OnError(fn func(msg string)) *Node {
	return n.On(wire.EvError, func(v any) {
		s, _ := v.(string)
		fn(s)
	})
}

func (n *Node) OnPlaying(fn func(playing bool)) *Node {
	n.onPlaying = fn
	return n
}

func flag(on []bool) bool { return len(on) == 0 || on[0] }

type pass struct{ token string }

type source struct {
	src     string
	headers map[string]string
}

var passes = struct {
	sync.Mutex
	routes map[string]source
}{routes: map[string]source{}}

func (n *Node) route() {
	abs := strings.HasPrefix(n.src, "http://") || strings.HasPrefix(n.src, "https://")
	if !abs && n.pass == nil {
		return
	}
	if n.pass == nil {
		n.pass = &pass{}
		runtime.AddCleanup(n, drop, n.pass)
	}
	drop(n.pass)
	path := ""
	if abs {
		n.pass.token = rand.Text()
		path = proxyPath + n.pass.token
		passes.Lock()
		passes.routes[n.pass.token] = source{n.src, maps.Clone(n.headers)}
		passes.Unlock()
	}
	n.SetProp(wire.PropProxy, path)
}

func drop(p *pass) {
	passes.Lock()
	delete(passes.routes, p.token)
	passes.Unlock()
}

func serveProxy(w http.ResponseWriter, r *http.Request) {
	passes.Lock()
	s, ok := passes.routes[strings.TrimPrefix(r.URL.Path, proxyPath)]
	passes.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	relay.Relay(w, r, http.DefaultClient, s.src, s.headers)
}
