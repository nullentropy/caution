package ui

import "github.com/nullentropy/caution/internal/terminal/gfx"

type Panel struct {
	Core
	Bg          *gfx.Color
	BorderColor *gfx.Color
	BorderWidth float32
	Radius      gfx.Corners
	DropShadow  *Shadow
}

type Shadow struct {
	Blur   float32
	Color  gfx.Color
	Dx, Dy float32
}

func NewPanel() *Panel { p := &Panel{BorderWidth: 1}; p.self = p; return p }

func (p *Panel) IntrinsicSize() Size {
	s := p.Core.IntrinsicSize()
	if p.Width != nil && p.Height != nil {
		return s
	}
	p.adopt()
	var w, h float32
	for _, c := range p.Kids {
		cb := c.Base()
		if cb.modal {
			continue
		}
		if f := cb.Frame; f != nil {
			w, h = max(w, f.X+f.W), max(h, f.Y+f.H)
			continue
		}
		sz := sizeOf(c, cb)
		if a := cb.Anchors; a != nil {
			sz.W += inset(a.Left, a.Right, a.CenterX)
			sz.H += inset(a.Top, a.Bottom, a.CenterY)
		}
		w, h = max(w, sz.W), max(h, sz.H)
	}
	if p.Width == nil {
		s.W = w
	}
	if p.Height == nil {
		s.H = h
	}
	return s
}

func (p *Panel) HeightForWidth(w float32) (float32, bool) {
	if p.Height != nil {
		return *p.Height, true
	}
	p.adopt()
	var h float32
	for _, c := range p.Kids {
		if !c.Base().modal {
			h = max(h, bottomIn(c, w))
		}
	}
	return h, true
}

func bottomIn(c Widget, w float32) float32 {
	cb := c.Base()
	if f := cb.Frame; f != nil {
		return f.Y + f.H
	}
	a := cb.Anchors
	if a == nil {
		return sizeOf(c, cb).H
	}
	var h float32
	if a.Left != nil && a.Right != nil {
		h = heightOr(c, cb, max(0, w-*a.Left-*a.Right))
	} else {
		sz := sizeOf(c, cb)
		cw := sz.W
		switch {
		case a.Left != nil:
			cw = max(0, min(cw, w-*a.Left))
		case a.Right != nil:
			cw = max(0, min(cw, w-*a.Right))
		}
		h = sz.H
		if cb.Height == nil {
			if hh, ok := heightFor(c, cb, cw); ok {
				h = hh
			}
		}
	}
	return h + inset(a.Top, a.Bottom, a.CenterY)
}

func inset(lo, hi, mid *float32) float32 {
	var d float32
	if lo != nil {
		d += max(0, *lo)
	}
	if hi != nil {
		d += max(0, *hi)
	}
	if mid != nil {
		d += 2 * abs32(*mid)
	}
	return d
}

func (p *Panel) radii() gfx.Corners { return p.Radius }

func (p *Panel) clipRadius() float32 {
	r := p.Radius
	return min(r.TL, r.TR, r.BR, r.BL)
}

func shadowBounds(r gfx.Rect, blur, dx, dy float32) gfx.Rect {
	return gfx.Inflate(gfx.R(r.X+dx, r.Y+dy, r.W, r.H), blur*2.5+1)
}

func (p *Panel) visualBounds() gfx.Rect {
	if s := p.DropShadow; s != nil {
		return shadowBounds(p.Bounds, s.Blur, s.Dx, s.Dy)
	}
	return p.Bounds
}

func (p *Panel) PaintSelf(dl *gfx.DisplayList) {
	if s := p.DropShadow; s != nil {
		dl.Shadow(p.Bounds, s.Color, s.Blur, p.Radius, s.Dx, s.Dy)
	}
	if p.Bg != nil || p.BorderColor != nil {
		fill := gfx.Transparent
		if p.Bg != nil {
			fill = *p.Bg
		}
		var bw float32
		if p.BorderColor != nil {
			bw = p.BorderWidth
		}
		dl.Rect(p.Bounds, fill, gfx.RectOpts{Radius: p.Radius, BorderWidth: bw, BorderColor: p.BorderColor})
	}
}
