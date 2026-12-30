package caution

import (
	"maps"
	"regexp"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type FX struct {
	Frag     string
	Animate  bool
	Uniforms map[string]float64
	Arrays   map[string][]float32
	Bleed    float64
	Blur     float64
}

func fxProps(fx FX) map[string]any {
	m := map[string]any{"frag": fx.Frag}
	if fx.Animate {
		m["animate"] = true
	}
	if len(fx.Uniforms) > 0 {
		m["uniforms"] = finiteUniforms(fx.Uniforms)
	}
	if fx.Bleed > 0 {
		m["bleed"] = fx.Bleed
	}
	if fx.Blur > 0 {
		m["blur"] = fx.Blur
	}
	return m
}

func (b *Base) Effect(fx FX) *Base {
	if len(fx.Arrays) > 0 {
		clog.WarnOnce("effect arrays", "caution: Effect ignores FX.Arrays, only a Shader node reads arrays")
	}
	p := fxProps(fx)
	if b.sess != nil {
		b.sess.warnEffectCap(p)
	}
	return b.set(wire.PropEffect, p)
}

var blurredCall = regexp.MustCompile(`\bblurred\s*\(`)

func (s *Session) warnEffectCap(v any) {
	p, _ := v.(map[string]any)
	if p == nil || s.caps.has(wire.CapEffect) || s.warnedNamed["effect filter"] {
		return
	}
	frag, _ := p["frag"].(string)
	if p["bleed"] == nil && p["blur"] == nil && !blurredCall.MatchString(frag) && !strings.Contains(frag, "u_fxBleed") {
		return
	}
	if s.warnedNamed == nil {
		s.warnedNamed = map[string]bool{}
	}
	s.warnedNamed["effect filter"] = true
	clog.L.Warn().Msgf("caution: session %d: this client lacks the %s capability, so an Effect with Bleed, Blur, blurred() or u_fxBleed draws unfiltered there", s.sid, wire.CapEffect)
}

func (b *Base) ClearEffect() *Base { return b.set(wire.PropEffect, nil) }
func (n *node[T]) Effect(fx FX) T  { n.base.Effect(fx); return n.typed }
func (n *node[T]) ClearEffect() T  { return n.put(wire.PropEffect, nil) }

func (b *Base) SetEffectUniforms(u map[string]float64) *Base {
	fx, _ := b.props.get(wire.PropEffect).(map[string]any)
	if fx == nil {
		clog.WarnOnce("effect uniforms without effect", "caution: SetEffectUniforms does nothing on a node without an Effect")
		return b
	}
	u = finiteUniforms(u)
	merged := map[string]float64{}
	if have, ok := fx["uniforms"].(map[string]float64); ok {
		maps.Copy(merged, have)
	}
	maps.Copy(merged, u)
	fx = maps.Clone(fx)
	fx["uniforms"] = merged
	b.props.put(wire.PropEffect, fx)
	switch {
	case b.sess == nil:
	case b.sess.caps.has(wire.CapEffect):
		b.sess.queueUniforms(b.id, wire.PropEffectUniforms, u, true)
	default:
		b.sess.queueSet(b.id, wire.PropEffect, fx)
	}
	return b
}

func (b *Base) SetEffectUniform(k string, v float64) *Base {
	return b.SetEffectUniforms(map[string]float64{k: v})
}

func (n *node[T]) SetEffectUniforms(u map[string]float64) T {
	n.base.SetEffectUniforms(u)
	return n.typed
}

func (n *node[T]) SetEffectUniform(k string, v float64) T {
	n.base.SetEffectUniform(k, v)
	return n.typed
}

func (s *Session) SetEffect(fx FX) {
	if len(fx.Arrays) > 0 {
		clog.WarnOnce("effect arrays", "caution: Effect ignores FX.Arrays, only a Shader node reads arrays")
	}
	s.effect = nil
	if fx.Frag != "" {
		s.effect = fxProps(fx)
	}
	if s.mounted && s.clientHas(wire.CapEffect, "SetEffect") {
		s.ops = append(s.ops, effectOp{Op: wire.OpEffect, P: s.effect})
	}
}

func (s *Session) SetEffectUniforms(u map[string]float64) {
	if s.effect == nil {
		clog.WarnOnce("window effect uniforms without effect", "caution: SetEffectUniforms does nothing without a window effect from SetEffect")
		return
	}
	u = finiteUniforms(u)
	merged := map[string]float64{}
	if have, ok := s.effect["uniforms"].(map[string]float64); ok {
		maps.Copy(merged, have)
	}
	maps.Copy(merged, u)
	s.effect = maps.Clone(s.effect)
	s.effect["uniforms"] = merged
	if !s.mounted || !s.clientHas(wire.CapEffect, "SetEffect") {
		return
	}
	if n := len(s.ops); n > 0 {
		if op, ok := s.ops[n-1].(effectOp); ok && op.Op == wire.OpEffectUniforms {
			for k, v := range u {
				op.P[k] = v
			}
			return
		}
	}
	p := make(map[string]any, len(u))
	for k, v := range u {
		p[k] = v
	}
	s.ops = append(s.ops, effectOp{Op: wire.OpEffectUniforms, P: p})
}

func (s *Session) SetEffectUniform(k string, v float64) {
	s.SetEffectUniforms(map[string]float64{k: v})
}

type effectOp struct {
	Op wire.Op        `json:"op"`
	P  map[string]any `json:"p"`
}

type ShaderNode struct{ box[*ShaderNode] }

func Shader(fx FX) *ShaderNode {
	if fx.Bleed > 0 || fx.Blur > 0 {
		clog.WarnOnce("shader bleed", "caution: Shader ignores FX.Bleed and FX.Blur, only Effect reads them")
	}
	sh := mk[ShaderNode](kShader).put(wire.PropFrag, fx.Frag)
	if fx.Animate {
		sh.put(wire.PropAnimate, true)
	}
	if len(fx.Uniforms) > 0 {
		sh.SetUniforms(fx.Uniforms)
	}
	for name, values := range fx.Arrays {
		sh.SetArray(name, values)
	}
	return sh
}

const (
	URate     = wire.URate
	URateEase = wire.URateEase
	UFPS      = wire.UFPS
)

func (n *ShaderNode) SetUniforms(u map[string]float64) *ShaderNode {
	have, _ := n.props.get(wire.PropUniforms).(map[string]float64)
	if have == nil {
		have = make(map[string]float64, len(u))
		n.props.put(wire.PropUniforms, have)
	}
	finite := true
	for k, v := range u {
		if v-v != 0 {
			v, finite = 0, false
		}
		have[k] = v
	}
	if n.sess != nil {
		if !finite {
			u = finiteUniforms(u)
		}
		n.sess.queueUniforms(n.id, wire.PropUniforms, u, !finite)
	}
	return n
}

func (n *ShaderNode) SetUniform(k string, v float64) *ShaderNode {
	return n.SetUniforms(map[string]float64{k: v})
}

func finiteUniforms(u map[string]float64) map[string]float64 {
	if u == nil {
		return nil
	}
	out := make(map[string]float64, len(u))
	for k, v := range u {
		if v-v != 0 {
			v = 0
		}
		out[k] = v
	}
	return out
}

func (n *ShaderNode) SetArray(name string, values []float32) *ShaderNode {
	have, _ := n.props.get(wire.PropArrays).(floatArrays)
	if have == nil {
		have = floatArrays{}
		n.props.put(wire.PropArrays, have)
	}
	own := append(have[name][:0], values...)
	for i, v := range own {
		if v-v != 0 {
			own[i] = 0
		}
	}
	if own == nil {
		own = []float32{}
	}
	have[name] = own
	if n.sess != nil {
		n.sess.queueArray(&n.base, name)
	}
	return n
}

func (n *ShaderNode) SetClock(seconds float64) *ShaderNode {
	if n.shaderClock("SetClock") {
		n.sess.queueCmd(n.id, wire.CmdClock, strconv.FormatFloat(seconds, 'g', -1, 64))
	}
	return n
}

func (n *ShaderNode) Clock(fn func(seconds float64)) {
	if n.shaderClock("Clock") && n.sess.caps.clock {
		h := n.own()
		h.clockAsks = append(h.clockAsks, clockAsk{n.sess.conn, fn})
		n.sess.queueCmd(n.id, wire.CmdClock, nil)
	}
}

type clockAsk struct {
	conn *websocket.Conn
	fn   func(seconds float64)
}

// asks sent on an earlier connection never get their answer
func (h *hooks) answer(from *websocket.Conn, seconds float64) {
	for len(h.clockAsks) > 0 {
		a := h.clockAsks[0]
		h.clockAsks[0] = clockAsk{}
		h.clockAsks = h.clockAsks[1:]
		if a.conn == from {
			a.fn(seconds)
			break
		}
	}
	if len(h.clockAsks) == 0 {
		h.clockAsks = nil
	}
}

func (n *ShaderNode) shaderClock(method string) bool {
	switch {
	case n.sess == nil:
		clog.WarnOnce(method+" unmounted", "caution: %s does nothing before the Shader is mounted, its clock starts at zero then", method)
	default:
		if !n.sess.caps.clock {
			clog.WarnOnce(method+" cap", "caution: %s: this client is older than the shader clock command", method)
		}
		return true
	}
	return false
}
