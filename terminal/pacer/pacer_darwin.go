//go:build darwin

// AppKit menu tracking holds the main thread in a modal run loop. glfw.WaitEvents
// never returns inside that loop and posted wakes are not delivered, but
// timers and blocks in kCFRunLoopCommonModes still run
package pacer

/*
#cgo LDFLAGS: -framework CoreFoundation
void caution_pacer_install(void);
void caution_pacer_arm(double interval);
void caution_pacer_idle(void);
void caution_pacer_kick(void);
*/
import "C"

import "time"

var fire func(nested bool)

//export cautionPacerFire
func cautionPacerFire(nested C.int) {
	if fire != nil {
		fire(nested != 0)
	}
}

func Install(fn func(nested bool)) {
	fire = fn
	C.caution_pacer_install()
}

func Arm(d time.Duration) { C.caution_pacer_arm(C.double(d.Seconds())) }

func Idle() { C.caution_pacer_idle() }

func Kick() { C.caution_pacer_kick() }
