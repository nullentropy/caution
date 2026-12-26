//go:build !darwin

package terminal

import "github.com/go-gl/glfw/v3.3/glfw"

func captureKeys(*glfw.Window, bool) {}

func beep() {}
