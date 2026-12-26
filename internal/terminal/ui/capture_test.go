package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestCapture(t *testing.T) {
	u := realUi()
	root := NewPanel()
	tf := NewTextField()
	tf.Frame = &gfx.Rect{X: 10, Y: 10, W: 200, H: 28}
	root.Add(tf)
	u.Root = root
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	u.FocusWidget(tf)
	beeps, combos := 0, 0
	u.Beep = func() { beeps++ }
	u.KeyCombos = map[string]int{"alt+k": 1}
	u.OnKeyCombo = func(int) { combos++ }
	var got []string
	record := func() { u.Capture(func(c string) { got = append(got, c) }) }

	record()
	u.CharInput('a')
	u.KeyDown(Key{Name: "Enter"})
	u.KeyDown(Key{Name: "a", Shift: true})
	u.KeyDown(Key{Name: "k", Alt: true})
	u.CharInput('˚')
	record()
	u.KeyDown(Key{Name: "F5"})
	record()
	u.KeyDown(Key{Name: "Escape"})
	record()
	u.PointerDown(300, 200)

	want := []string{"alt+k", "f5", "", ""}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("captured %q, want %q", got, want)
	}
	if beeps != 3 || combos != 0 || tf.Value != "" || u.Capturing() {
		t.Fatalf("beeps %d, combos %d, field %q, capturing %v", beeps, combos, tf.Value, u.Capturing())
	}
}
