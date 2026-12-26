package ui

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/font"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

type Label struct {
	Core
	Text       string
	Font       gfx.Font
	Color      *gfx.Color
	Selectable bool
	Wrap       bool

	lastFit   *labelFit
	lastLines *labelLines
	lastSize  *labelSize
	wrap      *labelWrap
}

type labelWrap struct {
	cache text.WrapCache
	meas  *text.Measurer
	font  string
	epoch int
	tail  text.Appender
}

func (l *Label) leaveWindow() {
	if l.wrap != nil && l.wrap.meas != nil {
		l.wrap.meas.Trim()
	}
}

func (l *Label) Append(s string) {
	if l.wrap == nil {
		l.wrap = &labelWrap{}
	}
	l.Text = l.wrap.tail.Append(l.Text, s)
	l.InvalidateWidget()
}

type labelSize struct {
	text    string
	fontKey string
	epoch   int
	size    Size
}

type labelFit struct {
	text    string
	fontKey string
	epoch   int
	w       float32
	display string
}

type labelLines struct {
	text    string
	fontKey string
	epoch   int
	w       float32
	lines   []text.Line
}

func NewLabel(textStr string, f gfx.Font, color *gfx.Color) *Label {
	if color == nil {
		color = Theme["ink"]
	}
	l := &Label{Text: textStr, Font: f, Color: color}
	l.self = l
	return l
}

func (l *Label) displayText() string {
	avail := l.Bounds.W
	if avail <= 0 {
		return l.Text
	}
	whole := l.UI.Measure(l.Font, l.Text)
	if whole.Width <= avail {
		return l.Text
	}
	if f := l.lastFit; f != nil && f.text == l.Text && f.fontKey == l.Font.Key &&
		f.epoch == l.UI.MeasureEpoch() && abs32(f.w-avail) < 0.5 {
		return f.display
	}
	dotsRun := l.UI.Measure(l.Font, "…")
	display, ok := l.cutPlain(whole, dotsRun, avail)
	if !ok {
		fits := func(end int) bool { return l.UI.Measure(l.Font, l.Text[:end]+"…").Width <= avail }
		dots := dotsRun.Width
		kern := func(r rune) float32 {
			return l.UI.Measure(l.Font, string(r)+"…").Width - l.UI.Measure(l.Font, string(r)).Width - dots
		}
		end, near := cutNear(l.Text, whole, avail-dots, fits, kern)
		if !near {
			end = cutSearch(l.Text, fits)
		}
		display = l.Text[:end] + "…"
	}
	l.lastFit = &labelFit{text: l.Text, fontKey: l.Font.Key, epoch: l.UI.MeasureEpoch(), w: avail, display: display}
	return display
}

func (l *Label) dotsAfter(r rune, gid font.GID, dots *text.Run) (kern float32, same bool) {
	alone, pair := l.UI.Measure(l.Font, string(r)), l.UI.Measure(l.Font, string(r)+"…")
	if len(alone.Glyphs) != 1 || alone.Glyphs[0].GID != gid || len(pair.Glyphs) != 1+len(dots.Glyphs) || pair.Glyphs[0].GID != gid {
		return 0, false
	}
	for i, g := range dots.Glyphs {
		if pair.Glyphs[1+i].GID != g.GID {
			return 0, false
		}
	}
	return pair.Width - alone.Width - dots.Width, true
}

