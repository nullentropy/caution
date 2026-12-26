package video

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/wire"
)

type quietHost struct{}

func (quietHost) Event(int, wire.Event, any) {}
func (quietHost) Post(fn func())             { fn() }
func (quietHost) Server() *proto.Server      { return nil }

type stub struct{ st state }

func (*stub) play()                                    {}
func (*stub) pause()                                   {}
func (*stub) seek(float64)                             {}
func (*stub) setMuted(bool)                            {}
func (*stub) setVolume(float64)                        {}
func (*stub) setLoop(bool)                             {}
func (*stub) setSize(int, int)                         {}
func (s *stub) state() state                           { return s.st }
func (*stub) frame(gpu.Device) (gpu.Texture, int, int) { return nil, 0, 0 }
func (*stub) close()                                   {}

func TestIdle(t *testing.T) {
	for _, c := range []struct {
		name    string
		st      state
		animate bool
	}{
		{"paused", state{ready: true}, false},
		{"playing", state{ready: true, playing: true}, true},
		{"frame pending", state{ready: true, fresh: true}, true},
		{"ended", state{ready: true, ended: true}, false},
	} {
		v := newView(quietHost{})
		v.Bounds = gfx.R(0, 0, 320, 180)
		v.p = &stub{c.st}
		v.st = c.st
		var dl gfx.DisplayList
		v.PaintSelf(&dl)
		if got := dl.WantsAnimation(); got != c.animate {
			t.Errorf("%s: animating = %v", c.name, got)
		}
	}
}
