package ui

import (
	"math"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func paintIcon(dl *gfx.DisplayList, name string, b gfx.Rect, c gfx.Color) {
	switch name {
	case "trash":
		paintTrash(dl, b, c)
	}
}

func paintTrash(dl *gfx.DisplayList, b gfx.Rect, c gfx.Color) {
	const w, h = 12, 14
	x := float32(math.Floor(float64(b.X + (b.W-w)/2)))
	y := float32(math.Floor(float64(b.Y + (b.H-h)/2)))
	none := gfx.Corners{}
	dl.Fill(gfx.R(x+4, y, 4, 1), c, none)
	dl.Fill(gfx.R(x+4, y, 1, 2), c, none)
	dl.Fill(gfx.R(x+7, y, 1, 2), c, none)
	dl.Fill(gfx.R(x, y+2, w, 2), c, gfx.CornerRadius(1))
	dl.Fill(gfx.R(x+1, y+5, 1.5, 9), c, none)
	dl.Fill(gfx.R(x+9.5, y+5, 1.5, 9), c, none)
	dl.Fill(gfx.R(x+1, y+12.5, 10, 1.5), c, gfx.Corners{BL: 1, BR: 1})
	dl.Fill(gfx.R(x+4, y+6, 1, 5), c, none)
	dl.Fill(gfx.R(x+7, y+6, 1, 5), c, none)
}