func (l *Label) cutPlain(whole, dots *text.Run, avail float32) (string, bool) {
	if l.UI.Join == nil || len(whole.Glyphs) == 0 || len(dots.Glyphs) == 0 {
		return "", false
	}
	face := whole.Glyphs[0].Face
	for _, g := range dots.Glyphs {
		if g.Face != face {
			return "", false
		}
	}
	room := avail - dots.Width
	n := 0
	for i := range whole.Glyphs {
		g := &whole.Glyphs[i]
		if g.Cluster != i || g.Face != face {
			return "", false
		}
		if g.X > room {
			break
		}
		n = i
	}
	end, at := len(l.Text), 0
	var before, cut rune
	for i, r := range l.Text {
		if at == n-1 {
			before = r
		}
		if at == n {
			end, cut = i, r
			break
		}
		at++
	}
	if n > 0 {
		if kern, same := l.dotsAfter(before, whole.Glyphs[n-1].GID, dots); !same || kern != 0 {
			return "", false
		}
	}
	next := whole.Width
	if n+1 < len(whole.Glyphs) {
		g := &whole.Glyphs[n+1]
		if g.Cluster != n+1 {
			return "", false
		}
		next = g.X
	}
	if kern, same := l.dotsAfter(cut, whole.Glyphs[n].GID, dots); !same || next+kern <= room {
		return "", false
	}
	display := l.Text[:end] + "…"
	l.UI.Join(l.Font, display, whole, n, dots, whole.Glyphs[n].X)
	return display, true
}

