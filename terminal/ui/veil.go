package ui

import (
	"slices"
	"time"

	"github.com/nullentropy/caution/terminal/gfx"
)

const veilOut = 150 * time.Millisecond

type Veil struct {
	Core
	OnDismiss func()
}

func NewVeil() *Veil { v := &Veil{}; v.self = v; return v }

func (v *Veil) PaintSelf(_ *gfx.DisplayList) {
	if v.UI != nil && !slices.Contains(v.UI.veils, v) {
		v.UI.veils = append(v.UI.veils, v)
	}
}

func (v *Veil) dismiss() {
	v.StartFadeOut(veilOut)
	if v.OnDismiss != nil {
		v.OnDismiss()
	}
}

func (u *UI) attached(w Widget) bool {
	for w != nil {
		if w == u.Root {
			return true
		}
		w = w.Base().Parent
	}
	return false
}

func (u *UI) input() bool {
	if u.OnInput != nil {
		u.OnInput()
	}
	if len(u.veils) == 0 {
		return false
	}
	u.veils = slices.DeleteFunc(u.veils, func(v *Veil) bool { return v.FadedOut() || !u.attached(v) })
	for _, v := range u.veils {
		if !v.fadeOut {
			v.dismiss()
		}
	}
	return len(u.veils) > 0
}
