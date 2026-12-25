package caution

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

func TestHidden(t *testing.T) {
	a, b, c, d := Label("a"), TextField(""), Label("c"), Label("d")
	b.Hidden(true)
	col := VStack().Kids(a, b, c)
	var ses *Session
	srv := httptest.NewServer(wsHandler(func(s *Session) Node { ses = s; return col }, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		return &text.Run{Glyphs: make([]text.Placed, len(s)), Width: float32(len(s)) * 7, Ascent: 10, Descent: 3}
	}
	cl := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	shown := func() string {
		cl.Pump()
		u.BuildFrame(&gfx.DisplayList{}, 400, 300)
		u.NoteTick()
		if u.Root == nil {
			return ""
		}
		names := map[int]string{a.id: "a", b.id: "b", c.id: "c", d.id: "d"}
		var out []string
		y := float32(-1)
		for _, k := range u.Root.Base().Kids {
			kb := k.Base()
			name := names[kb.ID]
			if y >= 0 && kb.Bounds.Y != y+ui.NewVStack().Spacing {
				name += "(gap)"
			}
			y = kb.Bounds.Y + kb.Bounds.H
			out = append(out, name)
		}
		return strings.Join(out, " ")
	}
	await := func(what, want string) {
		t.Helper()
		got := ""
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if got = shown(); got == want {
				return
			}
		}
		t.Fatalf("%s: the client shows %q; want %q", what, got, want)
	}
	await("mounted with b hidden", "a c")

	ses.Update(func() { col.Insert(2, d) })
	await("d inserted after the hidden b", "a d c")
	ses.Update(func() { b.Hidden(false) })
	await("b shown", "a b d c")

	field := u.Root.Base().Kids[1].(*ui.TextField)
	u.FocusWidget(field)
	u.CharInput('x')
	ses.Update(func() { b.Hidden(true) })
	await("b hidden again", "a d c")
	if st, ok := u.FocusedText(); ok {
		t.Fatalf("the hidden field still has the keyboard focus: %+v", st)
	}
	ses.Update(func() {
		a.Remove()
		b.Hidden(false)
	})
	await("a removed, then b shown", "b d c")
	if got := u.Root.Base().Kids[0]; got != ui.Widget(field) || field.Value != "x" {
		t.Fatalf("after hiding and showing, the field is %p with text %q; want the same widget %p with the typed x", got, field.Value, field)
	}
}
