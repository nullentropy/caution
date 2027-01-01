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

	open      []plannedLayer
	scene     []Rect
	backdrops []backdropAt
	layerBufs rectBufs
	diff      diffScratch
}

type diffScratch struct {
	rects  []Rect
	open   []layerDiff
	layers []LayerDamage
	bufs   rectBufs
}

type rectBufs struct {
	bufs [][]Rect
	n    int
}

func (b *rectBufs) take() (int, []Rect) {
	if b.n == len(b.bufs) {
		b.bufs = append(b.bufs, nil)
	}
	b.n++
	return b.n - 1, b.bufs[b.n-1][:0]
}

func (b *rectBufs) keep(i int, rs []Rect) { b.bufs[i] = rs }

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

type backdropAt struct {
	layer int
	r     Rect
}

type plannedLayer struct {
	begin int
	buf   int
	set   damageSet
	pace  pace
}

func PlanDamage(dl *DisplayList, view Rect) DamagePlan {
	var p DamagePlan
	p.Plan(dl, view)
	return p
}

// overwrites the slices of this plan's earlier Plan and Compare results
func (plan *DamagePlan) Plan(dl *DisplayList, view Rect) {
	if plan.Layers == nil {
		plan.Layers = make(map[int]LayerSpan)
	}
	clear(plan.Layers)
	plan.Order, plan.Every = plan.Order[:0], 0
	plan.layerBufs.n = 0
	plan.backdrops = plan.backdrops[:0]
	open := plan.open[:0]
	scene := plannedLayer{begin: -1, set: damageSet{view: view, rects: plan.scene[:0], limit: limitNever}}

	animate := func(r Rect) *plannedLayer {
		l := &scene
		if n := len(open); n > 0 {
			l = &open[n-1]
		}
		r = Intersect(r, l.set.view)
		if r.W <= 0 || r.H <= 0 {
			return nil
		}
		l.set.add(r)
		return l
	}

	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdLayerBegin:
			buf, rects := plan.layerBufs.take()
			open = append(open, plannedLayer{begin: i, buf: buf, set: damageSet{view: c.Rect, rects: rects, limit: limitNever}})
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
			plan.layerBufs.keep(l.buf, l.set.rects)
			if len(l.set.rects) > 0 {
				span.Animated = plan.cover(mergeRects(l.set.rects), l.begin)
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
		case CmdBackdrop:
			at, in := -1, view
			if n := len(open); n > 0 {
				at, in = open[n-1].begin, open[n-1].set.view
			}
			if r := Intersect(PaintedBounds(dl, c), in); r.W > 0 && r.H > 0 {
				plan.backdrops = append(plan.backdrops, backdropAt{at, r})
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
	plan.open, plan.scene = open[:0], scene.set.rects
	plan.Rects = plan.cover(mergeRects(scene.set.rects), -1)
	if !scene.pace.uncapped {
		plan.Every = scene.pace.every
	}
}

func mergeRects(rs []Rect) []Rect { return reduceRects(rs, maxDamageRects) }

// a backdrop samples everything under it, so damage touching one repaints all of it
func (plan *DamagePlan) cover(rs []Rect, layer int) []Rect {
	for grown := len(plan.backdrops) > 0; grown; {
		grown = false
		for i := range rs {
			for _, b := range plan.backdrops {
				if b.layer == layer && Overlaps(rs[i], b.r) {
					if u := Union(rs[i], b.r); u != rs[i] {
						rs[i], grown = u, true
					}
				}
			}
		}
		if grown {
			rs = mergeRects(rs)
		}
	}
	return rs
}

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
		bi, bj, _ := bestPair(rs)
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

const maxDiffRects = 16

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
	buf   int
	whole bool
	set   damageSet
}

func Compare(prev, next *DisplayList, view Rect, plan *DamagePlan) Diff {
	if prev == nil || next == nil {
		return Diff{}
	}
	pc, nc := prev.Cmds, next.Cmds
	sc := &plan.diff
	sc.bufs.n = 0
	d := &damageSet{view: view, rects: sc.rects[:0]}
	// giving up early would drop cached layers that could have been composited as they are
	if len(plan.Layers) == 0 {
		d.limit = limitEarly
	}
	defer func() { sc.rects = d.rects }()
	for _, r := range plan.Rects {
		d.add(r)
	}
	if len(pc) != len(nc) || !sameLayerShape(pc, nc) {
		p, s := commonEnds(prev, next)
		d.addRange(prev, p, len(pc)-s)
		d.addRange(next, p, len(nc)-s)
		rects, partial := d.result(plan, -1)
		return Diff{Rects: rects, Partial: partial}
	}

	out := Diff{Layers: sc.layers[:0]}
	open := sc.open[:0]
	defer func() { sc.open, sc.layers = open[:0], out.Layers }()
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
			buf, rects := sc.bufs.take()
			l := layerDiff{begin: i, buf: buf, whole: !same, set: damageSet{view: nc[i].Rect, rects: rects}}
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
			sc.bufs.keep(l.buf, l.set.rects)
			rects, partial := l.set.result(plan, l.begin)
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
	out.Rects, out.Partial = d.result(plan, -1)
	out.Stable = true
	return out
}

func (d *damageSet) result(plan *DamagePlan, layer int) ([]Rect, bool) {
	if d.over {
		return nil, false
	}
	rects := plan.cover(mergeRects(d.rects), layer)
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

type areaLimit uint8

const (
	limitOnOverflow areaLimit = iota
	limitEarly
	limitNever
)

type damageSet struct {
	rects     []Rect
	view      Rect
	over      bool
	limit     areaLimit
	paired    bool
	pi, pj    int
	pairWaste float32
}

func (d *damageSet) add(r Rect) {
	r = Intersect(r, d.view)
	if d.over || r.W <= 0 || r.H <= 0 {
		return
	}
	for i, o := range d.rects {
		if Overlaps(r, o) || joinable(r, o) {
			if u := Union(o, r); u != o {
				d.grow(i, u)
				if d.limit == limitEarly {
					d.updateOver()
				}
			}
			return
		}
	}
	if len(d.rects) < maxDiffRects {
		d.rects = append(d.rects, r)
		d.repair(len(d.rects) - 1)
		if d.limit == limitEarly {
			d.updateOver()
		}
		return
	}
	bi, best := 0, float32(math.MaxFloat32)
	for i, o := range d.rects {
		if w := waste(o, r); w < best {
			bi, best = i, w
		}
	}
	if !d.paired {
		d.pi, d.pj, d.pairWaste = bestPair(d.rects)
		d.paired = true
	}
	if d.pairWaste < best {
		u := Union(d.rects[d.pi], d.rects[d.pj])
		d.rects[d.pj] = r
		d.paired = false
		d.grow(d.pi, u)
	} else {
		d.grow(bi, Union(d.rects[bi], r))
	}
	d.updateOver()
}

func (d *damageSet) updateOver() {
	d.over = d.limit != limitNever && totalArea(d.rects) > diffAreaLimit*area(d.view)
}

func (d *damageSet) grow(i int, u Rect) {
	d.rects[i] = u
	n := len(d.rects)
	for j := 0; j < len(d.rects); j++ {
		if j != i && (Overlaps(d.rects[i], d.rects[j]) || joinable(d.rects[i], d.rects[j])) {
			d.rects[i] = Union(d.rects[i], d.rects[j])
			last := len(d.rects) - 1
			d.rects[j] = d.rects[last]
			d.rects = d.rects[:last]
			if i == last {
				i = j
			}
			j = -1
		}
	}
	if len(d.rects) != n || i == d.pi || i == d.pj {
		d.paired = false
	}
	d.repair(i)
}

func (d *damageSet) repair(i int) {
	if !d.paired {
		return
	}
	for j, o := range d.rects {
		if j != i {
			if w := waste(d.rects[i], o); w < d.pairWaste {
				d.pi, d.pj, d.pairWaste = min(i, j), max(i, j), w
			}
		}
	}
}

func waste(a, b Rect) float32 { return area(Union(a, b)) - area(a) - area(b) }

func bestPair(rs []Rect) (int, int, float32) {
	bi, bj, best := 0, 1, float32(math.MaxFloat32)
	for i := range rs {
		for j := i + 1; j < len(rs); j++ {
			if w := waste(rs[i], rs[j]); w < best {
				bi, bj, best = i, j, w
			}
		}
	}
	return bi, bj, best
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
	case CmdRect, CmdShadow, CmdBackdrop:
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
