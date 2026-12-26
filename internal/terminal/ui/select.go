package ui

import (
	"math"
	"strings"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

type Select struct {
	Core
	Options  []string
	Selected int
	OnSelect func(i int)

	hovered bool
}

var selectFont = gfx.NewFont(13, gfx.FontOpts{})

const (
	selPad      = 6
	selChevronW = 24
)

func NewSelect() *Select { s := &Select{Selected: -1}; s.self = s; return s }

func (s *Select) value() string {
	if s.Selected >= 0 && s.Selected < len(s.Options) {
		return s.Options[s.Selected]
	}
	return ""
}

func (s *Select) IntrinsicSize() Size {
	var w float32
	for _, o := range s.Options {
		w = max(w, s.UI.Measure(selectFont, o).Width)
	}
	return Size{ceil32(w) + Metrics.SpacePad*2 + selChevronW, Metrics.ControlHeight}
}

func (s *Select) Interactive() bool { return true }
func (s *Select) Focusable() bool   { return true }

func (s *Select) PaintSelf(dl *gfx.DisplayList) {
	b := s.Bounds
	if s.UI.ShowFocusRing(s) {
		PaintFocusRing(dl, b, Metrics.RadiusControl)
	}
	bg := *Theme["control"]
	if s.hovered {
		bg = gfx.Mix(bg, gfx.White, 0.06)
	}
	dl.Rect(b, bg, gfx.RectOpts{Radius: gfx.CornerRadius(Metrics.RadiusControl), BorderWidth: Metrics.BorderWidth, BorderColor: Theme["controlEdge"]})
	m := s.UI.Measure(selectFont, s.value())
	dl.PushClip(gfx.R(b.X, b.Y, b.W-selChevronW, b.H))
	dl.Text(s.value(), b.X+Metrics.SpacePad, b.Y+(b.H-(m.Ascent+m.Descent))/2, selectFont, *Theme["ink"])
	dl.PopClip()
	paintChevron(dl, b)
}

func paintChevron(dl *gfx.DisplayList, b gfx.Rect) {
	cx := float32(math.Floor(float64(b.X + b.W - 15)))
	cy := float32(math.Floor(float64(b.Y + b.H/2)))
	for i := 0; i < 5; i++ {
		w := float32(9 - 2*i)
		dl.Fill(gfx.R(cx-w/2, cy-3+float32(i), w, 1), *Theme["inkDim"], gfx.Corners{})
	}
}

func (s *Select) OnPointerDown(_, _ float32, _ int) { s.toggle() }

func (s *Select) OnKey(k Key) bool {
	if pop := s.popup(); pop != nil {
		return pop.key(k)
	}
	if k.Name == " " || k.Name == "Enter" {
		s.toggle()
		return true
	}
	return false
}

func (s *Select) OnChar(r rune) bool {
	if pop := s.popup(); pop != nil && r != ' ' {
		pop.typeSelect(string(r))
		return true
	}
	return false
}

func (s *Select) Activate() { s.toggle() }

func (s *Select) OnHoverChange(h bool) {
	s.hovered = h
	s.Repaint()
}

func (s *Select) Pick(i int) {
	if i != s.Selected {
		s.Selected = i
		s.sound("select")
		if s.OnSelect != nil {
			s.OnSelect(i)
		}
	}
	s.UI.dismissOverlay()
	s.InvalidateWidget()
}

func (s *Select) popup() *selectPopup {
	if s.UI == nil {
		return nil
	}
	if pop, ok := s.UI.Overlay.(*selectPopup); ok && pop.owner == s {
		return pop
	}
	return nil
}

func (s *Select) toggle() {
	if s.UI == nil || len(s.Options) == 0 {
		return
	}
	if s.popup() != nil {
		s.UI.CloseOverlay()
		return
	}
	pop := &selectPopup{owner: s, hoverRow: -1}
	pop.self = pop
	at := ScreenBounds(s)
	w := at.W
	for _, o := range s.Options {
		w = max(w, s.UI.Measure(selectFont, o).Width+40)
	}
	full := float32(len(s.Options))*Metrics.RowHeight + selPad*2
	y, h := popupFrame(at, full, s.UI.ViewH())
	pop.Bounds = gfx.R(at.X, y, w, h)
	pop.ContentH = full - selPad*2
	pop.viewportFn = pop.rows
	s.UI.openOverlayFor(pop, s)
	if s.Selected >= 0 && s.Selected < len(s.Options) {
		pop.move(s.Selected)
	}
	s.sound("open")
}

func popupFrame(at gfx.Rect, full, viewH float32) (y, h float32) {
	below := viewH - 8 - (at.Y + at.H + 4)
	above := at.Y - 4 - 8
	least := min(full, 4*Metrics.RowHeight+selPad*2)
	switch {
	case full <= below:
		return at.Y + at.H + 4, full
	case above >= below && above >= least:
		h = min(full, above)
		return at.Y - 4 - h, h
	case below >= least:
		return at.Y + at.H + 4, below
	}
	h = min(full, max(viewH-16, Metrics.RowHeight+selPad*2))
	return max(8, (viewH-h)/2), h
}

type selectPopup struct {
	Scroller
	owner    *Select
	hoverRow int
	typed    string
	typedAt  time.Time
}

func (p *selectPopup) Interactive() bool      { return true }
func (p *selectPopup) visualBounds() gfx.Rect { return shadowBounds(p.Bounds, 24, 0, 10) }

func (p *selectPopup) rows() gfx.Rect {
	b := p.Bounds
	return gfx.R(b.X, b.Y+selPad, b.W, b.H-selPad*2)
}

func (p *selectPopup) PaintSelf(dl *gfx.DisplayList) {
	b := p.Bounds
	dl.Shadow(b, gfx.WithAlpha(gfx.Black, 0.45), 24, gfx.CornerRadius(Metrics.RadiusPopover), 0, 10)
	dl.Rect(b, *Theme["panel"], gfx.RectOpts{Radius: gfx.CornerRadius(Metrics.RadiusPopover), BorderWidth: Metrics.BorderWidth, BorderColor: Theme["edge"]})
	v := p.rows()
	dl.PushClip(v)
	first := max(0, int(p.ScrollY/Metrics.RowHeight))
	for i := first; i < len(p.owner.Options); i++ {
		y := v.Y + float32(i)*Metrics.RowHeight - p.ScrollY
		if y >= v.Y+v.H {
			break
		}
		if i == p.hoverRow {
			dl.Fill(gfx.R(b.X+4, y, b.W-8, Metrics.RowHeight), gfx.WithAlpha(*Theme["accent"], 0.25), gfx.CornerRadius(Metrics.RadiusControl))
		}
		opt := p.owner.Options[i]
		m := p.UI.Measure(selectFont, opt)
		dl.Text(opt, b.X+26, y+(Metrics.RowHeight-(m.Ascent+m.Descent))/2, selectFont, *Theme["ink"])
		if i == p.owner.Selected {
			PaintCheck(dl, b.X+14, y+Metrics.RowHeight/2, *Theme["accent"])
		}
	}
	dl.PopClip()
}

func (p *selectPopup) OnPointerDown(x, y float32, _ int) {
	if p.thumbDown(x, y) {
		return
	}
	if i := p.rowAt(y); i >= 0 {
		p.owner.Pick(i)
	}
}

func (p *selectPopup) OnPointerDrag(x, y float32) { p.thumbDrag(x, y) }
func (p *selectPopup) OnPointerUp(_, _ float32)   { p.thumbUp() }

func (p *selectPopup) OnPointerHover(_, y float32) {
	if i := p.rowAt(y); i != p.hoverRow {
		p.hoverRow = i
		p.InvalidateWidget()
	}
}

func (p *selectPopup) rowAt(y float32) int {
	v := p.rows()
	if y < v.Y || y >= v.Y+v.H {
		return -1
	}
	i := int((y - v.Y + p.ScrollY) / Metrics.RowHeight)
	if i >= 0 && i < len(p.owner.Options) {
		return i
	}
	return -1
}

func (p *selectPopup) key(k Key) bool {
	if k.Meta || k.Ctrl || k.Alt {
		return false
	}
	n := len(p.owner.Options)
	page := max(1, int(p.rows().H/Metrics.RowHeight)-1)
	switch k.Name {
	case "Up":
		if p.hoverRow < 0 {
			p.move(n - 1)
		} else {
			p.move(p.hoverRow - 1)
		}
	case "Down":
		p.move(p.hoverRow + 1)
	case "Home":
		p.move(0)
	case "End":
		p.move(n - 1)
	case "PageUp":
		p.move(max(p.hoverRow, 0) - page)
	case "PageDown":
		p.move(max(p.hoverRow, 0) + page)
	case "Enter", " ":
		if p.hoverRow >= 0 {
			p.owner.Pick(p.hoverRow)
		} else {
			p.UI.CloseOverlay()
		}
	default:
		if k.Text == "" || k.Text == " " {
			return false
		}
		p.typeSelect(k.Text)
	}
	return true
}

func (p *selectPopup) move(i int) {
	i = min(max(i, 0), len(p.owner.Options)-1)
	if i != p.hoverRow {
		p.hoverRow = i
		p.InvalidateWidget()
	}
	top := float32(i) * Metrics.RowHeight
	v := p.rows()
	if top < p.ScrollY {
		p.ScrollBy(top - p.ScrollY)
	} else if top+Metrics.RowHeight > p.ScrollY+v.H {
		p.ScrollBy(top + Metrics.RowHeight - v.H - p.ScrollY)
	}
}

func (p *selectPopup) typeSelect(s string) {
	if time.Since(p.typedAt) > time.Second {
		p.typed = ""
	}
	p.typed += strings.ToLower(s)
	p.typedAt = time.Now()
	for i, o := range p.owner.Options {
		if strings.HasPrefix(strings.ToLower(o), p.typed) {
			p.move(i)
			return
		}
	}
}
