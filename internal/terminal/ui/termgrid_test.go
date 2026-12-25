package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func termGrid(t *testing.T) (*UI, *TermGrid) {
	t.Helper()
	u := realUi()
	g := NewTermGrid()
	g.UI = u
	u.Root = g
	g.Bounds = gfx.R(0, 0, 400, 100)
	g.LayoutChildren()
	if g.cols < 10 || g.rows < 1 {
		t.Fatalf("grid %dx%d", g.cols, g.rows)
	}
	return u, g
}

func fillAt(dl *gfx.DisplayList, c gfx.Color) []gfx.Rect {
	var out []gfx.Rect
	for _, cmd := range dl.Cmds {
		if cmd.Kind == gfx.CmdRect && cmd.Color == c {
			out = append(out, cmd.Rect)
		}
	}
	return out
}

func textAt(dl *gfx.DisplayList, s string) (float32, bool) {
	for i := range dl.Cmds {
		if t := dl.TextOf(&dl.Cmds[i]); dl.Cmds[i].Kind == gfx.CmdText && t.Text == s {
			return t.X, true
		}
	}
	return 0, false
}

func TestWideCells(t *testing.T) {
	_, g := termGrid(t)
	cw, _ := g.cell()
	red, blue, green := gfx.Hex("#ff0000"), gfx.Hex("#0000ff"), gfx.Hex("#00ff00")
	g.Lines[0] = []TermRun{
		{X: 0, Text: "漢a", Bg: &red},
		{X: 3, Text: "é👩‍💻", Bg: &blue},
		{X: 6, Text: "?", Cells: 2, Bg: &green},
	}
	var dl gfx.DisplayList
	g.PaintSelf(&dl)

	col := func(c int) float32 { return float32(c) * cw }
	near := func(a, b float32) bool { return a-b < 1 && b-a < 1 }
	for _, tc := range []struct {
		name       string
		c          gfx.Color
		start, end int
	}{{"wide", red, 0, 3}, {"combining and zwj", blue, 3, 6}, {"cells", green, 6, 8}} {
		rs := fillAt(&dl, tc.c)
		if len(rs) != 1 || !near(rs[0].X, col(tc.start)) || !near(rs[0].X+rs[0].W, col(tc.end)) {
			t.Errorf("%s: fills %v, want cols %d..%d (cw %v)", tc.name, rs, tc.start, tc.end, cw)
		}
	}
	if x, ok := textAt(&dl, "a"); !ok || !near(x, col(2)) {
		t.Errorf("a drawn at %v (found %v), want col 2", x, ok)
	}
}

func TestChordSwallow(t *testing.T) {
	u, g := termGrid(t)
	u.FocusWidget(g)
	var got []string
	g.OnInput = func(v map[string]any) {
		if s, ok := v["t"].(string); ok {
			got = append(got, s)
		}
	}
	u.KeyDown(Key{Name: "c", Ctrl: true})
	u.CharInput('x')
	u.KeyDown(Key{Name: "a", Alt: true})
	u.CharInput('å')
	if len(got) != 1 || got[0] != "x" {
		t.Fatalf("chars %q, want just x", got)
	}
}

func TestRowSeams(t *testing.T) {
	_, g := termGrid(t)
	g.Bounds.Y = 0.3
	g.Pad = 6.25
	bg := gfx.Hex("#424449")
	for y := 0; y < g.rows; y++ {
		g.Lines[y] = []TermRun{{X: 0, Text: "  ", Bg: &bg}}
	}
	var dl gfx.DisplayList
	g.PaintSelf(&dl)

	var rows []gfx.Cmd
	for _, cmd := range dl.Cmds {
		if cmd.Kind == gfx.CmdRect && cmd.Color == bg {
			rows = append(rows, cmd)
		}
	}
	if len(rows) != g.rows {
		t.Fatalf("%d fills, want %d", len(rows), g.rows)
	}
	for i, c := range rows {
		if !c.Crisp {
			t.Errorf("row %d fill is antialiased", i)
		}
		if i > 0 && rows[i-1].Rect.Y+rows[i-1].Rect.H != c.Rect.Y {
			t.Errorf("row %d starts at %v, row above ends at %v", i, c.Rect.Y, rows[i-1].Rect.Y+rows[i-1].Rect.H)
		}
	}
}

