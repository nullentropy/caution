package ui

import (
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/wire"
)

type ShaderPane struct {
	Core
	Frag     string
	Uniforms map[string]float32
	Animate  bool
	clock    gfx.Clock
	clockSet bool
	data     gfx.ShaderData
}

func NewShaderPane() *ShaderPane { s := &ShaderPane{}; s.self = s; return s }

func (s *ShaderPane) SetUniform(name string, v float32) {
	old, had := s.Uniforms[name]
	if had && old == v {
		return
	}
	if s.Uniforms == nil {
		s.Uniforms = map[string]float32{}
	}
	s.Uniforms[name] = v
	s.data.Rev++
	if !had {
		s.data.Shape++
	}
}

func (s *ShaderPane) Clock() float64 { return s.clock.Value() }

func (s *ShaderPane) SetClock(seconds float64) {
	s.clock.Set(seconds)
	s.clockSet = true
	s.data.Rev++
}

func (s *ShaderPane) SetArray(name string, values []float32) { s.data.SetArray(name, values) }

func (s *ShaderPane) PaintSelf(dl *gfx.DisplayList) {
	if s.Frag == "" {
		return
	}
	sh := gfx.ShaderRef{Frag: s.Frag, Uniforms: s.Uniforms, FPS: s.Uniforms[wire.UFPS], Data: &s.data, Rev: s.data.Rev}
	if _, ok := s.Uniforms[wire.URate]; ok || s.clockSet {
		sh.Clock = &s.clock
	}
	dl.ShaderQuadOf(s.Bounds, sh, s.Animate)
}
