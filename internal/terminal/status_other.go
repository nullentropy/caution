//go:build !darwin

package terminal

import (
	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/internal/terminal/proto"
)

const canHideToStatus = false

func installStatus(_ *proto.StatusSpec, _ func(id int)) {}

func hideWindow(platform.Window) {}

func showWindow(platform.Window) {}

func quitting() bool { return false }

func markQuitting() {}
