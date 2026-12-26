package caution

import (
	"testing"

	"github.com/nullentropy/caution/wire"
)

func TestCaptureShortcut(t *testing.T) {
	s := liveSession(Panel())
	s.caps = clientCaps{names: map[string]bool{wire.CapCapture: true}}
	var got []string
	s.CaptureShortcut(func(c string) { got = append(got, "first:"+c) })
	s.CaptureShortcut(func(c string) { got = append(got, "second:"+c) })
	capture := func(id int, chord string) {
		s.dispatch(clientMsg{T: wire.MsgEvent, Ev: wire.EvCapture, Value: map[string]any{"id": float64(id), "chord": chord}})
	}
	capture(1, "cmd+j")
	capture(2, "Shift+Cmd+K")
	cancel := s.CaptureShortcut(func(c string) { got = append(got, "third:"+c) })
	cancel()
	capture(3, "cmd+l")
	want := []string{"first:", "second:cmd+shift+k"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("callbacks %q, want %q", got, want)
	}
	if ops := opsJSON(t, s); ops != `[{"op":"capture","id":1},{"op":"capture","id":2},{"op":"capture","id":3},{"op":"capture","id":0}]` {
		t.Fatalf("ops = %s", ops)
	}
}
