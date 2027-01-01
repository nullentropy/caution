package terminal

import (
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/vulkan"
	"github.com/nullentropy/caution/internal/terminal/platform"
)

func OpenDevice(win platform.Window) (gpu.Device, error) {
	n := win.Native()
	return vulkan.NewWayland(n.Display, n.View)
}
