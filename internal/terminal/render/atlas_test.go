package render

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu/gputest"
	"github.com/nullentropy/caution/internal/terminal/text"
)

func textFrame(r *Renderer, s string, size float32) { textFrameAt(r, s, size, 4) }

func textFrameAt(r *Renderer, s string, size, x float32) {
	dl := &gfx.DisplayList{}
	dl.Text(s, x, 4, gfx.NewFont(size, gfx.FontOpts{}), gfx.White)
	r.Render(dl, gfx.Hex("#16181d"), Frame{ViewW: 1600, ViewH: 600, DevW: 1600, DevH: 600})
}

func TestAtlasReset(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	for size := float32(60); size < 260; size += 2 {
		textFrame(r, "abcdefghijklmnop", size)
	}
	if dev.texels < 2*text.AtlasSize*text.AtlasSize {
		t.Fatalf("drew %d glyph texels, not enough to fill the atlas twice", dev.texels)
	}
	if dev.blank > 0 {
		t.Fatalf("%d of %d glyph quads sampled cleared atlas space", dev.blank, dev.glyphs)
	}
}

func TestDamageFill(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	bg := gfx.RGBA(0.1, 0.1, 0.1, 0.5)
	frame := Frame{ViewW: 400, ViewH: 300, DevW: 400, DevH: 300}
	for _, x := range []float32{10, 120} {
		dl := &gfx.DisplayList{}
		dl.Fill(gfx.R(x, 10, 50, 50), gfx.RGBA(1, 0, 0, 1), gfx.Corners{})
		r.Render(dl, bg, frame)
	}
	if r.Frames.Damage == 0 || len(dev.solidAlphas) == 0 {
		t.Fatalf("the move did not take the damage path: %+v", r.Frames)
	}
	for _, a := range dev.solidAlphas {
		if a != 1 {
			t.Fatalf("damage fill alpha %v, want 1", a)
		}
	}
}

func TestImageLimits(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{0, 0}, {fakeMaxTexture + 1, 1}, {1, fakeMaxTexture + 1}} {
		src := fmt.Sprintf("data:%dx%d", size[0], size[1])
		r.Images.entries[src] = &imageEntry{}
		r.Images.done = append(r.Images.done, decodedImage{src: src, w: size[0], h: size[1], pix: make([]byte, size[0]*size[1]*4)})
		r.Images.drainUploads()
		if st := r.Images.entries[src].state; st != imgError {
			t.Errorf("%dx%d image: state %v, want imgError", size[0], size[1], st)
		}
	}
}

func TestTallLayer(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	dl := &gfx.DisplayList{}
	tall := gfx.R(0, 0, 200, 3*fakeMaxTexture)
	dl.BeginLayer(tall)
	dl.Fill(tall, gfx.White, gfx.Corners{})
	dl.EndLayer("vec4 effect(vec2 uv) { return src(uv); }", nil, false)
	r.Render(dl, gfx.Hex("#16181d"), Frame{ViewW: 400, ViewH: 300, DevW: 800, DevH: 600})
}

func TestOversizedFrame(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	dl := &gfx.DisplayList{}
	dl.Fill(gfx.R(0, 0, 10, 10), gfx.White, gfx.Corners{})
	dl.ShaderQuad(gfx.R(20, 20, 10, 10), "vec4 effect(vec2 uv) { return vec4(fract(u_time)); }", nil, true)
	bg := gfx.Hex("#16181d")
	if !r.Render(dl, bg, Frame{ViewW: 300, ViewH: 100, DevW: 600, DevH: 200}).Painted {
		t.Fatal("the fitting frame did not paint")
	}
	fr := Frame{ViewW: 3000, ViewH: 100, DevW: 2 * 3000, DevH: 200}
	if res := r.Render(dl, bg, fr); res.Painted || !res.Oversized {
		t.Fatalf("frame larger than the texture limit: %+v", res)
	}
}

