package ui

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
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
	tail  text.Appender
	offs  []int
	rev   int

	fonts     []gfx.Font
	fontsKey  string
	fontsN    int
	fontCache map[fontStyle]gfx.Font
	shifts    []float32
	shiftsKey richSize
	owned     bool
	minW      float32
	minWKey   richSize
	minWValid bool
	wrap      text.WrapCache
	wrapKey   richSize
	meas      *text.Measurer
	measEpoch int
	stableTo  int

	lastSize   *richSize
	lastLayout *richLayout
	pressSpan  int
	hoverSpan  int
	overText   bool

	monoAt  int
	hasMono bool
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

type fontStyle struct {
	bold, italic, mono bool
	family             string
}

func sameColor(a, b *gfx.Color) bool { return a == b || a != nil && b != nil && *a == *b }

func sameSpan(a, b *Span) bool {
	return a.Text == b.Text && a.Bold == b.Bold && a.Italic == b.Italic && a.Mono == b.Mono && a.Font == b.Font &&
		sameColor(a.Color, b.Color) && sameColor(a.Bg, b.Bg) && a.Action == b.Action && a.Underline == b.Underline && a.Tip == b.Tip
}

func mergeable(a, b *Span) bool {
	return a.Bold == b.Bold && a.Italic == b.Italic && a.Mono == b.Mono && a.Font == b.Font &&
		sameColor(a.Color, b.Color) && a.Bg == nil && b.Bg == nil && !a.Underline && !b.Underline &&
		a.Action == "" && b.Action == "" && a.Tip == "" && b.Tip == ""
}

func sameFont(a, b *Span) bool {
	return a.Bold == b.Bold && a.Italic == b.Italic && a.Mono == b.Mono && a.Font == b.Font
}

func restyledFrom(spans []Span, offs []int, old []Span, oldOffs []int, same int, sameText bool) int {
	if same == len(spans) || same == len(old) {
		return -1
	}
	if sameText {
		for i, j := same, same; i < len(spans) && j < len(old); {
			if !sameFont(&spans[i], &old[j]) && max(offs[i], oldOffs[j]) < min(offs[i+1], oldOffs[j+1]) {
				return max(offs[i], oldOffs[j])
			}
			end, oldEnd := offs[i+1], oldOffs[j+1]
			if end <= oldEnd {
				i++
			}
			if oldEnd <= end {
				j++
			}
		}
		return -1
	}
	if len(spans) == len(old) {
		for i := same; i < len(spans); i++ {
			if !sameFont(&spans[i], &old[i]) {
				return oldOffs[same]
			}
		}
		return -1
	}
	return oldOffs[same]
}

func (r *RichText) SetSpans(spans []Span) {
	same := 0
	for same < len(spans) && same < len(r.spans) && sameSpan(&spans[same], &r.spans[same]) {
		same++
	}
	old, oldOffs, oldText := r.spans, r.offs, r.text
	if same < len(old) {
		r.stableTo = min(r.stableTo, oldOffs[same])
	}
	r.fontsN = min(r.fontsN, same)
	r.shifts = r.shifts[:min(len(r.shifts), same)]
	r.owned = false
	r.spans = spans
	r.offs = make([]int, len(spans)+1)
	var b strings.Builder
	n := 0
	for _, s := range spans {
		n += len(s.Text)
	}
	b.Grow(n)
	for i, s := range spans {
		r.offs[i] = b.Len()
		b.WriteString(s.Text)
	}
	r.text = b.String()
	r.offs[len(spans)] = len(r.text)
	if at := restyledFrom(spans, r.offs, old, oldOffs, same, r.text == oldText); at >= 0 {
		r.wrap.Remeasured(at)
	}
	r.changed()
}

func (r *RichText) AppendSpans(spans []Span) {
	if len(spans) == 0 {
		return
	}
	if !r.owned {
		r.spans = append(make([]Span, 0, len(r.spans)+len(spans)+8), r.spans...)
		r.owned = true
	}
	r.stableTo = min(r.stableTo, len(r.text))
	if len(r.offs) > 0 {
		r.offs = r.offs[:len(r.offs)-1]
	}
	for _, s := range spans {
		at := len(r.text)
		r.text = r.tail.Append(r.text, s.Text)
		if k := len(r.spans); k > 0 && mergeable(&r.spans[k-1], &s) {
			r.spans[k-1].Text = r.text[r.offs[k-1]:]
			continue
		}
		r.spans = append(r.spans, s)
		r.offs = append(r.offs, at)
	}
	r.offs = append(r.offs, len(r.text))
	r.changed()
}

