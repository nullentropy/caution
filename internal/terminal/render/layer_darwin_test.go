package render

import (
	"bytes"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/metal"
)

type layerShot struct {
	glow, slide, fade float32
	label             string
	tint              gfx.Color
}

func (s layerShot) list() *gfx.DisplayList {
	dl := &gfx.DisplayList{}
	font := gfx.NewFont(13, gfx.FontOpts{})
	dl.Fill(gfx.R(0, 0, 320, 220), gfx.Hex("#203040"), gfx.Corners{})
	dl.BeginLayer(gfx.R(4, 6, 300, 200))
	dl.Fill(gfx.R(4, 6, 300, 200), gfx.Hex("#101418"), gfx.CornerRadius(9))
	for i := range 24 {
		x, y := 10+float32(i%6)*48, 12+float32(i/6)*46
		dl.Fill(gfx.R(x, y, 40.5, 38), gfx.Hex("#3a6ea5"), gfx.CornerRadius(5))
		dl.Text("ag", x+5, y+9, font, gfx.White)
	}
	dl.Text(s.label, 20, 150, font, gfx.White)
	dl.ShaderQuad(gfx.R(200, 20, 61, 33), `vec4 effect(vec2 uv) { return vec4(uv.x * u_glow, uv.y, u_glow, 1.0); }`,
		map[string]float32{"u_glow": s.glow}, false)
	dl.Fill(gfx.R(90, 40, 130, 90), s.tint, gfx.CornerRadius(12))
	dl.BeginLayer(gfx.R(51, 49, 121, 81))
	dl.Fill(gfx.R(51, 49, 121, 81), gfx.RGBA(0.9, 0.4, 0.1, 0.6), gfx.Corners{})
	dl.Fill(gfx.R(60+s.slide, 60, 30, 20), gfx.White, gfx.CornerRadius(3))
	dl.Text("in", 64, 100, font, gfx.Black)
	dl.EndLayer(`vec4 effect(vec2 uv) { return src(uv + vec2(0.02, 0.0)) * u_fade; }`, map[string]float32{"u_fade": s.fade}, false)
	dl.EndLayer(`vec4 effect(vec2 uv) { return mix(src(uv), src(vec2(1.0 - uv.x, uv.y)), 0.25); }`, nil, false)
	dl.Fill(gfx.R(280, 180, 30, 30), gfx.Hex("#c0392b"), gfx.Corners{})
	return dl
}

func TestLayerPixels(t *testing.T) {
	dev, err := metal.New(nil)
	if err != nil {
		t.Skip(err)
	}
	const W, H = 480, 330
	fr := Frame{ViewW: 320, ViewH: 220, DevW: W, DevH: H}
	bg := gfx.Hex("#16181d")
	draw := func(r *Renderer, dl *gfx.DisplayList) []byte {
		target, err := dev.NewTexture(W, H, gpu.Nearest, gpu.RGBA8)
		if err != nil {
			t.Fatal(err)
		}
		f := fr
		f.Target = target
		r.Render(dl, bg, f)
		pix, err := dev.ReadPixels(target)
		if err != nil {
			t.Fatal(err)
		}
		return pix
	}
	kept, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	shot := layerShot{glow: 0.2, fade: 1, label: "first", tint: gfx.RGBA(0.2, 0.8, 0.3, 0.5)}
	steps := []struct {
		name   string
		change func()
	}{
		{"first frame", func() {}},
		{"shader uniform", func() { shot.glow = 0.9 }},
		{"rect moved in the inner layer", func() { shot.slide = 7.5 }},
		{"text", func() { shot.label = "second label" }},
		{"inner effect uniform", func() { shot.fade = 0.5 }},
		{"see-through rect", func() { shot.tint = gfx.RGBA(0.8, 0.2, 0.6, 0.35) }},
		{"two layers at once", func() { shot.glow, shot.slide = 0.4, 21 }},
	}
	var last []byte
	for _, s := range steps {
		s.change()
		got := draw(kept, shot.list())
		fresh, err := New(dev)
		if err != nil {
			t.Fatal(err)
		}
		want := draw(fresh, shot.list())
		if !bytes.Equal(got, want) {
			diff := 0
			for i := 0; i < len(got); i += 4 {
				if !bytes.Equal(got[i:i+4], want[i:i+4]) {
					diff++
				}
			}
			t.Fatalf("%s: %d pixels differ from a fresh draw", s.name, diff)
		}
		if bytes.Equal(got, last) {
			t.Fatalf("%s: the frame looks like the one before it", s.name)
		}
		last = got
	}
}

func TestBlurEdge(t *testing.T) {
	dev, err := metal.New(nil)
	if err != nil {
		t.Skip(err)
	}
	const W, H = 64, 64
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	target, err := dev.NewTexture(W, H, gpu.Nearest, gpu.RGBA8)
	if err != nil {
		t.Fatal(err)
	}
	dl := &gfx.DisplayList{}
	dl.BeginLayer(gfx.R(0, 0, W, H))
	dl.Fill(gfx.R(0, 0, W, H), gfx.White, gfx.Corners{})
	dl.EndLayerShader(gfx.ShaderRef{Frag: `vec4 effect(vec2 uv) { return blurred(uv); }`, Blur: 8}, false)
	r.Render(dl, gfx.Black, Frame{ViewW: W, ViewH: H, DevW: W, DevH: H, Target: target})
	pix, err := dev.ReadPixels(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range [][2]int{{0, 0}, {W - 1, 0}, {0, H - 1}, {W - 1, H - 1}, {W / 2, 0}} {
		p := pix[(at[1]*W+at[0])*4:][:3]
		if p[0] < 250 || p[1] < 250 || p[2] < 250 {
			t.Errorf("a blur of a white window reads %v at %v, want white up to the edge", p, at)
		}
	}
}
