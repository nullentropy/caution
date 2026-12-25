package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

func richUi() *UI {
	u := New()
	u.Measure = func(f gfx.Font, s string) *text.Run {
		adv := float32(7)
		if f.Mono {
			adv = 10
		}
		runes := []rune(s)
		glyphs := make([]text.Placed, len(runes))
		for i := range runes {
			glyphs[i] = text.Placed{GID: 1, X: float32(i) * adv, Cluster: i}
		}
		return &text.Run{Glyphs: glyphs, Width: float32(len(runes)) * adv, Ascent: 10, Descent: 3}
	}
	return u
}

func mountRich(u *UI, w float32, spans ...Span) *RichText {
	r := NewRichText(gfx.NewFont(13, gfx.FontOpts{}), nil)
	r.SetSpans(spans)
	r.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	root := NewPanel()
	root.Add(r)
	u.Root = root
	u.BuildFrame(&gfx.DisplayList{}, w, 300)
	return r
}

type placedText struct {
	s    string
	x, y float32
}

func paintedText(dl *gfx.DisplayList) []placedText {
	var out []placedText
	for i := range dl.Cmds {
		if c := &dl.Cmds[i]; c.Kind == gfx.CmdText {
			t := dl.TextOf(c)
			out = append(out, placedText{t.Text, t.X, t.Y})
		}
	}
	return out
}

func TestRichWrap(t *testing.T) {
	u := richUi()
	r := mountRich(u, 50, Span{Text: "foo"}, Span{Text: "bar baz", Bold: true})
	dl := &gfx.DisplayList{}
	r.PaintSelf(dl)
	want := []placedText{{"foo", 0, 0}, {"bar", 21, 0}, {"baz", 0, 16}}
	got := paintedText(dl)
	if len(got) != len(want) {
		t.Fatalf("painted %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("painted %v, want %v", got, want)
		}
	}
	if r.Bounds.H != 29 {
		t.Fatalf("two lines of 13px with 25%% leading should be 29 tall, got %g", r.Bounds.H)
	}
}

func TestRichHeight(t *testing.T) {
	u := richUi()
	r := mountRich(u, 200, Span{Text: "aaaa "}, Span{Text: "bbbb", Mono: true})
	if h, _ := r.HeightForWidth(80); h != 13 {
		t.Fatalf("one line should be 13 tall, got %g", h)
	}
	if h, _ := r.HeightForWidth(70); h != 29 {
		t.Fatalf("two lines should be 29 tall, got %g", h)
	}
}

func TestRichSelection(t *testing.T) {
	u := richUi()
	r := mountRich(u, 50, Span{Text: "foo"}, Span{Text: "bar baz", Bold: true})
	r.Selectable = true

	u.PointerDown(28, 5)
	u.PointerMove(14, 20)
	u.PointerUp(14, 20)
	if got := u.SelectedText(); got != "ar ba" {
		t.Fatalf("selected %q, want %q", got, "ar ba")
	}

	u.PointerDown(10, 5)
	u.PointerUp(10, 5)
	u.PointerDown(10, 5)
	u.PointerUp(10, 5)
	if got := u.SelectedText(); got != "foobar" {
		t.Fatalf("double-click selected %q, want %q", got, "foobar")
	}
}

