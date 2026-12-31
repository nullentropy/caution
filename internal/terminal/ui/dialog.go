package ui

import (
	"sync"
	"weak"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

var dialogTitleFont = gfx.NewFont(15, gfx.FontOpts{Weight: 600})

func dialogTitleH() float32 { return Metrics.DialogTitleH }

type Dialog struct {
	Core
	Title     string
	CardW     float32
	CardH     float32
	OnDismiss func()
	fitH      float32
}

var dialogs struct {
	sync.Mutex
	made []weak.Pointer[Dialog]
}

func NewDialog() *Dialog {
	d := &Dialog{CardW: 420, CardH: 200}
	d.self, d.modal = d, true
	dialogs.Lock()
	dialogs.made = append(dialogs.made, weak.Make(d))
	dialogs.Unlock()
	return d
}

func (d *Dialog) Interactive() bool { return true }

func (d *Dialog) cover() {
	u := d.UI
	if u == nil || u.Root == nil || u.Root == Widget(d) {
		return
	}
	win := u.Root.Base().Bounds
	if d.Anchors == nil && d.Frame == nil && d.Width == nil && d.Height == nil {
		d.Bounds = win
		return
	}
	d.Bounds = placeIn(d, &d.Core, win)
}

func (d *Dialog) cardRect() gfx.Rect {
	b := d.Bounds
	h := max(d.CardH, d.fitH)
	return gfx.R(b.X+(b.W-d.CardW)/2, b.Y+(b.H-h)/2, d.CardW, h)
}

const dialogBodyGap = 12

func (d *Dialog) contentH() float32 {
	var top, bottom float32
	for _, c := range d.Kids {
		cb := c.Base()
		a := cb.Anchors
		if a == nil || (a.Top == nil) == (a.Bottom == nil) {
			continue
		}
		sz := sizeOf(c, cb)
		w, h := sz.W, sz.H
		switch {
		case a.Left != nil && a.Right != nil:
			w = d.CardW - *a.Left - *a.Right
		case a.Left != nil:
			w = min(w, d.CardW-*a.Left)
		case a.Right != nil:
			w = min(w, d.CardW-*a.Right)
		}
		if cb.Height == nil {
			if hh, ok := heightFor(c, cb, max(0, w)); ok {
				h = hh
			}
		}
		if a.Top != nil {
			top = max(top, *a.Top+h)
		} else {
			bottom = max(bottom, *a.Bottom+h)
		}
	}
	if top == 0 || bottom == 0 {
		return 0
	}
	return d.titleH() + top + dialogBodyGap + bottom
}

func (d *Dialog) titleH() float32 {
	if d.Title == "" {
		return 0
	}
	return dialogTitleH()
}

func (d *Dialog) LayoutChildren() {
	d.adopt()
	d.fitH = min(d.contentH(), d.Bounds.H-2*dialogBodyGap)
	card := d.cardRect()
	d.LayoutInto(gfx.R(card.X, card.Y+d.titleH(), card.W, card.H-d.titleH()))
}

func (d *Dialog) visualBounds() gfx.Rect {
	return gfx.Union(d.Bounds, shadowBounds(d.cardRect(), 40, 0, 18))
}

func (d *Dialog) PaintSelf(dl *gfx.DisplayList) {
	dl.Fill(d.Bounds, gfx.WithAlpha(gfx.Black, 0.45), gfx.Corners{})
	card := d.cardRect()
	dl.Shadow(card, gfx.WithAlpha(gfx.Black, 0.5), 40, gfx.CornerRadius(Metrics.RadiusPanel), 0, 18)
	dl.Rect(card, *Theme["panel"], gfx.RectOpts{
		Radius: gfx.CornerRadius(Metrics.RadiusPanel), BorderWidth: Metrics.BorderWidth, BorderColor: Theme["edge"],
	})
	if d.Title == "" {
		return
	}
	m := d.UI.Measure(dialogTitleFont, d.Title)
	dl.Text(d.Title, card.X+20, card.Y+(dialogTitleH()-(m.Ascent+m.Descent))/2, dialogTitleFont, *Theme["ink"])
	hair := Metrics.BorderWidth
	dl.Fill(gfx.R(card.X, card.Y+dialogTitleH()-hair, card.W, hair), *Theme["edge"], gfx.Corners{})
}

func (d *Dialog) OnPointerDown(x, y float32, _ int) {
	if !Contains(d.cardRect(), x, y) && d.OnDismiss != nil {
		d.sound("close")
		d.OnDismiss()
	}
}
