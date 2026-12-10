package terminal

import (
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func TestAltTap(t *testing.T) {
	var a altTap
	a.key(glfw.KeyLeftAlt, glfw.Press, glfw.ModAlt)
	if !a.key(glfw.KeyLeftAlt, glfw.Release, 0) {
		t.Fatal("alt alone must toggle")
	}
	a.key(glfw.KeyRightAlt, glfw.Press, 0)
	a.key(glfw.KeyRightAlt, glfw.Repeat, glfw.ModAlt)
	if !a.key(glfw.KeyRightAlt, glfw.Release, glfw.ModAlt) {
		t.Fatal("held alt alone must toggle")
	}
}

func TestAltChord(t *testing.T) {
	var a altTap
	a.key(glfw.KeyLeftAlt, glfw.Press, glfw.ModAlt)
	a.key(glfw.KeyK, glfw.Press, glfw.ModAlt)
	a.key(glfw.KeyK, glfw.Release, glfw.ModAlt)
	if a.key(glfw.KeyLeftAlt, glfw.Release, glfw.ModAlt) {
		t.Fatal("alt+k must not toggle")
	}
	a.key(glfw.KeyLeftAlt, glfw.Press, glfw.ModAlt|glfw.ModControl)
	if a.key(glfw.KeyLeftAlt, glfw.Release, glfw.ModControl) {
		t.Fatal("ctrl+alt must not toggle")
	}
	a.key(glfw.KeyLeftAlt, glfw.Press, glfw.ModAlt)
	a.cancel()
	if a.key(glfw.KeyLeftAlt, glfw.Release, 0) {
		t.Fatal("alt+click must not toggle")
	}
	if a.key(glfw.KeyLeftAlt, glfw.Release, 0) {
		t.Fatal("a stray release must not toggle")
	}
}
