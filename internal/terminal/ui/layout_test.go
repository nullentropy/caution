package ui

import (
	"fmt"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

func fakeUi() *UI {
	u := New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		runes := []rune(s)
		glyphs := make([]text.Placed, len(runes))
		for i := range runes {
			glyphs[i] = text.Placed{GID: 1, X: float32(i) * 7, Cluster: i}
		}
		return &text.Run{Glyphs: glyphs, Width: float32(len(runes)) * 7, Ascent: 10, Descent: 3}
	}
	return u
}

func layout(u *UI, root Widget, w, h float32) {
	root.Base().UI = u
	root.Base().Bounds = gfx.R(0, 0, w, h)
	root.LayoutChildren()
}

func wantBounds(t *testing.T, w Widget, x, y, wd, ht float32) {
	t.Helper()
	b := w.Base().Bounds
	if b.X != x || b.Y != y || b.W != wd || b.H != ht {
		t.Fatalf("bounds = (%g,%g %gx%g); want (%g,%g %gx%g)", b.X, b.Y, b.W, b.H, x, y, wd, ht)
	}
}

func TestAnchorsStretch(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	root.Add(c)
	c.Anchors = &Anchors{Left: f32p(10), Right: f32p(20), Top: f32p(5), Bottom: f32p(5)}
	layout(u, root, 200, 100)
	wantBounds(t, c, 10, 5, 170, 90)
}

func TestAnchorsPin(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	root.Add(c)
	c.Width, c.Height = f32p(50), f32p(20)
	c.Anchors = &Anchors{Right: f32p(10), Bottom: f32p(10)}
	layout(u, root, 200, 100)
	wantBounds(t, c, 140, 70, 50, 20)

	c.Width = f32p(500)
	layout(u, root, 200, 100)
	wantBounds(t, c, 0, 70, 190, 20)
}

func TestAnchorTopKeepsHeight(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	root.Add(c)
	c.Height = f32p(40)
	c.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(80)}
	layout(u, root, 200, 100)
	wantBounds(t, c, 0, 80, 200, 40)
}

func TestAnchorsCenter(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	root.Add(c)
	c.Width, c.Height = f32p(40), f32p(20)
	c.Anchors = &Anchors{CenterX: f32p(0), CenterY: f32p(-10)}
	layout(u, root, 200, 100)
	wantBounds(t, c, 80, 30, 40, 20)
}

func TestDockOrder(t *testing.T) {
	u := fakeUi()
	d := NewDock()
	top := NewPanel()
	top.Height = f32p(30)
	top.Dock = "top"
	left := NewPanel()
	left.Width = f32p(50)
	left.Dock = "left"
	fill := NewPanel()
	fill.Dock = "fill"
	d.Add(top)
	d.Add(left)
	d.Add(fill)
	layout(u, d, 200, 100)
	wantBounds(t, top, 0, 0, 200, 30)
	wantBounds(t, left, 0, 30, 50, 70)
	wantBounds(t, fill, 50, 30, 150, 70)
}

func TestStackWeights(t *testing.T) {
	u := fakeUi()
	s := NewVStack()
	s.Spacing = 0
	s.Align = "stretch"
	a := NewPanel()
	a.StackSize = StackSize{Kind: "fixed", Px: 20}
	b := NewPanel()
	b.StackSize = StackSize{Kind: "fill", Weight: 1}
	c := NewPanel()
	c.StackSize = StackSize{Kind: "fill", Weight: 3}
	s.Add(a)
	s.Add(b)
	s.Add(c)
	layout(u, s, 100, 100)
	wantBounds(t, a, 0, 0, 100, 20)
	wantBounds(t, b, 0, 20, 100, 20)
	wantBounds(t, c, 0, 40, 100, 60)
}

func wrapFixtureLabel() *Label {
	textStr := "aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa"
	l := NewLabel(textStr, gfx.NewFont(13, gfx.FontOpts{}), nil)
	l.Wrap = true
	return l
}

func TestAnchoredWrap(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	l := wrapFixtureLabel()
	root.Add(l)
	l.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	layout(u, root, 100, 400)
	wantBounds(t, l, 0, 0, 100, 61)
}

