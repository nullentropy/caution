package caution

import (
	"strconv"

	"github.com/nullentropy/caution/wire"
)

type Menu struct {
	Title string
	Items []MenuItem
	App   bool
}

type MenuItem struct {
	Title    string
	Key      string
	OnPick   func()
	Sep      bool
	Items    []MenuItem
	Checked  bool
	Disabled bool
}

func (s *Session) SetMenu(menus ...Menu) {
	s.menuHandlers = map[int]func(){}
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
				next++
				m := map[string]any{"id": next, "title": it.Title}
				if it.Key != "" {
					key, err := wire.MenuCombo(it.Key)
					if err != nil {
						panic("caution: menu item " + strconv.Quote(it.Title) + ": " + err.Error())
					}
					m["key"] = key
				}
				if it.Checked {
					m["checked"] = true
				}
				if it.Disabled {
					m["disabled"] = true
				} else if it.OnPick != nil {
					s.menuHandlers[next] = it.OnPick
				}
				out = append(out, m)
			}
		}
		return out
	}
	specs := make([]any, 0, len(menus))
	for _, m := range menus {
		spec := map[string]any{"title": m.Title, "items": conv(m.Items)}
		if m.App {
			spec["app"] = true
		}
		specs = append(specs, spec)
	}
	s.menu = specs
	if s.mounted {
		s.ops = append(s.ops, menuOp{Op: wire.OpMenu, Menu: specs})
	}
}
