package ui

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/nullentropy/caution/terminal/gfx"
	"github.com/nullentropy/caution/terminal/text"
)

type Span struct {
	Text               string
	Bold, Italic, Mono bool
	Font               string
	Color              *gfx.Color
	Bg                 *gfx.Color
	Action             string
	Underline          bool
	Tip                string
}

type RichText struct {
	Core
	Font         gfx.Font
	Color        *gfx.Color
	Selectable   bool
	ClickThrough bool
	SingleLine   bool
	OnSpanClick  func(action string)

	spans []Span
	text  string
	offs  []int
	rev   int

	lastSize   *richSize
	lastLayout *richLayout
	pressSpan  int
	hoverSpan  int
	overText   bool
}

type richSize struct {
	rev, epoch int
	fontKey    string
	size       Size
}

type fragment struct {
	span       int
	start, end int
	x, w       float32
	tab        bool
}

type richLine struct {
	text.Line
	frags []fragment
}

type richLayout struct {
	rev, epoch int
	fontKey    string
	w          float32
	lines      []richLine
	fonts      []gfx.Font
	shift      []float32
	singleLine bool
	elided     bool
}

func NewRichText(f gfx.Font, color *gfx.Color) *RichText {
	if color == nil {
		color = Theme["ink"]
	}
	r := &RichText{Font: f, Color: color, pressSpan: -1, hoverSpan: -1}
	r.self = r
	return r
}

func (r *RichText) SetSpans(spans []Span) {
	r.spans = spans
	r.offs = make([]int, len(spans)+1)
	r.text = ""
	for i, s := range spans {
		r.offs[i] = len(r.text)
		r.text += s.Text
	}
	r.offs[len(spans)] = len(r.text)
	r.rev++
	r.hoverSpan, r.pressSpan = -1, -1
	r.InvalidateWidget()
}

func (r *RichText) Text() string { return r.text }

func (r *RichText) spanFont(s Span) gfx.Font {
	w := r.Font.Weight
	if s.Bold {
		w = 700
	}
	family := s.Font
	if family == "" {
		family = r.Font.Family
	}
	return gfx.NewFont(r.Font.Size, gfx.FontOpts{Weight: w, Italic: s.Italic, Mono: s.Mono, Family: family})
}

func (r *RichText) measureRange(fonts []gfx.Font, a, b int) float32 {
	var w float32
	for _, f := range r.pieces(fonts, a, b) {
		w += f.w
	}
	return w
}

func (r *RichText) fragments(fonts []gfx.Font, ln text.Line) []fragment {
	return r.pieces(fonts, ln.Start, ln.End)
}

func (r *RichText) pieces(fonts []gfx.Font, a, b int) []fragment {
	var out []fragment
	var x float32
	for i := range r.spans {
		lo, hi := max(a, r.offs[i]), min(b, r.offs[i+1])
		for lo < hi {
			if r.text[lo] == '\t' {
				stop := r.UI.Measure(fonts[i], " ").Width * text.TabSize
				w := text.NextTabStop(x, stop) - x
				out = append(out, fragment{span: i, start: lo, end: lo + 1, x: x, w: w, tab: true})
				x += w
				lo++
				continue
			}
			end := hi
			if t := strings.IndexByte(r.text[lo:hi], '\t'); t >= 0 {
				end = lo + t
			}
			w := r.UI.Measure(fonts[i], r.text[lo:end]).Width
			out = append(out, fragment{span: i, start: lo, end: end, x: x, w: w})
			x += w
			lo = end
		}
	}
	return out
}

func (r *RichText) layout(w float32) *richLayout {
	if c := r.lastLayout; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key &&
		c.epoch == r.UI.MeasureEpoch() && abs32(c.w-w) < 0.5 && c.singleLine == r.SingleLine {
		return c
	}
	l := &richLayout{rev: r.rev, epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key, w: w}
	base := r.UI.Measure(r.Font, "Mg").Ascent
	for _, s := range r.spans {
		f := r.spanFont(s)
		l.fonts = append(l.fonts, f)
		l.shift = append(l.shift, base-r.UI.Measure(f, "Mg").Ascent)
	}
	measure := func(a, b int) float32 { return r.measureRange(l.fonts, a, b) }
	wrapW := max(1, w)
	if r.SingleLine {
		wrapW = math.MaxFloat32
	}
	for _, ln := range text.WrapRanges(measure, r.text, wrapW) {
		l.lines = append(l.lines, richLine{Line: ln, frags: r.fragments(l.fonts, ln)})
	}
	l.singleLine = r.SingleLine
	if r.SingleLine && len(l.lines) > 0 && w > 0 {
		if ln := l.lines[0].Line; measure(ln.Start, ln.End) > w {
			ln.End = fitEnd(measure, r.text, ln, w-r.UI.Measure(r.Font, "…").Width)
			l.lines = []richLine{{Line: ln, frags: r.fragments(l.fonts, ln)}}
			l.elided = true
		}
	}
	r.lastLayout = l
	return l
}

