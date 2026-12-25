package ui

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

const taPadY = 8

type TextArea struct {
	TextField
	Rows       int
	MaxRows    int
	EnterSends bool
	OnHeight   func(h float32)

	scrollY   float32
	shownH    float32
	thumbGrab *float32
	seenSel   int
	seenValue string
	seenH     float32
	goalX     *float32
	cache     *taCache
	wrap      text.WrapCache
}

type taCache struct {
	value   string
	fontKey string
	epoch   int
	w       float32
	lines   []text.Line
}

func NewTextArea() *TextArea {
	a := &TextArea{TextField: TextField{FontSize: 14}, Rows: 4}
	a.self = a
	return a
}

func (a *TextArea) metrics() (lineH, advance float32) {
	m := a.UI.Measure(a.font(), "Mg")
	lineH = m.Ascent + m.Descent
	return lineH, lineH + float32(int(lineH*0.25+0.5))
}

func (a *TextArea) volatileSize() {}

func (a *TextArea) IntrinsicSize() Size {
	return Size{280, a.heightOf(a.rowsAt(a.Bounds.W))}
}

func (a *TextArea) HeightForWidth(w float32) (float32, bool) {
	if a.MaxRows <= a.Rows {
		return 0, false
	}
	return a.heightOf(a.rowsAt(w)), true
}

func (a *TextArea) heightOf(rows int) float32 {
	lineH, adv := a.metrics()
	return ceil32(taPadY*2 + lineH + float32(rows-1)*adv)
}

func (a *TextArea) rowsAt(w float32) int {
	lo := max(1, a.Rows)
	hi := max(lo, a.MaxRows)
	if hi == lo || w <= 0 {
		return lo
	}
	var n int
	if abs32(w-a.Bounds.W) < 0.5 {
		n = len(a.lines().lines)
	} else {
		f := a.font()
		n = len(text.Wrap(func(s string) float32 { return a.UI.Measure(f, s).Width }, a.Value, max(1, w-tfPadX()*2)))
	}
	return min(max(n, lo), hi)
}

func (a *TextArea) ForceClear() {
	a.TextField.ForceClear()
	a.scrollY = 0
	a.goalX = nil
}

func (a *TextArea) lines() *taCache {
	w := max(1, a.Bounds.W-tfPadX()*2)
	f := a.font()
	if c := a.cache; c != nil && c.value == a.Value && c.fontKey == f.Key &&
		c.epoch == a.UI.MeasureEpoch() && abs32(c.w-w) < 0.5 {
		return c
	}
	if c := a.cache; c == nil || c.fontKey != f.Key || c.epoch != a.UI.MeasureEpoch() {
		a.wrap = text.WrapCache{}
	}
	ls := a.wrap.Wrap(func(s string) float32 { return a.UI.Measure(f, s).Width }, a.Value, w)
	a.cache = &taCache{value: a.Value, fontKey: f.Key, epoch: a.UI.MeasureEpoch(), w: w, lines: ls}
	return a.cache
}

func (a *TextArea) lineOf(c *taCache, offset int) int {
	return max(0, sort.Search(len(c.lines), func(i int) bool { return c.lines[i].Start > offset })-1)
}

func (a *TextArea) lineRun(c *taCache, i int) ([]float32, string) {
	lineText := a.Value[c.lines[i].Start:c.lines[i].End]
	run := a.UI.Measure(a.font(), lineText)
	return runeBoundaryXs(run, utf8.RuneCountInString(lineText)), lineText
}

func (a *TextArea) xIn(c *taCache, i, offset int, xs []float32) float32 {
	ln := c.lines[i]
	return xs[min(utf8.RuneCountInString(a.Value[ln.Start:clampInt(offset, ln.Start, ln.End)]), len(xs)-1)]
}

func (a *TextArea) caretPos(c *taCache, offset int) (li int, x float32) {
	if len(c.lines) == 0 {
		return 0, 0
	}
	li = a.lineOf(c, offset)
	xs, _ := a.lineRun(c, li)
	return li, a.xIn(c, li, offset, xs)
}