func TestSpanClick(t *testing.T) {
	u := richUi()
	var cursor string
	u.SetCursor = func(name string) { cursor = name }
	r := mountRich(u, 200, Span{Text: "see "}, Span{Text: "here", Action: "open"}, Span{Text: " now"})
	r.Selectable = true
	var fired []string
	r.OnSpanClick = func(a string) { fired = append(fired, a) }

	u.PointerDown(40, 5)
	u.PointerUp(40, 5)
	if len(fired) != 1 || fired[0] != "open" {
		t.Fatalf("click on the span fired %v, want [open]", fired)
	}

	u.PointerDown(30, 5)
	u.PointerMove(50, 5)
	u.PointerUp(50, 5)
	if len(fired) != 1 {
		t.Fatalf("a drag that selected %q fired %v", u.SelectedText(), fired)
	}
	if got := u.SelectedText(); got == "" {
		t.Fatal("the drag should have selected text")
	}

	u.PointerDown(10, 5)
	u.PointerUp(10, 5)
	if len(fired) != 1 {
		t.Fatalf("click on plain text fired %v", fired)
	}

	u.PointerMove(40, 5)
	if cursor != "pointer" {
		t.Fatalf("cursor over the span is %q, want pointer", cursor)
	}
	u.PointerMove(10, 5)
	if cursor != "text" {
		t.Fatalf("cursor over plain selectable text is %q, want text", cursor)
	}
}

func TestSpanClickPlain(t *testing.T) {
	u := richUi()
	r := mountRich(u, 200, Span{Text: "go", Action: "run"})
	var fired []string
	r.OnSpanClick = func(a string) { fired = append(fired, a) }
	u.PointerDown(5, 5)
	u.PointerUp(5, 5)
	if len(fired) != 1 || fired[0] != "run" {
		t.Fatalf("fired %v, want [run]", fired)
	}
}

func TestRichTabs(t *testing.T) {
	u := richUi()
	r := mountRich(u, 500,
		Span{Text: "a\tx\n"},
		Span{Text: "ab", Bold: true}, Span{Text: "cd\ty\n", Mono: true},
		Span{Text: "abcdefghi\tz"})
	dl := &gfx.DisplayList{}
	r.PaintSelf(dl)
	stop := float32(7 * text.TabSize)
	want := map[string]placedText{
		"x": {"x", stop, 0},
		"y": {"y", 10 * text.TabSize, 16},
		"z": {"z", 2 * stop, 32},
	}
	seen := 0
	for _, p := range paintedText(dl) {
		if strings.Contains(p.s, "\t") {
			t.Fatalf("tab reached the shaper: %q", p.s)
		}
		if w, ok := want[p.s]; ok {
			if p != w {
				t.Fatalf("painted %v, want %v", p, w)
			}
			seen++
		}
	}
	if seen != len(want) {
		t.Fatalf("painted %v, want x, y and z on their own", paintedText(dl))
	}
}

func TestMonoTabs(t *testing.T) {
	u := richUi()
	r := mountRich(u, 500, Span{Text: "\tx\n", Mono: true}, Span{Text: "        x", Mono: true})
	dl := &gfx.DisplayList{}
	r.PaintSelf(dl)
	var xs []float32
	for _, p := range paintedText(dl) {
		if strings.TrimSpace(p.s) == "x" {
			xs = append(xs, p.x+float32(strings.Index(p.s, "x"))*10)
		}
	}
	if len(xs) != 2 || xs[0] != xs[1] {
		t.Fatalf("x at %v, want the tab and 8 spaces to land on the same column", xs)
	}
}

func TestSpanClickThrough(t *testing.T) {
	u := richUi()
	r := mountRich(u, 200, Span{Text: "see "}, Span{Text: "here", Action: "open", Tip: "https://h2g2.example/42"})
	r.ClickThrough = true
	if hit := u.Root.HitTest(10, 5); hit == Widget(r) {
		t.Fatal("plain text of a click-through RichText took the pointer")
	}
	if hit := u.Root.HitTest(40, 5); hit != Widget(r) {
		t.Fatalf("the span should take the pointer, hit %T", hit)
	}
	if tip := tipFor(r, 40, 5); tip != "https://h2g2.example/42" {
		t.Fatalf("tip over the span is %q", tip)
	}
}

func TestRichSingleLine(t *testing.T) {
	u := richUi()
	r := mountRich(u, 60, Span{Text: "Mostly harmless, "}, Span{Text: "https://h2g2.example/earth", Action: "open"})
	r.SingleLine = true
	l := r.layout(60)
	if len(l.lines) != 1 || !l.elided {
		t.Fatalf("single line laid out %d lines, elided %v", len(l.lines), l.elided)
	}
	if got := r.text[l.lines[0].Start:l.lines[0].End]; got != "Mostly " {
		t.Fatalf("kept %q before the ellipsis", got)
	}
}

