package gfx

import (
	"math"
	"slices"
)

type LayerSpan struct {
	End      int
	Parent   int
	Animated []Rect
}

type DamagePlan struct {
	Rects  []Rect
	Layers map[int]LayerSpan
	Order  []int
	Every  float32
}

const maxDamageRects = 12

type pace struct {
	every    float32
	uncapped bool
	any      bool
}

func (p *pace) note(fps float32) {
	p.any = true
	switch d := 1 / fps; {
	case fps <= 0:
		p.uncapped = true
	case p.every == 0 || d < p.every:
		p.every = d
	}
}

func (p *pace) join(q pace) {
	if !q.any {
		return
	}
	p.any = true
	p.uncapped = p.uncapped || q.uncapped
	if q.every > 0 && (p.every == 0 || q.every < p.every) {
		p.every = q.every
	}
}

type plannedLayer struct {
	begin int
	rects []Rect
	pace  pace
}

func PlanDamage(dl *DisplayList, view Rect) DamagePlan {
	plan := DamagePlan{Layers: make(map[int]LayerSpan)}
	var open []plannedLayer
	scene := plannedLayer{begin: -1}

	animate := func(r Rect) *plannedLayer {
		l, bounds := &scene, view
		if n := len(open); n > 0 {
			l, bounds = &open[n-1], dl.Cmds[open[n-1].begin].Rect
		}
		r = Intersect(r, bounds)
		if r.W <= 0 || r.H <= 0 {
			return nil
		}
		l.rects = append(l.rects, r)
		return l
	}

	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdLayerBegin:
			open = append(open, plannedLayer{begin: i})
		case CmdLayerEnd:
			if len(open) == 0 {
				continue
			}
			l := open[len(open)-1]
			open = open[:len(open)-1]
			span := LayerSpan{End: i, Parent: -1}
			if n := len(open); n > 0 {
				span.Parent = open[n-1].begin
			}
			if len(l.rects) > 0 {
				span.Animated = mergeRects(l.rects)
			}
			plan.Layers[l.begin] = span
			plan.Order = append(plan.Order, l.begin)
			if c.Animated {
				l.pace.note(dl.ShaderOf(c).FPS)
			}
			if l.pace.any {
				if outer := animate(c.Rect); outer != nil {
					outer.pace.join(l.pace)
				}
			}
		case CmdShaderQuad:
			if c.Animated {
				if l := animate(c.Rect); l != nil {
					l.pace.note(dl.ShaderOf(c).FPS)
				}
			}
		case CmdImage:
			if c.Animated {
				if l := animate(Intersect(c.Rect, c.Clip)); l != nil {
					l.pace.note(0)
				}
			}
		}
	}

	slices.Sort(plan.Order)
	plan.Rects = mergeRects(scene.rects)
	if !scene.pace.uncapped {
		plan.Every = scene.pace.every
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

func PaintedBounds(dl *DisplayList, c *Cmd) Rect {
	switch c.Kind {
	case CmdText:
		if c.Rect.W > 0 && c.Rect.H > 0 {
			return Intersect(Inflate(c.Rect, max32(TextInk(dl.TextOf(c).Font), c.Rect.H)), Inflate(c.Clip, 1))
		}
		return Inflate(c.Clip, 1)
	case CmdShadow:
		return Intersect(Inflate(c.Rect, dl.StrokeOf(c).Blur*2.5+1), Inflate(c.Clip, 1))
	case CmdShaderQuad, CmdLayerBegin, CmdLayerEnd:
		return c.Rect
	default:
		return Intersect(Inflate(c.Rect, 1), Inflate(c.Clip, 1))
	}
}

const maxDiffRects = 64

const diffAreaLimit = 0.6

func DiffDamage(prev, next *DisplayList, view Rect, animated []Rect) ([]Rect, bool) {
	d := Compare(prev, next, view, &DamagePlan{Rects: animated})
	return d.Rects, d.Partial
}

type Diff struct {
	Rects   []Rect
	Partial bool
	Layers  []LayerDamage
	Stable  bool
}

type LayerDamage struct {
	Begin int
	Whole bool
	Rects []Rect
}

type layerDiff struct {
	begin int
	whole bool
	set   damageSet
}

func Compare(prev, next *DisplayList, view Rect, plan *DamagePlan) Diff {
	if prev == nil || next == nil {
		return Diff{}
	}
	pc, nc := prev.Cmds, next.Cmds
	d := &damageSet{view: view}
	for _, r := range plan.Rects {
		d.add(r)
	}
	if len(pc) != len(nc) || !sameLayerShape(pc, nc) {
		p, s := commonEnds(prev, next)
		d.addRange(prev, p, len(pc)-s)
		d.addRange(next, p, len(nc)-s)
		rects, partial := d.result()
		return Diff{Rects: rects, Partial: partial}
	}

	var out Diff
	var open []layerDiff
	spans := next.copiedFrom(prev)
	si := 0
	for i := 0; i < len(pc) && !d.over; i++ {
		for si < len(spans) && spans[si].at+spans[si].n <= i {
			si++
		}
		if si < len(spans) && spans[si].at <= i && spans[si].at == spans[si].from && !spans[si].layers {
			i = spans[si].at + spans[si].n - 1
			continue
		}
		same := CmdEqual(prev, &pc[i], next, &nc[i])
		into := d
		if n := len(open); n > 0 {
			into = &open[n-1].set
		}
		switch nc[i].Kind {
		case CmdLayerBegin:
			l := layerDiff{begin: i, whole: !same, set: damageSet{view: nc[i].Rect}}
			for _, r := range plan.Layers[i].Animated {
				l.set.add(r)
			}
			open = append(open, l)
		case CmdLayerEnd:
			if len(open) == 0 {
				continue
			}
			l := open[len(open)-1]
			open = open[:len(open)-1]
			rects, partial := l.set.result()
			whole := l.whole || !partial
			if whole || len(rects) > 0 {
				out.Layers = append(out.Layers, LayerDamage{Begin: l.begin, Whole: whole, Rects: rects})
			}
			if whole || len(rects) > 0 || !same {
				outer := d
				if n := len(open); n > 0 {
					outer = &open[n-1].set
				}
				outer.add(pc[l.begin].Rect)
				outer.add(nc[l.begin].Rect)
			}
		default:
			if !same {
				into.add(PaintedBounds(prev, &pc[i]))
				into.add(PaintedBounds(next, &nc[i]))
			}
		}
	}
	if d.over || len(open) > 0 {
		return Diff{}
	}
	out.Rects, out.Partial = d.result()
	out.Stable = true
	return out
}

func (d *damageSet) result() ([]Rect, bool) {
	if d.over {
		return nil, false
	}
	rects := mergeRects(d.rects)
	if totalArea(rects) > diffAreaLimit*area(d.view) {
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

func (d *damageSet) addCmd(dl *DisplayList, open []int, i int) {
	if len(open) > 0 {
		d.add(dl.Cmds[open[0]].Rect)
	} else {
		d.add(PaintedBounds(dl, &dl.Cmds[i]))
	}
}

func (d *damageSet) addRange(dl *DisplayList, lo, hi int) {
	var open []int
	for i := 0; i < hi && !d.over; i++ {
		if i >= lo {
			d.addCmd(dl, open, i)
		}
		open = trackLayers(open, dl.Cmds, i)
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

func commonEnds(pa, pb *DisplayList) (prefix, suffix int) {
	a, b := pa.Cmds, pb.Cmds
	n := min(len(a), len(b))
	for prefix < n && CmdEqual(pa, &a[prefix], pb, &b[prefix]) {
		prefix++
	}
	for suffix < n-prefix && CmdEqual(pa, &a[len(a)-1-suffix], pb, &b[len(b)-1-suffix]) {
		suffix++
	}
	return prefix, suffix
}

func CmdEqual(pa *DisplayList, a *Cmd, pb *DisplayList, b *Cmd) bool {
	if a.Kind != b.Kind || a.Rect != b.Rect || a.Radii != b.Radii || a.Clip != b.Clip || a.ClipR != b.ClipR ||
		a.Animated != b.Animated || a.Color != b.Color || a.Crisp != b.Crisp {
		return false
	}
	if a.Ext == 0 && b.Ext == 0 {
		return true
	}
	switch a.Kind {
	case CmdText:
		return *pa.TextOf(a) == *pb.TextOf(b)
	case CmdImage:
		return *pa.ImageOf(a) == *pb.ImageOf(b)
	case CmdRect, CmdShadow:
		return pa.StrokeOf(a) == pb.StrokeOf(b)
	case CmdShaderQuad, CmdLayerEnd:
		return shaderEqual(pa.ShaderOf(a), pb.ShaderOf(b))
	}
	return true
}

func shaderEqual(a, b *ShaderRef) bool {
	if a.Frag != b.Frag || a.UV != b.UV || a.Clock != b.Clock || a.FPS != b.FPS || a.Data != b.Data || a.Rev != b.Rev || a.Bleed != b.Bleed || a.Blur != b.Blur {
		return false
	}
	if a.Data != nil {
		return true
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
