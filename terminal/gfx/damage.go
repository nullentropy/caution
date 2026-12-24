package gfx

import "math"

type LayerSpan struct {
	End       int
	Cacheable bool
}

type DamagePlan struct {
	Rects  []Rect
	Layers map[int]LayerSpan
	Every  float32
}

const maxDamageRects = 12

func PlanDamage(dl *DisplayList, view Rect) DamagePlan {
	plan := DamagePlan{Layers: make(map[int]LayerSpan)}
	var open []int
	cacheable := make(map[int]bool)
	var rects []Rect
	every, uncapped := float32(0), false

	damage := func(c *Cmd) {
		r := c.Rect
		if len(open) > 0 {
			r = dl.Cmds[open[0]].Rect
		}
		r = Intersect(r, view)
		if r.W <= 0 || r.H <= 0 {
			return
		}
		rects = append(rects, r)
		switch d := 1 / c.FPS; {
		case c.FPS <= 0:
			uncapped = true
		case every == 0 || d < every:
			every = d
		}
	}
	poison := func() {
		for _, b := range open {
			cacheable[b] = false
		}
	}

	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdLayerBegin:
			open = append(open, i)
			cacheable[i] = true
		case CmdLayerEnd:
			if len(open) == 0 {
				continue
			}
			begin := open[len(open)-1]
			open = open[:len(open)-1]
			plan.Layers[begin] = LayerSpan{End: i, Cacheable: cacheable[begin]}
			if c.Animated {
				poison()
				damage(c)
			}
		case CmdShaderQuad:
			if c.Animated {
				poison()
				damage(c)
			}
		}
	}

	plan.Rects = mergeRects(rects)
	if !uncapped {
		plan.Every = every
	}
	return plan
}

func mergeRects(rs []Rect) []Rect { return reduceRects(rs, maxDamageRects) }

func area(r Rect) float32 { return r.W * r.H }

func joinable(a, b Rect) bool {
	return a.X <= b.X+b.W && b.X <= a.X+a.W && a.Y <= b.Y+b.H && b.Y <= a.Y+a.H &&
		area(Union(a, b)) <= area(a)+area(b)
}

func mergeTouching(rs []Rect) []Rect {
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(rs); i++ {
			for j := i + 1; j < len(rs); j++ {
				if Overlaps(rs[i], rs[j]) || joinable(rs[i], rs[j]) {
					rs[i] = Union(rs[i], rs[j])
					rs = append(rs[:j], rs[j+1:]...)
					merged = true
					j = i
				}
			}
		}
	}
	return rs
}

func reduceRects(rs []Rect, limit int) []Rect {
	rs = mergeTouching(rs)
	for len(rs) > limit {
		bi, bj, best := 0, 1, float32(math.MaxFloat32)
		for i := range rs {
			for j := i + 1; j < len(rs); j++ {
				if w := area(Union(rs[i], rs[j])) - area(rs[i]) - area(rs[j]); w < best {
					bi, bj, best = i, j, w
				}
			}
		}
		rs[bi] = Union(rs[bi], rs[bj])
		rs = append(rs[:bj], rs[bj+1:]...)
		rs = mergeTouching(rs)
	}
	return rs
}

func TextInk(f Font) float32 { return max32(2, f.Size) }

func PaintedBounds(c *Cmd) Rect {
	switch c.Kind {
	case CmdText:
		if c.Rect.W > 0 && c.Rect.H > 0 {
			return Intersect(Inflate(c.Rect, TextInk(c.Font)), Inflate(c.Clip, 1))
		}
		return Inflate(c.Clip, 1)
	case CmdShadow:
		return Intersect(Inflate(c.Rect, c.Blur*2.5+1), Inflate(c.Clip, 1))
	case CmdShaderQuad, CmdLayerBegin, CmdLayerEnd:
		return c.Rect
	default:
		return Intersect(Inflate(c.Rect, 1), Inflate(c.Clip, 1))
	}
}

const maxDiffRects = 64

const diffAreaLimit = 0.6

