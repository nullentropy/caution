package render

import (
	"math"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/wire"
)

type pxBox struct{ x0, y0, x1, y1 int32 }

func (b pxBox) empty() bool { return b.x1 <= b.x0 || b.y1 <= b.y0 }

func (b pxBox) intersect(o pxBox) pxBox {
	return pxBox{max(b.x0, o.x0), max(b.y0, o.y0), min(b.x1, o.x1), min(b.y1, o.y1)}
}

func (b pxBox) union(o pxBox) pxBox {
	if b.empty() {
		return o
	}
	return pxBox{min(b.x0, o.x0), min(b.y0, o.y0), max(b.x1, o.x1), max(b.y1, o.y1)}
}

func boxOf(r gfx.Rect, originX, originY, sx, sy float32) pxBox {
	return pxBox{
		int32(math.Floor(float64((r.X - originX) * sx))), int32(math.Floor(float64((r.Y - originY) * sy))),
		int32(math.Ceil(float64((r.X + r.W - originX) * sx))), int32(math.Ceil(float64((r.Y + r.H - originY) * sy))),
	}
}

func opaqueSquare(dl *gfx.DisplayList, c *gfx.Cmd) bool {
	if c.Kind != gfx.CmdRect || c.Color.A < 1 || c.ClipR != 0 ||
		c.Rect.W <= 0 || c.Rect.H <= 0 || c.Clip.W <= 0 || c.Clip.H <= 0 {
		return false
	}
	if c.Crisp {
		return true
	}
	if c.Radii != (gfx.Corners{}) {
		return false
	}
	st := dl.StrokeOf(c)
	return st.Width <= 0 || st.Border == c.Color
}

func coversBox(c *gfx.Cmd, b pxBox, sx, sy float32) bool {
	cx0, cx1 := (float32(b.x0)+0.5)/sx, (float32(b.x1)-0.5)/sx
	cy0, cy1 := (float32(b.y0)+0.5)/sy, (float32(b.y1)-0.5)/sy
	inside := func(r gfx.Rect) bool {
		return cx0-r.X >= 0.5 && r.X+r.W-cx1 >= 0.5 && cy0-r.Y >= 0.5 && r.Y+r.H-cy1 >= 0.5
	}
	if !inside(c.Clip) {
		return false
	}
	if c.Crisp {
		r := c.Rect
		return r.X*sx <= float32(b.x0) && (r.X+r.W)*sx >= float32(b.x1) &&
			r.Y*sy <= float32(b.y0) && (r.Y+r.H)*sy >= float32(b.y1)
	}
	return inside(c.Rect)
}

func coverOf(dl *gfx.DisplayList, layers map[int]gfx.LayerSpan, region *gfx.Rect, box pxBox, sx, sy float32, bg gfx.Color) (int, gfx.Color) {
	from, clear := 0, bg
	var under pxBox
	cmds := dl.Cmds
	for i := 0; i < len(cmds); i++ {
		c := &cmds[i]
		var bounds gfx.Rect
		switch c.Kind {
		case gfx.CmdLayerBegin:
			span, ok := layers[i]
			if !ok {
				continue
			}
			i = span.End
			if region != nil && !gfx.Overlaps(c.Rect, *region) {
				continue
			}
			bounds = gfx.Union(c.Rect, cmds[span.End].Rect)
		case gfx.CmdLayerEnd:
			continue
		default:
			bounds = gfx.PaintedBounds(dl, c)
			if region != nil && !gfx.Overlaps(bounds, *region) {
				continue
			}
			if opaqueSquare(dl, c) && (coversBox(c, box, sx, sy) || c.Color == bg && (under.empty() || coversBox(c, under, sx, sy))) {
				from, clear = i+1, c.Color
			}
		}
		if b := boxOf(bounds, 0, 0, sx, sy).intersect(box); !b.empty() {
			under = under.union(b)
		}
	}
	return from, clear
}

func (r *Renderer) prepareCovered(cmd *gfx.Cmd) {
	switch cmd.Kind {
	case gfx.CmdShaderQuad:
		sh := r.retained.ShaderOf(cmd)
		st := r.shaders[sh.Data]
		if r.program(sh, st, false, false) == nil {
			return
		}
		if sh.Data != nil && len(sh.Data.Arrays) > 0 && (st == nil || st.tex == nil) {
			return
		}
		if sh.Clock != nil {
			sh.Clock.Advance(r.time, sh.Uniforms[wire.URate], sh.Uniforms[wire.URateEase])
		}
	case gfx.CmdLayerEnd:
		sh := r.retained.ShaderOf(cmd)
		if r.program(sh, r.shaders[sh.Data], true, sh.Blur > 0) == nil {
			r.userProgram(passthroughFrag, nil, nil, true, false)
		}
	case gfx.CmdImage:
		if cmd.Rect.W <= 0 || cmd.Rect.H <= 0 || cmd.Clip.W <= 0 || cmd.Clip.H <= 0 {
			return
		}
		if im := r.retained.ImageOf(cmd); im.Live == nil {
			r.Images.get(im.Src, false)
		}
	}
}