func TestDockedWrap(t *testing.T) {
	u := fakeUi()
	d := NewDock()
	l := wrapFixtureLabel()
	l.Dock = "top"
	fill := NewPanel()
	fill.Dock = "fill"
	d.Add(l)
	d.Add(fill)
	layout(u, d, 100, 400)
	wantBounds(t, l, 0, 0, 100, 61)
	wantBounds(t, fill, 0, 61, 100, 339)
}

func TestNestedWrap(t *testing.T) {
	u := fakeUi()
	col := NewVStack()
	col.Spacing = 0
	col.Align = "stretch"
	row := NewHStack()
	row.Spacing = 0
	gutter := NewPanel()
	w := float32(20)
	gutter.Width = &w
	l := wrapFixtureLabel()
	l.StackSize = StackSize{Kind: "fill", Weight: 1}
	row.Add(gutter)
	row.Add(l)
	next := NewPanel()
	h := float32(10)
	next.Height = &h
	col.Add(row)
	col.Add(next)
	layout(u, col, 120, 400)
	wantBounds(t, row, 0, 0, 120, 61)
	wantBounds(t, l, 20, 0, 100, 61)
	wantBounds(t, next, 0, 61, 120, 10)
}

func TestStickBottom(t *testing.T) {
	u := fakeUi()
	sv := NewScrollView()
	sv.StickBottom = true
	content := NewPanel()
	h := float32(500)
	content.Height = &h
	content.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	sv.Add(content)
	layout(u, sv, 100, 200)
	if sv.ScrollY != 300 {
		t.Fatalf("initial ScrollY = %g; want 300", sv.ScrollY)
	}
	h = 700
	sv.LayoutChildren()
	if sv.ScrollY != 500 {
		t.Fatalf("after growth ScrollY = %g; want 500", sv.ScrollY)
	}
	sv.ScrollBy(-100)
	h = 900
	sv.LayoutChildren()
	if sv.ScrollY != 400 {
		t.Fatalf("scrolled away ScrollY = %g; want 400", sv.ScrollY)
	}
}

func TestSplitOnePane(t *testing.T) {
	u := fakeUi()
	sp := NewSplitView()
	a := NewPanel()
	sp.Add(a)
	layout(u, sp, 600, 400)
	wantBounds(t, a, 0, 0, 600, 400)
	if hit := sp.HitTest(300, 10); hit == sp {
		t.Fatal("a one-pane split hit-tests a divider")
	}
}

func TestPinEnd(t *testing.T) {
	u := fakeUi()
	sp := NewSplitView()
	sp.PinEnd, sp.Pos, sp.MinA, sp.MinB = true, 200, 100, 100
	a, b := NewPanel(), NewPanel()
	sp.Add(a)
	sp.Add(b)
	layout(u, sp, 600, 400)
	wantBounds(t, a, 0, 0, 600-splitDivider-200, 400)
	wantBounds(t, b, 600-200, 0, 200, 400)
	layout(u, sp, 900, 400)
	wantBounds(t, b, 900-200, 0, 200, 400)

	layout(u, sp, 600, 400)
	sp.OnPointerDown(394+3, 10, 0)
	sp.OnPointerDrag(294+3, 10)
	sp.OnPointerUp(294+3, 10)
	layout(u, sp, 600, 400)
	wantBounds(t, b, 300, 0, 300, 400)
	if sp.Pos != 300 {
		t.Fatalf("Pos after drag = %g, want the second pane's 300", sp.Pos)
	}
}

func TestDialogTabTrap(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	bg := NewButton("background")
	root.Add(bg)
	dlg := NewDialog()
	inA := NewButton("in-a")
	inB := NewButton("in-b")
	dlg.Add(inA)
	dlg.Add(inB)
	root.Add(dlg)
	u.SetRoot(root)
	layout(u, root, 400, 300)

	u.moveFocus(1)
	if u.focused != Widget(inA) {
		t.Fatalf("first Tab focused %T; want the dialog's first button", u.focused)
	}
	u.moveFocus(1)
	if u.focused != Widget(inB) {
		t.Fatalf("second Tab focused %T; want the dialog's second button", u.focused)
	}
	u.moveFocus(1)
	if u.focused != Widget(inA) {
		t.Fatal("third Tab must wrap inside the dialog, not reach the background")
	}
}

