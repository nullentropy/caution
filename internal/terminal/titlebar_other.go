//go:build !darwin

package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

func applyCustomTitlebar(*glfw.Window, string, int, int) {}

func watchFullscreen(*glfw.Window, func(on bool)) {}

func setFullscreen(win *glfw.Window, on bool, w, h int, report func(bool)) {
	monitorFullscreen(win, on, w, h, report)
}
