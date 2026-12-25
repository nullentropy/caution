package gfx

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

type drawn struct {
	sig string
	at  Rect
}

type entry struct {
	c  Cmd
	t  TextRun
	im ImageRef
	sh ShaderRef
	st Stroke
}

func explode(dl *DisplayList) []entry {
	out := make([]entry, len(dl.Cmds))
	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		out[i] = entry{c: *c, t: *dl.TextOf(c), im: *dl.ImageOf(c), sh: *dl.ShaderOf(c), st: dl.StrokeOf(c)}
		out[i].c.Ext = 0
	}
	return out
}

func build(es []entry) *DisplayList {
	dl := &DisplayList{}
	for _, e := range es {
		switch e.c.Kind {
		case CmdText:
			dl.AddText(e.c, e.t)
		case CmdImage:
			dl.AddImage(e.c, e.im)
		case CmdShaderQuad, CmdLayerEnd:
			dl.AddShader(e.c, e.sh)
		case CmdRect, CmdShadow:
			dl.AddStroke(e.c, e.st)
		default:
			dl.add(e.c)
		}
	}
	return dl
}

func flatten(dl *DisplayList) []drawn {
	cmds := dl.Cmds
	es := explode(dl)
	var out []drawn
	var open []int
	var ends []Cmd
	for i := range cmds {
		c := cmds[i]
		switch c.Kind {
		case CmdLayerBegin:
			open = append(open, i)
			ends = append(ends, Cmd{})
			continue
		case CmdLayerEnd:
			if len(open) > 0 {
				open, ends = open[:len(open)-1], ends[:len(ends)-1]
			}
			continue
		}
		at := PaintedBounds(dl, &c)
		if len(open) > 0 {
			if !reaches(cmds, open, at) {
				continue
			}
			at = cmds[open[0]].Rect
		}
		out = append(out, drawn{sig: fmt.Sprint(es[i], layerChain(es, open)), at: at})
	}
	return out
}

func reaches(cmds []Cmd, open []int, r Rect) bool {
	for i := len(open) - 1; i >= 0; i-- {
		lr := cmds[open[i]].Rect
		if in := Intersect(r, lr); in.W <= 0 || in.H <= 0 {
			return false
		}
		r = lr
	}
	return true
}

func layerChain(cmds []entry, open []int) []entry {
	var chain []entry
	for _, b := range open {
		depth := 0
		for j := b; j < len(cmds); j++ {
			switch cmds[j].c.Kind {
			case CmdLayerBegin:
				depth++
			case CmdLayerEnd:
				depth--
			}
			if depth == 0 {
				chain = append(chain, cmds[b], cmds[j])
				break
			}
		}
	}
	return chain
}

func drawsAt(d []drawn, x, y float32) []string {
	var out []string
	for _, c := range d {
		if inside(c.at, x, y) {
			out = append(out, c.sig)
		}
	}
	return out
}