func TestTabScroll(t *testing.T) {
	u := fakeUi()
	sv := NewScrollView()
	one := NewButton("one")
	one.Anchors = &Anchors{Left: f32p(0), Top: f32p(0)}
	two := NewButton("two")
	two.Anchors = &Anchors{Left: f32p(0), Top: f32p(500)}
	sv.Add(one)
	sv.Add(two)
	u.SetRoot(sv)
	layout(u, sv, 200, 100)

	u.moveFocus(1)
	if sv.ScrollY != 0 {
		t.Fatalf("focusing a visible widget scrolled to %g", sv.ScrollY)
	}
	u.moveFocus(1)
	want := float32(432)
	if sv.ScrollY != want {
		t.Fatalf("scrollY = %g; want %g", sv.ScrollY, want)
	}
}

func TestThemeTween(t *testing.T) {
	u := fakeUi()
	orig := *Theme["accent"]
	defer func() { *Theme["accent"] = orig }()
	*Theme["accent"] = gfx.Hex("#000000")

	u.AnimateTheme(map[string]string{"accent": "#ffffff"})
	var dl gfx.DisplayList
	u.BuildFrame(&dl, 100, 100)
	if Theme["accent"].R > 0.5 {
		t.Fatalf("tween jumped straight to the target: %v", *Theme["accent"])
	}
	if u.TickIn() == 0 {
		t.Fatal("an active tween must keep the shell awake")
	}

	u.tween.start = u.tween.start.Add(-themeTweenDur)
	u.BuildFrame(&dl, 100, 100)
	if c := *Theme["accent"]; c.R != 1 || c.G != 1 || c.B != 1 {
		t.Fatalf("tween did not land on target: %v", c)
	}
	if u.tween != nil {
		t.Fatal("a finished tween must clear")
	}
}

func TestRowCacheEvict(t *testing.T) {
	u := fakeUi()
	tv := NewTableView()
	tv.RowCount = 10000
	tv.UI = u
	tv.Bounds = gfx.R(0, 0, 400, 300)
	tv.ScrollY = 5000 * tv.RowHeight
	for start := 0; start < 6000; start += 100 {
		rows := make([][]string, 100)
		for i := range rows {
			rows[i] = []string{"cell"}
		}
		tv.ApplyRows(start, rows, nil, false)
	}
	if len(tv.cache) > 2100 {
		t.Fatalf("cache holds %d rows; want it bounded near 2000", len(tv.cache))
	}
	if _, ok := tv.cache[5000]; !ok {
		t.Fatal("eviction dropped a row inside the viewport")
	}
}

func TestEvictSent(t *testing.T) {
	tv := NewTableView()
	tv.RowCount = 10000
	tv.UI = fakeUi()
	tv.Bounds = gfx.R(0, 0, 400, 300)
	tv.OnVisibleRange = func(int, int) {}
	tv.sendRange([2]int{100, 140})
	tv.ScrollY = 5000 * tv.RowHeight
	for start := 0; start < 6000; start += 100 {
		tv.ApplyRows(start, make([][]string, 100), nil, false)
	}
	if _, ok := tv.cache[120]; !ok {
		t.Fatal("eviction dropped a row the server counts as sent")
	}
}

func TestRequestFocus(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	b := NewButton("go")
	root.Add(b)
	u.SetRoot(root)
	layout(u, root, 200, 100)

	b.RequestFocus()
	var dl gfx.DisplayList
	u.BuildFrame(&dl, 200, 100)
	if u.focused != Widget(b) {
		t.Fatalf("RequestFocus focused %T; want the button", u.focused)
	}
}

func TestVStackWrap(t *testing.T) {
	u := fakeUi()
	s := NewVStack()
	s.Spacing = 0
	s.Align = "stretch"
	l := wrapFixtureLabel()
	b := NewPanel()
	b.StackSize = StackSize{Kind: "fixed", Px: 10}
	s.Add(l)
	s.Add(b)
	layout(u, s, 100, 400)
	wantBounds(t, l, 0, 0, 100, 61)
	wantBounds(t, b, 0, 61, 100, 10)
}

