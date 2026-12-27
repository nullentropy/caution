//go:build !darwin && !linux

package terminal

import (
	"image"

	"github.com/go-gl/glfw/v3.3/glfw"
)

func setShape(*glfw.Window, []image.Rectangle) {}

func trackShape(*glfw.Window, func(x, y int) bool) {}
