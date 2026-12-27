package gfx

import "testing"

func covered(rects []Rect, x, y float32) bool {
	for _, r := range rects {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return true
		}
	}
	return false
}

func TestShapeRects(t *testing.T) {
	dl := &DisplayList{Cmds: []Cmd{
		{Kind: CmdShadow, Rect: R(0, 0, 200, 200), Clip: NoClip, Color: Hex("#000")},
		{Kind: CmdRect, Rect: R(0, 0, 100, 100), Clip: NoClip, Radii: CornerRadius(50), Color: Hex("#fff")},
		{Kind: CmdRect, Rect: R(120, 0, 40, 40), Clip: NoClip},
		{Kind: CmdText, Rect: R(150, 150, 40, 40), Clip: R(150, 150, 20, 20)},
	}}
	got := dl.ShapeRects(200, 200, 1)
	for _, c := range []struct {
		x, y float32
		in   bool
	}{
		{50, 50, true},
		{50, 1, true},
		{4, 4, false},
		{96, 96, false},
		{130, 20, false},
		{180, 180, false},
		{155, 155, true},
		{175, 175, false},
	} {
		if covered(got, c.x, c.y) != c.in {
			t.Errorf("(%v,%v) covered = %v, want %v", c.x, c.y, !c.in, c.in)
		}
	}
}
