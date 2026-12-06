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
	Tone Tone
}

type Tone string

const (
	TonePlain Tone = ""
	ToneDim   Tone = "dim"
	ToneWarn  Tone = "warn"
	ToneCrit  Tone = "crit"
)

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
				default:
					m := map[string]any{"title": it.Title}
					if it.Checked {
						m["checked"] = true
					}
					if it.OnPick != nil && !it.Disabled {
						next++
						s.statusHandlers[next] = it.OnPick
						m["id"] = next
					}
					out = append(out, m)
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
				mustBeOneOf("status tone", sp.Tone, TonePlain, ToneDim, ToneWarn, ToneCrit)
				spans = append(spans, map[string]any{"text": sp.Text, "tone": string(sp.Tone)})
			}
			s.status["spans"] = spans
		}
	}
	if s.mounted {
		s.ops = append(s.ops, statusOp{Op: wire.OpStatus, Status: s.status})
	}
}

func (s *Session) HideWindow() { s.window(wire.WindowHide) }

func (s *Session) ShowWindow() { s.window(wire.WindowShow) }

func (s *Session) Quit() { s.window(wire.WindowQuit) }

func (s *Session) OnCloseRequest(fn func() bool) {
	s.onClose = fn
	s.window(wire.WindowInterceptClose)
}

func (s *Session) window(cmd wire.Window) {
	if s.mounted {
		s.ops = append(s.ops, windowOp{Op: wire.OpWindow, Value: cmd})
	}
}
