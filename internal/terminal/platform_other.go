//go:build !darwin && !linux

package terminal

import (
	"github.com/go-gl/glfw/v3.3/glfw"

	"github.com/nullentropy/caution/wire"
)

func notify(string, string) {}

func setBadge(string) {}

func systemDark() bool { return false }

func watchSystem(func()) {}

func fileDialog(_ *glfw.Window, _ wire.ClientRequest, reply func(any, string)) {
	reply(nil, wire.ReplyUnsupported)
}
