package ui

import (
	"slices"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

type ImageView struct {
	Core
	Src    string
	Fit    gfx.Fit
	Radius gfx.Corners
	Alt    string

	shown   string
	waiting []string
}

func NewImageView() *ImageView { v := &ImageView{Fit: gfx.FitContain}; v.self = v; return v }

// keep drawing the last decoded frame until the next one is ready
func (v *ImageView) PaintSelf(dl *gfx.DisplayList) {
	src := v.Src
	if src != "" && v.shown != "" && src != v.shown && v.UI != nil && v.UI.ImageReady != nil {
		if n := len(v.waiting); n == 0 || v.waiting[n-1] != src {
			v.waiting = append(v.waiting, src)
			if len(v.waiting) > maxWaitingFrames {
				v.waiting = v.waiting[1:]
			}
		}
		src = v.shown
		for i := len(v.waiting) - 1; i >= 0; i-- {
			if v.UI.ImageReady(v.waiting[i]) {
				src = v.waiting[i]
				v.waiting = slices.Clone(v.waiting[i+1:])
				break
			}
		}
	} else {
		v.waiting = nil
	}
	v.shown = src
	if len(v.waiting) > 0 && v.UI != nil {
		if v.UI.imageWaiters == nil {
			v.UI.imageWaiters = map[*ImageView]struct{}{}
		}
		v.UI.imageWaiters[v] = struct{}{}
	}
	if src != "" {
		dl.Image(v.Bounds, src, v.Fit, v.Radius)
	}
}

const maxWaitingFrames = 8
