package caution

import (
	"github.com/nullentropy/caution/wire"
)

func (s *Session) CaptureShortcut(fn func(chord string)) (cancel func()) {
	s.endCapture("")
	s.captureID++
	id := s.captureID
	s.capture = fn
	if s.mounted {
		if !s.clientHas(wire.CapCapture, "CaptureShortcut") {
			s.endCapture("")
			return func() {}
		}
		s.ops = append(s.ops, captureOp{Op: wire.OpCapture, ID: id})
	}
	return func() {
		if s.captureID != id || s.capture == nil {
			return
		}
		s.capture = nil
		if s.mounted && s.caps.has(wire.CapCapture) {
			s.ops = append(s.ops, captureOp{Op: wire.OpCapture})
		}
	}
}

func (s *Session) noteCapture(id int, chord string) {
	if id != s.captureID || s.capture == nil {
		return
	}
	c, err := wire.Combo(chord)
	if err != nil {
		c = ""
	}
	s.endCapture(c)
}

func (s *Session) endCapture(chord string) {
	fn := s.capture
	s.capture = nil
	if fn != nil {
		fn(chord)
	}
}

func (s *Session) mountCapture(msg map[string]any) {
	if s.capture == nil {
		return
	}
	if s.clientHas(wire.CapCapture, "CaptureShortcut") {
		msg["capture"] = s.captureID
		return
	}
	id := s.captureID
	s.Update(func() {
		if s.captureID == id {
			s.endCapture("")
		}
	})
}
