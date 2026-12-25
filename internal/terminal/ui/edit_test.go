package ui

import (
	"math/rand"
	"testing"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

type runeField struct {
	rs               []rune
	selStart, selEnd int
	undo, redo       []runeShot
	typing           bool
}

type runeShot struct {
	value            string
	selStart, selEnd int
}

func (m *runeField) sel() (int, int) { return min(m.selStart, m.selEnd), max(m.selStart, m.selEnd) }

func (m *runeField) shot() runeShot { return runeShot{string(m.rs), m.selStart, m.selEnd} }

func (m *runeField) edit(s, e int, insert string, typing bool) {
	s = clampInt(s, 0, len(m.rs))
	e = clampInt(e, s, len(m.rs))
	next := string(m.rs[:s]) + insert + string(m.rs[e:])
	if next != string(m.rs) {
		coalesce := typing && m.typing && len(m.undo) > 0
		m.typing, m.redo = typing, nil
		if !coalesce {
			m.undo = append(m.undo, m.shot())
			if len(m.undo) > tfUndoCap {
				m.undo = m.undo[len(m.undo)-tfUndoCap:]
			}
		}
	}
	m.rs = []rune(next)
	m.selStart = s + utf8.RuneCountInString(insert)
	m.selEnd = m.selStart
}

func (m *runeField) swap(from, to *[]runeShot) {
	if len(*from) == 0 {
		return
	}
	top := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, m.shot())
	m.rs, m.selStart, m.selEnd, m.typing = []rune(top.value), top.selStart, top.selEnd, false
}

func (m *runeField) move(to int, extend bool) {
	to = clampInt(to, 0, len(m.rs))
	if !extend {
		m.selStart = to
	}
	m.selEnd = to
}

func (m *runeField) wordLeft() int {
	i := m.selEnd
	for i > 0 && !isWordRune(m.rs[i-1]) {
		i--
	}
	for i > 0 && isWordRune(m.rs[i-1]) {
		i--
	}
	return i
}

func (m *runeField) wordRight() int {
	i := m.selEnd
	for i < len(m.rs) && !isWordRune(m.rs[i]) {
		i++
	}
	for i < len(m.rs) && isWordRune(m.rs[i]) {
		i++
	}
	return i
}

func (m *runeField) key(k Key) {
	s, e := m.sel()
	switch k.Name {
	case "Backspace":
		switch {
		case s != e:
			m.edit(s, e, "", false)
		case k.Alt:
			m.edit(m.wordLeft(), m.selEnd, "", false)
		case m.selEnd > 0:
			m.edit(m.selEnd-1, m.selEnd, "", false)
		}
	case "Delete":
		if s != e {
			m.edit(s, e, "", false)
		} else if m.selEnd < len(m.rs) {
			m.edit(m.selEnd, m.selEnd+1, "", false)
		}
	case "Left":
		to := m.selEnd - 1
		switch {
		case k.Alt:
			to = m.wordLeft()
		case s != e && !k.Shift:
			to = s
		}
		m.move(to, k.Shift)
	case "Right":
		to := m.selEnd + 1
		switch {
		case k.Alt:
			to = m.wordRight()
		case s != e && !k.Shift:
			to = e
		}
		m.move(to, k.Shift)
	case "a":
		m.selStart, m.selEnd = 0, len(m.rs)
	case "z":
		if k.Shift {
			m.swap(&m.redo, &m.undo)
		} else {
			m.swap(&m.undo, &m.redo)
		}
	}
}

func TestEditModel(t *testing.T) {
	u := realUi()
	root := NewPanel()
	area := NewTextArea()
	area.Frame = &gfx.Rect{X: 10, Y: 10, W: 180, H: 120}
	root.Add(area)
	u.Root = root
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	u.FocusWidget(area)

	alphabet := []rune("ab z_9 é ñ 世界 🙂 \n")
	keys := []Key{
		{Name: "Backspace"}, {Name: "Backspace", Alt: true}, {Name: "Delete"},
		{Name: "Left"}, {Name: "Right"}, {Name: "Left", Shift: true}, {Name: "Right", Shift: true},
		{Name: "Left", Alt: true}, {Name: "Right", Alt: true}, {Name: "Left", Alt: true, Shift: true},
		{Name: "a", Meta: true}, {Name: "z", Meta: true}, {Name: "z", Meta: true}, {Name: "z", Meta: true, Shift: true},
	}
	r := rand.New(rand.NewSource(3))
	var m runeField
	for step := 0; step < 6000; step++ {
		what := "type"
		switch n := r.Intn(10); {
		case n < 5:
			c := alphabet[r.Intn(len(alphabet))]
			s, e := m.sel()
			if c == '\n' {
				area.OnKey(Key{Name: "Enter"})
				m.edit(s, e, "\n", false)
			} else {
				area.OnChar(c)
				m.edit(s, e, string(c), true)
			}
		case n < 6:
			what = "insert"
			text := string([]rune{alphabet[r.Intn(len(alphabet))], 'q', alphabet[r.Intn(len(alphabet))]})
			s, e := m.sel()
			area.Insert(text)
			m.edit(s, e, text, false)
		default:
			k := keys[r.Intn(len(keys))]
			what = k.Name
			area.OnKey(k)
			m.key(k)
		}
		if area.Value != string(m.rs) || area.runeOf(area.selStart) != m.selStart || area.runeOf(area.selEnd) != m.selEnd {
			t.Fatalf("step %d (%s): field %q sel %d..%d, model %q sel %d..%d", step, what,
				area.Value, area.runeOf(area.selStart), area.runeOf(area.selEnd), string(m.rs), m.selStart, m.selEnd)
		}
		if step%40 != 0 {
			continue
		}
		u.BuildFrame(&gfx.DisplayList{}, 400, 300)
		c := area.lines()
		for off := 0; off <= len(area.Value); off = area.after(off) {
			li, x := area.caretPos(c, off)
			if ln := c.lines[li]; off <= ln.End {
				if back := area.offsetNear(c, li, x); back != off && area.xIn(c, li, back, mustXs(area, c, li)) != x {
					t.Fatalf("step %d: offset %d of %q is on line %d at x %.1f, which reads back as offset %d", step, off, area.Value, li, x, back)
				}
			}
			if off == len(area.Value) {
				break
			}
		}
	}
}

func mustXs(a *TextArea, c *taCache, li int) []float32 {
	xs, _ := a.lineRun(c, li)
	return xs
}

func TestUndoOutsideSet(t *testing.T) {
	_, tf := focusedField(t)
	for _, c := range "héllo" {
		tf.OnChar(c)
	}
	tf.Value = "wörld, set by the server"
	tf.OnKey(Key{Name: "Backspace"})
	want := []string{"wörld, set by the server", "héllo", ""}
	for i, w := range want {
		tf.OnKey(Key{Name: "z", Meta: true})
		if tf.Value != w {
			t.Fatalf("undo %d gave %q, want %q", i+1, tf.Value, w)
		}
	}
	for i := len(want) - 2; i >= 0; i-- {
		tf.OnKey(Key{Name: "z", Meta: true, Shift: true})
		if tf.Value != want[i] {
			t.Fatalf("redo gave %q, want %q", tf.Value, want[i])
		}
	}

	tf.OnKey(Key{Name: "z", Meta: true})
	tf.Value = "set again"
	tf.OnKey(Key{Name: "z", Meta: true, Shift: true})
	if tf.Value != "set again" {
		t.Fatalf("redo after an outside set gave %q", tf.Value)
	}
}
