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

func flatten(cmds []Cmd) []drawn {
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
		at := PaintedBounds(&c)
		if len(open) > 0 {
			at = cmds[open[0]].Rect
		}
		out = append(out, drawn{sig: fmt.Sprint(c, layerChain(cmds, open)), at: at})
	}
	return out
}

func layerChain(cmds []Cmd, open []int) []Cmd {
	var chain []Cmd
	for _, b := range open {
		depth := 0
		for j := b; j < len(cmds); j++ {
			switch cmds[j].Kind {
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

func randomList(r *rand.Rand, n int) []Cmd {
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
	return dl.Cmds
}

func mutate(r *rand.Rand, cmds []Cmd) []Cmd {
	out := slices.Clone(cmds)
	for range 1 + r.IntN(4) {
		if len(out) == 0 {
			break
		}
		i := r.IntN(len(out))
		switch r.IntN(5) {
		case 0:
			if !isLayerCmd(out[i].Kind) {
				out = slices.Delete(out, i, i+1)
			}
		case 1:
			extra := randomList(r, 1+r.IntN(3))
			out = slices.Insert(out, i, extra...)
		case 2:
			if !isLayerCmd(out[i].Kind) {
				out[i].Rect.X += float32(1 + r.IntN(30))
			}
		case 3:
			j := i + r.IntN(len(out)-i)
			if !hasLayerCmd(out[i:j]) {
				lr := R(float32(r.IntN(900)), float32(r.IntN(600)), 120, 90)
				out = slices.Insert(out, j, Cmd{Kind: CmdLayerEnd, Rect: lr, Frag: "f"})
				out = slices.Insert(out, i, Cmd{Kind: CmdLayerBegin, Rect: lr})
			}
		case 4:
			if out[i].Kind == CmdLayerEnd {
				out[i].Uniforms = map[string]float32{"u_fade": r.Float32()}
			}
		}
	}
	return out
}

func TestDiffCovers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	partial := 0
	for n := range 400 {
		prev := randomList(r, 30)
		next := mutate(r, prev)
		got, ok := DiffDamage(&DisplayList{Cmds: prev}, &DisplayList{Cmds: next}, testView, nil)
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
	if partial < 200 {
		t.Fatalf("only %d of 400 changes were partial frames", partial)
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

func hasLayerCmd(cmds []Cmd) bool {
	for i := range cmds {
		if isLayerCmd(cmds[i].Kind) {
			return true
		}
	}
	return false
}
