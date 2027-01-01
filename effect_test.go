package caution

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

const glowFrag = `vec4 effect(vec2 uv) { return src(uv) + blurred(uv) * u_glow; }`

func TestEffectReachesClient(t *testing.T) {
	p := Panel().Effect(FX{Frag: glowFrag, Bleed: 12, Blur: 6, Uniforms: map[string]float64{"u_glow": 1}})
	var ses *Session
	srv := httptest.NewServer(wsHandler(func(s *Session) Node { ses = s; return p }, Options{}))
	t.Cleanup(srv.Close)
	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run { return &text.Run{} }
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal(what)
			}
			c.Pump()
		}
	}
	until("the client never mounted", func() bool { return u.Root != nil })
	fx := u.Root.Base().Effect
	if fx == nil || fx.Bleed != 12 || fx.Blur != 6 || fx.Uniforms["u_glow"] != 1 {
		t.Fatalf("mounted effect = %+v; want bleed 12, blur 6, u_glow 1", fx)
	}
	ses.Update(func() {
		p.SetEffectUniform("u_glow", 0.5)
		ses.SetEffect(FX{Frag: glowFrag, Blur: 3})
	})
	until("the uniform patch and window effect never arrived", func() bool {
		return u.Root.Base().Effect.Uniforms["u_glow"] == 0.5 && u.Effect != nil
	})
	if u.Effect.Blur != 3 || u.Root.Base().Effect.Frag != glowFrag {
		t.Fatalf("window effect %+v, node effect %+v", u.Effect, u.Root.Base().Effect)
	}
	ses.Update(func() {
		ses.SetEffect(FX{Frag: glowFrag, Blur: 3, Uniforms: map[string]float64{"u_glow": 1, "u_scan": 1}})
		ses.SetEffectUniform("u_glow", 2)
		ses.SetEffectUniform("u_scan", 0.25)
	})
	until("the window effect uniforms never arrived", func() bool {
		return u.Effect.Uniforms["u_glow"] == 2 && u.Effect.Uniforms["u_scan"] == 0.25
	})
	if u.Effect.Blur != 3 || u.Effect.Frag != glowFrag {
		t.Fatalf("a window uniform patch changed the rest of the effect: %+v", u.Effect)
	}
	ses.Update(func() { ses.SetEffect(FX{}) })
	until("clearing the window effect never arrived", func() bool { return u.Effect == nil })
}

func TestEffectWithoutCap(t *testing.T) {
	var buf syncBuffer
	old := clog.L
	clog.L = zerolog.New(&buf)
	t.Cleanup(func() { clog.L = old })
	ready := make(chan *Session, 1)
	p := Panel().Effect(FX{Frag: glowFrag, Uniforms: map[string]float64{"u_glow": 1}})
	tc := dialSession(t, func(s *Session) Node { ready <- s; return p })
	tc.read()
	s := <-ready
	s.Update(func() {
		s.SetEffect(FX{Frag: glowFrag})
		s.SetEffectUniform("u_glow", 0.7)
		p.SetEffectUniform("u_glow", 0.5)
	})
	_ = tc.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := tc.c.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	msg := string(raw)
	if strings.Contains(msg, `"effectUniforms"`) || strings.Contains(msg, `"op":"effect"`) {
		t.Fatalf("a client without the effect cap got the new wire forms: %s", msg)
	}
	if !strings.Contains(msg, `"u_glow":0.5`) || !strings.Contains(msg, `"frag"`) {
		t.Fatalf("the uniform did not travel as a whole effect: %s", msg)
	}
	if !strings.Contains(buf.String(), "draws unfiltered") {
		t.Fatalf("no warning that the blurred() effect draws unfiltered on this client:\n%s", buf.String())
	}
}

func TestBackdropWithoutCap(t *testing.T) {
	var buf syncBuffer
	old := clog.L
	clog.L = zerolog.New(&buf)
	t.Cleanup(func() { clog.L = old })
	tc := dialSession(t, func(s *Session) Node { return Panel().BackdropBlur(12).Kids(Panel().BackdropBlur(4)) })
	msg := fmt.Sprint(tc.read())
	if !strings.Contains(msg, "backdropBlur:12") {
		t.Fatalf("the prop didn't travel: %s", msg)
	}
	if n := strings.Count(buf.String(), "draws unblurred"); n != 1 {
		t.Fatalf("got %d warnings that BackdropBlur draws unblurred, want 1:\n%s", n, buf.String())
	}
}