func (a *TextArea) offsetNear(c *taCache, i int, x float32) int {
	xs, lineText := a.lineRun(c, i)
	best, bestD := 0, float32(1e30)
	for j, bx := range xs {
		if d := abs32(x - bx); d < bestD {
			bestD, best = d, j
		}
	}
	return c.lines[i].Start + byteOf(lineText, best)
}

func (a *TextArea) offsetAtPoint(x, y float32) int {
	c := a.lines()
	if len(c.lines) == 0 {
		return 0
	}
	_, adv := a.metrics()
	localY := y - (a.Bounds.Y + taPadY) + a.scrollY
	li := clampInt(int(localY/adv), 0, len(c.lines)-1)
	return a.offsetNear(c, li, x-(a.Bounds.X+tfPadX()))
}

func (a *TextArea) lineStart(offset int) int {
	c := a.lines()
	if len(c.lines) == 0 {
		return 0
	}
	return c.lines[a.lineOf(c, offset)].Start
}

func (a *TextArea) lineEnd(offset int) int {
	c := a.lines()
	if len(c.lines) == 0 {
		return 0
	}
	return c.lines[a.lineOf(c, offset)].End
}

func (a *TextArea) verticalMove(dir int, extend bool) {
	c := a.lines()
	li, x := a.caretPos(c, a.caret())
	if a.goalX != nil {
		x = *a.goalX
	}
	gx := x
	a.goalX = &gx
	var to int
	target := li + dir
	switch {
	case target < 0:
		to = 0
	case target >= len(c.lines):
		to = len(a.Value)
	default:
		to = a.offsetNear(c, target, x)
	}
	a.moveCaret(to, extend)
}

func (a *TextArea) SyncFromHost(value string, selStart, selEnd int, typed bool) {
	if selStart != a.selStart || selEnd != a.selEnd {
		a.goalX = nil
	}
	a.TextField.SyncFromHost(value, selStart, selEnd, typed)
}

func (a *TextArea) hostKey(k Key) bool {
	plain := !k.Meta && !k.Ctrl && !k.Alt
	switch {
	case k.Name == "Up" && plain:
		a.verticalMove(-1, k.Shift)
		return true
	case k.Name == "Down" && plain:
		a.verticalMove(1, k.Shift)
		return true
	case k.Name == "Enter" && (k.Meta || k.Ctrl || a.EnterSends && plain && !k.Shift):
		a.Submit()
		return true
	case k.Name == "Escape":
		return !a.EnterSends && a.revert()
	}
	return false
}

func (a *TextArea) OnKey(k Key) bool {
	if a.hostEdited() {
		return a.hostKey(k)
	}
	n := len(a.Value)
	s, e := a.selRange()
	caret := a.caret()
	cmdish := k.Meta || k.Ctrl
	vertical := k.Name == "Up" || k.Name == "Down"
	if !vertical {
		a.goalX = nil
	}
	switch k.Name {
	case "Enter":
		if cmdish || a.EnterSends && !k.Shift && !k.Alt {
			a.Submit()
			return true
		}
		a.edit(s, e, "\n")
		return true
	case "Backspace":
		switch {
		case s != e:
			a.edit(s, e, "")
		case k.Meta:
			a.edit(a.lineStart(caret), caret, "")
		case k.Alt:
			a.edit(a.wordLeft(caret), caret, "")
		case caret > 0:
			a.edit(a.before(caret), caret, "")
		}
		return true
	case "Delete":
		if s != e {
			a.edit(s, e, "")
		} else if caret < n {
			a.edit(caret, a.after(caret), "")
		}
		return true
	case "Left":
		to := a.before(caret)
		switch {
		case k.Meta:
			to = a.lineStart(caret)
		case k.Alt:
			to = a.wordLeft(caret)
		case s != e && !k.Shift:
			to = s
		}
		a.moveCaret(to, k.Shift)
		return true
	case "Right":
		to := a.after(caret)
		switch {
		case k.Meta:
			to = a.lineEnd(caret)
		case k.Alt:
			to = a.wordRight(caret)
		case s != e && !k.Shift:
			to = e
		}
		a.moveCaret(to, k.Shift)
		return true
	case "Up":
		if k.Meta {
			a.moveCaret(0, k.Shift)
		} else {
			a.verticalMove(-1, k.Shift)
		}
		return true
	case "Down":
		if k.Meta {
			a.moveCaret(n, k.Shift)
		} else {
			a.verticalMove(1, k.Shift)
		}
		return true
	case "Home":
		a.moveCaret(a.lineStart(caret), k.Shift)
		return true
	case "End":
		a.moveCaret(a.lineEnd(caret), k.Shift)
		return true
	case "a":
		if cmdish {
			a.SelectAll()
			return true
		}
	case "c":
		if cmdish && s != e {
			a.writeClipboard(s, e)
			return true
		}
	case "x":
		if cmdish {
			if s != e {
				a.writeClipboard(s, e)
				a.edit(s, e, "")
			}
			return true
		}
	case "v":
		if cmdish {
			a.pasteMultiline()
			return true
		}
	case "z":
		if cmdish {
			if k.Shift {
				a.redoEdit()
			} else {
				a.undoEdit()
			}
			return true
		}
	case "Escape":
		return !a.EnterSends && a.revert()
	}
	return false
}

