//go:build !darwin && !linux

package terminal

import (
	"github.com/nullentropy/caution/internal/terminal/platform"

	"github.com/nullentropy/caution/wire"
)

func notify(string, string) {}

func setBadge(string) {}

func systemDark() bool { return false }

func watchSystem(func()) {}

func fileDialog(_ platform.Window, _ wire.ClientRequest, reply func(any, string)) {
	reply(nil, wire.ReplyUnsupported)
}
