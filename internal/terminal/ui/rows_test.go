package ui

import (
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestAreaRows(t *testing.T) {
	u := realUi()
	ta := NewTextArea()
	ta.UI = u
	ta.Rows, ta.MaxRows = 2, 4
	ta.Bounds = gfx.R(0, 0, 300, 0)
	long := strings.Repeat("word ", 40)
	per := int(280 / u.Measure(ta.font(), "word ").Width)
	for _, c := range []struct {
		value string
		want  int
	}{
		{"", 2},
		{"one", 2},
		{"a\nb\nc", 3},
		{"a\n", 2},
		{long, 4},
		{strings.Repeat("word ", per*2+1), 3},
		{"a\nb\nc\nd\ne\nf", 4},
	} {
		ta.Value = c.value
		got := ta.rowsAt(300)
		if got != c.want {
			t.Errorf("%q: %d rows, want %d", c.value, got, c.want)
		}
		h, ok := ta.HeightForWidth(300)
		if !ok || h != ta.heightOf(c.want) {
			t.Errorf("%q: height %v, want %v", c.value, h, ta.heightOf(c.want))
		}
	}
}
