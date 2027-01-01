package gfx

import (
	"reflect"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gpu"
)

var testView = R(0, 0, 1000, 700)

func rectsEqual(a, b []Rect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPlanQuad(t *testing.T) {
	dl := &DisplayList{}
	dl.Fill(R(0, 0, 1000, 700), White, Corners{})
	dl.ShaderQuad(R(100, 100, 200, 150), "f", nil, true)
	dl.ShaderQuad(R(600, 50, 50, 50), "f", nil, false)

	p := PlanDamage(dl, testView)
	want := []Rect{R(100, 100, 200, 150)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}
	if len(p.Layers) != 0 {
		t.Fatalf("layers = %v, want none", p.Layers)
	}
}

func TestPlanStatic(t *testing.T) {
	dl := &DisplayList{}
	dl.Fill(R(0, 0, 100, 100), White, Corners{})
	dl.BeginLayer(R(10, 10, 50, 50))
	dl.Text("hello", 12, 12, Font{}, White)
	dl.EndLayer("f", nil, false)

	p := PlanDamage(dl, testView)
	if len(p.Rects) != 0 {
		t.Fatalf("rects = %v, want none", p.Rects)
	}
	span := p.Layers[1]
	if span.End != 3 || len(span.Animated) != 0 {
		t.Fatalf("layer span = %+v, want End 3 with nothing animated", span)
	}
}

func TestPlanPromotes(t *testing.T) {
	dl := &DisplayList{}
	dl.BeginLayer(R(0, 0, 400, 400))
	dl.BeginLayer(R(50, 50, 100, 100))
	dl.ShaderQuad(R(60, 60, 20, 20), "f", nil, true)
	dl.EndLayer("f", nil, false)
	dl.EndLayer("f", nil, false)

	p := PlanDamage(dl, testView)
	want := []Rect{R(0, 0, 400, 400)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}
	if !rectsEqual(p.Layers[0].Animated, []Rect{R(50, 50, 100, 100)}) {
		t.Fatalf("outer layer animates %v, want the inner layer's rect", p.Layers[0].Animated)
	}
	if !rectsEqual(p.Layers[1].Animated, []Rect{R(60, 60, 20, 20)}) {
		t.Fatalf("inner layer animates %v, want the quad's rect", p.Layers[1].Animated)
	}
	if p.Layers[0].Parent != -1 || p.Layers[1].Parent != 0 {
		t.Fatalf("parents = %d, %d; want -1, 0", p.Layers[0].Parent, p.Layers[1].Parent)
	}
	if p.Layers[0].End != 4 || p.Layers[1].End != 3 {
		t.Fatalf("spans = %v, want 0->4, 1->3", p.Layers)
	}
}

func TestPlanComposite(t *testing.T) {
	dl := &DisplayList{}
	dl.BeginLayer(R(0, 0, 1000, 700))
	dl.Text("static", 10, 10, Font{}, White)
	dl.EndLayer("crt", nil, true)

	p := PlanDamage(dl, testView)
	want := []Rect{R(0, 0, 1000, 700)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}
	if len(p.Layers[0].Animated) != 0 {
		t.Fatalf("layer animates %v, want nothing", p.Layers[0].Animated)
	}
}

func TestPlanNestedComposite(t *testing.T) {
	dl := &DisplayList{}
	dl.BeginLayer(R(0, 0, 500, 500))
	dl.BeginLayer(R(10, 10, 50, 50))
	dl.Text("x", 12, 12, Font{}, White)
	dl.EndLayer("spin", nil, true)
	dl.EndLayer("f", nil, false)

	p := PlanDamage(dl, testView)
	want := []Rect{R(0, 0, 500, 500)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}
	if !rectsEqual(p.Layers[0].Animated, []Rect{R(10, 10, 50, 50)}) {
		t.Fatalf("outer layer animates %v, want the inner layer's rect", p.Layers[0].Animated)
	}
	if len(p.Layers[1].Animated) != 0 {
		t.Fatalf("inner layer animates %v, want nothing", p.Layers[1].Animated)
	}
}

func TestPlanMerge(t *testing.T) {
	dl := &DisplayList{}
	dl.ShaderQuad(R(0, 0, 100, 100), "f", nil, true)
	dl.ShaderQuad(R(50, 50, 100, 100), "f", nil, true)
	dl.ShaderQuad(R(500, 500, 40, 40), "f", nil, true)

	p := PlanDamage(dl, testView)
	want := []Rect{R(0, 0, 150, 150), R(500, 500, 40, 40)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}
}

func TestPlanClamp(t *testing.T) {
	dl := &DisplayList{}
	dl.ShaderQuad(R(950, 650, 200, 200), "f", nil, true)
	p := PlanDamage(dl, testView)
	want := []Rect{R(950, 650, 50, 50)}
	if !rectsEqual(p.Rects, want) {
		t.Fatalf("rects = %v, want %v", p.Rects, want)
	}

	dl = &DisplayList{}
	for i := range maxDamageRects + 1 {
		dl.ShaderQuad(R(float32(i*70), float32(i*50), 10, 10), "f", nil, true)
	}
	p = PlanDamage(dl, testView)
	if len(p.Rects) > maxDamageRects {
		t.Fatalf("capped rects = %v, want at most %d", p.Rects, maxDamageRects)
	}
	for i := range maxDamageRects + 1 {
		if !coveredBy(R(float32(i*70), float32(i*50), 10, 10), p.Rects) {
			t.Fatalf("quad %d is not in %v", i, p.Rects)
		}
	}
}

func coveredBy(r Rect, rs []Rect) bool {
	for _, o := range rs {
		if within(r, o) {
			return true
		}
	}
	return false
}

func TestPaintedBounds(t *testing.T) {
	dl := &DisplayList{}
	dl.AddStroke(Cmd{Kind: CmdShadow, Rect: R(100, 100, 50, 50), Clip: NoClip}, Stroke{Blur: 10})
	b := PaintedBounds(dl, &dl.Cmds[0])
	if b.X > 100-26 || b.Y > 100-26 || b.X+b.W < 176 || b.Y+b.H < 176 {
		t.Fatalf("shadow bounds %v don't cover the inflated quad", b)
	}

	rc := &Cmd{Kind: CmdRect, Rect: R(10, 10, 20, 20), Clip: NoClip}
	b = PaintedBounds(dl, rc)
	if b.X > 9 || b.X+b.W < 31 {
		t.Fatalf("rect bounds %v miss the AA margin", b)
	}

	tx := &Cmd{Kind: CmdText, Clip: R(50, 50, 100, 20)}
	if !Overlaps(PaintedBounds(dl, tx), R(140, 60, 5, 5)) {
		t.Fatal("clipped text must intersect damage inside its clip")
	}
	if Overlaps(PaintedBounds(dl, tx), R(400, 400, 5, 5)) {
		t.Fatal("clipped text must not intersect damage far outside its clip")
	}
	free := &Cmd{Kind: CmdText, Clip: NoClip}
	if !Overlaps(PaintedBounds(dl, free), R(400, 400, 5, 5)) {
		t.Fatal("unclipped text must conservatively intersect everything")
	}

	clipped := &Cmd{Kind: CmdRect, Rect: R(0, 0, 900, 900), Clip: R(200, 200, 50, 50)}
	if Overlaps(PaintedBounds(dl, clipped), R(600, 600, 10, 10)) {
		t.Fatal("clip must bound a huge rect's painted extent")
	}

	sq := &Cmd{Kind: CmdShaderQuad, Rect: R(100, 100, 50, 50)}
	if !Overlaps(PaintedBounds(dl, sq), R(120, 120, 5, 5)) {
		t.Fatal("shader quad must intersect damage inside its rect despite zero Clip")
	}
}

func TestCmdEqual(t *testing.T) {
	cmd := Cmd{Rect: R(1, 2, 3, 4), Radii: Corners{1, 2, 3, 4}, Clip: R(0, 0, 9, 9), Color: RGBA(0.1, 0.2, 0.3, 1)}
	sides := []any{
		&TextRun{X: 5, Y: 6, Text: "hi", Font: NewFont(12, FontOpts{})},
		&ImageRef{Src: "a.png", Fit: "cover"},
		&ShaderRef{Frag: "f", UV: [4]float32{0, 0, 1, 1}, FPS: 1, Uniforms: map[string]float32{"u": 1}},
		&Stroke{Border: RGBA(0.4, 0.5, 0.6, 1), Width: 1, Blur: 2},
	}
	add := func(dl *DisplayList, c Cmd, side any) {
		switch v := side.(type) {
		case *TextRun:
			dl.AddText(c, *v)
		case *ImageRef:
			dl.AddImage(c, *v)
		case *ShaderRef:
			c.Kind = CmdShaderQuad
			dl.AddShader(c, *v)
		case *Stroke:
			c.Kind = CmdRect
			dl.AddStroke(c, *v)
		}
	}
	for _, side := range sides {
		base := &DisplayList{}
		add(base, cmd, side)
		if !CmdEqual(base, &base.Cmds[0], base, &base.Cmds[0]) {
			t.Fatalf("%T: a command must equal itself", side)
		}
		fields := []reflect.Value{reflect.ValueOf(&cmd).Elem(), reflect.ValueOf(side).Elem()}
		for fi, fv := range fields {
			for i := 0; i < fv.NumField(); i++ {
				name := fv.Type().Field(i).Name
				if fi == 0 && (name == "Kind" || name == "Ext") {
					continue
				}
				saved := reflect.New(fv.Field(i).Type()).Elem()
				saved.Set(fv.Field(i))
				if !perturb(fv.Field(i)) {
					t.Fatalf("field %s: the test cannot mutate this kind", name)
				}
				other := &DisplayList{}
				add(other, cmd, side)
				fv.Field(i).Set(saved)
				if CmdEqual(base, &base.Cmds[0], other, &other.Cmds[0]) {
					t.Fatalf("%T: CmdEqual ignores field %s", side, name)
				}
			}
		}
	}
}

func perturb(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Float32:
		v.SetFloat(v.Float() + 1)
		return true
	case reflect.Uint8, reflect.Uint32, reflect.Uint:
		v.SetUint(v.Uint() + 1)
		return true
	case reflect.Int:
		v.SetInt(v.Int() + 1)
		return true
	case reflect.String:
		v.SetString(v.String() + "x")
		return true
	case reflect.Bool:
		v.SetBool(!v.Bool())
		return true
	case reflect.Map:
		v.Set(reflect.ValueOf(map[string]float32{"u": 2}))
		return true
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		return true
	case reflect.Interface:
		if s := reflect.ValueOf(&liveStub{}); s.Type().Implements(v.Type()) {
			v.Set(s)
			return true
		}
	case reflect.Struct:
		for _, field := range v.Fields() {
			if perturb(field) {
				return true
			}
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if perturb(v.Index(i)) {
				return true
			}
		}
	}
	return false
}

