//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
void caution_capture_keys(void *nswindow, int on);
void caution_beep(void);
*/
import "C"

import "github.com/nullentropy/caution/internal/terminal/platform"

func captureKeys(win platform.Window, on bool) {
	C.caution_capture_keys(win.Native().Window, cbool(on))
}

func beep() { C.caution_beep() }
