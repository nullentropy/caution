package proto

import (
	"strconv"
	"strings"

	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func applyTermGrid(t *ui.TermGrid, id int, p props, sink EventSink) {
	setOr(p, wire.PropFontSize, &t.FontSize, 14)
	set(p, wire.PropFont, &t.Family)
	set(p, wire.PropPad, &t.Pad)
	if c := color(p[wire.PropFg]); c != nil {
		t.Fg = *c
	}
	if c := color(p[wire.PropBg]); c != nil {
		t.Bg = *c
	}
	if o, ok := p[wire.PropCursor].(props); ok {
		f := func(k string) int { n, _ := num(o[k]); return int(n) }
		t.Caret.X, t.Caret.Y = f("x"), f("y")
		t.Caret.Cells = f("w")
		x, y := t.Caret.X, t.Caret.Y
		t.Caret.Visible, _ = boolean(o["v"])
		t.Caret.Blink, _ = boolean(o["blink"])
		t.Caret.Shape, _ = str(o["shape"])
		t.Caret.Ch, _ = str(o["ch"])
		t.Caret.Fg, t.Caret.Bg = color(o["f"]), color(o["b"])
		if t.Caret.X != x || t.Caret.Y != y {
			t.Touch()
		}
	}
	for k, v := range p {
		row, ok := strings.CutPrefix(k, wire.PropLinePrefix)
		if !ok {
			continue
		}
		y, err := strconv.Atoi(row)
		if err != nil {
			continue
		}
		line, _ := v.(termLine)
		for _, tk := range line.tokens {
			r := &line.runs[tk.run]
			switch c := color(tk.name); tk.field {
			case termFg:
				r.Fg = c
			case termBg:
				r.Bg = c
			case termUnder:
				r.UnderColor = c
			}
		}
		t.Lines[y] = line.runs
	}
	if subscribed(p, wire.EvTermInput) {
		t.OnInput = func(v map[string]any) { sink.Event(id, wire.EvTermInput, v) }
	}
	if subscribed(p, wire.EvTermFocus) {
		t.OnFocus = func(f bool) { sink.Event(id, wire.EvTermFocus, f) }
	}
	if subscribed(p, wire.EvTermMouse) {
		t.OnMouse = func(v map[string]any) { sink.Event(id, wire.EvTermMouse, v) }
	}
	if subscribed(p, wire.EvGridSize) {
		t.OnGridSize = func(c, r int) { sink.Event(id, wire.EvGridSize, map[string]any{"cols": c, "rows": r}) }
	}
}