type liveStub struct{ n int }

func (*liveStub) Frame(gpu.Device) (gpu.Texture, int, int) { return nil, 0, 0 }

func TestDiffClean(t *testing.T) {
	build := func() *DisplayList {
		dl := &DisplayList{}
		dl.Fill(R(0, 0, 1000, 700), White, Corners{})
		dl.Text("hello", 10, 10, Font{}, White)
		return dl
	}
	got, ok := DiffDamage(build(), build(), testView, nil)
	if !ok {
		t.Fatal("identical lists must be diffable")
	}
	if len(got) != 0 {
		t.Fatalf("rects = %v, want none", got)
	}
}

func TestDiffChange(t *testing.T) {
	build := func(y float32) *DisplayList {
		dl := &DisplayList{}
		dl.Fill(R(0, 0, 1000, 700), White, Corners{})
		dl.Fill(R(100, y, 40, 20), White, Corners{})
		dl.Fill(R(500, 500, 40, 20), White, Corners{})
		return dl
	}
	got, ok := DiffDamage(build(200), build(300), testView, nil)
	if !ok {
		t.Fatal("want a partial frame")
	}
	want := []Rect{R(99, 199, 42, 22), R(99, 299, 42, 22)}
	if !rectsEqual(got, want) {
		t.Fatalf("rects = %v, want %v", got, want)
	}
}