func TestRichAppend(t *testing.T) {
	u := realUi()
	f := gfx.NewFont(13, gfx.FontOpts{})
	grown := NewRichText(f, nil)
	grown.UI = u
	var all []Span
	same := func(step int, w float32) {
		t.Helper()
		at := 0
		for _, sp := range all {
			got := grown.spans[grown.spanAtByte(at)]
			if !strings.HasPrefix(grown.Text()[at:], sp.Text) || got.Bold != sp.Bold || got.Mono != sp.Mono {
				t.Fatalf("step %d: the text at byte %d is not the span sent", step, at)
			}
			at += len(sp.Text)
		}
		if at != len(grown.Text()) {
			t.Fatalf("step %d: %d bytes of text for %d bytes of spans", step, len(grown.Text()), at)
		}
		fresh := NewRichText(f, nil)
		fresh.UI = u
		fresh.SetSpans(append([]Span(nil), grown.spans...))
		a, b := grown.layout(w), fresh.layout(w)
		if len(a.lines) != len(b.lines) {
			t.Fatalf("step %d: appended layout has %d lines, fresh has %d", step, len(a.lines), len(b.lines))
		}
		for i := range a.lines {
			if fmt.Sprint(a.lines[i]) != fmt.Sprint(b.lines[i]) {
				t.Fatalf("step %d line %d: appended %v, fresh %v", step, i, a.lines[i], b.lines[i])
			}
		}
		if got, want := grown.IntrinsicSize(), fresh.IntrinsicSize(); got != want {
			t.Fatalf("step %d: appended size %v, fresh %v", step, got, want)
		}
	}
	for i := range 120 {
		sp := Span{Text: fmt.Sprintf("chunk %d streams in ", i), Bold: i%4 == 0, Mono: i%11 == 5}
		if i%9 == 8 {
			sp.Text += "\n"
		}
		all = append(all, sp)
		grown.AppendSpans([]Span{sp})
		switch {
		case i%6 == 5:
			all = append([]Span(nil), all...)
			k := i * 7 % len(all)
			all[k].Bold = !all[k].Bold
			grown.SetSpans(append([]Span(nil), all...))
			same(i, 220)
		case i%13 == 6:
			k := i / 3
			head, tail := all[k], all[k]
			cut := len(head.Text) / 2
			head.Text, tail.Text, tail.Color = head.Text[:cut], tail.Text[cut:], &gfx.Color{R: 1, A: 1}
			all = slices.Concat(all[:k], []Span{head, tail}, all[k+1:])
			grown.SetSpans(append([]Span(nil), all...))
			same(i, 220)
		case i%5 != 0:
			same(i, 220)
		case i%10 == 0:
			same(i, 340)
		}
	}
	same(120, 220)
}

func TestRichRestyle(t *testing.T) {
	u := realUi()
	r := NewRichText(gfx.NewFont(13, gfx.FontOpts{}), nil)
	r.UI = u
	plain := []Span{{Text: "first words "}, {Text: "thenoneword"}}
	bold := []Span{{Text: "first words "}, {Text: "thenoneword", Bold: true}}
	r.SetSpans(plain)
	narrow := r.IntrinsicSize().W
	r.SetSpans(bold)
	w := (narrow + r.IntrinsicSize().W) / 2
	if n := len(r.layout(w).lines); n != 2 {
		t.Fatalf("the bold text takes %d lines at a width between plain and bold, want 2", n)
	}
	r.SetSpans(plain)
	l := r.layout(w)
	if len(l.lines) != 1 || l.lines[0].End != len(r.Text()) || len(l.lines[0].frags) != 2 {
		t.Fatalf("after the bold went away the text still wraps as it did in bold: %v", l.lines)
	}
}