func cutSearch(s string, fits func(end int) bool) int {
	ends := make([]int32, 0, utf8.RuneCountInString(s)+1)
	for i := range s {
		ends = append(ends, int32(i))
	}
	ends = append(ends, int32(len(s)))
	lo, hi := 0, len(ends)-1
	for lo < hi {
		mid := (lo + hi + 1) >> 1
		if fits(int(ends[mid])) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return int(ends[lo])
}

const cutSteps = 6

func cutNear(s string, whole *text.Run, room float32, fits func(end int) bool, kern func(rune) float32) (int, bool) {
	runes, last, plain := 0, -1, true
	nextX := whole.Width
	for i, g := range whole.Glyphs {
		if g.Cluster < last {
			return 0, false
		}
		plain = plain && g.Cluster == i
		if g.Cluster > last {
			if g.X > room {
				nextX = g.X
				break
			}
			runes, last = g.Cluster, g.Cluster
		}
	}
	end := len(s)
	for i := range s {
		if runes == 0 {
			end = i
			break
		}
		runes--
	}
	start := end
	for steps := 0; end > 0 && !fits(end); steps++ {
		if steps == cutSteps {
			return 0, false
		}
		_, size := utf8.DecodeLastRuneInString(s[:end])
		end -= size
	}
	for steps := 0; end < len(s); steps++ {
		r, size := utf8.DecodeRuneInString(s[end:])
		if plain && end == start && nextX+kern(r) > room+0.01 {
			break
		}
		if !fits(end + size) {
			break
		}
		if steps == cutSteps {
			return 0, false
		}
		end += size
	}
	return end, true
}

func (l *Label) run() *text.Run {
	return l.UI.Measure(l.Font, l.displayText())
}

func (l *Label) IntrinsicSize() Size {
	if c := l.lastSize; c != nil && c.text == l.Text && c.fontKey == l.Font.Key &&
		c.epoch == l.UI.MeasureEpoch() {
		return c.size
	}
	var sz Size
	if l.Wrap {
		w, asc, desc := l.measurer().Natural()
		sz = Size{ceil32(w), ceil32(asc + desc)}
	} else {
		r := l.UI.Measure(l.Font, l.Text)
		sz = Size{ceil32(r.Width), ceil32(r.Ascent + r.Descent)}
	}
	if l.lastSize == nil {
		l.lastSize = &labelSize{}
	}
	*l.lastSize = labelSize{text: l.Text, fontKey: l.Font.Key, epoch: l.UI.MeasureEpoch(), size: sz}
	return sz
}

func (l *Label) wrappedLines(w float32) []text.Line {
	if c := l.lastLines; c != nil && c.text == l.Text && c.fontKey == l.Font.Key &&
		c.epoch == l.UI.MeasureEpoch() && abs32(c.w-w) < 0.5 {
		return c.lines
	}
	m := l.measurer()
	lines := l.wrap.cache.WrapRanges(m.Width, l.Text, max(1, w))
	l.lastLines = &labelLines{text: l.Text, fontKey: l.Font.Key, epoch: l.UI.MeasureEpoch(), w: w, lines: lines}
	return lines
}

func (l *Label) measurer() *text.Measurer {
	if l.wrap == nil {
		l.wrap = &labelWrap{}
	}
	wr := l.wrap
	if wr.meas == nil || wr.font != l.Font.Key || wr.epoch != l.UI.MeasureEpoch() {
		f := l.Font
		wr.cache, wr.font, wr.epoch = text.WrapCache{}, l.Font.Key, l.UI.MeasureEpoch()
		wr.meas = text.NewMeasurer(func(_ int, sub string) *text.Run { return l.UI.Measure(f, sub) }, nil)
	}
	wr.meas.Reset(l.Text, nil)
	return wr.meas
}

const advanceSample = "the quick brown fox jumps over the lazy dog"

func estimateText(u *UI, f gfx.Font, s string, w float32) (widest float32, lines int) {
	adv := u.Measure(f, advanceSample).Width / float32(len(advanceSample))
	for para := range strings.SplitSeq(s, "\n") {
		pw := float32(utf8.RuneCountInString(para)) * adv
		widest = max(widest, pw)
		lines += max(1, int(math.Ceil(float64(pw/max(1, w)))))
	}
	return ceil32(widest), lines
}

func (l *Label) canEstimate() bool { return true }

func (l *Label) estimateSize() Size {
	if c := l.lastSize; c != nil && c.text == l.Text && c.fontKey == l.Font.Key {
		return c.size
	}
	w, _ := estimateText(l.UI, l.Font, l.Text, 1)
	m := l.UI.Measure(l.Font, "Mg")
	return Size{w, ceil32(m.Ascent + m.Descent)}
}

func (l *Label) estimateHeight(w float32) (float32, bool) {
	if !l.Wrap {
		return 0, false
	}
	if c := l.lastLines; c != nil && c.text == l.Text && c.fontKey == l.Font.Key && abs32(c.w-w) < 0.5 {
		return wrappedHeight(l.UI, l.Font, len(c.lines)), true
	}
	_, lines := estimateText(l.UI, l.Font, l.Text, w)
	return wrappedHeight(l.UI, l.Font, lines), true
}

func lineMetrics(u *UI, f gfx.Font) (lineH, advance float32) {
	m := u.Measure(f, "Mg")
	lineH = m.Ascent + m.Descent
	return lineH, lineH + float32(int(lineH*0.25+0.5))
}

func wrappedHeight(u *UI, f gfx.Font, lines int) float32 {
	lineH, adv := lineMetrics(u, f)
	return ceil32(lineH + float32(max(1, lines)-1)*adv)
}

func (l *Label) HeightForWidth(w float32) (float32, bool) {
	if !l.Wrap {
		return 0, false
	}
	return wrappedHeight(l.UI, l.Font, len(l.wrappedLines(w))), true
}

func (l *Label) MinContentWidth() (float32, bool) {
	if !l.Wrap {
		return 0, false
	}
	var w float32
	for _, wd := range wordRanges(l.Text) {
		w = max(w, l.UI.Measure(l.Font, l.Text[wd[0]:wd[1]]).Width)
	}
	return ceil32(w), true
}

// splits only where text.WrapRanges can break a line
func wordRanges(s string) [][2]int {
	var out [][2]int
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' || s[i] == '\n' {
			if start >= 0 {
				out = append(out, [2]int{start, i})
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

func (l *Label) xInLine(lineText string, bo int) float32 {
	run := l.UI.Measure(l.Font, lineText)
	ri := utf8.RuneCountInString(lineText[:min(bo, len(lineText))])
	xs := runeBoundaryXs(run, utf8.RuneCountInString(lineText))
	return xs[clampInt(ri, 0, len(xs)-1)]
}

func (l *Label) byteAtPoint(x, y float32) int {
	lines := l.wrappedLines(l.Bounds.W)
	if len(lines) == 0 {
		return 0
	}
	_, adv := lineMetrics(l.UI, l.Font)
	li := clampInt(int((y-l.Bounds.Y)/adv), 0, len(lines)-1)
	ln := lines[li]
	lineText := l.Text[ln.Start:ln.End]
	run := l.UI.Measure(l.Font, lineText)
	xs := runeBoundaryXs(run, utf8.RuneCountInString(lineText))
	best := nearestBoundary(xs, x-l.Bounds.X)
	bo := ln.Start
	for i := 0; i < best; i++ {
		_, sz := utf8.DecodeRuneInString(l.Text[bo:])
		bo += sz
	}
	return bo
}

func nearestBoundary(xs []float32, x float32) int {
	best, bestD := 0, float32(math.Inf(1))
	for i, bx := range xs {
		if d := abs32(x - bx); d < bestD {
			bestD, best = d, i
		}
	}
	return best
}

func wordRangeAtByte(text string, bo int) (int, int) {
	if len(text) == 0 {
		return 0, 0
	}
	bo = clampInt(bo, 0, len(text)-1)
	for bo > 0 && !utf8.RuneStart(text[bo]) {
		bo--
	}
	r, _ := utf8.DecodeRuneInString(text[bo:])
	target := isWordRune(r)
	s, e := bo, bo
	for s > 0 {
		pr, sz := utf8.DecodeLastRuneInString(text[:s])
		if isWordRune(pr) != target {
			break
		}
		s -= sz
	}
	for e < len(text) {
		nr, sz := utf8.DecodeRuneInString(text[e:])
		if isWordRune(nr) != target {
			break
		}
		e += sz
	}
	if e == bo {
		_, sz := utf8.DecodeRuneInString(text[bo:])
		e = bo + sz
	}
	return s, e
}

func paintSelectionBand(dl *gfx.DisplayList, s, e int, ln text.Line, xAt func(bo int) float32, x, y, lineH float32) {
	a := max(s, ln.Start)
	b := min(e, ln.End)
	if b > a || (ln.Start == ln.End && s <= ln.Start && e > ln.End) {
		x0 := xAt(max(ln.Start, a))
		x1 := x0 + 4
		if b > a {
			x1 = xAt(b)
		}
		dl.Fill(gfx.R(x+x0-1, y-1, x1-x0+2, lineH+2),
			gfx.WithAlpha(*Theme["accent"], 0.35), gfx.CornerRadius(2))
	}
}

func pressSelection(u *UI, w selectionOwner, text string, bo, detail int) {
	switch {
	case detail >= 3:
		u.setSelection(w, 0, len(text))
	case detail == 2:
		s, e := wordRangeAtByte(text, bo)
		u.setSelection(w, s, e)
	default:
		u.setSelection(w, bo, bo)
	}
}

func (l *Label) paintWrapped(dl *gfx.DisplayList) {
	lines := l.wrappedLines(l.Bounds.W)
	lineH, adv := lineMetrics(l.UI, l.Font)
	sel := l.UI.selectionFor(l)
	var s, e int
	if sel != nil {
		s, e = min(sel.Start, sel.End), max(sel.Start, sel.End)
	}
	first, last := visibleLines(dl, l.Bounds.Y, lineH, adv, 2*l.UI.textSize(l.Font), len(lines))
	for i := first; i < last; i++ {
		ln := lines[i]
		y := l.Bounds.Y + float32(i)*adv
		t := l.Text[ln.Start:ln.End]
		if sel != nil && e > s {
			paintSelectionBand(dl, s, e, ln, func(bo int) float32 { return l.xInLine(t, bo-ln.Start) }, l.Bounds.X, y, lineH)
		}
		dl.Text(t, l.Bounds.X, y, l.Font, *l.Color)
	}
}

func visibleLines(dl *gfx.DisplayList, top, lineH, adv, margin float32, n int) (int, int) {
	c := dl.Clip()
	if c == gfx.NoClip || adv <= 0 {
		return 0, n
	}
	c = gfx.Inflate(c, margin)
	first := clampInt(int((c.Y-top-lineH)/adv), 0, n)
	last := clampInt(int((c.Y+c.H-top)/adv)+1, first, n)
	return first, last
}

func (l *Label) Interactive() bool { return l.Selectable }

func (l *Label) Cursor() string {
	if l.Selectable {
		return "text"
	}
	return ""
}

func (l *Label) visualBounds() gfx.Rect {
	b := l.Bounds
	if l.Wrap && l.UI != nil && !l.sizedByEstimate() {
		b.H = max(b.H, wrappedHeight(l.UI, l.Font, len(l.wrappedLines(b.W))))
	}
	return gfx.Inflate(b, 2*l.UI.textSize(l.Font))
}

func (l *Label) PaintSelf(dl *gfx.DisplayList) {
	if l.Wrap {
		l.paintWrapped(dl)
		return
	}
	if sel := l.UI.selectionFor(l); sel != nil {
		run := l.run()
		s := min(sel.Start, sel.End)
		e := max(sel.Start, sel.End)
		if e > s {
			x0 := l.boundaryX(s)
			x1 := l.boundaryX(e)
			dl.Fill(gfx.R(l.Bounds.X+x0-1, l.Bounds.Y-1, x1-x0+2, run.Ascent+run.Descent+2),
				gfx.WithAlpha(*Theme["accent"], 0.35), gfx.CornerRadius(2))
		}
	}
	dl.Text(l.displayText(), l.Bounds.X, l.Bounds.Y, l.Font, *l.Color)
}

func (l *Label) boundaryX(i int) float32 {
	run := l.run()
	if i < len(run.Glyphs) {
		return run.Glyphs[i].X
	}
	return run.Width
}

func (l *Label) BoundaryAt(absX float32) int {
	local := absX - l.Bounds.X
	n := len(l.run().Glyphs)
	best, bestD := 0, float32(math.Inf(1))
	for i := 0; i <= n; i++ {
		if d := abs32(local - l.boundaryX(i)); d < bestD {
			bestD, best = d, i
		}
	}
	return best
}

func (l *Label) GlyphText(start, end int) string {
	s := min(start, end)
	e := max(start, end)
	if l.Wrap {
		return l.Text[clampInt(s, 0, len(l.Text)):clampInt(e, 0, len(l.Text))]
	}
	run := l.run()
	if s >= e || len(run.Glyphs) == 0 {
		return ""
	}
	runes := []rune(l.displayText())
	from := run.Glyphs[min(s, len(run.Glyphs)-1)].Cluster
	to := len(runes)
	if e < len(run.Glyphs) {
		to = run.Glyphs[e].Cluster
	}
	if from > to {
		from, to = to, from
	}
	return string(runes[from:to])
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
}

func (l *Label) wordRangeAt(boundary int) (int, int) {
	run := l.run()
	n := len(run.Glyphs)
	if n == 0 {
		return 0, 0
	}
	runes := []rune(l.displayText())
	at := func(i int) rune {
		c := run.Glyphs[i].Cluster
		if c < len(runes) {
			return runes[c]
		}
		return ' '
	}
	i := min(boundary, n-1)
	target := isWordRune(at(i))
	s, e := i, i+1
	for s > 0 && isWordRune(at(s-1)) == target {
		s--
	}
	for e < n && isWordRune(at(e)) == target {
		e++
	}
	return s, e
}

func (l *Label) OnPointerDown(x, y float32, detail int) {
	if !l.Selectable || l.UI == nil {
		return
	}
	if l.Wrap {
		pressSelection(l.UI, l, l.Text, l.byteAtPoint(x, y), detail)
		return
	}
	switch {
	case detail >= 3:
		l.UI.setSelection(l, 0, len(l.run().Glyphs))
	case detail == 2:
		s, e := l.wordRangeAt(l.BoundaryAt(x))
		l.UI.setSelection(l, s, e)
	default:
		i := l.BoundaryAt(x)
		l.UI.setSelection(l, i, i)
	}
}

func (l *Label) OnPointerDrag(x, y float32) {
	if !l.Selectable || l.UI == nil {
		return
	}
	if l.Wrap {
		l.UI.moveSelectionEnd(l, l.byteAtPoint(x, y))
		return
	}
	l.UI.moveSelectionEnd(l, l.BoundaryAt(x))
}
