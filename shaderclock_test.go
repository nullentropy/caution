package caution

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu/gputest"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

func TestShaderClock(t *testing.T) {
	sh := Shader(FX{Frag: `vec4 effect(vec2 uv) { return vec4(fract(u_clock)); }`, Animate: true,
		Uniforms: map[string]float64{URate: 2}}).Frame(0, 0, 64, 16)
	var ses *Session
	srv := httptest.NewServer(wsHandler(func(s *Session) Node { ses = s; return Panel().Kids(sh) }, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run { return &text.Run{} }
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	r, err := render.New(gputest.New())
	if err != nil {
		t.Fatal(err)
	}
	now := float32(0)
	draw := func() {
		c.Pump()
		dl := &gfx.DisplayList{}
		u.BuildFrame(dl, 64, 16)
		now += 0.05
		r.Render(dl, gfx.Black, render.Frame{ViewW: 64, ViewH: 16, DevW: 64, DevH: 16, Time: now})
	}
	for deadline := time.Now().Add(5 * time.Second); u.Root == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the client never mounted")
		}
		draw()
	}
	got := make(chan float64, 2)
	read := func(what string) float64 {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			c.Pump()
			select {
			case v := <-got:
				return v
			default:
			}
		}
		t.Fatalf("%s: the client never answered", what)
		return 0
	}
	ses.Update(func() {
		sh.SetClock(40)
		sh.Clock(func(v float64) { got <- v })
		sh.Clock(func(v float64) { got <- v })
	})
	for range 2 {
		if v := read("clock right after SetClock(40)"); v != 40 {
			t.Fatalf("clock right after SetClock(40) = %v; want 40", v)
		}
	}
	for range 10 {
		draw()
	}
	ses.Update(func() { sh.Clock(func(v float64) { got <- v }) })
	if v := read("clock after ten 50 ms frames at rate 2"); v < 40.99 || v > 41.01 {
		t.Fatalf("clock after ten 50 ms frames at rate 2 = %v; want 41", v)
	}
}