func DiffDamage(prev, next *DisplayList, view Rect, animated []Rect) ([]Rect, bool) {
	if prev == nil || next == nil {
		return nil, false
	}
	pc, nc := prev.Cmds, next.Cmds
	d := &damageSet{view: view}
	for _, r := range animated {
		d.add(r)
	}
	if len(pc) != len(nc) || !sameLayerShape(pc, nc) {
		p, s := commonEnds(pc, nc)
		d.addRange(pc, p, len(pc)-s)
		d.addRange(nc, p, len(nc)-s)
	} else {
		var pOpen, nOpen []int
		for i := 0; i < len(pc) && !d.over; i++ {
			if !CmdEqual(&pc[i], &nc[i]) {
				d.addCmd(pc, pOpen, i)
				d.addCmd(nc, nOpen, i)
			}
			if isLayerCmd(pc[i].Kind) {
				pOpen = trackLayers(pOpen, pc, i)
			}
			if isLayerCmd(nc[i].Kind) {
				nOpen = trackLayers(nOpen, nc, i)
			}
		}
	}
	if d.over {
		return nil, false
	}
	rects := mergeRects(d.rects)
	if totalArea(rects) > diffAreaLimit*area(view) {
		return nil, false
	}
	return rects, true
}

func totalArea(rs []Rect) float32 {
	var t float32
	for _, r := range rs {
		t += area(r)
	}
	return t
}

type damageSet struct {
	rects []Rect
	view  Rect
	over  bool
}

func (d *damageSet) add(r Rect) {
	r = Intersect(r, d.view)
	if d.over || r.W <= 0 || r.H <= 0 {
		return
	}
	for i, o := range d.rects {
		if Overlaps(r, o) || joinable(r, o) {
			d.rects[i] = Union(o, r)
			return
		}
	}
	d.rects = append(d.rects, r)
	if len(d.rects) > maxDiffRects {
		d.rects = reduceRects(d.rects, maxDiffRects/2)
		d.over = totalArea(d.rects) > diffAreaLimit*area(d.view)
	}
}

func (d *damageSet) addCmd(cmds []Cmd, open []int, i int) {
	if len(open) > 0 {
		d.add(cmds[open[0]].Rect)
	} else {
		d.add(PaintedBounds(&cmds[i]))
	}
}

func (d *damageSet) addRange(cmds []Cmd, lo, hi int) {
	var open []int
	for i := 0; i < hi && !d.over; i++ {
		if i >= lo {
			d.addCmd(cmds, open, i)
		}
		open = trackLayers(open, cmds, i)
	}
}

func sameLayerShape(a, b []Cmd) bool {
	for i := range a {
		if (isLayerCmd(a[i].Kind) || isLayerCmd(b[i].Kind)) && a[i].Kind != b[i].Kind {
			return false
		}
	}
	return true
}

func isLayerCmd(k CmdKind) bool { return k == CmdLayerBegin || k == CmdLayerEnd }

func trackLayers(open []int, cmds []Cmd, i int) []int {
	switch cmds[i].Kind {
	case CmdLayerBegin:
		return append(open, i)
	case CmdLayerEnd:
		if len(open) > 0 {
			return open[:len(open)-1]
		}
	}
	return open
}

func commonEnds(a, b []Cmd) (prefix, suffix int) {
	n := min(len(a), len(b))
	for prefix < n && CmdEqual(&a[prefix], &b[prefix]) {
		prefix++
	}
	for suffix < n-prefix && CmdEqual(&a[len(a)-1-suffix], &b[len(b)-1-suffix]) {
		suffix++
	}
	return prefix, suffix
}

func CmdEqual(a, b *Cmd) bool {
	if a.Kind != b.Kind || a.Rect != b.Rect || a.Radii != b.Radii || a.Clip != b.Clip || a.ClipR != b.ClipR ||
		a.Animated != b.Animated || a.FPS != b.FPS || a.Color != b.Color || a.Border != b.Border ||
		a.BorderWidth != b.BorderWidth || a.Blur != b.Blur || a.Crisp != b.Crisp ||
		a.X != b.X || a.Y != b.Y || a.Text != b.Text || a.Font != b.Font ||
		a.Src != b.Src || a.Fit != b.Fit || a.Frag != b.Frag || a.UV != b.UV || a.Clock != b.Clock {
		return false
	}
	if len(a.Uniforms) != len(b.Uniforms) {
		return false
	}
	for k, v := range a.Uniforms {
		if bv, ok := b.Uniforms[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
