package ui

import (
	"slices"
	"sort"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func heightOr(c Widget, cb *Core, w float32) float32 {
	if cb.Height != nil {
		return *cb.Height
	}
	if h, ok := heightFor(c, cb, max(0, w)); ok {
		return h
	}
	return sizeOf(c, cb).H
}

func heightAt(c Widget, w, fallback float32) float32 {
	cb := c.Base()
	if cb.Height != nil {
		return *cb.Height
	}
	if h, ok := heightFor(c, cb, max(0, w)); ok {
		return h
	}
	return fallback
}

type Dock struct {
	Core
	Padding float32
	Gap     float32
}

func NewDock() *Dock { d := &Dock{}; d.self = d; return d }

func (d *Dock) LayoutChildren() {
	d.adopt()
	rem := gfx.Inset(d.Bounds, d.Padding)
	for _, c := range d.Kids {
		cb := c.Base()
		sz := sizeOf(c, cb)
		var b gfx.Rect
		switch cb.Dock {
		case "top":
			h := min(heightAt(c, rem.W, sz.H), rem.H)
			b = gfx.R(rem.X, rem.Y, rem.W, h)
			rem.Y += h + d.Gap
			rem.H = max(0, rem.H-h-d.Gap)
		case "bottom":
			h := min(heightAt(c, rem.W, sz.H), rem.H)
			b = gfx.R(rem.X, rem.Y+rem.H-h, rem.W, h)
			rem.H = max(0, rem.H-h-d.Gap)
		case "left":
			w := min(sz.W, rem.W)
			b = gfx.R(rem.X, rem.Y, w, rem.H)
			rem.X += w + d.Gap
			rem.W = max(0, rem.W-w-d.Gap)
		case "right":
			w := min(sz.W, rem.W)
			b = gfx.R(rem.X+rem.W-w, rem.Y, w, rem.H)
			rem.W = max(0, rem.W-w-d.Gap)
		default:
			b = rem
		}
		cb.Bounds = b
		layoutSubtree(c, cb)
	}
}

type Align string

const (
	AlignStart   Align = "start"
	AlignCenter  Align = "center"
	AlignEnd     Align = "end"
	AlignStretch Align = "stretch"
)

type Axis string

const (
	AxisH Axis = "h"
	AxisV Axis = "v"
)

type Stack struct {
	Core
	Axis         Axis
	Padding      float32
	Spacing      float32
	Align        Align
	mains        []float32
	trial        []float32
	weights      []float32
	trialWeights []float32
	laid         *stackLaid
}

const notFill = -1

type stackLaid struct {
	in      gfx.Rect
	spacing float32
	align   Align
	axis    Axis
	epoch   int
	height  float32
	summed  bool
	est     bool
	weights []float32
}

func (s *Stack) weight(c Widget, cb *Core) float32 {
	switch ss := cb.StackSize; {
	case ss.Kind == SizeFill:
		return ss.Weight
	case ss.Kind == SizeFixed || !fills(c, cb):
		return notFill
	case s.Axis == AxisV && cb.Height == nil, s.Axis == AxisH && cb.Width == nil:
		return 1
	}
	return notFill
}

func (s *Stack) spans(c Widget, cb *Core) bool {
	return fills(c, cb) && (s.Axis == AxisV && cb.Width == nil || s.Axis == AxisH && cb.Height == nil)
}

func fills(c Widget, cb *Core) bool {
	return capsOf(c, cb)&capFills != 0 && cb.Anchors == nil
}

func (s *Stack) gaps() float32 {
	n := 0
	for _, c := range s.Kids {
		if !c.Base().modal {
			n++
		}
	}
	return s.Spacing * float32(max(0, n-1))
}

func NewHStack() *Stack { s := &Stack{Axis: AxisH, Spacing: 8}; s.self = s; return s }
func NewVStack() *Stack { s := &Stack{Axis: AxisV, Spacing: 8}; s.self = s; return s }

func (s *Stack) adopt() {
	if t := s.track; t == nil || !t.laid {
		s.Core.adopt()
	}
}

func (s *Stack) IntrinsicSize() Size {
	s.adopt()
	main := s.gaps()
	var cross float32
	for _, c := range s.Kids {
		cb := c.Base()
		if cb.modal {
			continue
		}
		sz := sizeOf(c, cb)
		ss := cb.StackSize
		if ss.Kind == SizeFixed {
			main += ss.Px
		} else if s.Axis == AxisH {
			main += sz.W
		} else {
			main += sz.H
		}
		if s.Axis == AxisH {
			cross = max(cross, sz.H)
		} else {
			cross = max(cross, sz.W)
		}
	}
	pad := s.Padding * 2
	if s.Axis == AxisH {
		return Size{main + pad, cross + pad}
	}
	return Size{cross + pad, main + pad}
}

func (s *Stack) HeightForWidth(w float32) (float32, bool) {
	inner := max(0, w-s.Padding*2)
	if l := s.laid; l != nil && l.summed && s.Axis == AxisV && l.in.W == inner {
		if s.unchanged(inner) {
			s.UI.estimates += boolInt(l.est)
			return l.height, true
		}
		if d, _, ok := s.shifted(inner); ok {
			s.UI.estimates += boolInt(l.est)
			return l.height + d, true
		}
	}
	s.adopt()
	var h float32
	if s.Axis == AxisV {
		h = s.gaps()
		for _, c := range s.Kids {
			cb := c.Base()
			if cb.modal {
				continue
			}
			if ss := cb.StackSize; ss.Kind == SizeFixed {
				h += ss.Px
				continue
			}
			h += heightOr(c, cb, s.childWidth(c, cb, inner))
		}
	} else {
		mains, _, _, _ := s.mainSizes(&s.trial, &s.trialWeights, inner, 0)
		for i, c := range s.Kids {
			h = max(h, heightOr(c, c.Base(), mains[i]))
		}
	}
	return h + s.Padding*2, true
}

func (s *Stack) mainOf(c Widget, cb *Core, crossAvail float32) float32 {
	switch ss := cb.StackSize; {
	case cb.modal:
		return 0
	case ss.Kind == SizeFixed:
		return ss.Px
	case s.Axis == AxisV:
		return heightOr(c, cb, s.childWidth(c, cb, crossAvail))
	}
	return sizeOf(c, cb).W
}

func (s *Stack) unchanged(crossAvail float32) bool {
	t, l, u := s.track, s.laid, s.UI
	if t == nil || l == nil || u == nil || u.layoutAll || !t.laid || !t.walked ||
		l.spacing != s.Spacing || l.align != s.Align || l.axis != s.Axis || l.epoch != u.measureEpoch ||
		len(s.mains) != len(s.Kids) || len(l.weights) != len(s.Kids) {
		return false
	}
	for _, c := range t.touched {
		cb := c.Base()
		i := int(cb.kidIdx)
		if i >= len(s.Kids) || s.Kids[i] != c || s.weight(c, cb) != l.weights[i] {
			return false
		}
		if l.weights[i] == notFill && s.mainOf(c, cb, crossAvail) != s.mains[i] {
			return false
		}
	}
	if !l.est {
		return true
	}
	lo, hi := s.windowed()
	for i, c := range s.Kids[lo:hi] {
		if cb := c.Base(); cb.due(u) && l.weights[i+lo] == notFill && s.mainOf(c, cb, crossAvail) != s.mains[i+lo] {
			return false
		}
	}
	return true
}

func (s *Stack) shifted(crossAvail float32) (d float32, from int, ok bool) {
	t, l, u := s.track, s.laid, s.UI
	if t == nil || l == nil || u == nil || !l.summed || u.layoutAll || !t.laid || !t.walked ||
		l.spacing != s.Spacing || l.align != s.Align || l.axis != s.Axis || l.epoch != u.measureEpoch ||
		len(s.mains) != len(s.Kids) || len(l.weights) != len(s.Kids) {
		return 0, 0, false
	}
	from = len(s.Kids)
	for _, c := range t.touched {
		cb := c.Base()
		i := int(cb.kidIdx)
		if i >= len(s.Kids) || s.Kids[i] != c || cb.modal || s.weight(c, cb) != notFill {
			return 0, 0, false
		}
		if m := s.mainOf(c, cb, crossAvail); m != s.mains[i] {
			// a zero main may be a kid that was modal, which also changes the gaps
			if s.mains[i] == 0 {
				return 0, 0, false
			}
			d += m - s.mains[i]
			from = min(from, i)
		}
	}
	if l.est {
		lo, hi := s.windowed()
		for i, c := range s.Kids[lo:hi] {
			if cb := c.Base(); cb.due(u) && s.mainOf(c, cb, crossAvail) != s.mains[i+lo] {
				return 0, 0, false
			}
		}
	}
	return d, from, true
}

func (s *Stack) windowed() (lo, hi int) {
	u, kids := s.UI, s.Kids
	if u.win == nil || u.offWindow(&s.Core) {
		return 0, 0
	}
	if s.Axis == AxisH || s.Spacing < 0 {
		return 0, len(kids)
	}
	lo = sort.Search(len(kids), func(i int) bool {
		b := kids[i].Base().Bounds
		return b.Y+b.H > u.win.y0
	})
	hi = sort.Search(len(kids), func(i int) bool { return kids[i].Base().Bounds.Y >= u.win.y1 })
	return lo, max(lo, hi)
}

func (s *Stack) childWidth(c Widget, cb *Core, crossAvail float32) float32 {
	if s.Align == AlignStretch || s.spans(c, cb) {
		return crossAvail
	}
	return min(sizeOf(c, cb).W, crossAvail)
}

func (s *Stack) mainSizes(buf, wbuf *[]float32, mainAvail, crossAvail float32) (mains []float32, gaps, sum float32, weighted bool) {
	n := len(s.Kids)
	*buf = slices.Grow((*buf)[:0], n)[:n]
	*wbuf = slices.Grow((*wbuf)[:0], n)[:n]
	mains, weights := *buf, *wbuf
	var weightSum float32
	vis, fill := 0, false
	for i, c := range s.Kids {
		cb := c.Base()
		w := s.weight(c, cb)
		weights[i] = w
		weighted = weighted || w != notFill
		var m float32
		if !cb.modal {
			vis++
			if w != notFill {
				weightSum += w
				fill = true
			} else {
				m = s.mainOf(c, cb, crossAvail)
			}
		}
		mains[i] = m
		sum += m
	}
	gaps = s.Spacing * float32(max(0, vis-1))
	if !fill || weightSum <= 0 {
		return mains, gaps, sum, weighted
	}
	used := gaps
	for _, m := range mains {
		used += m
	}
	leftover := max(0, mainAvail-used)
	sum = 0
	for i, c := range s.Kids {
		if w := weights[i]; w != notFill && !c.Base().modal {
			mains[i] = leftover * w / weightSum
		}
		sum += mains[i]
	}
	return mains, gaps, sum, weighted
}

func (s *Stack) LayoutChildren() {
	if len(s.Kids) == 0 {
		return
	}
	r := gfx.Inset(s.Bounds, s.Padding)
	mainAvail, crossAvail := r.W, r.H
	if s.Axis == AxisV {
		mainAvail, crossAvail = r.H, r.W
	}
	u, t := s.UI, s.track
	if l := s.laid; l != nil && l.in == r && s.unchanged(crossAvail) {
		est := u.estimates
		for _, c := range t.touched {
			s.replace(c, r, crossAvail)
		}
		if l.est {
			lo, hi := s.windowed()
			l.est = hi-lo < len(s.Kids)
			for _, c := range s.Kids[lo:hi] {
				cb := c.Base()
				if cb.due(u) {
					s.replace(c, r, crossAvail)
				}
				l.est = l.est || cb.approx
			}
		}
		l.est = l.est || u.estimates != est
		u.estimates += boolInt(l.est)
		return
	}
	if l := s.laid; l != nil && s.sameStart(l.in, r) {
		if d, from, ok := s.shifted(crossAvail); ok {
			s.reflow(l, r, crossAvail, d, from)
			return
		}
	}
	s.adopt()
	var est int
	if u != nil {
		est = u.estimates
	}
	mains, gaps, sum, weighted := s.mainSizes(&s.mains, &s.weights, mainAvail, crossAvail)

	pos := r.X
	if s.Axis == AxisV {
		pos = r.Y
	}
	for i, c := range s.Kids {
		cb := c.Base()
		cb.kidIdx = int32(i)
		s.place(c, cb, r, pos, mains[i], crossAvail)
		if !cb.modal {
			pos += mains[i] + s.Spacing
		}
	}
	if t = s.tracking(); t == nil || u == nil {
		s.laid = nil
		return
	}
	l := s.laid
	if l == nil {
		l = &stackLaid{}
		s.laid = l
	}
	l.in, l.spacing, l.align, l.axis, l.epoch = r, s.Spacing, s.Align, s.Axis, u.measureEpoch
	l.weights = append(l.weights[:0], s.weights...)
	l.summed = !weighted
	l.height = sum + gaps + s.Padding*2
	l.est = u.estimates != est
	t.laid = true
}

func (s *Stack) sameStart(a, b gfx.Rect) bool {
	if s.Axis == AxisV {
		return a.X == b.X && a.Y == b.Y && a.W == b.W
	}
	return a.X == b.X && a.Y == b.Y && a.H == b.H
}

func (s *Stack) reflow(l *stackLaid, r gfx.Rect, crossAvail, d float32, from int) {
	u, t := s.UI, s.track
	est := u.estimates
	for _, c := range t.touched {
		cb := c.Base()
		if i := int(cb.kidIdx); i < from {
			s.replace(c, r, crossAvail)
		} else {
			s.mains[i] = s.mainOf(c, cb, crossAvail)
		}
	}
	if from < len(s.Kids) {
		b := s.Kids[from].Base().Bounds
		pos := b.X
		if s.Axis == AxisV {
			pos = b.Y
		}
		for i, c := range s.Kids[from:] {
			i += from
			cb := c.Base()
			s.place(c, cb, r, pos, s.mains[i], crossAvail)
			if !cb.modal {
				pos += s.mains[i] + s.Spacing
			}
		}
	}
	if l.est {
		lo, hi := s.windowed()
		l.est = hi-lo < len(s.Kids)
		for i, c := range s.Kids[lo:hi] {
			cb := c.Base()
			if i+lo < from && cb.due(u) {
				s.replace(c, r, crossAvail)
			}
			l.est = l.est || cb.approx
		}
	}
	l.est = l.est || u.estimates != est
	u.estimates += boolInt(l.est)
	l.in = r
	l.height += d
}

func (s *Stack) replace(c Widget, r gfx.Rect, crossAvail float32) {
	cb := c.Base()
	pos := cb.Bounds.X
	if s.Axis == AxisV {
		pos = cb.Bounds.Y
	}
	s.place(c, cb, r, pos, s.mains[cb.kidIdx], crossAvail)
}

func (s *Stack) place(c Widget, cb *Core, r gfx.Rect, pos, main, crossAvail float32) {
	cross := crossAvail
	if s.Align != AlignStretch && !s.spans(c, cb) {
		crossNat := sizeOf(c, cb).W
		if s.Axis == AxisH {
			crossNat = heightOr(c, cb, main)
		}
		cross = min(crossNat, crossAvail)
	}
	crossPos := r.Y
	if s.Axis == AxisV {
		crossPos = r.X
	}
	switch s.Align {
	case AlignCenter:
		crossPos += (crossAvail - cross) / 2
	case AlignEnd:
		crossPos += crossAvail - cross
	}
	if s.Axis == AxisH {
		cb.Bounds = gfx.R(pos, crossPos, main, cross)
	} else {
		cb.Bounds = gfx.R(crossPos, pos, cross, main)
	}
	layoutSubtree(c, cb)
}

type Flow struct {
	Core
	Padding float32
	Gap     float32
	RowGap  *float32
	Align   Align
	ws      []float32
	rowBuf  []flowRow
}

func NewFlow() *Flow { f := &Flow{Gap: 8}; f.self = f; return f }

func (f *Flow) rowGap() float32 {
	if f.RowGap != nil {
		return *f.RowGap
	}
	return f.Gap
}

type flowRow struct {
	start, end int
	h          float32
}

func (f *Flow) rows(avail float32) ([]flowRow, []float32) {
	f.ws = slices.Grow(f.ws[:0], len(f.Kids))[:len(f.Kids)]
	ws := f.ws
	rows := f.rowBuf[:0]
	x := float32(0)
	for i, c := range f.Kids {
		cb := c.Base()
		w := min(sizeOf(c, cb).W, avail)
		ws[i] = w
		if len(rows) == 0 || x > 0 && x+f.Gap+w > avail {
			rows = append(rows, flowRow{start: i})
			x = w
		} else {
			x += f.Gap + w
		}
		r := &rows[len(rows)-1]
		r.end = i + 1
		r.h = max(r.h, heightAt(c, w, sizeOf(c, cb).H))
	}
	f.rowBuf = rows
	return rows, ws
}

func (f *Flow) IntrinsicSize() Size {
	f.adopt()
	w := f.Gap * float32(max(0, len(f.Kids)-1))
	var h float32
	for _, c := range f.Kids {
		sz := sizeOf(c, c.Base())
		w += sz.W
		h = max(h, sz.H)
	}
	return Size{w + f.Padding*2, h + f.Padding*2}
}

func (f *Flow) HeightForWidth(w float32) (float32, bool) {
	f.adopt()
	rows, _ := f.rows(max(0, w-f.Padding*2))
	h := f.rowGap() * float32(max(0, len(rows)-1))
	for _, r := range rows {
		h += r.h
	}
	return h + f.Padding*2, true
}

func (f *Flow) LayoutChildren() {
	f.adopt()
	r := gfx.Inset(f.Bounds, f.Padding)
	rows, ws := f.rows(r.W)
	y := r.Y
	for _, row := range rows {
		x := r.X
		for i := row.start; i < row.end; i++ {
			c := f.Kids[i]
			cb := c.Base()
			h := heightAt(c, ws[i], sizeOf(c, cb).H)
			top := y
			switch f.Align {
			case AlignCenter:
				top += (row.h - h) / 2
			case AlignEnd:
				top += row.h - h
			case AlignStretch:
				h = row.h
			}
			cb.Bounds = gfx.R(x, top, ws[i], h)
			x += ws[i] + f.Gap
			layoutSubtree(c, cb)
		}
		y += row.h + f.rowGap()
	}
}

const scrollGutter = 10

type Scroller struct {
	Core
	ScrollY  float32
	ScrollX  float32
	ContentH float32
	ContentW float32

	dragGrab   *float32
	dragGrabX  *float32
	viewportFn func() gfx.Rect
}

type ScrollTarget interface {
	Widget
	ScrollBy(dy float32)
	Scrollable() bool
}

type HScrollTarget interface {
	ScrollByX(dx float32)
	ScrollableX() bool
}

func (s *Scroller) viewport() gfx.Rect {
	if s.viewportFn != nil {
		return s.viewportFn()
	}
	return s.Bounds
}

func (s *Scroller) maxScroll() float32 {
	return max(0, s.ContentH-s.viewport().H)
}

func (s *Scroller) maxScrollX() float32 {
	return max(0, s.ContentW-s.viewport().W)
}

func (s *Scroller) Scrollable() bool  { return s.maxScroll() > 0.5 }
func (s *Scroller) ScrollableX() bool { return s.maxScrollX() > 0.5 }

func (s *Scroller) clampScroll() {
	s.ScrollY = min(max(s.ScrollY, 0), s.maxScroll())
	s.ScrollX = min(max(s.ScrollX, 0), s.maxScrollX())
}

func (s *Scroller) ScrollBy(dy float32) {
	next := min(max(s.ScrollY+dy, 0), s.maxScroll())
	if next != s.ScrollY {
		s.ScrollY = next
		s.scrolled()
	}
}

func (s *Scroller) ScrollByX(dx float32) {
	next := min(max(s.ScrollX+dx, 0), s.maxScrollX())
	if next != s.ScrollX {
		s.ScrollX = next
		s.scrolled()
	}
}

func (s *Scroller) scrolled() {
	if sv, ok := s.self.(*ScrollView); ok && !sv.needsMeasure() {
		sv.markRepaint()
		if sv.UI != nil {
			sv.UI.changed()
		}
		return
	}
	s.InvalidateWidget()
}

func (s *Scroller) thumbRect() (gfx.Rect, bool) {
	if !s.Scrollable() {
		return gfx.Rect{}, false
	}
	v := s.viewport()
	track := v.H - 8
	h := max(28, track*(v.H/s.ContentH))
	y := v.Y + 4 + (s.ScrollY/s.maxScroll())*(track-h)
	return gfx.R(v.X+v.W-scrollGutter, y, 6, h), true
}

func (s *Scroller) hThumbRect() (gfx.Rect, bool) {
	if !s.ScrollableX() {
		return gfx.Rect{}, false
	}
	v := s.viewport()
	track := v.W - 8
	w := max(28, track*(v.W/s.ContentW))
	x := v.X + 4 + (s.ScrollX/s.maxScrollX())*(track-w)
	return gfx.R(x, v.Y+v.H-10, w, 6), true
}

func (s *Scroller) PaintOverlay(dl *gfx.DisplayList) {
	if t, ok := s.thumbRect(); ok {
		alpha := float32(0.25)
		if s.dragGrab != nil {
			alpha = 0.5
		}
		dl.Fill(t, gfx.WithAlpha(*Theme["ink"], alpha), gfx.CornerRadius(3))
	}
	if t, ok := s.hThumbRect(); ok {
		alpha := float32(0.25)
		if s.dragGrabX != nil {
			alpha = 0.5
		}
		dl.Fill(t, gfx.WithAlpha(*Theme["ink"], alpha), gfx.CornerRadius(3))
	}
}

func (s *Scroller) thumbDown(x, y float32) bool {
	if t, ok := s.thumbRect(); ok && Contains(t, x, y) {
		grab := y - t.Y
		s.dragGrab = &grab
		s.InvalidateWidget()
		return true
	}
	if t, ok := s.hThumbRect(); ok && Contains(t, x, y) {
		grab := x - t.X
		s.dragGrabX = &grab
		s.InvalidateWidget()
		return true
	}
	return false
}

func (s *Scroller) thumbDrag(x, y float32) bool {
	if s.dragGrab != nil {
		v := s.viewport()
		track := v.H - 8
		h := max(28, track*(v.H/s.ContentH))
		rng := track - h
		if rng > 0 {
			ratio := (y - *s.dragGrab - (v.Y + 4)) / rng
			next := min(max(ratio*s.maxScroll(), 0), s.maxScroll())
			if next != s.ScrollY {
				s.ScrollY = next
				s.scrolled()
			}
		}
		return true
	}
	if s.dragGrabX != nil {
		v := s.viewport()
		track := v.W - 8
		w := max(28, track*(v.W/s.ContentW))
		rng := track - w
		if rng > 0 {
			ratio := (x - *s.dragGrabX - (v.X + 4)) / rng
			next := min(max(ratio*s.maxScrollX(), 0), s.maxScrollX())
			if next != s.ScrollX {
				s.ScrollX = next
				s.scrolled()
			}
		}
		return true
	}
	return false
}

func (s *Scroller) thumbUp() {
	if s.dragGrab != nil || s.dragGrabX != nil {
		s.dragGrab = nil
		s.dragGrabX = nil
		s.InvalidateWidget()
	}
}

type ScrollView struct {
	Scroller
	ContentInsetBottom float32
	StickBottom        bool
	lastMax            float32
	gutter             bool

	laidY, laidScroll float32
	win               measureWin
	laid              bool
	estimated         bool
	measured0         float32
	measured1         float32
	semX, semY        float32
}

func NewScrollView() *ScrollView {
	sv := &ScrollView{}
	sv.self = sv
	sv.Clips = true
	return sv
}

const maxMeasurePasses = 12

func (sv *ScrollView) LayoutChildren() {
	sv.adopt()
	u := sv.UI
	if u == nil {
		sv.layoutPass()
		return
	}
	outer, all := u.win, u.layoutAll
	defer func() { u.win, u.layoutAll = outer, all }()
	pinned := sv.StickBottom && (sv.ContentH == 0 || sv.ScrollY >= sv.lastMax-1)
	anchor, anchorY := sv.anchor()
	scroll0 := sv.ScrollY
	est0 := u.estimates
	for pass := 0; ; pass++ {
		corr0 := u.corrections
		sv.win = sv.window()
		win := &sv.win
		u.win, u.inView = win, false
		u.layoutAll = all && pass == 0
		sv.layoutPass()
		sv.noteLaid()
		sv.measured0, sv.measured1 = win.cy0-sv.Bounds.Y, win.cy1-sv.Bounds.Y
		corrected := u.corrections != corr0
		moved := false
		if corrected && anchor != nil && !pinned && !u.structural {
			if d := sv.contentY(anchor) - anchorY; d != 0 {
				prev := sv.ScrollY
				sv.ScrollY = scroll0 + d
				sv.clampScroll()
				moved = sv.ScrollY != prev
			}
		}
		if !(u.inView || moved) || pass == maxMeasurePasses {
			break
		}
	}
	sv.estimated = u.estimates != est0
}

func (sv *ScrollView) noteLaid() {
	sv.laidY, sv.laidScroll, sv.laid = sv.Bounds.Y, sv.ScrollY, true
}

func (sv *ScrollView) needsMeasure() bool {
	if !sv.estimated || !sv.laid || sv.UI == nil {
		return false
	}
	v := sv.viewport()
	return sv.ScrollY < sv.measured0 || sv.ScrollY+v.H > sv.measured1
}

func (sv *ScrollView) contentOffset() (float32, float32) { return -sv.ScrollX, -sv.ScrollY }

type contentShifter interface{ contentOffset() (dx, dy float32) }

func ScreenBounds(w Widget) gfx.Rect { return boundsIn(w, nil) }

func boundsIn(w, anc Widget) gfx.Rect {
	r := w.Base().Bounds
	for a := w.Base().Parent; a != nil && !w.Base().modal; w, a = a, a.Base().Parent {
		if s, ok := a.(contentShifter); ok {
			dx, dy := s.contentOffset()
			r.X += dx
			r.Y += dy
		}
		if a == anc {
			break
		}
	}
	return r
}

func toLocal(w Widget, x, y float32) (float32, float32) {
	if w == nil {
		return x, y
	}
	for a := w.Base().Parent; a != nil && !w.Base().modal; w, a = a, a.Base().Parent {
		if s, ok := a.(contentShifter); ok {
			dx, dy := s.contentOffset()
			x -= dx
			y -= dy
		}
	}
	return x, y
}

func intoContent(w Widget, x, y float32) (float32, float32) {
	if s, ok := w.(contentShifter); ok {
		dx, dy := s.contentOffset()
		return x - dx, y - dy
	}
	return x, y
}

func (sv *ScrollView) window() measureWin {
	v := sv.viewport()
	margin := v.H / 2
	shift := float32(0)
	if sv.laid {
		shift = sv.laidY - sv.Bounds.Y
	}
	top := v.Y + sv.ScrollY
	return measureWin{y0: top - margin + shift, y1: top + v.H + margin + shift, cy0: top - margin, cy1: top + v.H + margin}
}

func (sv *ScrollView) contentY(w Widget) float32 {
	return w.Base().Bounds.Y - sv.laidY
}

func (sv *ScrollView) anchor() (Widget, float32) {
	if !sv.laid {
		return nil, 0
	}
	top := sv.laidY + sv.laidScroll
	var found Widget
	for at := &sv.Core; len(at.Kids) > 0; {
		var next Widget
		from, _ := at.kidsAt(top)
		for _, k := range at.Kids[from:] {
			kb := k.Base()
			if kb.laidOut && kb.Bounds.Y+kb.Bounds.H > top {
				next = k
				break
			}
		}
		if next == nil {
			break
		}
		found = next
		if next.Base().Bounds.Y >= top {
			break
		}
		at = next.Base()
	}
	if found == nil {
		return nil, 0
	}
	return found, sv.contentY(found)
}

func (sv *ScrollView) layoutPass() {
	extent, extentW := sv.extent(sv.contentWidth())
	if over := extent+sv.ContentInsetBottom-sv.viewport().H > 0.5; over != sv.gutter {
		sv.gutter = over
		extent, extentW = sv.extent(sv.contentWidth())
	}
	pinned := sv.StickBottom && (sv.ContentH == 0 || sv.ScrollY >= sv.lastMax-1)
	sv.ContentH = extent + sv.ContentInsetBottom
	sv.ContentW = extentW
	if pinned {
		sv.ScrollY = sv.maxScroll()
	}
	sv.clampScroll()
	sv.lastMax = sv.maxScroll()
	sv.LayoutInto(gfx.R(sv.Bounds.X, sv.Bounds.Y,
		max(sv.ContentW, sv.contentWidth()), max(sv.ContentH, sv.Bounds.H)))
}

func (sv *ScrollView) contentWidth() float32 {
	if sv.gutter {
		return max(0, sv.Bounds.W-scrollGutter)
	}
	return sv.Bounds.W
}

func (sv *ScrollView) extent(width float32) (extent, extentW float32) {
	for _, c := range sv.Kids {
		cb := c.Base()
		var top, h float32
		if cb.Frame != nil {
			top, h = cb.Frame.Y, cb.Frame.H
		} else {
			a := cb.Anchors
			if a != nil && a.Top != nil {
				top = *a.Top
			}
			if a != nil && a.Left != nil && a.Right != nil {
				h = heightOr(c, cb, width-*a.Left-*a.Right)
			} else {
				h = heightOr(c, cb, sizeOf(c, cb).W)
			}
		}
		extent = max(extent, top+h)
		var left, w float32
		if cb.Frame != nil {
			left, w = cb.Frame.X, cb.Frame.W
		} else {
			a := cb.Anchors
			if a == nil || a.Right == nil {
				w = sizeOf(c, cb).W
			}
			if a != nil && a.Left != nil {
				left = *a.Left
			}
		}
		extentW = max(extentW, left+w)
	}
	return extent, extentW
}

func (sv *ScrollView) HitTest(x, y float32) Widget {
	if !Contains(sv.Bounds, x, y) {
		return nil
	}
	if t, ok := sv.thumbRect(); ok && Contains(t, x, y) {
		return sv
	}
	if t, ok := sv.hThumbRect(); ok && Contains(t, x, y) {
		return sv
	}
	x, y = intoContent(sv, x, y)
	return hitKids(&sv.Core, x, y)
}

func (sv *ScrollView) OnPointerDown(x, y float32, _ int) { sv.thumbDown(x, y) }
func (sv *ScrollView) OnPointerDrag(x, y float32)        { sv.thumbDrag(x, y) }
func (sv *ScrollView) OnPointerUp(_, _ float32)          { sv.thumbUp() }
