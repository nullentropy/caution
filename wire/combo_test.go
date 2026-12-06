package wire

import "testing"

func TestCombo(t *testing.T) {
	for _, c := range []struct{ in, key, menu string }{
		{"i", "i", "cmd+i"},
		{"Shift+Cmd+A", "cmd+shift+a", "cmd+shift+a"},
		{"option+control+super+K", "cmd+ctrl+alt+k", "cmd+ctrl+alt+k"},
		{"ctrl+x", "ctrl+x", "ctrl+x"},
		{"shift+/", "shift+/", "shift+/"},
		{"cmd + Esc", "cmd+escape", "cmd+escape"},
		{" ", "space", "cmd+space"},
		{"ctrl+ ", "ctrl+space", "ctrl+space"},
		{"return", "enter", "cmd+enter"},
		{"+", "+", "cmd++"},
		{"cmd++", "cmd++", "cmd++"},
		{"cmd+=", "cmd+=", "cmd+="},
	} {
		if got, err := Combo(c.in); got != c.key || err != nil {
			t.Errorf("Combo(%q) = %q, %v; want %q", c.in, got, err, c.key)
		}
		if got, err := MenuCombo(c.in); got != c.menu || err != nil {
			t.Errorf("MenuCombo(%q) = %q, %v; want %q", c.in, got, err, c.menu)
		}
	}
	for _, bad := range []string{"", "cmd", "cmd+", "+k", "k+j", "cmmd+k"} {
		if _, err := Combo(bad); err == nil {
			t.Errorf("Combo(%q) did not fail", bad)
		}
		if _, err := MenuCombo(bad); err == nil {
			t.Errorf("MenuCombo(%q) did not fail", bad)
		}
	}
}
