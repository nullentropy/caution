package caution

import "github.com/nullentropy/caution/wire"

type StatusItem struct {
	Title string
	Spans []StatusSpan
	Size  float64
	Items []MenuItem
	// png drawn 18pt tall, so a 36px-high image is sharp on retina
	Image    []byte
	Template bool
}

type StatusSpan struct {
	Text string
	Tone string
}

func (s *Session) SetStatusItem(si *StatusItem) {
	s.statusHandlers = map[int]func(){}
	if si == nil {
		s.status = nil
	} else {
		next := 0
		var conv func(items []MenuItem) []any
		conv = func(items []MenuItem) []any {
			out := make([]any, 0, len(items))
			for _, it := range items {
				switch {
				case it.Sep:
					out = append(out, map[string]any{"sep": true})
				case len(it.Items) > 0:
					out = append(out, map[string]any{"title": it.Title, "items": conv(it.Items)})
				case it.OnPick == nil:
					out = append(out, map[string]any{"title": it.Title})
				default:
					next++
					s.statusHandlers[next] = it.OnPick
					out = append(out, map[string]any{"id": next, "title": it.Title})
				}
			}
			return out
		}
		s.status = map[string]any{"title": si.Title, "items": conv(si.Items)}
		if si.Size > 0 {
			s.status["size"] = si.Size
		}
		if len(si.Image) > 0 {
			s.status["image"] = si.Image
			s.status["template"] = si.Template
		}
		if len(si.Spans) > 0 {
			spans := make([]any, 0, len(si.Spans))
			for _, sp := range si.Spans {
				spans = append(spans, map[string]any{"text": sp.Text, "tone": sp.Tone})
			}
			s.status["spans"] = spans
		}
	}
	if s.mounted {
		s.ops = append(s.ops, map[string]any{"op": wire.OpStatus, "status": s.status})
	}
}

func (s *Session) HideWindow() { s.window("hide") }

func (s *Session) ShowWindow() { s.window("show") }

func (s *Session) Quit() { s.window("quit") }

func (s *Session) OnCloseRequest(fn func() bool) {
	s.onClose = fn
	s.window("intercept-close")
}

func (s *Session) window(cmd string) {
	if s.mounted {
		s.ops = append(s.ops, map[string]any{"op": wire.OpWindow, "value": cmd})
	}
}