func (a *TextArea) pasteMultiline() {
	if a.UI.ReadClipboard == nil {
		return
	}
	raw := a.UI.ReadClipboard()
	if a.refusePaste(raw) {
		return
	}
	if raw == "" {
		if a.UI.PasteImage != nil {
			b := a.Bounds
			a.UI.PasteImage(b.X+b.W/2, b.Y+b.H/2)
		}
		return
	}
	clip := strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, raw)
	if clip == "" {
		return
	}
	s, e := a.selRange()
	a.edit(s, e, clip)
}

func (a *TextArea) contentH() float32 {
	lineH, adv := a.metrics()
	n := max(1, len(a.lines().lines))
	return lineH + float32(n-1)*adv
}

func (a *TextArea) Scrollable() bool {
	return a.UI != nil && a.contentH() > a.Bounds.H-taPadY*2
}

func (a *TextArea) maxScroll() float32 {
	return max(0, a.contentH()-(a.Bounds.H-taPadY*2))
}

func (a *TextArea) thumbRect() (gfx.Rect, bool) {
	maxS := a.maxScroll()
	if maxS <= 0.5 {
		return gfx.Rect{}, false
	}
	b := a.Bounds
	track := b.H - 8
	h := max(28, track*((b.H-taPadY*2)/a.contentH()))
	y := b.Y + 4 + (a.scrollY/maxS)*(track-h)
	return gfx.R(b.X+b.W-scrollGutter, y, 6, h), true
}

func (a *TextArea) ScrollBy(dy float32) {
	maxS := a.maxScroll()
	next := min(max(a.scrollY+dy, 0), maxS)
	if next != a.scrollY {
		a.scrollY = next
		a.InvalidateWidget()
	}
}

