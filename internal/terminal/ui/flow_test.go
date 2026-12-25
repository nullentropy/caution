package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestFlow(t *testing.T) {
	u := fakeUi()
	root := NewVStack()
	root.Spacing = 0
	root.Align = AlignStretch
	f := NewFlow()
	f.Gap, f.RowGap, f.Padding = 4, f32p(6), 2
	root.Add(f)
	var kids []Widget
	for _, s := range []string{"aaaa", "bbbbbb", "cc", "dddddddddddddddddddd"} {
		l := NewLabel(s, gfx.NewFont(13, gfx.FontOpts{}), nil)
		f.Add(l)
		kids = append(kids, l)
	}
	tall := NewPanel()
	tall.Width, tall.Height = f32p(10), f32p(20)
	f.Add(tall)
	kids[1].Base().OnClick = func() {}
	layout(u, root, 90, 300)

	wantBounds(t, kids[0], 2, 2, 28, 13)
	wantBounds(t, kids[1], 34, 2, 42, 13)
	wantBounds(t, kids[2], 2, 21, 14, 13)
	wantBounds(t, kids[3], 2, 40, 86, 13)
	wantBounds(t, tall, 2, 59, 10, 20)
	wantBounds(t, f, 0, 0, 90, 81)
	if hit := root.HitTest(40, 5); hit != kids[1] {
		t.Fatalf("hit = %T; want second label", hit)
	}
}