func TestDiffAnimated(t *testing.T) {
	build := func() *DisplayList {
		dl := &DisplayList{}
		dl.ShaderQuad(R(10, 10, 30, 30), "f", nil, true)
		return dl
	}
	got, ok := DiffDamage(build(), build(), testView, []Rect{R(10, 10, 30, 30)})
	if !ok || !rectsEqual(got, []Rect{R(10, 10, 30, 30)}) {
		t.Fatalf("rects = %v (ok=%v), want the animated rect", got, ok)
	}
}

func TestDiffPromotes(t *testing.T) {
	build := func(x float32) *DisplayList {
		dl := &DisplayList{}
		dl.BeginLayer(R(100, 100, 200, 200))
		dl.BeginLayer(R(120, 120, 60, 60))
		dl.Fill(R(x, 130, 10, 10), White, Corners{})
		dl.EndLayer("f", nil, false)
		dl.EndLayer("g", nil, false)
		return dl
	}
	got, ok := DiffDamage(build(130), build(140), testView, nil)
	if !ok {
		t.Fatal("want a partial frame")
	}
	if !rectsEqual(got, []Rect{R(100, 100, 200, 200)}) {
		t.Fatalf("rects = %v, want the outer layer rect", got)
	}
}

func TestDiffInsert(t *testing.T) {
	prev := &DisplayList{}
	prev.Fill(R(0, 0, 1000, 700), White, Corners{})
	prev.Fill(R(600, 600, 10, 10), White, Corners{})
	next := &DisplayList{}
	next.Fill(R(0, 0, 1000, 700), White, Corners{})
	next.Fill(R(300, 300, 20, 20), White, Corners{})
	next.Fill(R(600, 600, 10, 10), White, Corners{})

	got, ok := DiffDamage(prev, next, testView, nil)
	if !ok {
		t.Fatal("want a partial frame")
	}
	if !rectsEqual(got, []Rect{R(299, 299, 22, 22)}) {
		t.Fatalf("rects = %v, want just the inserted rect", got)
	}
}