func (a *TextArea) PaintSelf(dl *gfx.DisplayList) {
	b := a.Bounds
	if a.UI.ShowFocusRing(a) {
		PaintFocusRing(dl, b, Metrics.RadiusControl)
	}
	border := Theme["controlEdge"]
	bw := Metrics.BorderWidth
	if a.Focused {
		border = Theme["accent"]
		bw = Metrics.BorderWidth * 1.5
	}
	dl.Rect(b, *Theme["panelInset"], gfx.RectOpts{
		Radius: gfx.CornerRadius(Metrics.RadiusControl), BorderWidth: bw, BorderColor: border,
	})

	lineH, adv := a.metrics()
	c := a.lines()
	innerH := b.H - taPadY*2

	moved := a.selEnd != a.seenSel || a.Value != a.seenValue || b.H != a.seenH
	a.seenSel, a.seenValue, a.seenH = a.selEnd, a.Value, b.H
	if a.Focused && moved && len(c.lines) > 0 {
		li := a.lineOf(c, a.caret())
		cy := float32(li) * adv
		if cy-a.scrollY < 0 {
			a.scrollY = cy
		}
		if cy+lineH-a.scrollY > innerH {
			a.scrollY = cy + lineH - innerH
		}
	}
	a.scrollY = min(max(a.scrollY, 0), max(0, a.contentH()-innerH))
	if h := a.heightOf(a.rowsAt(b.W)); h != a.shownH {
		a.shownH = h
		if a.OnHeight != nil {
			a.OnHeight(h)
		}
	}

	textX := b.X + tfPadX()
	topY := b.Y + taPadY - a.scrollY

	dl.PushClip(gfx.Inset(b, 1.5))
	if a.Value == "" && a.Placeholder != "" {
		dl.Text(a.Placeholder, textX, b.Y+taPadY, a.font(), *Theme["inkFaint"])
	}
	s, e := a.selRange()
	for i, ln := range c.lines {
		y := topY + float32(i)*adv
		if y+lineH < b.Y || y > b.Y+b.H {
			continue
		}
		lineText := a.Value[ln.Start:ln.End]
		if a.Focused && s != e {
			la := max(s, ln.Start)
			lb := min(e, ln.End)
			empty := ln.Start == ln.End
			if lb > la || (empty && s <= ln.Start && e > ln.End) {
				xs, _ := a.lineRun(c, i)
				x0 := a.xIn(c, i, la, xs)
				x1 := x0 + 4
				if lb > la {
					x1 = a.xIn(c, i, lb, xs)
				}
				dl.Fill(gfx.R(textX+x0-1, y-1, x1-x0+2, lineH+2),
					gfx.WithAlpha(*Theme["accent"], 0.35), gfx.CornerRadius(2))
			}
		}
		dl.Text(lineText, textX, y, a.font(), *Theme["ink"])
	}
	if a.Focused && s == e && a.blinkOn() {
		li, x := a.caretPos(c, a.caret())
		dl.Fill(gfx.R(textX+x, topY+float32(li)*adv-1, 1.5, lineH+2),
			*Theme["accent"], gfx.Corners{})
	}
	dl.PopClip()
	if t, ok := a.thumbRect(); ok {
		alpha := float32(0.25)
		if a.thumbGrab != nil {
			alpha = 0.5
		}
		dl.Fill(t, gfx.WithAlpha(*Theme["ink"], alpha), gfx.CornerRadius(3))
	}
}

func (a *TextArea) OnPointerDown(x, y float32, detail int) {
	a.goalX = nil
	if t, ok := a.thumbRect(); ok && Contains(t, x, y) {
		grab := y - t.Y
		a.thumbGrab = &grab
		a.InvalidateWidget()
		return
	}
	i := a.offsetAtPoint(x, y)
	switch {
	case detail >= 3:
		s := strings.LastIndexByte(a.Value[:i], '\n') + 1
		e := len(a.Value)
		if nl := strings.IndexByte(a.Value[i:], '\n'); nl >= 0 {
			e = i + nl
		}
		a.selStart, a.selEnd, a.anchor = s, e, s
		a.touch()
		a.InvalidateWidget()
	case detail == 2:
		s, e := a.wordRangeAt(i)
		a.selStart, a.selEnd, a.anchor = s, e, s
		a.touch()
		a.InvalidateWidget()
	default:
		a.selStart, a.selEnd, a.anchor = i, i, i
		a.touch()
		a.InvalidateWidget()
	}
}

func (a *TextArea) OnPointerDrag(x, y float32) {
	if a.thumbGrab != nil {
		t, _ := a.thumbRect()
		if rng := a.Bounds.H - 8 - t.H; rng > 0 {
			a.scrollY = min(max((y-*a.thumbGrab-(a.Bounds.Y+4))/rng*a.maxScroll(), 0), a.maxScroll())
			a.InvalidateWidget()
		}
		return
	}
	a.goalX = nil
	i := a.offsetAtPoint(x, y)
	if a.selStart != a.anchor || a.selEnd != i {
		a.selStart, a.selEnd = a.anchor, i
		a.touch()
		a.InvalidateWidget()
	}
}

func (a *TextArea) OnPointerUp(_, _ float32) {
	if a.thumbGrab != nil {
		a.thumbGrab = nil
		a.InvalidateWidget()
	}
}