func (r *RichText) changed() {
	r.rev++
	r.hoverSpan, r.pressSpan = -1, -1
	r.InvalidateWidget()
}

func (r *RichText) spanFonts() []gfx.Font {
	if r.fontsKey != r.Font.Key {
		r.fontsKey, r.fontsN = r.Font.Key, 0
		clear(r.fontCache)
	}
	n := min(r.fontsN, len(r.spans), len(r.fonts))
	r.fonts = r.fonts[:n]
	for i := n; i < len(r.spans); i++ {
		r.fonts = append(r.fonts, r.styleFont(&r.spans[i]))
	}
	r.fontsN = len(r.fonts)
	return r.fonts
}

func (r *RichText) styleFont(s *Span) gfx.Font {
	k := fontStyle{s.Bold, s.Italic, s.Mono, s.Font}
	if f, ok := r.fontCache[k]; ok {
		return f
	}
	if r.fontCache == nil {
		r.fontCache = map[fontStyle]gfx.Font{}
	}
	f := r.spanFont(*s)
	r.fontCache[k] = f
	return f
}

func (r *RichText) lineFont() gfx.Font {
	if r.monoAt != r.rev+1 {
		r.monoAt, r.hasMono = r.rev+1, false
		for i := range r.spans {
			if r.spans[i].Mono {
				r.hasMono = true
				break
			}
		}
	}
	f := r.Font
	if !r.hasMono || f.Mono {
		return f
	}
	m := gfx.NewFont(f.Size, gfx.FontOpts{Weight: f.Weight, Italic: f.Italic, Mono: true, Family: f.Family})
	a, b := r.UI.Measure(f, "Mg"), r.UI.Measure(m, "Mg")
	if b.Ascent+b.Descent > a.Ascent+a.Descent {
		return m
	}
	return f
}

func (r *RichText) spanShifts(fonts []gfx.Font) []float32 {
	line := r.lineFont()
	key := richSize{epoch: r.UI.MeasureEpoch(), fontKey: line.Key}
	if r.shiftsKey != key {
		r.shiftsKey, r.shifts = key, r.shifts[:0]
	}
	n := min(len(r.shifts), len(fonts))
	r.shifts = r.shifts[:n]
	if n < len(fonts) {
		base := r.UI.Measure(line, "Mg").Ascent
		for _, f := range fonts[n:] {
			r.shifts = append(r.shifts, base-r.UI.Measure(f, "Mg").Ascent)
		}
	}
	return r.shifts
}

func (r *RichText) spanAtByte(a int) int {
	return sort.Search(len(r.spans), func(i int) bool { return r.offs[i+1] > a })
}

func (r *RichText) measurer() func(a, b int) float32 {
	r.spanFonts()
	if r.meas == nil || r.measEpoch != r.UI.MeasureEpoch() {
		r.measEpoch = r.UI.MeasureEpoch()
		r.meas = text.NewMeasurer(
			func(i int, sub string) *text.Run { return r.UI.Measure(r.fonts[i], sub) },
			func(i int) string { return r.fonts[i].Key })
	}
	r.meas.Reset(r.text, r.offs)
	return r.meas.Width
}