type termScene struct {
	u      *UI
	scroll *ScrollView
	grid   *TermGrid
}

func newTermScene() *termScene {
	s := &termScene{u: realUi(), scroll: NewScrollView(), grid: NewTermGrid()}
	root := NewPanel()
	s.scroll.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0), Bottom: f32p(0)}
	root.Add(s.scroll)
	col := NewVStack()
	col.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	s.scroll.Add(col)
	for _, h := range []float32{100, 150, 300} {
		var w Widget = NewPanel()
		if h == 150 {
			w = s.grid
			s.grid.Width = f32p(480)
		}
		w.Base().StackSize = StackSize{Kind: SizeFixed, Px: h}
		col.Add(w)
	}
	s.u.Root = root
	s.u.SetMotion(MotionReduced)
	s.grid.focused = true
	return s
}

func termLine(s string) []TermRun {
	red, blue := gfx.Hex("#ff0000"), gfx.Hex("#0000ff")
	return []TermRun{
		{X: 0, Text: s, Fg: &red, Bold: true},
		{X: 12, Text: "┌─┐ 漢", Bg: &blue, Under: true, UnderStyle: "curly"},
		{X: 20, Text: "tail", Strike: true, Faint: true},
	}
}

func TestTermRowReuse(t *testing.T) {
	steps := []struct {
		name string
		do   func(s *termScene)
	}{
		{"first paint", func(s *termScene) {
			for y := 0; y < 8; y++ {
				s.grid.Lines[y] = termLine("row")
			}
			s.grid.Caret = TermCursor{X: 2, Y: 1, Visible: true, Ch: "w"}
		}},
		{"quiet", func(*termScene) {}},
		{"one line", func(s *termScene) { s.grid.Lines[1] = termLine("changed") }},
		{"caret", func(s *termScene) { s.grid.Caret.X, s.grid.Caret.Y = 5, 0 }},
		{"shorter line", func(s *termScene) { s.grid.Lines[3] = termLine("x")[:1] }},
		{"line cleared", func(s *termScene) { s.grid.Lines[0] = nil }},
		{"scrolled", func(s *termScene) { s.scroll.ScrollBy(40) }},
		{"line after scroll", func(s *termScene) { s.grid.Lines[5] = termLine("after scroll") }},
		{"scrolled partly out", func(s *termScene) { s.scroll.ScrollBy(130) }},
		{"padding", func(s *termScene) { s.grid.Pad = 6 }},
		{"ink", func(s *termScene) { s.grid.Fg = gfx.Hex("#00ff00") }},
		{"font size", func(s *termScene) { s.grid.FontSize = 18 }},
		{"line after font size", func(s *termScene) { s.grid.Lines[4] = termLine("bigger") }},
		{"family", func(s *termScene) { s.grid.Family = "serif" }},
		{"scrolled back", func(s *termScene) { s.scroll.ScrollBy(-170) }},
	}
	kept, full := newTermScene(), newTermScene()
	lists := [2]gfx.DisplayList{}
	for i, step := range steps {
		for _, s := range []*termScene{kept, full} {
			step.do(s)
			s.grid.InvalidateWidget()
		}
		got := &lists[i&1]
		got.Cmds = got.Cmds[:0]
		kept.u.BuildFrame(got, 500, 300)
		want := &gfx.DisplayList{}
		full.u.InvalidateAll()
		full.u.BuildFrame(want, 500, 300)
		if len(got.Cmds) != len(want.Cmds) {
			t.Fatalf("%s: %d commands; a full frame has %d", step.name, len(got.Cmds), len(want.Cmds))
		}
		for j := range got.Cmds {
			if !gfx.CmdEqual(got, &got.Cmds[j], want, &want.Cmds[j]) {
				t.Fatalf("%s: command %d is %+v %+v; a full frame has %+v %+v", step.name, j,
					got.Cmds[j], *got.TextOf(&got.Cmds[j]), want.Cmds[j], *want.TextOf(&want.Cmds[j]))
			}
		}
		if i > 1 && i < 6 && kept.u.Reused() == 0 {
			t.Fatalf("%s: no commands were reused", step.name)
		}
	}
}
