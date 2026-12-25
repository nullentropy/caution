package ui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

type listScene struct {
	root   *Panel
	scroll *ScrollView
	list   *Stack
	labels []*Label
	flat   bool
}

func newListScene(rows int) *listScene { return listSceneOf(rows, false, false) }

func listSceneOf(rows int, flat, boxed bool) *listScene {
	font := gfx.NewFont(13, gfx.FontOpts{})
	s := &listScene{root: NewPanel(), scroll: NewScrollView(), list: NewVStack(), flat: flat}
	s.scroll.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0), Bottom: f32p(0)}
	s.root.Add(s.scroll)
	s.list.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	s.list.Padding = 8
	if boxed {
		box := NewPanel()
		box.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
		box.Height = f32p(float32(rows) * 34)
		s.scroll.Add(box)
		s.list.Anchors.Bottom = f32p(0)
		box.Add(s.list)
	} else {
		s.scroll.Add(s.list)
	}
	for i := range rows {
		s.list.Add(s.row(fmt.Sprintf("row %d", i), font))
	}
	return s
}

func (s *listScene) row(text string, font gfx.Font) Widget {
	l := NewLabel(text, font, nil)
	s.labels = append(s.labels, l)
	if s.flat {
		return l
	}
	row := NewHStack()
	bg := NewPanel()
	bg.Bg = Theme["panel"]
	bg.Width, bg.Height = f32p(40), f32p(20)
	bg.OnClick = func() {}
	row.Add(bg)
	row.Add(l)
	return row
}

var listSteps = []struct {
	name   string
	w, h   float32
	mutate func(u *UI, s *listScene)
}{
	{"initial", 600, 400, nil},
	{"quiet", 600, 400, nil},
	{"text in view", 600, 400, func(_ *UI, s *listScene) {
		s.labels[3].Text = "changed"
		s.labels[3].InvalidateWidget()
	}},
	{"scroll to rows not shown yet", 600, 400, func(_ *UI, s *listScene) { s.scroll.ScrollBy(450) }},
	{"scroll home", 600, 400, func(_ *UI, s *listScene) { s.scroll.ScrollBy(-450) }},
	{"text out of view", 600, 400, func(_ *UI, s *listScene) {
		s.labels[150].Text = "changed far away"
		s.labels[150].InvalidateWidget()
	}},
	{"repaint", 600, 400, func(_ *UI, s *listScene) { s.labels[5].Repaint() }},
	{"scroll", 600, 400, func(_ *UI, s *listScene) { s.scroll.ScrollBy(900) }},
	{"text after scroll", 600, 400, func(_ *UI, s *listScene) {
		s.labels[40].Text = "now in view"
		s.labels[40].InvalidateWidget()
	}},
	{"taller row", 600, 400, func(_ *UI, s *listScene) {
		row := s.list.Kids[38].Base()
		row.StackSize = StackSize{Kind: SizeFixed, Px: 70}
		row.InvalidateWidget()
	}},
	{"scroll back", 600, 400, func(_ *UI, s *listScene) { s.scroll.ScrollBy(-700) }},
	{"insert", 600, 400, func(u *UI, s *listScene) {
		row := s.row("inserted", gfx.NewFont(13, gfx.FontOpts{}))
		row.Base().Parent = s.list
		s.list.Kids = append(s.list.Kids[:9], append([]Widget{row}, s.list.Kids[9:]...)...)
		u.Damage(s.list)
	}},
	{"text after insert", 600, 400, func(_ *UI, s *listScene) {
		s.labels[12].Text = "after the insert"
		s.labels[12].InvalidateWidget()
	}},
	{"remove", 600, 400, func(u *UI, s *listScene) {
		s.list.Kids = append(s.list.Kids[:20], s.list.Kids[21:]...)
		u.Damage(s.list)
	}},
	{"fill row", 600, 400, func(_ *UI, s *listScene) {
		row := s.list.Kids[2].Base()
		row.StackSize = StackSize{Kind: SizeFill, Weight: 1}
		row.InvalidateWidget()
	}},
	{"wrapped text out of view", 600, 400, func(_ *UI, s *listScene) {
		for i := 100; i < 140; i++ {
			l := s.labels[i]
			l.Wrap = true
			if !s.flat {
				l.StackSize = StackSize{Kind: SizeFill, Weight: 1}
			}
			l.Text = strings.Repeat(fmt.Sprintf("wrapped words %d ", i), 4+i%23)
			l.InvalidateWidget()
		}
	}},
	{"scroll to end", 600, 400, func(_ *UI, s *listScene) { s.scroll.ScrollBy(1e6) }},
	{"text at end", 600, 400, func(_ *UI, s *listScene) {
		s.labels[199].Text = "last"
		s.labels[199].InvalidateWidget()
	}},
	{"wider", 800, 500, nil},
	{"text after resize", 800, 500, func(_ *UI, s *listScene) {
		s.labels[198].Text = "after resize"
		s.labels[198].InvalidateWidget()
	}},
	{"spacing", 800, 500, func(_ *UI, s *listScene) {
		s.list.Spacing = 14
		s.list.InvalidateWidget()
	}},
	{"scroll up", 800, 500, func(_ *UI, s *listScene) { s.scroll.ScrollBy(-333) }},
	{"scroll away", 800, 500, func(_ *UI, s *listScene) { s.scroll.ScrollBy(-2000) }},
	{"scroll back to the same place", 800, 500, func(_ *UI, s *listScene) { s.scroll.ScrollBy(2000) }},
	{"every row shown", 800, 500, func(u *UI, s *listScene) {
		for y := float32(0); y < s.scroll.ContentH; y += 300 {
			s.scroll.ScrollBy(y - s.scroll.ScrollY)
			u.BuildFrame(&gfx.DisplayList{}, 800, 500)
		}
	}},
	{"spacing with every row measured", 800, 500, func(_ *UI, s *listScene) {
		s.list.Spacing = 10
		s.list.InvalidateWidget()
	}},
	{"text out of view after that", 800, 500, func(_ *UI, s *listScene) {
		s.labels[60].Text = "changed far away again"
		s.labels[60].InvalidateWidget()
	}},
	{"text in view after that", 800, 500, func(_ *UI, s *listScene) {
		s.labels[197].Text = "in view"
		s.labels[197].InvalidateWidget()
	}},
	{"scroll to the changed row", 800, 500, func(_ *UI, s *listScene) {
		s.scroll.ScrollBy(s.labels[60].Bounds.Y - 200 - s.scroll.ScrollY)
	}},
}

