//go:build !linux

package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

func waylandPointer() {}

func compositorMove(*glfw.Window) bool { return false }

func surfaceMonitor(*glfw.Window) *glfw.Monitor { return nil }
