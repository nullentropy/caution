package caution

import (
	"math"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

const (
	minZoom      = 0.25
	maxZoom      = 4
	minTextScale = 0.25
	maxTextScale = 4
)

func clampScale(f, lo, hi float64) float64 {
	if math.IsNaN(f) {
		return 1
	}
	return min(max(f, lo), hi)
}

func or1(f float64) float64 {
	if f == 0 {
		return 1
	}
	return f
}

func (s *Session) SetZoom(f float64) {
	f = clampScale(f, minZoom, maxZoom)
	if f == s.Zoom() {
		return
	}
	s.zoom = f
	if s.mounted && s.clientHas(wire.CapZoom, "SetZoom") {
		s.ops = append(s.ops, zoomOp{Op: wire.OpZoom, Zoom: f})
	}
}

func (s *Session) Zoom() float64 { return or1(s.zoom) }

func (s *Session) SetTextScale(ui, mono float64) {
	ui, mono = clampScale(ui, minTextScale, maxTextScale), clampScale(mono, minTextScale, maxTextScale)
	if have, haveMono := s.TextScale(); ui == have && mono == haveMono {
		return
	}
	s.textUI, s.textMono = ui, mono
	if s.mounted && s.clientHas(wire.CapTextScale, "SetTextScale") {
		s.ops = append(s.ops, textScaleOp{Op: wire.OpTextScale, Scale: [2]float64{ui, mono}})
	}
}

func (s *Session) TextScale() (ui, mono float64) { return or1(s.textUI), or1(s.textMono) }

func (s *Session) textSize(size float64, mono bool) float64 {
	ui, m := s.TextScale()
	if mono {
		return size * ui * m
	}
	return size * ui
}

func (s *Session) clientHas(c, what string) bool {
	if s.caps.has(c) {
		return true
	}
	if !s.warnedNamed[c] {
		if s.warnedNamed == nil {
			s.warnedNamed = map[string]bool{}
		}
		s.warnedNamed[c] = true
		clog.L.Warn().Msgf("caution: session %d: this client lacks the %s capability, so %s does nothing there", s.sid, c, what)
	}
	return false
}
