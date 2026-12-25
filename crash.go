package caution

import (
	"fmt"
	"runtime/debug"

	"github.com/nullentropy/caution/internal/clog"
)

func (s *Session) safely(what string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			clog.L.Warn().Msgf("caution: session %d panic in %s: %v\n%s", s.sid, what, r, debug.Stack())
			s.showCrash(fmt.Sprint(r))
		}
	}()
	fn()
}

func (s *Session) showCrash(msg string) {
	if s.root == nil || !s.mounted {
		return
	}
	dlg := Dialog("Internal error").CardSize(540, 190)
	dlg.OnDismiss(func() { dlg.Remove() })
	dlg.Kids(
		Label("a server-side handler panicked; the app may be in an inconsistent state").
			FontSize(13).Color("$inkDim").
			Anchor(A{Left: Px(20), Top: Px(14), Right: Px(20)}),
		Label(msg).FontSize(12).Mono().Color("#ff6b6b").Selectable().
			Anchor(A{Left: Px(20), Top: Px(44), Right: Px(20)}),
		Button("Dismiss").
			Anchor(A{Right: Px(20), Bottom: Px(16)}).
			OnClick(func() { dlg.Remove() }),
	)
	s.root.insert(len(s.root.kids), &dlg.base)
}

func crashTree(msg string) Node {
	return Panel().Kids(
		Label("caution: the app failed to mount").FontSize(15).Weight(600).
			Anchor(A{Left: Px(24), Top: Px(24)}),
		Label(msg).FontSize(13).Mono().Color("#ff6b6b").Selectable().
			Anchor(A{Left: Px(24), Top: Px(54), Right: Px(24)}),
	)
}