func (r *RichText) leaveWindow() {
	if r.meas != nil {
		r.meas.Trim()
	}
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

func (r *RichText) fragments(fonts []gfx.Font, ln text.Line) []fragment {
	return r.pieces(fonts, ln.Start, ln.End)
}

func (r *RichText) pieces(fonts []gfx.Font, a, b int) []fragment {
	var out []fragment
	var x float32
	for i := r.spanAtByte(a); i < len(r.spans) && r.offs[i] < b; i++ {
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
	prev := r.lastLayout
	l := &richLayout{rev: r.rev, epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key, w: w}
	l.fonts = r.spanFonts()
	l.shift = r.spanShifts(l.fonts)
	measure := r.measurer()
	wrapW := max(1, w)
	if r.SingleLine {
		wrapW = math.MaxFloat32
	}
	key := richSize{epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key}
	if r.wrapKey != key {
		r.wrap, r.wrapKey = text.WrapCache{}, key
	}
	keep := 0
	if prev != nil && prev.epoch == l.epoch && prev.fontKey == l.fontKey && prev.w == w && prev.singleLine == r.SingleLine {
		keep = prev.stableLines(r)
	}
	lines := r.wrap.WrapRanges(measure, r.text, wrapW)
	if keep = min(keep, r.wrap.Kept(), len(lines)); keep > 0 {
		l.lines = prev.lines[:keep]
		prev.lines = nil
	}
	for _, ln := range lines[keep:] {
		l.lines = append(l.lines, richLine{Line: ln, frags: r.fragments(l.fonts, ln)})
	}
	r.stableTo = len(r.text)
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

func (l *richLayout) stableLines(r *RichText) int {
	if l.elided {
		return 0
	}
	return sort.Search(len(l.lines), func(i int) bool { return l.lines[i].End >= r.stableTo })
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
	lineH, _ := lineMetrics(r.UI, r.lineFont())
	var w float32
	if r.text != "" {
		r.measurer()
		w, _, _ = r.meas.Natural()
	}
	sz := Size{ceil32(w), ceil32(lineH)}
	r.lastSize = &richSize{rev: r.rev, epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key, size: sz}
	return sz
}

func (r *RichText) canEstimate() bool { return true }

func (r *RichText) estimateSize() Size {
	if c := r.lastSize; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key {
		return c.size
	}
	w, _ := estimateText(r.UI, r.Font, r.text, 1)
	lineH, _ := lineMetrics(r.UI, r.lineFont())
	return Size{w, ceil32(lineH)}
}

func (r *RichText) estimateHeight(w float32) (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	if c := r.lastLayout; c != nil && c.rev == r.rev && c.fontKey == r.Font.Key && abs32(c.w-w) < 0.5 && !c.singleLine {
		return wrappedHeight(r.UI, r.lineFont(), len(c.lines)), true
	}
	_, lines := estimateText(r.UI, r.Font, r.text, w)
	return wrappedHeight(r.UI, r.lineFont(), lines), true
}

func (r *RichText) MinContentWidth() (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	key := richSize{rev: r.rev, epoch: r.UI.MeasureEpoch(), fontKey: r.Font.Key}
	if r.minWValid && r.minWKey == key {
		return r.minW, true
	}
	measure := r.measurer()
	var w float32
	for _, wd := range wordRanges(r.text) {
		w = max(w, measure(wd[0], wd[1]))
	}
	r.minW, r.minWKey, r.minWValid = ceil32(w), key, true
	return r.minW, true
}

func (r *RichText) HeightForWidth(w float32) (float32, bool) {
	if r.SingleLine {
		return 0, false
	}
	return wrappedHeight(r.UI, r.lineFont(), len(r.layout(w).lines)), true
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
	_, adv := lineMetrics(r.UI, r.lineFont())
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
	_, adv := lineMetrics(r.UI, r.lineFont())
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
		b.H = max(b.H, wrappedHeight(r.UI, r.lineFont(), len(r.layout(b.W).lines)))
	}
	return gfx.Inflate(b, 2*r.UI.textSize(r.lineFont())+spanBgPad)
}

func (r *RichText) PaintSelf(dl *gfx.DisplayList) {
	l := r.layout(r.Bounds.W)
	lineH, adv := lineMetrics(r.UI, r.lineFont())
	sel := r.UI.selectionFor(r)
	var s, e int
	if sel != nil {
		s, e = min(sel.Start, sel.End), max(sel.Start, sel.End)
	}
	radius := gfx.CornerRadius(Metrics.RadiusControl / 2)
	first, last := visibleLines(dl, r.Bounds.Y, lineH, adv, 2*r.UI.textSize(r.lineFont())+spanBgPad, len(l.lines))
	for i := first; i < last; i++ {
		ln := l.lines[i]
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
