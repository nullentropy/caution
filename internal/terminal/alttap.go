package terminal

import "github.com/go-gl/glfw/v3.3/glfw"

type altTap struct{ armed bool }

func (a *altTap) key(key glfw.Key, action glfw.Action, mods glfw.ModifierKey) bool {
	alt := key == glfw.KeyLeftAlt || key == glfw.KeyRightAlt
	switch {
	case alt && action == glfw.Press:
		a.armed = mods&(glfw.ModShift|glfw.ModControl|glfw.ModSuper) == 0
	case alt && action == glfw.Release:
		tap := a.armed
		a.armed = false
		return tap
	case !alt && action != glfw.Release:
		a.armed = false
	}
	return false
}

func (a *altTap) cancel() { a.armed = false }
