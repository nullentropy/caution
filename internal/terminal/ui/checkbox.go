package ui

import (
	"math"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

var cbFont = gfx.NewFont(13, gfx.FontOpts{})

type Checkbox struct {
	Core
	Label    string
	Checked  bool
	OnToggle func(checked bool)

	hovered bool
}

func NewCheckbox(label string) *Checkbox { c := &Checkbox{Label: label}; c.self = c; return c }

func (c *Checkbox) IntrinsicSize() Size {
	m := c.UI.Measure(cbFont, c.Label)
	box := Metrics.CheckboxSize
	return Size{box + Metrics.SpaceGap + ceil32(m.Width), max(box, ceil32(m.Ascent+m.Descent))}
}

func (c *Checkbox) Interactive() bool { return true }
func (c *Checkbox) Focusable() bool   { return !c.Disabled }

func (c *Checkbox) OnKey(k Key) bool {
	if k.Name == " " {
		c.Activate()
		return true
	}
	return false
}

func (c *Checkbox) Activate() {
	c.Checked = !c.Checked
	c.sound("toggle")
	if c.OnToggle != nil {
		c.OnToggle(c.Checked)
	}
	c.InvalidateWidget()
}

func (c *Checkbox) PaintSelf(dl *gfx.DisplayList) {
	b := c.Bounds
	cb := Metrics.CheckboxSize
	boxY := b.Y + (b.H-cb)/2
	box := gfx.R(b.X, boxY, cb, cb)
	if c.UI.ShowFocusRing(c) {
		PaintFocusRing(dl, box, Metrics.CheckboxRadius())
	}
	if c.Checked {
		fill := *Theme["accent"]
		if c.hovered {
			fill = gfx.Mix(fill, gfx.White, 0.1)
		}
		dl.Fill(box, fill, gfx.CornerRadius(Metrics.CheckboxRadius()))
		PaintCheck(dl, b.X+cb/2, boxY+cb/2, gfx.White)
	} else {
		edge := *Theme["controlEdge"]
		if c.hovered {
			edge = gfx.Mix(edge, gfx.White, 0.25)
		}
		dl.Rect(box, *Theme["panelInset"], gfx.RectOpts{
			Radius: gfx.CornerRadius(Metrics.CheckboxRadius()), BorderWidth: Metrics.BorderWidth * 1.5, BorderColor: &edge,
		})
	}
	m := c.UI.Measure(cbFont, c.Label)
	ink := Theme["inkDim"]
	if c.Checked {
		ink = Theme["ink"]
	}
	dl.Text(c.Label, b.X+cb+Metrics.SpaceGap, b.Y+(b.H-(m.Ascent+m.Descent))/2, cbFont, *ink)
}

func (c *Checkbox) OnPointerUp(x, y float32) {
	if Contains(c.Bounds, x, y) {
		c.Activate()
	}
}

func (c *Checkbox) OnHoverChange(h bool) {
	c.hovered = h
	c.Repaint()
}

func PaintCheck(dl *gfx.DisplayList, cx, cy float32, c gfx.Color) {
	cx = float32(math.Floor(float64(cx)))
	cy = float32(math.Floor(float64(cy)))
	for i := 0; i < 8; i++ {
		y := cy - 1 + float32(i)
		if i > 2 {
			y = cy + 3 - float32(i)
		}
		dl.Fill(gfx.R(cx-4+float32(i), y, 1, 3), c, gfx.Corners{})
	}
}
