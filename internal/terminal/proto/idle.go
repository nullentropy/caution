package proto

import (
	"time"

	"github.com/nullentropy/caution/wire"
)

func (s *Session) setIdle(after time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
	s.idleAfter, s.idle, s.lastInput = after, false, time.Now()
	if after > 0 {
		s.idleTimer = time.AfterFunc(after, s.wentIdle)
	}
}

func (s *Session) wentIdle() {
	s.mu.Lock()
	if s.idleTimer == nil || s.idle || time.Since(s.lastInput) < s.idleAfter {
		s.mu.Unlock()
		return
	}
	s.idle = true
	s.mu.Unlock()
	s.send(0, wire.EvIdle, true)
}

func (s *Session) noteInput() {
	s.mu.Lock()
	if s.idleTimer == nil {
		s.mu.Unlock()
		return
	}
	s.lastInput = time.Now()
	s.idleTimer.Reset(s.idleAfter)
	was := s.idle
	s.idle = false
	s.mu.Unlock()
	if was {
		s.send(0, wire.EvIdle, false)
	}
}