func TestReflowSlide(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	root.Add(c)
	c.Frame = &gfx.Rect{X: 0, Y: 0, W: 100, H: 30}

	layout(u, root, 200, 400)
	u.animWalk(root, 0.016)
	wantBounds(t, c, 0, 0, 100, 30)

	c.Frame = &gfx.Rect{X: 0, Y: 100, W: 100, H: 30}
	layout(u, root, 200, 400)
	u.structural = true
	u.animWalk(root, 0.016)
	u.structural = false
	if y := c.Base().Bounds.Y; y < 0 || y >= 100 {
		t.Fatalf("mid-slide y = %g; want in [0, 100)", y)
	}

	prev := c.Base().Bounds.Y
	for range 20 {
		layout(u, root, 200, 400)
		u.animWalk(root, 0.02)
		y := c.Base().Bounds.Y
		if y < prev {
			t.Fatalf("slide reversed: %g after %g", y, prev)
		}
		prev = y
	}
	wantBounds(t, c, 0, 100, 100, 30)

	c.Frame = &gfx.Rect{X: 50, Y: 100, W: 100, H: 30}
	layout(u, root, 200, 400)
	u.animWalk(root, 0.016)
	wantBounds(t, c, 50, 100, 100, 30)
}

func TestPlacedSnaps(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	c := NewPanel()
	kid := NewPanel()
	root.Add(c)
	c.Add(kid)
	c.Frame = &gfx.Rect{X: 0, Y: 0, W: 100, H: 30}
	kid.Width, kid.Height = f32p(20), f32p(10)
	kid.Anchors = &Anchors{Right: f32p(0), Top: f32p(0)}
	layout(u, root, 200, 400)
	u.animWalk(root, 0.016)

	c.Frame = &gfx.Rect{X: 40, Y: 0, W: 120, H: 30}
	c.Base().NotePlaced()
	layout(u, root, 200, 400)
	u.structural = true
	u.animWalk(root, 0.016)
	u.structural = false
	wantBounds(t, c, 40, 0, 120, 30)
	wantBounds(t, kid, 140, 0, 20, 10)
}

func TestInsertFade(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	a := NewPanel()
	root.Add(a)
	layout(u, root, 200, 100)
	u.animWalk(root, 0.016)
	if fr := a.Base().still().fadeR; fr != 0 {
		t.Fatalf("mount-frame widget got fadeR %g; want 0", fr)
	}

	inserted := NewPanel()
	root.Add(inserted)
	layout(u, root, 200, 100)
	u.structural = true
	u.animWalk(root, 0.016)
	u.structural = false
	if fr := inserted.Base().still().fadeR; fr <= 0 || fr >= 1 {
		t.Fatalf("inserted widget fadeR = %g; want mid-fade in (0,1)", fr)
	}
	for range 20 {
		layout(u, root, 200, 100)
		u.animWalk(root, 0.02)
	}
	if fr := inserted.Base().still().fadeR; fr != 0 {
		t.Fatalf("fade never completed: fadeR = %g", fr)
	}
}

func TestSubtreeFade(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	layout(u, root, 200, 100)
	u.animWalk(root, 0.016)

	row := NewPanel()
	label := NewLabel("hi", gfx.NewFont(13, gfx.FontOpts{}), nil)
	row.Add(label)
	root.Add(row)
	layout(u, root, 200, 100)
	u.structural = true
	u.animWalk(root, 0.016)
	u.structural = false
	if fr := row.Base().still().fadeR; fr <= 0 {
		t.Fatalf("inserted row fadeR = %g; want fading", fr)
	}
	if fr := label.Base().still().fadeR; fr != 0 {
		t.Fatalf("label inside the inserted row fadeR = %g; want 0", fr)
	}
}

