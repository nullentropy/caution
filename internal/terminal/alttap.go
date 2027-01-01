package terminal

import "github.com/nullentropy/caution/internal/terminal/platform"

type altTap struct{ armed bool }

func (a *altTap) key(key platform.Key, action platform.Action, mods platform.Mods) bool {
	alt := key == platform.KeyLeftAlt || key == platform.KeyRightAlt
	switch {
	case alt && action == platform.Press:
		a.armed = mods&(platform.ModShift|platform.ModCtrl|platform.ModSuper) == 0
	case alt && action == platform.Release:
		tap := a.armed
		a.armed = false
		return tap
	case !alt && action != platform.Release:
		a.armed = false
	}
	return false
}

func (a *altTap) cancel() { a.armed = false }
