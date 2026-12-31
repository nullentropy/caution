package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func textLabel(s string) *Label { return NewLabel(s, gfx.NewFont(13, gfx.FontOpts{}), nil) }

func TestScrollFills(t *testing.T) {
	u := fakeUi()
	col := NewVStack()
	title := textLabel("title")
	list := NewScrollView()
	list.Add(textLabel("row"))
	sized := NewScrollView()
	sized.Width = f32p(120)
	col.Add(title)
	col.Add(list)
	col.Add(sized)
	layout(u, col, 300, 200)
	y := title.Bounds.H + col.Spacing
	share := (200 - y - col.Spacing) / 2
	wantBounds(t, list, 0, y, 300, share)
	wantBounds(t, sized, 0, y+share+col.Spacing, 120, share)

	side := NewPanel()
	side.Width = f32p(80)
	table := NewTableView()
	row := NewHStack()
	row.Add(side)
	row.Add(table)
	layout(u, row, 300, 200)
	wantBounds(t, table, 80+row.Spacing, 0, 300-80-row.Spacing, 200)
}

func TestPanelFits(t *testing.T) {
	u := fakeUi()
	col := NewVStack()
	card := NewPanel()
	body := NewVStack()
	body.Add(textLabel("first line"))
	body.Add(textLabel("second"))
	card.Add(body)
	badge := textLabel("new")
	badge.Anchors = &Anchors{Right: f32p(4), Top: f32p(30)}
	card.Add(badge)
	next := textLabel("next")
	col.Add(card)
	col.Add(next)
	layout(u, col, 300, 200)
	bs := sizeOf(badge, badge.Base())
	wantBounds(t, card, 0, 0, max(body.Bounds.W, bs.W+4), max(body.Bounds.H, 30+bs.H))
	if want := card.Bounds.H + col.Spacing; next.Bounds.Y != want {
		t.Fatalf("the next sibling starts at y=%g; want %g, below the panel", next.Bounds.Y, want)
	}
}

func TestDialogCovers(t *testing.T) {
	u := fakeUi()
	col := NewVStack()
	above := textLabel("above")
	dlg := NewDialog()
	ok := NewButton("ok")
	ok.Anchors = &Anchors{Left: f32p(20), Bottom: f32p(20)}
	dlg.Add(ok)
	var dismissed, clicked bool
	dlg.OnDismiss = func() { dismissed = true }
	below := NewButton("below")
	below.OnClick = func() { clicked = true }
	col.Add(above)
	col.Add(dlg)
	col.Add(below)
	u.SetRoot(col)
	layout(u, col, 400, 300)
	wantBounds(t, dlg, 0, 0, 400, 300)
	if want := above.Bounds.H + col.Spacing; below.Bounds.Y != want {
		t.Fatalf("the button below starts at y=%g; want %g, as if the dialog took no space", below.Bounds.Y, want)
	}
	b := below.Bounds
	u.PointerDown(b.X+b.W/2, b.Y+b.H/2)
	u.PointerUp(b.X+b.W/2, b.Y+b.H/2)
	if clicked || !dismissed {
		t.Fatalf("click beside the card: clicked %v, dismissed %v; want false, true", clicked, dismissed)
	}
}
