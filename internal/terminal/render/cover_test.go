package render

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestCover(t *testing.T) {
	bg := gfx.Hex("#16181d")
	card := gfx.Hex("#2a2f3a")
	view := gfx.R(0, 0, 200, 100)
	inside := gfx.R(40, 30, 20, 10)
	cases := []struct {
		name   string
		dpr    float32
		region *gfx.Rect
		build  func(dl *gfx.DisplayList)
		from   int
		clear  gfx.Color
	}{
		{"root", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.Fill(inside, bg, gfx.Corners{})
		}, 1, card},
		{"rounded", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.Fill(view, bg, gfx.CornerRadius(6))
		}, 1, card},
		{"translucent", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.Fill(view, gfx.WithAlpha(bg, 0.99), gfx.Corners{})
		}, 1, card},
		{"clipped", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.PushClip(gfx.R(0, 0, 200, 99))
			dl.Fill(view, bg, gfx.Corners{})
			dl.PopClip()
		}, 1, card},
		{"round clip", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.PushRoundClip(gfx.R(-50, -50, 300, 200), 4)
			dl.Fill(view, bg, gfx.Corners{})
			dl.PopClip()
		}, 1, card},
		{"border", 1, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
			dl.Rect(view, bg, gfx.RectOpts{BorderWidth: 1, BorderColor: &card})
		}, 1, card},
		{"soft edge", 2, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, card, gfx.Corners{})
		}, 0, bg},
		{"soft edge on bg", 2, nil, func(dl *gfx.DisplayList) {
			dl.Fill(view, bg, gfx.Corners{})
			dl.Fill(inside, card, gfx.Corners{})
		}, 1, bg},
		{"soft edge over text", 2, nil, func(dl *gfx.DisplayList) {
			dl.Text("x", 0, 0, gfx.NewFont(13, gfx.FontOpts{}), card)
			dl.Fill(view, bg, gfx.Corners{})
		}, 0, bg},
		{"crisp", 2, nil, func(dl *gfx.DisplayList) {
			dl.FillCrisp(view, card)
		}, 1, card},
		{"damage", 2, &inside, func(dl *gfx.DisplayList) {
			dl.Fill(view, bg, gfx.Corners{})
			dl.Fill(gfx.R(30, 20, 60, 40), card, gfx.Corners{})
			dl.Fill(gfx.R(100, 20, 60, 40), bg, gfx.Corners{})
		}, 2, card},
		{"layer", 1, nil, func(dl *gfx.DisplayList) {
			dl.BeginLayer(gfx.R(10, 10, 50, 50))
			dl.Fill(view, bg, gfx.Corners{})
			dl.EndLayer(`vec4 effect(vec2 uv) { return src(uv); }`, nil, false)
		}, 0, bg},
	}
	for _, c := range cases {
		dl := &gfx.DisplayList{}
		c.build(dl)
		var plan gfx.DamagePlan
		plan.Plan(dl, view)
		box := boxOf(view, 0, 0, c.dpr, c.dpr)
		if c.region != nil {
			box = boxOf(*c.region, 0, 0, c.dpr, c.dpr)
		}
		from, clear := coverOf(dl, plan.Layers, c.region, box, c.dpr, c.dpr, bg)
		if from != c.from || clear != c.clear {
			t.Errorf("%s: got %d %v, want %d %v", c.name, from, clear, c.from, c.clear)
		}
	}
}
