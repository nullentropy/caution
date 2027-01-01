package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

// glfw gives a no-API x11 window a visual without alpha
func canTranslucent() bool { return glfw.GetPlatform() == glfw.PlatformWayland }

func makeTranslucent(win *glfw.Window, blur bool) {
	if blur {
		setBlurWayland(win)
	}
}
