package ui

import (
	"fmt"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

func realUi() *UI {
	u := New()
	sh := text.NewShaper(text.NewRegistry())
	u.Measure = func(f gfx.Font, s string) *text.Run { return sh.Shape(f, 2, s) }
	u.Join = func(f gfx.Font, s string, head *text.Run, glyphs int, tail *text.Run, x float32) {
		sh.Join(f, 2, s, head, glyphs, tail, x)
	}
	return u
}

func rowTree(rows int) (Widget, *Label) {
	root := NewPanel()
	root.Bg = Theme["bg"]
	sv := NewScrollView()
	sv.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0), Bottom: f32p(0)}
	root.Add(sv)
	inner := NewVStack()
	inner.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	inner.Padding = 8
	sv.Add(inner)
	var first *Label
	for i := 0; i < rows; i++ {
		row := NewHStack()
		row.StackSize = StackSize{Kind: "fixed", Px: 34}
		inner.Add(row)
		for j := 0; j < 4; j++ {
			p := NewPanel()
			p.Bg = Theme["panel"]
			p.Radius = gfx.CornerRadius(6)
			row.Add(p)
			l := NewLabel(fmt.Sprintf("row %d cell %d", i, j), gfx.NewFont(13, gfx.FontOpts{}), nil)
			p.Add(l)
			if first == nil {
				first = l
			}
		}
		row.Add(NewButton(fmt.Sprintf("Go %d", i)))
	}
	return root, first
}

func TestPaintReuse(t *testing.T) {
	spliced, sLabel := rowTree(20)
	full, fLabel := rowTree(20)
	us, uf := realUi(), realUi()
	us.Root, uf.Root = spliced, full

	steps := []func(l *Label){
		func(*Label) {},
		func(l *Label) { l.Text = "changed" },
		func(l *Label) { l.Text = "changed again, and much longer than before" },
		func(l *Label) { l.Color = Theme["accent"] },
		func(l *Label) { l.Base().Parent.Base().Bounds.X += 5 },
		func(l *Label) { l.Text = "x" },
	}
	for i, step := range steps {
		step(sLabel)
		step(fLabel)
		sLabel.InvalidateWidget()
		fLabel.InvalidateWidget()
		ds, df := &gfx.DisplayList{}, &gfx.DisplayList{}
		us.BuildFrame(ds, 900, 600)
		uf.InvalidateAll()
		uf.BuildFrame(df, 900, 600)
		if len(ds.Cmds) != len(df.Cmds) {
			t.Fatalf("step %d: spliced list has %d commands, full walk %d", i, len(ds.Cmds), len(df.Cmds))
		}
		for j := range ds.Cmds {
			if !gfx.CmdEqual(ds, &ds.Cmds[j], df, &df.Cmds[j]) {
				t.Fatalf("step %d: command %d differs\n spliced %+v\n full    %+v", i, j, ds.Cmds[j], df.Cmds[j])
			}
		}
		if i > 0 && us.Reused() == 0 {
			t.Fatalf("step %d: nothing was reused", i)
		}
	}
}
