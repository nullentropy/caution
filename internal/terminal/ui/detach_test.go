package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestStructuralLayout(t *testing.T) {
	u := richUi()
	root := NewPanel()
	st := NewVStack()
	st.Anchors = &Anchors{Left: f32p(0), Top: f32p(0), Right: f32p(0)}
	root.Add(st)
	a := NewLabel("a", gfx.NewFont(13, gfx.FontOpts{}), nil)
	st.Add(a)
	u.Root = root
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	b := NewLabel("b", gfx.NewFont(13, gfx.FontOpts{}), nil)
	b.Parent = st
	st.Kids = append(st.Kids, b)
	u.NoteStructural()
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	if b.Bounds.W == 0 || b.Bounds.Y <= a.Bounds.Y {
		t.Fatalf("appended kid not laid out: %v", b.Bounds)
	}
}

func TestScrollClick(t *testing.T) {
	u := richUi()
	sv := NewScrollView()
	sv.Anchors = &Anchors{Left: f32p(0), Top: f32p(0), Right: f32p(0), Bottom: f32p(0)}
	st := NewVStack()
	st.Anchors = &Anchors{Left: f32p(0), Top: f32p(0), Right: f32p(0)}
	sv.Add(st)
	var clicked []int
	var buttons []*Button
	for i := range 40 {
		b := NewButton("b")
		b.OnClick = func() { clicked = append(clicked, i) }
		st.Add(b)
		buttons = append(buttons, b)
	}
	sl := NewSlider()
	st.Add(sl)
	u.Root = sv
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	sv.ScrollBy(600)
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	for _, i := range []int{0, 17} {
		r := ScreenBounds(buttons[i])
		if i == 0 && r.Y+r.H > 0 {
			t.Fatalf("button 0 still on screen at %v", r)
		}
		if i == 0 {
			continue
		}
		u.PointerDown(r.X+r.W/2, r.Y+r.H/2)
		u.PointerUp(r.X+r.W/2, r.Y+r.H/2)
	}
	if len(clicked) != 1 || clicked[0] != 17 {
		t.Fatalf("clicked %v, want [17]", clicked)
	}
	sv.ScrollBy(10000)
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	r := ScreenBounds(sl)
	u.PointerDown(r.X+r.W*0.75, r.Y+r.H/2)
	u.PointerUp(r.X+r.W*0.75, r.Y+r.H/2)
	if sl.Value < 0.6 || sl.Value > 0.9 {
		t.Fatalf("slider value %v after a press at three quarters", sl.Value)
	}
}
