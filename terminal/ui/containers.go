package ui

import (
	"github.com/nullentropy/caution/terminal/gfx"
)

func heightOr(c Widget, w float32) float32 {
	cb := c.Base()
	if cb.Height != nil {
		return *cb.Height
	}
	if h, ok := heightFor(c, max(0, w)); ok {
		return h
	}
	return sizeOf(c).H
}

func heightAt(c Widget, w, fallback float32) float32 {
	cb := c.Base()
	if cb.Height != nil {
		return *cb.Height
	}
	if h, ok := heightFor(c, max(0, w)); ok {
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
		sz := sizeOf(c)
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
		layoutSubtree(c)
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
	Axis    Axis
	Padding float32
	Spacing float32
	Align   Align
}

func NewHStack() *Stack { s := &Stack{Axis: AxisH, Spacing: 8}; s.self = s; return s }
func NewVStack() *Stack { s := &Stack{Axis: AxisV, Spacing: 8}; s.self = s; return s }

func (s *Stack) IntrinsicSize() Size {
	s.adopt()
	main := s.Spacing * float32(max(0, len(s.Kids)-1))
	var cross float32
	for _, c := range s.Kids {
		sz := sizeOf(c)
		ss := c.Base().StackSize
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
	s.adopt()
	inner := max(0, w-s.Padding*2)
	var h float32
	if s.Axis == AxisV {
		h = s.Spacing * float32(max(0, len(s.Kids)-1))
		for _, c := range s.Kids {
			if ss := c.Base().StackSize; ss.Kind == SizeFixed {
				h += ss.Px
				continue
			}
			h += heightOr(c, s.childWidth(c, inner))
		}
	} else {
		mains := s.mainSizes(inner, 0)
		for i, c := range s.Kids {
			h = max(h, heightOr(c, mains[i]))
		}
	}
	return h + s.Padding*2, true
}

func (s *Stack) childWidth(c Widget, crossAvail float32) float32 {
	if s.Align == AlignStretch {
		return crossAvail
	}
	return min(sizeOf(c).W, crossAvail)
}

func (s *Stack) mainSizes(mainAvail, crossAvail float32) []float32 {
	used := s.Spacing * float32(max(0, len(s.Kids)-1))
	var weightSum float32
	mains := make([]float32, len(s.Kids))
	for i, c := range s.Kids {
		ss := c.Base().StackSize
		if ss.Kind == SizeFill {
			weightSum += ss.Weight
			continue
		}
		var m float32
		switch {
		case ss.Kind == SizeFixed:
			m = ss.Px
		case s.Axis == AxisV:
			m = heightOr(c, s.childWidth(c, crossAvail))
		default:
			m = sizeOf(c).W
		}
		mains[i] = m
		used += m
	}
	leftover := max(0, mainAvail-used)
	for i, c := range s.Kids {
		if ss := c.Base().StackSize; ss.Kind == SizeFill && weightSum > 0 {
			mains[i] = leftover * ss.Weight / weightSum
		}
	}
	return mains
}

func (s *Stack) LayoutChildren() {
	s.adopt()
	if len(s.Kids) == 0 {
		return
	}
	r := gfx.Inset(s.Bounds, s.Padding)
	mainAvail, crossAvail := r.W, r.H
	if s.Axis == AxisV {
		mainAvail, crossAvail = r.H, r.W
	}
	mains := s.mainSizes(mainAvail, crossAvail)

	pos := r.X
	if s.Axis == AxisV {
		pos = r.Y
	}
	for i, c := range s.Kids {
		main := mains[i]
		cross := crossAvail
		if s.Align != AlignStretch {
			crossNat := sizeOf(c).W
			if s.Axis == AxisH {
				crossNat = heightOr(c, main)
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
			c.Base().Bounds = gfx.R(pos, crossPos, main, cross)
		} else {
			c.Base().Bounds = gfx.R(crossPos, pos, cross, main)
		}
		pos += main + s.Spacing
		layoutSubtree(c)
	}
}

type Flow struct {
	Core
	Padding float32
	Gap     float32
	RowGap  *float32
	Align   Align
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
	ws := make([]float32, len(f.Kids))
	var rows []flowRow
	x := float32(0)
	for i, c := range f.Kids {
		w := min(sizeOf(c).W, avail)
		ws[i] = w
		if len(rows) == 0 || x > 0 && x+f.Gap+w > avail {
			rows = append(rows, flowRow{start: i})
			x = w
		} else {
			x += f.Gap + w
		}
		r := &rows[len(rows)-1]
		r.end = i + 1
		r.h = max(r.h, heightAt(c, w, sizeOf(c).H))
	}
	return rows, ws
}

func (f *Flow) IntrinsicSize() Size {
	f.adopt()
	w := f.Gap * float32(max(0, len(f.Kids)-1))
	var h float32
	for _, c := range f.Kids {
		sz := sizeOf(c)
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
			h := heightAt(c, ws[i], sizeOf(c).H)
			top := y
			switch f.Align {
			case AlignCenter:
				top += (row.h - h) / 2
			case AlignEnd:
				top += row.h - h
			case AlignStretch:
				h = row.h
			}
			c.Base().Bounds = gfx.R(x, top, ws[i], h)
			x += ws[i] + f.Gap
			layoutSubtree(c)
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
		s.InvalidateWidget()
	}
}

func (s *Scroller) ScrollByX(dx float32) {
	next := min(max(s.ScrollX+dx, 0), s.maxScrollX())
	if next != s.ScrollX {
		s.ScrollX = next
		s.InvalidateWidget()
	}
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
				s.InvalidateWidget()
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
				s.InvalidateWidget()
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
	laid              bool
	estimated         bool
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
	est0 := u.estimates
	for pass := 0; ; pass++ {
		corr0 := u.corrections
		u.win, u.inView = sv.window(), false
		u.layoutAll = all && pass == 0
		sv.layoutPass()
		sv.laidY, sv.laidScroll, sv.laid = sv.Bounds.Y, sv.ScrollY, true
		corrected := u.corrections != corr0
		moved := false
		if corrected && anchor != nil && !pinned && !u.structural {
			if d := sv.contentY(anchor) - anchorY; d != 0 {
				prev := sv.ScrollY
				sv.ScrollY += d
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

func (sv *ScrollView) window() *measureWin {
	v := sv.viewport()
	margin := v.H / 2
	shift := float32(0)
	if sv.laid {
		shift = (sv.laidY - sv.laidScroll) - (sv.Bounds.Y - sv.ScrollY)
	}
	return &measureWin{y0: v.Y - margin + shift, y1: v.Y + v.H + margin + shift, cy0: v.Y - margin, cy1: v.Y + v.H + margin}
}

func (sv *ScrollView) contentY(w Widget) float32 {
	return w.Base().Bounds.Y - (sv.laidY - sv.laidScroll)
}

func (sv *ScrollView) anchor() (Widget, float32) {
	if !sv.laid {
		return nil, 0
	}
	top := sv.laidY
	var found Widget
	for kids := sv.Kids; len(kids) > 0; {
		var next Widget
		for _, k := range kids {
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
		kids = next.Base().Kids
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
	sv.LayoutInto(gfx.R(sv.Bounds.X-sv.ScrollX, sv.Bounds.Y-sv.ScrollY,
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
				h = heightOr(c, width-*a.Left-*a.Right)
			} else {
				h = heightOr(c, sizeOf(c).W)
			}
		}
		extent = max(extent, top+h)
		var left, w float32
		if cb.Frame != nil {
			left, w = cb.Frame.X, cb.Frame.W
		} else {
			a := cb.Anchors
			if a == nil || a.Right == nil {
				w = sizeOf(c).W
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
	for i := len(sv.Kids) - 1; i >= 0; i-- {
		if hit := sv.Kids[i].HitTest(x, y); hit != nil {
			return hit
		}
	}
	return nil
}

func (sv *ScrollView) OnPointerDown(x, y float32, _ int) { sv.thumbDown(x, y) }
func (sv *ScrollView) OnPointerDrag(x, y float32)        { sv.thumbDrag(x, y) }
func (sv *ScrollView) OnPointerUp(_, _ float32)          { sv.thumbUp() }
