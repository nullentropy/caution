package caution

import (
	"slices"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

func (s *Session) SetSounds(tokens map[string]string) {
	s.sounds = tokens
	if s.mounted {
		s.ops = append(s.ops, tokensOp{Op: wire.OpSounds, Tokens: tokens})
	}
}

func (s *Session) PreloadSounds(srcs ...string) {
	var fresh []string
	for _, src := range srcs {
		if !slices.Contains(s.soundPreloads, src) {
			s.soundPreloads = append(s.soundPreloads, src)
			fresh = append(fresh, src)
		}
	}
	if s.mounted && len(fresh) > 0 {
		s.ops = append(s.ops, resourceOp{Op: wire.OpResource, Sounds: fresh})
	}
}

func (s *Session) Play(src string) {
	if !s.mounted {
		clog.WarnOnce("play in mount", "caution: Play before the first mount reaches the client does nothing; play from an event handler or s.Update")
		return
	}
	s.ops = append(s.ops, srcOp{Op: wire.OpPlay, Src: src})
}

func (s *Session) Loop(src string) {
	if slices.Contains(s.loops, src) {
		return
	}
	s.loops = append(s.loops, src)
	if s.mounted {
		s.ops = append(s.ops, srcOp{Op: wire.OpPlay, Src: src, Loop: true})
	}
}

func (s *Session) Stop(src string) {
	s.loops = slices.DeleteFunc(s.loops, func(l string) bool { return l == src })
	if s.mounted {
		s.ops = append(s.ops, srcOp{Op: wire.OpStop, Src: src})
	}
}

func (s *Session) StopAll() {
	s.loops = nil
	if s.mounted {
		s.ops = append(s.ops, bareOp{Op: wire.OpStop})
	}
}