func inside(r Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func randomList(r *rand.Rand, n int) []entry {
	dl := &DisplayList{Measure: func(_ Font, s string) (float32, float32, float32) { return float32(len(s)) * 7, 10, 3 }}
	depth := 0
	for range n {
		x, y := float32(r.IntN(900)), float32(r.IntN(600))
		switch k := r.IntN(10); {
		case k < 4:
			dl.Fill(R(x, y, float32(10+r.IntN(200)), float32(10+r.IntN(100))), RGBA(r.Float32(), 0, 0, 1), Corners{})
		case k < 6:
			dl.Text("entry", x, y, NewFont(13, FontOpts{}), White)
		case k < 7:
			dl.Shadow(R(x, y, 60, 40), Black, 8, Corners{}, 0, 4)
		case k < 9:
			dl.BeginLayer(R(x, y, float32(40+r.IntN(300)), float32(40+r.IntN(200))))
			depth++
		default:
			if depth > 0 {
				dl.EndLayer("f", map[string]float32{"u_fade": r.Float32()}, false)
				depth--
			}
		}
	}
	for ; depth > 0; depth-- {
		dl.EndLayer("f", nil, false)
	}
	return explode(dl)
}

func mutate(r *rand.Rand, cmds []entry) []entry {
	out := slices.Clone(cmds)
	for range 1 + r.IntN(4) {
		if len(out) == 0 {
			break
		}
		i := r.IntN(len(out))
		switch r.IntN(5) {
		case 0:
			if !isLayerCmd(out[i].c.Kind) {
				out = slices.Delete(out, i, i+1)
			}
		case 1:
			extra := randomList(r, 1+r.IntN(3))
			out = slices.Insert(out, i, extra...)
		case 2:
			if !isLayerCmd(out[i].c.Kind) {
				out[i].c.Rect.X += float32(1 + r.IntN(30))
			}
		case 3:
			j := i + r.IntN(len(out)-i)
			if !hasLayerCmd(out[i:j]) {
				lr := R(float32(r.IntN(900)), float32(r.IntN(600)), 120, 90)
				out = slices.Insert(out, j, entry{c: Cmd{Kind: CmdLayerEnd, Rect: lr}, sh: ShaderRef{Frag: "f"}})
				out = slices.Insert(out, i, entry{c: Cmd{Kind: CmdLayerBegin, Rect: lr}})
			}
		case 4:
			if out[i].c.Kind == CmdLayerEnd {
				out[i].sh.Uniforms = map[string]float32{"u_fade": r.Float32()}
			}
		}
	}
	return out
}

func layerContent(dl *DisplayList, es []entry, b int) (out []drawn, end int) {
	bounds := dl.Cmds[b].Rect
	for i := b + 1; i < len(dl.Cmds); i++ {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdLayerEnd:
			return out, i
		case CmdLayerBegin:
			inner, j := layerContent(dl, es, i)
			if in := Intersect(c.Rect, bounds); j < len(es) && in.W > 0 && in.H > 0 {
				out = append(out, drawn{sig: fmt.Sprint(es[i], es[j], inner), at: c.Rect})
			}
			i = j
		default:
			at := PaintedBounds(dl, c)
			if in := Intersect(at, bounds); in.W > 0 && in.H > 0 {
				out = append(out, drawn{sig: fmt.Sprint(es[i]), at: at})
			}
		}
	}
	return out, len(dl.Cmds)
}

func layersCovered(t *testing.T, n int, prev, next *DisplayList, d Diff) int {
	checked := 0
	for b := range next.Cmds {
		if next.Cmds[b].Kind != CmdLayerBegin {
			continue
		}
		var dmg LayerDamage
		for _, l := range d.Layers {
			if l.Begin == b {
				dmg = l
			}
		}
		at := next.Cmds[b].Rect
		if dmg.Whole {
			continue
		}
		if prev.Cmds[b].Rect != at {
			t.Fatalf("case %d: layer %d moved without being marked whole", n, b)
		}
		fp, _ := layerContent(prev, explode(prev), b)
		fn, _ := layerContent(next, explode(next), b)
		for y := at.Y + 0.5; y < at.Y+at.H; y += 5 {
			for x := at.X + 0.5; x < at.X+at.W; x += 5 {
				if slices.ContainsFunc(dmg.Rects, func(r Rect) bool { return inside(r, x, y) }) {
					continue
				}
				if !slices.Equal(drawsAt(fp, x, y), drawsAt(fn, x, y)) {
					t.Fatalf("case %d: layer %d holds something else at (%v,%v), outside its damage %v", n, b, x, y, dmg.Rects)
				}
			}
		}
		if len(dmg.Rects) > 0 {
			checked++
		}
	}
	return checked
}

func nudge(r *rand.Rand, cmds []entry) []entry {
	out := slices.Clone(cmds)
	for range 1 + r.IntN(4) {
		i := r.IntN(len(out))
		switch k := out[i].c.Kind; {
		case k == CmdLayerEnd:
			out[i].sh.Uniforms = map[string]float32{"u_fade": r.Float32()}
		case k != CmdLayerBegin:
			out[i].c.Rect.X += float32(1 + r.IntN(30))
		}
	}
	return out
}

