//go:build !darwin && !linux

package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

func canTranslucent() bool { return false }

func makeTranslucent(*glfw.Window, bool) {}
