package terminal

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/vulkan"
)

func OpenDevice(win *glfw.Window) (gpu.Device, error) {
	if glfw.GetPlatform() == glfw.PlatformWayland {
		return vulkan.NewWayland(unsafe.Pointer(glfw.GetWaylandDisplay()), unsafe.Pointer(win.GetWaylandWindow()))
	}
	return vulkan.NewXlib(unsafe.Pointer(glfw.GetX11Display()), uint64(win.GetX11Window()))
}
