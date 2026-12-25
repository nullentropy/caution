package caution

import "github.com/nullentropy/caution/wire"

func (s *Session) HideWindow() { s.window(wire.WindowHide) }
func (s *Session) ShowWindow() { s.window(wire.WindowShow) }
func (s *Session) Quit()       { s.window(wire.WindowQuit) }

func (s *Session) OnCloseRequest(fn func() bool) {
	s.onClose = fn
	s.window(wire.WindowInterceptClose)
}

func (s *Session) window(cmd wire.Window) {
	if s.mounted {
		s.ops = append(s.ops, windowOp{Op: wire.OpWindow, Value: cmd})
	}
}