func fitEnd(measure func(a, b int) float32, s string, ln text.Line, w float32) int {
	var ends []int
	for i := range s[ln.Start:ln.End] {
		ends = append(ends, ln.Start+i)
	}
	lo, hi := 0, len(ends)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if measure(ln.Start, ends[mid]) <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return ends[lo]
}

func (r *RichText) IntrinsicSize() Size {
	if c := r.lastSize; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key && c.epoch == r.UI.MeasureEpoch() {
		return c.size
	}
	fonts := make([]gfx.Font, len(r.spans))
	for i, s := range r.spans {
		fonts[i] = r.spanFont(s)
	}
	lineH, _ := lineMetrics(r.UI, r.Font)
	sz := Size{ceil32(r.measureRange(fonts, 0, len(r.text))), ceil32(lineH)}
	r.lastSize = &richSize{rev: r.rev, epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key, size: sz}
	return sz
}

func (r *RichText) canEstimate() bool { return true }

func (r *RichText) estimateSize() Size {
	if c := r.lastSize; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key {
		return c.size
	}
	w, _ := estimateText(r.UI, r.Font, r.text, 1)
	lineH, _ := lineMetrics(r.UI, r.Font)
	return Size{w, ceil32(lineH)}
}

func (r *RichText) estimateHeight(w float32) (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	if c := r.lastLayout; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key && abs32(c.w-w) < 0.5 && !c.singleLine {
		return wrappedHeight(r.UI, r.Font, len(c.lines)), true
	}
	_, lines := estimateText(r.UI, r.Font, r.text, w)
	return wrappedHeight(r.UI, r.Font, lines), true
}

func (r *RichText) MinContentWidth() (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	fonts := make([]gfx.Font, len(r.spans))
	for i, s := range r.spans {
		fonts[i] = r.spanFont(s)
	}
	var w float32
	for _, wd := range wordRanges(r.text) {
		w = max(w, r.measureRange(fonts, wd[0], wd[1]))
	}
	return ceil32(w), true
}

func (r *RichText) HeightForWidth(w float32) (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	return wrappedHeight(r.UI, r.Font, len(r.layout(w).lines)), true
}

func (r *RichText) lineBoundaries(l *richLayout, ln richLine) (xs []float32, bos []int) {
	for _, f := range ln.frags {
		if f.tab {
			xs = append(xs, f.x)
			bos = append(bos, f.start)
			continue
		}
		s := r.text[f.start:f.end]
		n := utf8.RuneCountInString(s)
		rx := runeBoundaryXs(r.UI.Measure(l.fonts[f.span], s), n)
		bo := f.start
		for i := 0; i < n; i++ {
			xs = append(xs, f.x+rx[i])
			bos = append(bos, bo)
			_, sz := utf8.DecodeRuneInString(r.text[bo:])
			bo += sz
		}
	}
	var endX float32
	if n := len(ln.frags); n > 0 {
		endX = ln.frags[n-1].x + ln.frags[n-1].w
	}
	return append(xs, endX), append(bos, ln.End)
}

func (r *RichText) lineAt(l *richLayout, y float32) int {
	if len(l.lines) == 0 {
		return -1
	}
	_, adv := lineMetrics(r.UI, r.Font)
	return clampInt(int((y-r.Bounds.Y)/adv), 0, len(l.lines)-1)
}

func (r *RichText) byteAtPoint(x, y float32) int {
	l := r.layout(r.Bounds.W)
	li := r.lineAt(l, y)
	if li < 0 {
		return 0
	}
	xs, bos := r.lineBoundaries(l, l.lines[li])
	return bos[nearestBoundary(xs, x-r.Bounds.X)]
}

func (r *RichText) xAtByte(l *richLayout, ln richLine, bo int) float32 {
	xs, bos := r.lineBoundaries(l, ln)
	x := xs[0]
	for i, b := range bos {
		if b > bo {
			break
		}
		x = xs[i]
	}
	return x
}

func (r *RichText) spanAt(x, y float32) int {
	l := r.layout(r.Bounds.W)
	li := r.lineAt(l, y)
	if li < 0 {
		return -1
	}
	_, adv := lineMetrics(r.UI, r.Font)
	top := r.Bounds.Y + float32(li)*adv
	if y < top || y >= top+adv {
		return -1
	}
	lx := x - r.Bounds.X
	for _, f := range l.lines[li].frags {
		if lx >= f.x && lx < f.x+f.w {
			return f.span
		}
	}
	return -1
}

func (r *RichText) actionSpanAt(x, y float32) int {
	if i := r.spanAt(x, y); i >= 0 && r.spans[i].Action != "" {
		return i
	}
	return -1
}

