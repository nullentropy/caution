//go:build !darwin

package terminal

import (
	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/nullentropy/caution/internal/terminal/proto"
)

const canHideToStatus = false

func installStatus(_ *proto.StatusSpec, _ func(id int)) {}

func appBackground() {}

func hideWindow(_ *glfw.Window) {}

func showWindow(_ *glfw.Window) {}

func quitting() bool { return false }

func markQuitting() {}