func unevenUi() *UI {
	u := New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		runes := []rune(s)
		glyphs := make([]text.Placed, len(runes))
		var w float32
		for i, r := range runes {
			glyphs[i] = text.Placed{GID: 1, X: w, Cluster: i}
			w += 4 + float32(r%7)
		}
		return &text.Run{Glyphs: glyphs, Width: w, Ascent: 10, Descent: 3}
	}
	return u
}

func TestListParity(t *testing.T) {
	for run, v := range []struct {
		ui          func() *UI
		flat, boxed bool
	}{{ui: fakeUi}, {ui: unevenUi}, {ui: unevenUi, boxed: true}, {ui: unevenUi, flat: true}} {
		keptUI, kept := v.ui(), listSceneOf(200, v.flat, v.boxed)
		keptUI.Root = kept.root
		fullUI, full := v.ui(), listSceneOf(200, v.flat, v.boxed)
		fullUI.Root = full.root
		keptUI.SetMotion(MotionReduced)
		fullUI.SetMotion(MotionReduced)

		lists := [2]gfx.DisplayList{}
		for i, step := range listSteps {
			if step.mutate != nil {
				step.mutate(keptUI, kept)
				step.mutate(fullUI, full)
			}
			got := &lists[i&1]
			got.Cmds = got.Cmds[:0]
			keptUI.BuildFrame(got, step.w, step.h)
			want := &gfx.DisplayList{}
			fullUI.InvalidateAll()
			fullUI.BuildFrame(want, step.w, step.h)

			name := fmt.Sprintf("run %d step %d (%s)", run, i, step.name)
			compareBounds(t, name, "root", kept.root, full.root)
			if len(got.Cmds) != len(want.Cmds) {
				t.Fatalf("%s: %d commands; a full frame has %d", name, len(got.Cmds), len(want.Cmds))
			}
			for j := range got.Cmds {
				if !gfx.CmdEqual(got, &got.Cmds[j], want, &want.Cmds[j]) {
					t.Fatalf("%s: command %d is %+v; a full frame has %+v", name, j, got.Cmds[j], want.Cmds[j])
				}
			}
			for y := float32(5); y < step.h; y += 37 {
				if g, w := hitPath(keptUI.Root.HitTest(60, y)), hitPath(fullUI.Root.HitTest(60, y)); g != w {
					t.Fatalf("%s: hit at y=%g is %s; a full frame hits %s", name, y, g, w)
				}
			}
			for r, l := range kept.labels {
				if b := ScreenBounds(l); !l.Wrap && b.Y < step.h && b.Y+b.H > 0 && l.Parent != nil && b.W != l.IntrinsicSize().W {
					t.Fatalf("%s: label %d on screen is %v wide, its text measures %v", name, r, b.W, l.IntrinsicSize().W)
				}
			}
		}
	}
}

func hitPath(w Widget) string {
	path := ""
	for ; w != nil; w = w.Base().Parent {
		at := 0
		if p := w.Base().Parent; p != nil {
			for i, k := range p.Base().Kids {
				if k == w {
					at = i
				}
			}
		}
		path = fmt.Sprintf("/%d%s", at, path)
	}
	return path
}

