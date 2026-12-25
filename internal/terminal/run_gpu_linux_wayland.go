//go:build linux && wayland

package terminal

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"

	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/vulkan"
)

func OpenDevice(win *glfw.Window) (gpu.Device, error) {
	return vulkan.NewWayland(unsafe.Pointer(glfw.GetWaylandDisplay()), unsafe.Pointer(win.GetWaylandWindow()))
}
