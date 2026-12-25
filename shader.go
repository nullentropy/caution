package caution

import (
	"strconv"

	"github.com/gorilla/websocket"
	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type FX struct {
	Frag     string
	Animate  bool
	Uniforms map[string]float64
	Arrays   map[string][]float32
}

func fxProps(fx FX) map[string]any {
	m := map[string]any{"frag": fx.Frag}
	if fx.Animate {
		m["animate"] = true
	}
	if len(fx.Uniforms) > 0 {
		m["uniforms"] = fx.Uniforms
	}
	return m
}

func (b *Base) Effect(fx FX) *Base {
	if len(fx.Arrays) > 0 {
		clog.WarnOnce("effect arrays", "caution: Effect ignores FX.Arrays, only a Shader node reads arrays")
	}
	return b.set(wire.PropEffect, fxProps(fx))
}

func (b *Base) ClearEffect() *Base { return b.set(wire.PropEffect, nil) }
func (n *node[T]) Effect(fx FX) T  { n.base.Effect(fx); return n.typed }
func (n *node[T]) ClearEffect() T  { return n.put(wire.PropEffect, nil) }

type ShaderNode struct{ box[*ShaderNode] }

func Shader(fx FX) *ShaderNode {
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
	have, _ := n.props[wire.PropUniforms].(map[string]float64)
	if have == nil {
		have = make(map[string]float64, len(u))
		n.props[wire.PropUniforms] = have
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
		n.sess.queueUniforms(n.id, u, !finite)
	}
	return n
}

func (n *ShaderNode) SetUniform(k string, v float64) *ShaderNode {
	return n.SetUniforms(map[string]float64{k: v})
}

func finiteUniforms(u map[string]float64) map[string]float64 {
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
	have, _ := n.props[wire.PropArrays].(floatArrays)
	if have == nil {
		have = floatArrays{}
		n.props[wire.PropArrays] = have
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