func TestSemanticDiff(t *testing.T) {
	u, s := fakeUi(), newListScene(60)
	u.Root = s.root
	u.SetMotion(MotionReduced)
	mirror := map[int]SemanticNode{}
	steps := []struct {
		name   string
		mutate func()
	}{
		{"initial", func() {}},
		{"quiet", func() {}},
		{"text", func() {
			s.labels[4].Text = "changed"
			s.labels[4].InvalidateWidget()
		}},
		{"scroll", func() { s.scroll.ScrollBy(500) }},
		{"empty label", func() {
			s.labels[30].Text = ""
			s.labels[30].InvalidateWidget()
		}},
		{"focus", func() { u.FocusWidget(s.list.Kids[31].Base().Kids[0]) }},
		{"disable", func() { s.list.Kids[32].Base().Kids[0].Base().SetDisabled(true) }},
		{"remove", func() {
			gone := s.list.Kids[33]
			s.list.Kids = append(s.list.Kids[:33], s.list.Kids[34:]...)
			u.Detached(gone)
			u.Damage(s.list)
		}},
		{"taller row", func() {
			row := s.list.Kids[2].Base()
			row.StackSize = StackSize{Kind: SizeFixed, Px: 90}
			row.InvalidateWidget()
		}},
		{"scroll back", func() { s.scroll.ScrollBy(-200) }},
	}
	for i, step := range steps {
		step.mutate()
		u.BuildFrame(&gfx.DisplayList{}, 600, 400)
		d, changed := u.SemanticChanges()
		if i == 1 && changed {
			t.Fatalf("a quiet frame reported %d changed and %d gone nodes", len(d.Set), len(d.Gone))
		}
		for _, id := range d.Gone {
			delete(mirror, id)
		}
		for _, n := range d.Set {
			mirror[n.ID] = n
		}
		want := u.Semantics()
		if len(mirror) != len(want) {
			t.Fatalf("step %d (%s): the mirror holds %d nodes; the tree has %d", i, step.name, len(mirror), len(want))
		}
		for _, n := range want {
			if got := mirror[n.ID]; !reflect.DeepEqual(got, n) {
				t.Fatalf("step %d (%s): node %d is %+v; the tree has %+v", i, step.name, n.ID, got, n)
			}
		}
	}
}

func TestLabelAppend(t *testing.T) {
	u := realUi()
	f := gfx.NewFont(13, gfx.FontOpts{})
	grown := NewLabel("", f, nil)
	grown.Wrap, grown.UI = true, u
	want := ""
	for i := range 200 {
		add := fmt.Sprintf("word %d arrives ", i)
		switch {
		case i%17 == 16:
			add += "\n"
		case i%23 == 22:
			add = "👍"
		case i%23 == 0 && i > 0:
			add = "🏽 "
		}
		want += add
		grown.Append(add)
		if i%29 == 28 {
			want = want[:len(want)/2]
			grown.Text = want
		}
		w := float32(260)
		if i%7 == 0 {
			w = 410
		}
		fresh := NewLabel(want, f, nil)
		fresh.Wrap, fresh.UI = true, u
		if grown.Text != want {
			t.Fatalf("step %d: appended text differs from what was sent", i)
		}
		if got, want := fmt.Sprint(grown.wrappedLines(w)), fmt.Sprint(fresh.wrappedLines(w)); got != want {
			t.Fatalf("step %d: appended label wraps to %s, a fresh one to %s", i, got, want)
		}
		if got, want := grown.IntrinsicSize(), fresh.IntrinsicSize(); got != want {
			t.Fatalf("step %d: appended size %v, fresh %v", i, got, want)
		}
	}
}

func TestEllipsisCut(t *testing.T) {
	reg := text.NewRegistry()
	kept, fresh := text.NewShaper(reg), text.NewShaper(reg)
	u := New()
	u.Measure = func(f gfx.Font, s string) *text.Run { return kept.Shape(f, 2, s) }
	u.Join = func(f gfx.Font, s string, head *text.Run, glyphs int, tail *text.Run, x float32) {
		kept.Join(f, 2, s, head, glyphs, tail, x)
	}
	f := gfx.NewFont(13, gfx.FontOpts{})
	for _, s := range []string{
		"a plain line of words that is too long for its row",
		"thumbs 👍🏽 and flags 🇩🇪🇫🇷 in the middle of a line 👍🏽👍🏽👍🏽",
		"café naïve e\u0301te\u0301 with marks placed after their letters",
		"שלום עולם, this line starts right to left and then turns",
		"WWWWWWWWWWWW iiiiiiiiiiiiiiiiiiiiiiii WWWWWWWWWW",
		"x",
	} {
		l := NewLabel(s, f, nil)
		l.UI = u
		for w := float32(1); w < u.Measure(f, s).Width+4; w += 2.5 {
			l.Bounds.W = w
			fits := func(end int) bool { return fresh.Shape(f, 2, s[:end]+"…").Width <= w }
			want := s
			if fresh.Shape(f, 2, s).Width > w {
				want = s[:cutSearch(s, fits)] + "…"
			}
			got := l.displayText()
			if got != want {
				t.Fatalf("%q at width %g shows %q, the search over every cut gives %q", s, w, got, want)
			}
			a, b := u.Measure(f, got), fresh.Shape(f, 2, got)
			if a.Width != b.Width || a.Ascent != b.Ascent || a.Descent != b.Descent || !slices.Equal(a.Glyphs, b.Glyphs) {
				t.Fatalf("%q at width %g: the run of %q is not the one shaping it gives", s, w, got)
			}
		}
	}
}
