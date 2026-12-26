package caution

import "github.com/nullentropy/caution/internal/clog"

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
