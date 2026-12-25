package ui

import "testing"

func TestDialogEnter(t *testing.T) {
	u := fakeUi()
	root, g, _ := glassFixture(u)
	d := NewDialog()
	b := NewButton("Answer")
	d.Add(root)
	d.Add(b)
	u.Root = d
	picks, presses := 0, 0
	g.OnPick = func(_, _ float32, _ int) { picks++ }
	b.OnClick = func() { presses++ }

	u.setFocus(g, true)
	u.KeyDown(Key{Name: "Enter"})
	b.Default = true
	u.KeyDown(Key{Name: "Enter"})
	u.KeyDown(Key{Name: " "})
	if picks != 2 || presses != 1 {
		t.Fatalf("picks = %d, presses = %d; want 2 and 1", picks, presses)
	}
}
