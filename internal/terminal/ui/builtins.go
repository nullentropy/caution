package ui

import "github.com/nullentropy/caution/internal/terminal/gfx"

func BuiltinLayers() []gfx.ShaderRef {
	return []gfx.ShaderRef{{Frag: fadeFrag, Uniforms: disabledFade}}
}