func TestQuadReuse(t *testing.T) {
	draws := func(dev *fakeDev) *[]float32 {
		var got []float32
		dev.OnDraw = func(tex *gputest.Texture, inst []float32, count int) {
			got = append(got, inst[:count*floatsPerInstance]...)
			dev.countGlyphs(tex, inst, count)
		}
		return &got
	}
	keptDev := newFakeDev()
	kept, err := New(keptDev)
	if err != nil {
		t.Fatal(err)
	}
	got := draws(keptDev)
	steps := []struct {
		name string
		x    float32
		do   func()
	}{
		{"first draw", 4, nil}, {"same place", 4, nil}, {"quarter pixel", 4.25, nil}, {"half pixel", 4.5, nil},
		{"back", 4, nil}, {"after an atlas reset", 4, kept.Atlas.Reset},
	}
	for _, s := range steps {
		if s.do != nil {
			s.do()
		}
		*got = (*got)[:0]
		textFrameAt(kept, "Reused glyph quads, fj", 14, s.x)
		kept.retained = nil
		textFrameAt(kept, "Reused glyph quads, fj", 14, s.x)

		freshDev := newFakeDev()
		fresh, err := New(freshDev)
		if err != nil {
			t.Fatal(err)
		}
		want := draws(freshDev)
		textFrameAt(fresh, "Reused glyph quads, fj", 14, s.x)
		last := (*got)[len(*got)-len(*want):]
		for i := range *want {
			// atlas positions differ between the two renderers
			if col := i % floatsPerInstance; (col < 20 || col > 23) && last[i] != (*want)[i] {
				t.Fatalf("%s: instance %d field %d is %v; a fresh renderer draws %v", s.name, i/floatsPerInstance, col, last[i], (*want)[i])
			}
		}
		if keptDev.blank > 0 {
			t.Fatalf("%s: %d glyph quads sampled cleared atlas space", s.name, keptDev.blank)
		}
	}
}

func glyphInk(tex *gputest.Texture, inst []float32, count int) [][]byte {
	var out [][]byte
	for i := 0; i < count && (i+1)*floatsPerInstance <= len(inst); i++ {
		in := inst[i*floatsPerInstance:]
		if int(in[17]+0.5) != modeTextured || tex == nil {
			continue
		}
		x0, y0 := int(in[20]*float32(tex.W)+0.5), int(in[21]*float32(tex.H)+0.5)
		x1, y1 := int(in[22]*float32(tex.W)+0.5), int(in[23]*float32(tex.H)+0.5)
		var ink []byte
		for y := y0; y < y1; y++ {
			ink = append(ink, tex.Pix[(y*tex.W+x0)*4:(y*tex.W+x1)*4]...)
		}
		out = append(out, ink)
	}
	return out
}

func TestAtlasGrows(t *testing.T) {
	dev := newFakeDev()
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	var ink [][]byte
	dev.OnDraw = func(tex *gputest.Texture, inst []float32, count int) {
		ink = append(ink, glyphInk(tex, inst, count)...)
	}
	start := r.Atlas.Rows()
	textFrame(r, "small text first", 14)
	textFrame(r, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 64)
	ink = nil
	textFrame(r, "on a later shelf", 15)
	first := ink
	if len(first) == 0 {
		t.Fatal("no glyphs drawn")
	}
	for size := float32(40); r.Atlas.Rows() == start; size += 8 {
		if size > 400 {
			t.Fatal("the atlas never grew")
		}
		textFrame(r, "GROW", size)
	}
	ink = nil
	textFrame(r, "on a later shelf", 15)
	if len(ink) != len(first) {
		t.Fatalf("%d glyphs drawn after the atlas grew, %d before", len(ink), len(first))
	}
	for i := range ink {
		if len(ink[i]) == 0 || !bytes.Equal(ink[i], first[i]) {
			t.Fatalf("glyph %d samples different pixels after the atlas grew", i)
		}
	}
}
