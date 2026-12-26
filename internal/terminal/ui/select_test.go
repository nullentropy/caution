package ui

import (
	"fmt"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestSelectKeys(t *testing.T) {
	u := realUi()
	root := NewPanel()
	s := NewSelect()
	for i := range 50 {
		s.Options = append(s.Options, fmt.Sprintf("item %02d", i))
	}
	s.Options[30] = "melon"
	picked := -1
	s.OnSelect = func(i int) { picked = i }
	s.Frame = &gfx.Rect{X: 10, Y: 10, W: 160, H: 28}
	root.Add(s)
	u.Root = root
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	u.FocusWidget(s)

	u.KeyDown(Key{Name: " "})
	pop, ok := u.Overlay.(*selectPopup)
	if !ok {
		t.Fatal("space did not open the popup")
	}
	if b := pop.Bounds; b.Y < 8 || b.Y+b.H > 292 {
		t.Fatalf("popup %v runs off a 300 high window", b)
	}
	u.KeyDown(Key{Name: "End"})
	if pop.hoverRow != 49 || pop.ScrollY != pop.maxScroll() {
		t.Fatalf("end: row %d, scroll %v of %v", pop.hoverRow, pop.ScrollY, pop.maxScroll())
	}
	u.KeyDown(Key{Name: "Home"})
	u.KeyDown(Key{Name: "Down"})
	u.KeyDown(Key{Name: "PageDown"})
	if pop.hoverRow <= 1 || pop.ScrollY == 0 {
		t.Fatalf("pagedown: row %d, scroll %v", pop.hoverRow, pop.ScrollY)
	}
	u.CharInput('m')
	u.CharInput('e')
	u.KeyDown(Key{Name: "Enter"})
	if picked != 30 || u.Overlay != nil {
		t.Fatalf("picked %d, overlay %v", picked, u.Overlay)
	}
}
