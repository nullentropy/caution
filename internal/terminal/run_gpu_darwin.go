package terminal

import (
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/gpu/metal"
	"github.com/nullentropy/caution/internal/terminal/platform"
)

func OpenDevice(win platform.Window) (gpu.Device, error) {
	return metal.New(win.Native().View)
}
