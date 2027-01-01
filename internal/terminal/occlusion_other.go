//go:build !darwin

package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

func watchOcclusion(*glfw.Window, func(visible bool)) bool { return true }
