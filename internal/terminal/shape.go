package terminal

import (
	"image"
	"math"
	"slices"
)

func (f *frameLoop) reshape() {
	if !f.shaped || f.shown == nil || f.toView <= 0 {
		return
	}
	k := f.toView
	var shape []image.Rectangle
	for _, r := range f.shown.ShapeRects(f.viewW, f.viewH, k) {
		x0, y0 := int(math.Floor(float64(r.X/k))), int(math.Floor(float64(r.Y/k)))
		x1, y1 := int(math.Ceil(float64((r.X+r.W)/k))), int(math.Ceil(float64((r.Y+r.H)/k)))
		shape = append(shape, image.Rect(x0, y0, x1, y1))
	}
	if f.shape != nil && slices.Equal(shape, f.shape) {
		return
	}
	if shape == nil {
		shape = []image.Rectangle{}
	}
	f.shape = shape
	setShape(f.win, shape)
}

func (f *frameLoop) hitShape(x, y int) bool {
	p := image.Pt(x, y)
	for _, r := range f.shape {
		if p.In(r) {
			return true
		}
	}
	return false
}
