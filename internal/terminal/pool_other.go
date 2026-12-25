//go:build !darwin

package terminal

func drainPool(fn func()) { fn() }
