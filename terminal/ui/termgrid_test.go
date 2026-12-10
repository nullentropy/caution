package ui

import (
	"testing"

	"github.com/nullentropy/caution/terminal/gfx"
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
	for _, cmd := range dl.Cmds {
		if cmd.Kind == gfx.CmdText && cmd.Text == s {
			return cmd.X, true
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
