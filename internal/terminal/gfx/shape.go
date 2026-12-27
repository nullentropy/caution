package gfx

import (
	"math"
	"slices"
)

type span struct{ x0, x1 float32 }

func (dl *DisplayList) ShapeRects(w, h, step float32) []Rect {
	var out, open []Rect
	var prev, cur []span
	for y := float32(0); y < h; y += step {
		cur = mergeSpans(dl.rowSpans(y+step/2, cur[:0]), w)
		if slices.Equal(cur, prev) {
			for i := range open {
				open[i].H += step
			}
			continue
		}
		out = append(out, open...)
		open = open[:0]
		for _, s := range cur {
			open = append(open, Rect{s.x0, y, s.x1 - s.x0, step})
		}
		prev, cur = cur, prev
	}
	return append(out, open...)
}

func (dl *DisplayList) rowSpans(y float32, out []span) []span {
	var layers []Rect
	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdLayerBegin:
			layers = append(layers, c.Rect)
			continue
		case CmdLayerEnd:
			if len(layers) > 0 {
				layers = layers[:len(layers)-1]
			}
			continue
		case CmdShadow:
			continue
		case CmdRect:
			if st := dl.StrokeOf(c); c.Color.A <= 0 && (st.Width <= 0 || st.Border.A <= 0) {
				continue
			}
		}
		s, ok := rowOf(c.Rect, c.Radii, y)
		if ok {
			s, ok = clipSpan(s, c.Clip, CornerRadius(c.ClipR), y)
		}
		for _, l := range layers {
			if !ok {
				break
			}
			s, ok = clipSpan(s, l, Corners{}, y)
		}
		if ok {
			out = append(out, s)
		}
	}
	return out
}

func clipSpan(s span, r Rect, radii Corners, y float32) (span, bool) {
	c, ok := rowOf(r, radii, y)
	if !ok {
		return s, false
	}
	s.x0, s.x1 = max(s.x0, c.x0), min(s.x1, c.x1)
	return s, s.x1 > s.x0
}

func rowOf(r Rect, radii Corners, y float32) (span, bool) {
	if r.W <= 0 || r.H <= 0 || y < r.Y || y >= r.Y+r.H {
		return span{}, false
	}
	s := span{r.X, r.X + r.W}
	s.x0 += cornerInset(radii.TL, radii.BL, y-r.Y, r)
	s.x1 -= cornerInset(radii.TR, radii.BR, y-r.Y, r)
	return s, s.x1 > s.x0
}

func cornerInset(top, bottom, dy float32, r Rect) float32 {
	limit := min(r.W, r.H) / 2
	top, bottom = min(top, limit), min(bottom, limit)
	var rad, d float32
	switch {
	case dy < top:
		rad, d = top, top-dy
	case dy > r.H-bottom:
		rad, d = bottom, dy-(r.H-bottom)
	default:
		return 0
	}
	return rad - float32(math.Sqrt(float64(rad*rad-d*d)))
}

func mergeSpans(s []span, w float32) []span {
	slices.SortFunc(s, func(a, b span) int {
		switch {
		case a.x0 < b.x0:
			return -1
		case a.x0 > b.x0:
			return 1
		}
		return 0
	})
	out := s[:0]
	for _, x := range s {
		x.x0, x.x1 = max(x.x0, 0), min(x.x1, w)
		if x.x1 <= x.x0 {
			continue
		}
		if n := len(out); n > 0 && x.x0 <= out[n-1].x1 {
			out[n-1].x1 = max(out[n-1].x1, x.x1)
			continue
		}
		out = append(out, x)
	}
	return out
}
