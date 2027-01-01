package terminal

import (
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/d3d11"
	"github.com/nullentropy/caution/internal/terminal/platform"
)

func OpenDevice(win platform.Window) (gpu.Device, error) {
	return d3d11.New(win.Native().Window)
}
