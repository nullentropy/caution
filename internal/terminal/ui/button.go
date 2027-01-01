package ui

import "github.com/nullentropy/caution/internal/terminal/gfx"

var btnFont = gfx.NewFont(13, gfx.FontOpts{Weight: 600})

type Button struct {
	Core
	Label   string
	Primary bool
	Default bool
	Radius  *float32
	Icon    string
	Color   *gfx.Color
	OnClick func()

	hovered   bool
	pressed   bool
	lastSize  Size
	lastLabel string
	lastEpoch int
	sized     bool
}

func NewButton(label string) *Button { b := &Button{Label: label}; b.self = b; return b }

func radiusOr(over *float32, def float32) float32 {
	if over != nil {
		return *over
	}
	return def
}

func (b *Button) IntrinsicSize() Size {
	if b.Icon != "" {
		return Size{Metrics.ControlHeight, Metrics.ControlHeight}
	}
	if b.sized && b.lastLabel == b.Label && b.lastEpoch == b.UI.MeasureEpoch() {
		return b.lastSize
	}
	b.lastSize = Size{ceil32(b.UI.Measure(btnFont, b.Label).Width) + Metrics.ControlPadX*2, Metrics.ControlHeight}
	b.lastLabel, b.lastEpoch, b.sized = b.Label, b.UI.MeasureEpoch(), true
	return b.lastSize
}

func (b *Button) canEstimate() bool { return b.Icon == "" }

func (b *Button) estimateSize() Size {
	if b.sized && b.lastLabel == b.Label {
		return b.lastSize
	}
	w, _ := estimateText(b.UI, btnFont, b.Label, 1)
	return Size{w + Metrics.ControlPadX*2, Metrics.ControlHeight}
}

func (b *Button) estimateHeight(float32) (float32, bool) { return 0, false }
func (b *Button) Interactive() bool                      { return true }
func (b *Button) Focusable() bool                        { return !b.Disabled }

func (b *Button) OnKey(k Key) bool {
	if k.Name == " " || k.Name == "Enter" {
		b.Activate()
		return true
	}
	return false
}

func (b *Button) Activate() {
	b.sound("press")
	if b.OnClick != nil {
		b.OnClick()
	}
}

func (b *Button) radii() gfx.Corners {
	return gfx.CornerRadius(radiusOr(b.Radius, Metrics.RadiusControl))
}

func (b *Button) PaintSelf(dl *gfx.DisplayList) {
	r := b.Bounds
	rad := radiusOr(b.Radius, Metrics.RadiusControl)
	if b.UI.ShowFocusRing(b) {
		PaintFocusRing(dl, r, rad)
	}
	var bg gfx.Color
	var border *gfx.Color
	if b.Primary {
		accent := *Theme["accent"]
		switch {
		case b.pressed:
			bg = gfx.Mix(accent, gfx.Black, 0.18)
		case b.hovered:
			bg = gfx.Mix(accent, gfx.White, 0.1)
		default:
			bg = accent
		}
		dl.Shadow(r, gfx.WithAlpha(accent, 0.35), 10, gfx.CornerRadius(rad), 0, 3)
	} else {
		control := *Theme["control"]
		switch {
		case b.pressed:
			bg = gfx.Mix(control, gfx.Black, 0.2)
		case b.hovered:
			bg = gfx.Mix(control, gfx.White, 0.06)
		default:
			bg = control
		}
		border = Theme["controlEdge"]
	}
	var bw float32
	if border != nil {
		bw = Metrics.BorderWidth
	}
	dl.Rect(r, bg, gfx.RectOpts{Radius: gfx.CornerRadius(rad), BorderWidth: bw, BorderColor: border})
	ink := *Theme["ink"]
	if b.Primary {
		ink = gfx.White
	}
	if b.Color != nil {
		ink = *b.Color
	}
	if b.Icon != "" {
		paintIcon(dl, b.Icon, r, ink)
		return
	}
	m := b.UI.Measure(btnFont, b.Label)
	dl.Text(b.Label, r.X+(r.W-m.Width)/2, r.Y+(r.H-(m.Ascent+m.Descent))/2, btnFont, ink)
}

func (b *Button) OnPointerDown(_, _ float32, _ int) {
	b.pressed = true
	b.Repaint()
}

func (b *Button) OnPointerUp(x, y float32) {
	b.pressed = false
	b.Repaint()
	if Contains(b.Bounds, x, y) {
		b.Activate()
	}
}

func (b *Button) OnHoverChange(h bool) {
	b.hovered = h
	b.Repaint()
}

func PaintFocusRing(dl *gfx.DisplayList, around gfx.Rect, radius float32) {
	w := Metrics.FocusRing
	off := w + 1
	ring := gfx.WithAlpha(*Theme["accent"], 0.8)
	dl.Rect(gfx.Inflate(around, off), gfx.Transparent, gfx.RectOpts{
		Radius: gfx.CornerRadius(radius + off), BorderWidth: w, BorderColor: &ring,
	})
}
