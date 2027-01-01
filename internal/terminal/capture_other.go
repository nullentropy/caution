//go:build !darwin

package terminal

import "github.com/nullentropy/caution/internal/terminal/platform"

func captureKeys(platform.Window, bool) {}

func beep() {}
