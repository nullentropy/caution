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
	Shortcut string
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
				if it.Shortcut != "" {
					combo, err := wire.MenuCombo(it.Shortcut)
					if err != nil {
						panic("caution: menu item " + strconv.Quote(it.Title) + ": " + err.Error())
					}
					m["shortcut"] = combo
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

type ContextItem struct {
	Title     string
	Sep       bool
	Checked   bool
	Disabled  bool
	OnPick    func()
	OnPickRow func(row int, key string)
}

func (it ContextItem) picked(row int, key string) {
	if it.OnPick != nil {
		it.OnPick()
	}
	if it.OnPickRow != nil {
		it.OnPickRow(row, key)
	}
}

func contextSpecs(items []ContextItem) ([]any, map[int]func(row int, key string)) {
	specs := make([]any, 0, len(items))
	handlers := map[int]func(int, string){}
	id := 0
	for _, it := range items {
		if it.Sep {
			specs = append(specs, map[string]any{"sep": true})
			continue
		}
		id++
		m := map[string]any{"id": id, "title": it.Title}
		if it.Checked {
			m["checked"] = true
		}
		if it.Disabled {
			m["disabled"] = true
		}
		specs = append(specs, m)
		if !it.Disabled {
			handlers[id] = it.picked
		}
	}
	return specs, handlers
}

func (b *Base) Context(items ...ContextItem) *Base {
	specs, handlers := contextSpecs(items)
	b.own().contextHandlers = handlers
	b.set(wire.PropContext, specs)
	return b.subscribe(wire.EvContext)
}

func (b *Base) PopMenu(items ...ContextItem) *Base {
	specs, handlers := contextSpecs(items)
	b.own().popMenuHandlers = handlers
	b.set(wire.PropPopMenu, specs)
	return b.subscribe(wire.EvPopMenu)
}

func (n *node[T]) Context(items ...ContextItem) T { n.base.Context(items...); return n.typed }
func (n *node[T]) PopMenu(items ...ContextItem) T { n.base.PopMenu(items...); return n.typed }

func (n *node[T]) SelectionContext(items ...SelectionItem) T {
	n.base.SelectionContext(items...)
	return n.typed
}

type SelectionItem struct {
	Title  string
	Sep    bool
	OnPick func(start, end int)
}

func (b *Base) SelectionContext(items ...SelectionItem) *Base {
	specs := make([]any, 0, len(items))
	b.own().selectionHandlers = map[int]func(int, int){}
	id := 0
	for _, it := range items {
		if it.Sep {
			specs = append(specs, map[string]any{"sep": true})
			continue
		}
		id++
		specs = append(specs, map[string]any{"id": id, "title": it.Title})
		b.own().selectionHandlers[id] = it.OnPick
	}
	b.set(wire.PropSelectionContext, specs)
	return b.subscribe(wire.EvSelContext)
}