func TestDiffCovers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	partial, layers := 0, 0
	defer func() {
		if !t.Failed() && layers < 60 {
			t.Fatalf("only %d layers were redrawn in part", layers)
		}
	}()
	for n := range 800 {
		pe := randomList(r, 30)
		ne := mutate(r, pe)
		if n >= 400 {
			ne = nudge(r, pe)
		}
		prev, next := build(pe), build(ne)
		diff := Compare(prev, next, testView, &DamagePlan{})
		if diff.Stable {
			layers += layersCovered(t, n, prev, next, diff)
		}
		got, ok := diff.Rects, diff.Partial
		if !ok {
			continue
		}
		partial++
		fp, fn := flatten(prev), flatten(next)
		for y := float32(0.5); y < testView.H; y += 6 {
			for x := float32(0.5); x < testView.W; x += 6 {
				if slices.ContainsFunc(got, func(d Rect) bool { return inside(d, x, y) }) {
					continue
				}
				if !slices.Equal(drawsAt(fp, x, y), drawsAt(fn, x, y)) {
					t.Fatalf("case %d: (%v,%v) draws differently but is outside the damage %v", n, x, y, got)
				}
			}
		}
	}
	if partial < 400 {
		t.Fatalf("only %d of 800 changes were partial frames", partial)
	}
}

func TestDiffLayerInsert(t *testing.T) {
	build := func(rows int) *DisplayList {
		dl := &DisplayList{}
		for i := range rows {
			if i == rows-1 && rows > 20 {
				dl.BeginLayer(R(0, float32(i*30), 1000, 30))
			}
			dl.Fill(R(10, float32(i*30), 900, 28), White, Corners{})
			if i == rows-1 && rows > 20 {
				dl.EndLayer("f", map[string]float32{"u_fade": 0.2}, false)
			}
		}
		dl.Fill(R(10, 680, 20, 20), Black, Corners{})
		return dl
	}
	got, ok := DiffDamage(build(20), build(21), testView, nil)
	if !ok || len(got) != 1 || !within(got[0], R(-1, 599, 1002, 32)) {
		t.Fatalf("rects = %v (ok=%v), want only the new faded row", got, ok)
	}
}

func TestDiffFar(t *testing.T) {
	prev, next := &DisplayList{}, &DisplayList{}
	for i := range 20 {
		r := R(float32(i%5)*200, float32(i/5)*170, 8, 8)
		prev.Fill(r, White, Corners{})
		next.Fill(r, Black, Corners{})
	}
	got, ok := DiffDamage(prev, next, testView, nil)
	if !ok {
		t.Fatal("twenty small changes fell back to a full frame")
	}
	var total float32
	for _, r := range got {
		total += area(r)
	}
	if total > 0.1*testView.W*testView.H {
		t.Fatalf("damage %v covers %v px, want the small regions kept apart", got, total)
	}
}

func hasLayerCmd(cmds []entry) bool {
	for i := range cmds {
		if isLayerCmd(cmds[i].c.Kind) {
			return true
		}
	}
	return false
}

func TestDiffCopied(t *testing.T) {
	prev := &DisplayList{}
	for i := range 30 {
		prev.Fill(R(0, float32(i*20), 100, 18), White, Corners{})
	}
	next := &DisplayList{}
	next.AppendFrom(prev, 0, 10)
	next.Fill(R(0, 200, 100, 18), Black, Corners{})
	next.AppendFrom(prev, 11, 30)
	got, ok := DiffDamage(prev, next, testView, nil)
	if !ok || len(got) != 1 || !Overlaps(got[0], R(10, 205, 5, 5)) || Overlaps(got[0], R(10, 100, 5, 5)) {
		t.Fatalf("damage %v (ok=%v), want only row 10", got, ok)
	}
	moved := &DisplayList{}
	moved.AppendFrom(prev, 1, 30)
	moved.AppendFrom(prev, 0, 1)
	if got, ok := DiffDamage(prev, moved, testView, nil); ok && len(got) == 0 {
		t.Fatal("reordered copies reported no damage")
	}
}
