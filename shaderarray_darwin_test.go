package caution

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/metal"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/render"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

const arrayFrag = `
vec4 effect(vec2 uv) {
  int col = int(uv.x * 4.0);
  float v = col == 0 ? K(0) : col == 1 ? K(1500) : col == 2 ? K(2999) : K(3000) + K(-1);
  return vec4(v, K_n / 3000.0, S(1) == -0.0025 ? 1.0 : 0.0, 1.0);
}`

func TestShaderArray(t *testing.T) {
	dev, err := metal.New(nil)
	if err != nil {
		t.Skip("no Metal device:", err)
	}
	ramp := make([]float32, 3000)
	for i := range ramp {
		ramp[i] = float32(i) / 3000
	}
	var ses *Session
	sh := Shader(FX{Frag: arrayFrag, Arrays: map[string][]float32{"K": ramp, "S": {7, -0.0025}}}).Frame(0, 0, 64, 16)
	srv := httptest.NewServer(wsHandler(func(s *Session) Node { ses = s; return Panel().Kids(sh) }, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run { return &text.Run{} }
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	r, err := render.New(dev)
	if err != nil {
		t.Fatal(err)
	}
	target, err := dev.NewTexture(64, 16, gpu.Nearest, gpu.RGBA8)
	if err != nil {
		t.Fatal(err)
	}
	columns := func() [4][3]byte {
		c.Pump()
		dl := &gfx.DisplayList{}
		u.BuildFrame(dl, 64, 16)
		r.Render(dl, gfx.Black, render.Frame{ViewW: 64, ViewH: 16, DevW: 64, DevH: 16, Target: target})
		pix, err := dev.ReadPixels(target)
		if err != nil {
			t.Fatal(err)
		}
		var out [4][3]byte
		for i := range out {
			at := (8*64 + 8 + 16*i) * 4
			out[i] = [3]byte(pix[at : at+3])
		}
		return out
	}
	await := func(what string, want [4][3]byte) {
		t.Helper()
		var got [4][3]byte
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if got = columns(); got == want {
				return
			}
		}
		t.Fatalf("%s: the shader drew %v; want %v", what, got, want)
	}
	await("K(0), K(1500), K(2999) and an index past the end", [4][3]byte{{0, 255, 255}, {128, 255, 255}, {255, 255, 255}, {0, 255, 255}})

	ses.Update(func() { sh.SetArray("K", []float32{1, 1, 1}) })
	await("after K shrinks to 3 values", [4][3]byte{{255, 0, 255}, {0, 0, 255}, {0, 0, 255}, {0, 0, 255}})

	ses.Update(func() { sh.SetArray("S", []float32{7, 2}) })
	await("after S changes", [4][3]byte{{255, 0, 0}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0}})
}
