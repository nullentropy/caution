//go:build !darwin

package terminal

func watchWindowServer(lost func()) {}
