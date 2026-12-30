package render

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/gputest"
)

const passFrag = `vec4 effect(vec2 uv) { return src(uv); }`

func layerScene(v float32, badge gfx.Color) *gfx.DisplayList {
	dl := &gfx.DisplayList{}
	dl.BeginLayer(gfx.R(0, 0, 400, 300))
	for i := range 20 {
		dl.Fill(gfx.R(float32(i%5)*80+4, float32(i/5)*70+4, 60, 50), gfx.White, gfx.Corners{})
	}
	dl.ShaderQuad(gfx.R(10, 10, 20, 20), `vec4 effect(vec2 uv) { return vec4(u_v); }`, map[string]float32{"u_v": v}, false)
	dl.EndLayer(passFrag, nil, false)
	dl.Fill(gfx.R(390, 290, 30, 30), badge, gfx.Corners{})
	return dl
}

type plainDev struct{ gpu.Device }

func TestLayerRegion(t *testing.T) {
	fr := Frame{ViewW: 1000, ViewH: 700, DevW: 2000, DevH: 1400}
	bg := gfx.Hex("#16181d")
	run := func(dev gpu.Device, fake *gputest.Device) (uniform, outside int) {
		rects := 0
		fake.OnDraw = func(_ *gputest.Texture, inst []float32, count int) {
			for i := 0; i < count && (i+1)*floatsPerInstance <= len(inst); i++ {
				if int(inst[i*floatsPerInstance+17]+0.5) == modeRect {
					rects++
				}
			}
		}
		r, err := New(dev)
		if err != nil {
			t.Fatal(err)
		}
		r.Render(layerScene(0.2, gfx.White), bg, fr)
		if rects != 21 {
			t.Fatalf("the first frame drew %d rects, want all 21", rects)
		}
		rects = 0
		r.Render(layerScene(0.7, gfx.White), bg, fr)
		uniform, rects = rects, 0
		r.Render(layerScene(0.7, gfx.Black), bg, fr)
		return uniform, rects
	}

	fake := gputest.New()
	uniform, outside := run(fake, fake)
	if uniform != 2 {
		t.Errorf("a uniform change on a small shader drew %d rects, want the 1 under it and the 1 over its layer", uniform)
	}
	if outside != 1 {
		t.Errorf("a change over the layer's corner drew %d rects, want only the changed one", outside)
	}

	fake = gputest.New()
	uniform, outside = run(plainDev{fake}, fake)
	if uniform != 21 {
		t.Errorf("without a way to erase part of a layer, a change in it drew %d rects, want its 20 and the 1 over it", uniform)
	}
	if outside != 1 {
		t.Errorf("a change over the layer's corner drew %d rects on a plain device, want only the changed one", outside)
	}
}

func TestTrim(t *testing.T) {
	dev := gputest.New()
	rects := 0
	dev.OnDraw = func(_ *gputest.Texture, inst []float32, count int) {
		for i := 0; i < count && (i+1)*floatsPerInstance <= len(inst); i++ {
			if int(inst[i*floatsPerInstance+17]+0.5) == modeRect {
				rects++
			}
		}
	}
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	fr := Frame{ViewW: 1000, ViewH: 700, DevW: 2000, DevH: 1400}
	bg := gfx.Hex("#16181d")
	r.Render(layerScene(0.2, gfx.White), bg, fr)
	kept := dev.Textures()
	if r.Held() != 800*600*4 {
		t.Fatalf("held %d bytes with one 800x600 layer kept", r.Held())
	}
	r.Trim()
	if r.Held() != 0 || dev.Textures() != kept-1 {
		t.Fatalf("after Trim %d bytes are held and %d of %d textures are left, want the layer's freed", r.Held(), dev.Textures(), kept)
	}
	rects = 0
	r.Render(layerScene(0.7, gfx.White), bg, fr)
	if rects != 21 {
		t.Fatalf("the frame after Trim drew %d rects, want the layer's 20 again and the 1 over it", rects)
	}

	plain := &gfx.DisplayList{}
	plain.Fill(gfx.R(0, 0, 10, 10), gfx.White, gfx.Corners{})
	r.Render(plain, bg, fr)
	if r.Held() != 800*600*4 {
		t.Fatalf("held %d bytes after the layer went away, want its texture pooled", r.Held())
	}
	r.Trim()
	if r.Held() != 0 || dev.Textures() != kept-1 {
		t.Fatalf("after Trim %d bytes are pooled and %d textures are left", r.Held(), dev.Textures())
	}
}

func TestLayerOverBudget(t *testing.T) {
	dev := gputest.New()
	dev.MaxTexture = 8192
	rects := 0
	dev.OnDraw = func(_ *gputest.Texture, inst []float32, count int) {
		for i := 0; i < count && (i+1)*floatsPerInstance <= len(inst); i++ {
			if int(inst[i*floatsPerInstance+17]+0.5) == modeRect {
				rects++
			}
		}
	}
	r, err := New(dev)
	if err != nil {
		t.Fatal(err)
	}
	fr := Frame{ViewW: 2100, ViewH: 2100, DevW: 4200, DevH: 4200}
	scene := func() *gfx.DisplayList {
		dl := &gfx.DisplayList{}
		dl.BeginLayer(gfx.R(0, 0, 2100, 2100))
		for i := range 20 {
			dl.Fill(gfx.R(float32(i%5)*400+4, float32(i/5)*400+4, 300, 300), gfx.White, gfx.Corners{})
		}
		dl.EndLayer(passFrag, nil, true)
		return dl
	}
	bg := gfx.Hex("#16181d")
	r.Render(scene(), bg, fr)
	if r.Held() <= maxPoolBytes {
		t.Fatalf("held %d bytes, want a window layer larger than the %d byte budget", r.Held(), maxPoolBytes)
	}
	rects = 0
	r.Render(scene(), bg, fr)
	if rects != 0 {
		t.Fatalf("an animated window layer over the budget redrew %d rects on the next frame, want it kept and only composited", rects)
	}
}
