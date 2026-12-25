package cautiontest

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nullentropy/caution"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type Options struct {
	W, H  int
	Serve caution.Options
}

type Window struct {
	t      testing.TB
	ui     *ui.UI
	client *proto.Session
	wake   chan struct{}
	w, h   float32
}

const (
	wait  = 5 * time.Second
	quiet = 20 * time.Millisecond
)

func Open(t testing.TB, mount caution.MountFunc, o Options) *Window {
	t.Helper()
	if o.W <= 0 || o.H <= 0 {
		o.W, o.H = 1200, 800
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go caution.ServeListener(l, mount, o.Serve)
	fonts := text.NewRegistry()
	shaper := text.NewShaper(fonts)
	w := &Window{t: t, ui: ui.New(), wake: make(chan struct{}, 1), w: float32(o.W), h: float32(o.H)}
	w.ui.Measure = func(f gfx.Font, s string) *text.Run { return shaper.Shape(f, 1, s) }
	w.client = proto.NewSession(w.ui, proto.Config{
		URL:      "ws://" + l.Addr().String() + "/ws",
		Local:    true,
		DPR:      1,
		Fonts:    fonts,
		ViewSize: func() (int, int) { return o.W, o.H },
		Wake: func() {
			select {
			case w.wake <- struct{}{}:
			default:
			}
		},
	})
	t.Cleanup(func() {
		w.client.Close()
		l.Close()
	})
	w.until(func() bool { return w.ui.Root != nil }, func() string { return "the app never mounted" })
	w.Settle()
	return w
}

func (w *Window) Click(label string) {
	w.t.Helper()
	var hits []spot
	w.until(func() bool {
		hits = w.match(label, true)
		return len(hits) > 0
	}, func() string { return fmt.Sprintf("nothing on screen shows %q; it shows %q", label, w.Texts()) })
	if len(hits) > 1 {
		w.t.Fatalf("%d things on screen show %q", len(hits), label)
	}
	at := hits[0].at
	x, y := at.X+at.W/2, at.Y+at.H/2
	top := w.ui.Root
	if w.ui.Overlay != nil {
		top = w.ui.Overlay
	}
	if hit := top.HitTest(x, y); hit == nil {
		w.t.Fatalf("%q takes no clicks", label)
	} else if !within(hit, hits[0].w) && !within(hits[0].w, hit) {
		w.t.Fatalf("a click on %q would land on a %T", label, hit)
	}
	w.ui.PointerMove(x, y)
	w.ui.PointerDown(x, y)
	w.ui.PointerUp(x, y)
	w.Settle()
}

func (w *Window) Type(s string) {
	w.client.Pump()
	for _, r := range s {
		if r == '\n' {
			w.ui.KeyDown(ui.Key{Name: "Enter"})
			continue
		}
		w.ui.CharInput(r)
	}
	w.Settle()
}

func (w *Window) Key(combo string) {
	w.t.Helper()
	name, err := wire.Combo(combo)
	if err != nil {
		w.t.Fatal(err)
	}
	var k ui.Key
	for _, m := range []struct {
		prefix string
		on     *bool
	}{{"cmd+", &k.Meta}, {"ctrl+", &k.Ctrl}, {"alt+", &k.Alt}, {"shift+", &k.Shift}} {
		if rest, ok := strings.CutPrefix(name, m.prefix); ok {
			name, *m.on = rest, true
		}
	}
	w.client.Pump()
	if r, n := utf8.DecodeRuneInString(name); n == len(name) && !k.Meta && !k.Ctrl && !k.Alt {
		if k.Shift {
			r = []rune(strings.ToUpper(string(r)))[0]
		}
		w.ui.CharInput(r)
	} else {
		k.Name = keyName(name)
		w.ui.KeyDown(k)
	}
	w.Settle()
}

func (w *Window) Shows(text string) {
	w.t.Helper()
	w.until(func() bool { return len(w.match(text, false)) > 0 },
		func() string { return fmt.Sprintf("nothing on screen shows %q; it shows %q", text, w.Texts()) })
}

func (w *Window) Gone(text string) {
	w.t.Helper()
	w.until(func() bool { return len(w.match(text, false)) == 0 },
		func() string { return fmt.Sprintf("the screen still shows %q", text) })
}

func (w *Window) Texts() []string {
	var out []string
	for _, s := range w.spots() {
		out = append(out, s.text)
	}
	return out
}

type spot struct {
	text  string
	cells []string
	at    gfx.Rect
	w     ui.Widget
}

func (w *Window) spots() []spot {
	var out []spot
	for _, n := range w.ui.OnScreen(w.w, w.h) {
		if n.Role != ui.RoleGrid && n.Label != "" {
			out = append(out, spot{text: n.Label, at: n.Bounds, w: n.Widget})
		}
		if n.Value != "" && n.Value != n.Label {
			out = append(out, spot{text: n.Value, at: n.Bounds, w: n.Widget})
		}
		for _, r := range n.Rows {
			out = append(out, spot{text: r.Label, cells: strings.Split(r.Label, " · "), at: r.Bounds, w: n.Widget})
		}
	}
	return out
}

func (w *Window) match(text string, exact bool) []spot {
	var out []spot
	for _, s := range w.spots() {
		if exact && (s.text == text || slices.Contains(s.cells, text)) || !exact && strings.Contains(s.text, text) {
			out = append(out, s)
		}
	}
	return out
}

func (w *Window) Wait() {
	w.t.Helper()
	select {
	case <-w.wake:
	case <-time.After(wait):
		w.t.Fatal("the server sent nothing")
	}
}

func (w *Window) Pump()  { w.client.Pump() }
func (w *Window) Frame() { w.ui.BuildFrame(&gfx.DisplayList{}, w.w, w.h) }

func (w *Window) until(ok func() bool, why func() string) {
	w.t.Helper()
	deadline := time.Now().Add(wait)
	for {
		w.client.Pump()
		w.Frame()
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			w.t.Fatal(why())
		}
		select {
		case <-w.wake:
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (w *Window) Settle() {
	for end := time.Now().Add(wait / 10); time.Now().Before(end); {
		select {
		case <-w.wake:
			w.client.Pump()
			continue
		case <-time.After(quiet):
		}
		break
	}
	w.client.Pump()
	w.Frame()
}

func within(w, anc ui.Widget) bool {
	for ; w != nil; w = w.Base().Parent {
		if w == anc {
			return true
		}
	}
	return false
}

var keyNames = map[string]string{
	"enter": "Enter", "escape": "Escape", "tab": "Tab", "space": " ", "backspace": "Backspace",
	"delete": "Delete", "insert": "Insert", "left": "Left", "right": "Right", "up": "Up", "down": "Down",
	"home": "Home", "end": "End", "pageup": "PageUp", "pagedown": "PageDown",
}

func keyName(name string) string {
	if n, ok := keyNames[name]; ok {
		return n
	}
	if len(name) > 1 && name[0] == 'f' && strings.Trim(name[1:], "0123456789") == "" {
		return "F" + name[1:]
	}
	return name
}