func (r *RichText) pointerSpanAt(x, y float32) int {
	if i := r.spanAt(x, y); i >= 0 && (r.spans[i].Action != "" || r.spans[i].Tip != "") {
		return i
	}
	return -1
}

func (r *RichText) hasPointerSpans() bool {
	for _, s := range r.spans {
		if s.Action != "" || s.Tip != "" {
			return true
		}
	}
	return false
}

func (r *RichText) Interactive() bool { return r.Selectable || r.hasPointerSpans() }

func (r *RichText) HitTest(x, y float32) Widget {
	if r.ClickThrough && r.pointerSpanAt(x, y) < 0 {
		return nil
	}
	return r.Core.HitTest(x, y)
}

func (r *RichText) TipAt(x, y float32) string {
	if i := r.spanAt(x, y); i >= 0 {
		return r.spans[i].Tip
	}
	return ""
}

func (r *RichText) Cursor() string {
	switch {
	case r.hoverSpan >= 0:
		return "pointer"
	case r.Selectable && r.overText:
		return "text"
	}
	return ""
}

func (r *RichText) Semantics() *Semantic {
	if r.text == "" {
		return nil
	}
	return &Semantic{Role: RoleText, Label: r.text}
}

const spanBgPad = 3

func (r *RichText) visualBounds() gfx.Rect {
	b := r.Bounds
	if r.UI != nil && !r.sizedByEstimate() {
		b.H = max(b.H, wrappedHeight(r.UI, r.Font, len(r.layout(b.W).lines)))
	}
	return gfx.Inflate(b, 2*r.Font.Size+spanBgPad)
}

func (r *RichText) PaintSelf(dl *gfx.DisplayList) {
	l := r.layout(r.Bounds.W)
	lineH, adv := lineMetrics(r.UI, r.Font)
	sel := r.UI.selectionFor(r)
	var s, e int
	if sel != nil {
		s, e = min(sel.Start, sel.End), max(sel.Start, sel.End)
	}
	radius := gfx.CornerRadius(Metrics.RadiusControl / 2)
	for i, ln := range l.lines {
		y := r.Bounds.Y + float32(i)*adv
		for _, f := range ln.frags {
			if bg := r.spans[f.span].Bg; bg != nil {
				dl.Fill(gfx.R(r.Bounds.X+f.x-spanBgPad, y, f.w+2*spanBgPad, lineH), *bg, radius)
			}
		}
		if sel != nil && e > s {
			paintSelectionBand(dl, s, e, ln.Line, func(bo int) float32 { return r.xAtByte(l, ln, bo) }, r.Bounds.X, y, lineH)
		}
		for _, f := range ln.frags {
			if f.tab {
				continue
			}
			sp := r.spans[f.span]
			color := r.Color
			if sp.Color != nil {
				color = sp.Color
			}
			dl.Text(r.text[f.start:f.end], r.Bounds.X+f.x, y+l.shift[f.span], l.fonts[f.span], *color)
			if sp.Underline {
				baseline := y + l.shift[f.span] + r.UI.Measure(l.fonts[f.span], "Mg").Ascent
				dl.FillCrisp(gfx.R(r.Bounds.X+f.x, baseline+1, f.w, 1), *color)
			}
		}
		if l.elided && len(ln.frags) > 0 {
			end := ln.frags[len(ln.frags)-1]
			dl.Text("…", r.Bounds.X+end.x+end.w, y, r.Font, *r.Color)
		}
	}
}

func (r *RichText) GlyphText(start, end int) string {
	s := clampInt(min(start, end), 0, len(r.text))
	e := clampInt(max(start, end), 0, len(r.text))
	return r.text[s:e]
}

func (r *RichText) OnPointerHover(x, y float32) {
	r.hoverSpan = r.actionSpanAt(x, y)
	r.overText = r.spanAt(x, y) >= 0
}

func (r *RichText) OnHoverChange(h bool) {
	if !h {
		r.hoverSpan, r.overText = -1, false
	}
}

func (r *RichText) OnPointerDown(x, y float32, detail int) {
	if r.UI == nil {
		return
	}
	r.pressSpan = r.actionSpanAt(x, y)
	if r.Selectable {
		pressSelection(r.UI, r, r.text, r.byteAtPoint(x, y), detail)
	}
}

func (r *RichText) OnPointerDrag(x, y float32) {
	if r.Selectable && r.UI != nil {
		r.UI.moveSelectionEnd(r, r.byteAtPoint(x, y))
	}
}

func (r *RichText) OnPointerUp(x, y float32) {
	pressed := r.pressSpan
	r.pressSpan = -1
	if pressed < 0 || r.UI == nil || r.spanAt(x, y) != pressed {
		return
	}
	if sel := r.UI.selectionFor(r); sel != nil && sel.Start != sel.End {
		return
	}
	r.sound("press")
	if r.OnSpanClick != nil {
		r.OnSpanClick(r.spans[pressed].Action)
	}
}
