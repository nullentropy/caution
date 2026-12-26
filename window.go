package caution

import "github.com/nullentropy/caution/wire"

func (s *Session) HideWindow() { s.window(wire.WindowHide) }
func (s *Session) ShowWindow() { s.window(wire.WindowShow) }

func (s *Session) Quit() {
	if s.win != nil {
		s.win.end()
		return
	}
	s.window(wire.WindowQuit)
}

func (s *Session) OnCloseRequest(fn func() bool) {
	s.onClose = fn
	s.window(wire.WindowInterceptClose)
}

func (s *Session) SetFullscreen(on bool) {
	cmd := wire.WindowWindowed
	if on {
		cmd = wire.WindowFullscreen
	}
	if !s.mounted || s.conn == nil {
		s.fullscreenAsk = cmd
		return
	}
	if s.clientHas(wire.CapFullscreen, "SetFullscreen") {
		s.window(cmd)
	}
}

func (s *Session) window(cmd wire.Window) {
	if s.mounted {
		s.ops = append(s.ops, windowOp{Op: wire.OpWindow, Value: cmd})
	}
}
