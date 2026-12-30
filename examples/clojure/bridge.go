package main

import (
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/glojurelang/glojure/pkg/lang"
	caution "github.com/nullentropy/caution"
)

type mounted struct {
	tag      string
	node     caution.Node
	props    map[string]bool
	handlers map[string]lang.IFn
	kids     []*mounted
}

type app struct {
	view   lang.IFn
	state  *lang.Atom
	root   *caution.PanelNode
	tree   *mounted
	timing bool
}

func (a *app) render() {
	t0 := time.Now()
	form := a.view.Invoke(a.state.Deref())
	t1 := time.Now()
	next := a.reconcile(form, a.tree)
	if next != a.tree {
		a.root.SetKids(next.node)
	}
	a.tree = next
	if a.timing {
		log.Printf("render: view %v, reconcile %v", t1.Sub(t0), time.Since(t1))
	}
}

func (a *app) fire(m *mounted, event string, args ...any) {
	f := m.handlers[event]
	if f == nil {
		return
	}
	a.state.Reset(f.Invoke(append([]any{a.state.Deref()}, args...)...))
	a.render()
}

var aliases = map[string]string{"col": "vstack", "row": "hstack"}

func create(tag string) caution.Node {
	switch tag {
	case "panel":
		return caution.Panel()
	case "vstack":
		return caution.VStack()
	case "hstack":
		return caution.HStack()
	case "label":
		return caution.Label("")
	case "button":
		return caution.Button("")
	case "textfield":
		return caution.TextField("")
	}
	panic(fmt.Sprintf("caution: no widget for tag %q", tag))
}

var textProp = map[string]string{"label": "text", "button": "label"}

func (a *app) reconcile(form any, prev *mounted) *mounted {
	if s, ok := form.(string); ok {
		form = lang.NewVector(lang.NewKeyword("label"), s)
	}
	v, ok := form.(lang.IPersistentVector)
	if !ok || v.Count() == 0 {
		panic(fmt.Sprintf("caution: not a widget form: %v", form))
	}
	kw, ok := v.Nth(0).(lang.Keyword)
	if !ok {
		panic(fmt.Sprintf("caution: widget form starts with %v, not a keyword", v.Nth(0)))
	}
	tag := kw.Name()
	if t, ok := aliases[tag]; ok {
		tag = t
	}
	var attrs lang.IPersistentMap
	from := 1
	if v.Count() > 1 {
		if m, ok := v.Nth(1).(lang.IPersistentMap); ok {
			attrs, from = m, 2
		}
	}
	var kids []any
	for i := from; i < v.Count(); i++ {
		kids = flatten(kids, v.Nth(i))
	}

	m := prev
	if m == nil || m.tag != tag {
		m = &mounted{tag: tag, node: create(tag), handlers: map[string]lang.IFn{}}
	}
	b := m.node.Base()
	seen := map[string]bool{}
	for s := lang.Seq(attrs); s != nil; s = s.Next() {
		e := s.First().(lang.IMapEntry)
		k := e.Key().(lang.Keyword).Name()
		if k == "key" {
			continue
		}
		if ev, ok := strings.CutPrefix(k, "on-"); ok {
			a.handle(m, ev, e.Val().(lang.IFn))
			continue
		}
		name := camel(k)
		seen[name] = true
		val := wireValue(e.Val())
		if name == "value" && b.Prop("value") == val {
			continue
		}
		b.SetProp(name, val)
	}
	if p, ok := textProp[tag]; ok {
		var sb strings.Builder
		for _, k := range kids {
			sb.WriteString(fmt.Sprint(k))
		}
		if len(kids) > 0 || !seen[p] {
			b.SetProp(p, sb.String())
		}
		seen[p] = true
		kids = nil
	}
	for k := range m.props {
		if !seen[k] {
			b.SetProp(k, nil)
		}
	}
	m.props = seen
	for ev := range m.handlers {
		if attrs == nil || attrs.EntryAt(lang.NewKeyword("on-"+ev)) == nil {
			m.handlers[ev] = nil
		}
	}

	next := make([]*mounted, len(kids))
	changed := len(next) != len(m.kids)
	for i, k := range kids {
		var p *mounted
		if i < len(m.kids) {
			p = m.kids[i]
		}
		next[i] = a.reconcile(k, p)
		changed = changed || next[i] != p
	}
	m.kids = next
	if changed {
		nodes := make([]caution.Node, len(next))
		for i, k := range next {
			nodes[i] = k.node
		}
		switch n := m.node.(type) {
		case *caution.PanelNode:
			n.SetKids(nodes...)
		case *caution.StackNode:
			n.SetKids(nodes...)
		default:
			if len(nodes) > 0 {
				panic(fmt.Sprintf("caution: %s takes no children", tag))
			}
		}
	}
	return m
}

func (a *app) handle(m *mounted, ev string, f lang.IFn) {
	_, registered := m.handlers[ev]
	m.handlers[ev] = f
	if registered {
		return
	}
	switch n := m.node.(type) {
	case *caution.ButtonNode:
		if ev == "click" {
			n.OnClick(func() { a.fire(m, "click") })
			return
		}
	case *caution.TextFieldNode:
		switch ev {
		case "input":
			n.OnInput(func(s string) { a.fire(m, "input", s) })
			return
		case "commit":
			n.OnCommit(func(s string) { a.fire(m, "commit", s) })
			return
		case "submit":
			n.OnSubmit(func(s string) { a.fire(m, "submit", s) })
			return
		}
	}
	panic(fmt.Sprintf("caution: %s has no on-%s", m.tag, ev))
}

func flatten(out []any, x any) []any {
	switch x := x.(type) {
	case nil:
		return out
	case lang.IPersistentVector:
		return append(out, x)
	case lang.ISeq, lang.Sequential:
		for s := lang.Seq(x); s != nil; s = s.Next() {
			out = flatten(out, s.First())
		}
		return out
	}
	return append(out, x)
}

func camel(s string) string {
	parts := strings.Split(s, "-")
	for i := 1; i < len(parts); i++ {
		r := []rune(parts[i])
		if len(r) > 0 {
			r[0] = unicode.ToUpper(r[0])
		}
		parts[i] = string(r)
	}
	return strings.Join(parts, "")
}

func wireValue(x any) any {
	switch x := x.(type) {
	case nil, string, bool, float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case lang.Keyword:
		return x.Name()
	case lang.IPersistentMap:
		m := map[string]any{}
		for s := lang.Seq(x); s != nil; s = s.Next() {
			e := s.First().(lang.IMapEntry)
			k := fmt.Sprint(e.Key())
			if kw, ok := e.Key().(lang.Keyword); ok {
				k = kw.Name()
			}
			m[camel(k)] = wireValue(e.Val())
		}
		return m
	case lang.Sequential, lang.ISeq:
		var out []any
		for s := lang.Seq(x); s != nil; s = s.Next() {
			out = append(out, wireValue(s.First()))
		}
		return out
	}
	panic(fmt.Sprintf("caution: %T is not data", x))
}
