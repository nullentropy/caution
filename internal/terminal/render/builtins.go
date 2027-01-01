package render

import "github.com/nullentropy/caution/internal/terminal/gfx"

type ShaderPair struct{ Vert, Frag string }

func BuiltinShaders(layers ...gfx.ShaderRef) []ShaderPair {
	out := []ShaderPair{
		{vertSrc, fragSrc},
		{quadVertSrc, wrapUserFrag(passthroughFrag, nil, nil, true, false)},
		{quadVertSrc, wrapUserFrag(blurFrag, nil, nil, true, false)},
		{quadVertSrc, wrapUserFrag(halveFrag, nil, nil, true, false)},
	}
	for _, l := range layers {
		out = append(out, ShaderPair{quadVertSrc, wrapUserFrag(l.Frag, uniformNames(l.Uniforms), nil, true, l.Blur > 0)})
	}
	return out
}