func TestDiffNewLayer(t *testing.T) {
	prev := &DisplayList{}
	prev.Fill(R(0, 0, 100, 100), White, Corners{})
	next := &DisplayList{}
	next.BeginLayer(R(0, 0, 100, 100))
	next.Fill(R(0, 0, 100, 100), White, Corners{})
	next.EndLayer("f", nil, false)

	got, ok := DiffDamage(prev, next, testView, nil)
	if !ok || !coveredBy(R(0, 0, 100, 100), got) {
		t.Fatalf("rects = %v (ok=%v), want a partial frame over the layer", got, ok)
	}
}

func TestDiffWholeScreen(t *testing.T) {
	prev := &DisplayList{}
	next := &DisplayList{}
	for i := range 20 {
		prev.Fill(R(0, float32(i)*35, 1000, 35), RGBA(0, 0, 0, 1), Corners{})
		next.Fill(R(0, float32(i)*35, 1000, 35), RGBA(1, 1, 1, 1), Corners{})
	}
	if got, ok := DiffDamage(prev, next, testView, nil); ok {
		t.Fatalf("rects = %v, want the full frame: a theme change is not damage", got)
	}
}

func TestDiffNoRetained(t *testing.T) {
	if _, ok := DiffDamage(nil, &DisplayList{}, testView, nil); ok {
		t.Fatal("no retained list means no partial frame")
	}
}

func TestPlanEvery(t *testing.T) {
	quad := func(dl *DisplayList, r Rect, fps float32) {
		dl.ClockedShaderQuad(r, "f", nil, true, fps, nil)
	}
	cases := []struct {
		name  string
		build func(dl *DisplayList)
		want  float32
	}{
		{"none", func(dl *DisplayList) {}, 0},
		{"one capped", func(dl *DisplayList) { quad(dl, R(0, 0, 10, 10), 20) }, 1.0 / 20},
		{"fastest wins", func(dl *DisplayList) {
			quad(dl, R(0, 0, 10, 10), 20)
			quad(dl, R(50, 0, 10, 10), 30)
		}, 1.0 / 30},
		{"uncapped", func(dl *DisplayList) {
			quad(dl, R(0, 0, 10, 10), 20)
			quad(dl, R(50, 0, 10, 10), 0)
		}, 0},
		{"offscreen uncapped", func(dl *DisplayList) {
			quad(dl, R(0, 0, 10, 10), 20)
			quad(dl, R(2000, 0, 10, 10), 0)
		}, 1.0 / 20},
		{"capped layer", func(dl *DisplayList) {
			dl.BeginLayer(R(0, 0, 10, 10))
			dl.EndLayerAt("f", nil, true, 15)
		}, 1.0 / 15},
	}
	for _, c := range cases {
		dl := &DisplayList{}
		c.build(dl)
		if got := PlanDamage(dl, testView).Every; got != c.want {
			t.Errorf("%s: Every = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBackdropDamage(t *testing.T) {
	frame := func(s string) *DisplayList {
		dl := &DisplayList{}
		dl.Fill(R(0, 0, 1000, 700), White, Corners{})
		dl.AddText(Cmd{Rect: R(100, 100, 20, 10), Clip: NoClip}, TextRun{X: 100, Y: 100, Text: s})
		dl.Backdrop(R(50, 50, 300, 200), CornerRadius(12), 10, 1)
		return dl
	}
	prev, next := frame("a"), frame("b")
	var plan DamagePlan
	plan.Plan(next, testView)
	d := Compare(prev, next, testView, &plan)
	if !d.Partial || len(d.Rects) != 1 {
		t.Fatalf("diff = %+v, want one partial rect", d)
	}
	if u := Union(d.Rects[0], R(49, 49, 302, 202)); u != d.Rects[0] {
		t.Fatalf("damage %v under a backdrop doesn't cover the backdrop", d.Rects[0])
	}
}
