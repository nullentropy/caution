//go:build !darwin

package pacer

import "time"

func Install(func(nested bool)) {}
func Arm(time.Duration)         {}
func Idle()                     {}
func Kick()                     {}