func TestTreeKeys(t *testing.T) {
	tv := NewTableView()
	tv.Tree = true
	tv.RowCount = 3
	tv.UI = fakeUi()
	tv.Bounds = gfx.R(0, 0, 300, 200)
	tv.ApplyRows(0, [][]string{{"a"}, {"a1"}, {"b"}}, []RowMeta{
		{Key: "a", Depth: 0, Expandable: true, Expanded: true},
		{Key: "a1", Depth: 1},
		{Key: "b", Depth: 0},
	}, false)
	var toggled []string
	tv.OnToggle = func(_ int, key string) { toggled = append(toggled, key) }

	tv.cursorRow = 1
	if !tv.OnKey(Key{Name: "Left"}) {
		t.Fatal("Left on a child not handled")
	}
	if tv.cursorRow != 0 || len(toggled) != 0 {
		t.Fatalf("cursor %d toggled %v; want parent 0, no toggles", tv.cursorRow, toggled)
	}

	if !tv.OnKey(Key{Name: "Left"}) {
		t.Fatal("Left on open parent not handled")
	}
	if len(toggled) != 1 || toggled[0] != "a" {
		t.Fatalf("toggled = %v; want [a]", toggled)
	}

	tv.meta[0] = RowMeta{Key: "a", Depth: 0, Expandable: true, Expanded: false}
	if !tv.OnKey(Key{Name: "Right"}) {
		t.Fatal("Right on collapsed parent not handled")
	}
	if len(toggled) != 2 || toggled[1] != "a" {
		t.Fatalf("toggled = %v; want [a a]", toggled)
	}
}

func TestCellWidgets(t *testing.T) {
	tv := NewTableView()
	tv.UI = fakeUi()
	tv.RowCount = 2
	tv.Bounds = gfx.R(0, 0, 300, 200)
	tv.Columns = []TableColumn{
		{Key: "name", Title: "N", Weight: 1},
		{Key: "ok", Title: "", Width: 60, Kind: "checkbox"},
		{Key: "act", Title: "", Width: 80, Kind: "button"},
	}
	tv.ApplyRows(0, [][]string{{"a", "true", "Go"}, {"b", "false", "Go"}}, nil, false)
	var got []string
	tv.OnCellActivate = func(row int, _, col, value string) {
		got = append(got, fmt.Sprintf("%d/%s/%s", row, col, value))
	}
	tv.OnRowSelect = func(row int, _ string) { t.Fatalf("cell click selected row %d", row) }

	tv.OnPointerDown(180, 46, 1)
	tv.OnPointerDown(250, 46, 1)
	want := []string{"0/ok/false", "0/act/"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("cell activations = %v; want %v", got, want)
	}
	if cell := tv.cache[0][1]; cell != "false" {
		t.Fatalf("checkbox local echo = %q; want false", cell)
	}

	selected := -1
	tv.OnRowSelect = func(row int, _ string) { selected = row }
	tv.OnPointerDown(80, 46, 1)
	if selected != 0 {
		t.Fatalf("text-cell click selected %d; want 0", selected)
	}
}

func TestColWidthsFollowChanges(t *testing.T) {
	tv := NewTableView()
	tv.UI = fakeUi()
	tv.Bounds = gfx.R(0, 0, 600, 300)
	tv.Columns = []TableColumn{{Key: "a", Title: "A", Weight: 1}, {Key: "b", Title: "B", Width: 100}}
	if w := tv.colWidths(); w[0] != 500 || w[1] != 100 {
		t.Fatalf("widths = %v; want [500 100]", w)
	}
	tv.Bounds.W = 800
	if w := tv.colWidths(); w[0] != 700 {
		t.Fatalf("after resize widths = %v; want [700 100]", w)
	}
	tv.Columns[1].Width = 300
	if w := tv.colWidths(); w[0] != 500 || w[1] != 300 {
		t.Fatalf("after width edit widths = %v; want [500 300]", w)
	}
	tv.Columns = append(tv.Columns, TableColumn{Key: "c", Title: "C", Weight: 1})
	if w := tv.colWidths(); len(w) != 3 || w[0] != 250 || w[2] != 250 {
		t.Fatalf("after adding a column widths = %v; want [250 300 250]", w)
	}
}
