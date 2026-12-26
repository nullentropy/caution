package caution

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"

	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/wire"
)

type Node interface {
	Base() *Base
	Parent() Node
	Kid(i int) Node
	NumKids() int
	Type() wire.Type
	Prop(k string) any
	PropKeys() []string
	Remove()
	Bounds(fn func(x, y, w, h float64))
}

type Base struct {
	id     int
	kind   *nodeKind
	props  map[string]any
	kids   []*Base
	parent *Base
	sess   *Session
	born   int
	self   Node

	spansOwned bool
	wantsFocus bool

	onClick func()
	*hooks
}

type hooks struct {
	onToggle     func(bool)
	onInput      func(string)
	onCommit     func(string)
	onSubmit     func(string)
	onTab        func(shift bool, value string, caret int) bool
	onLargePaste func(text string) string
	onNav        func(dir int)
	onHeight     func(h float64)
	onSpanClick  func(action string)
	custom       map[wire.Event]func(value any)

	onSelect  func(index int)
	onDismiss func()
	onBounds  func(x, y, w, h float64)
	clockAsks []clockAsk
	onResize  func(pos float64)

	rowsFn           func(start, end int) [][]string
	onSort           func(key string, asc bool)
	onRowSelect      func(row int)
	onRowSelectKey   func(row int, key string)
	onRowActivate    func(row int)
	onRowActivateKey func(row int, key string)

	treeItems    []TreeItem
	treeOpen     map[string]bool
	treeFlat     []flatRow
	onTreeToggle func(key string, expanded bool)

	onCellActivate func(row int, key, col, value string)

	onSlide    func(v float64)
	onSlideEnd func(v float64)

	onPick   func(x, y float64, target Node)
	onDragTo func(x, y float64)
	onDrop   func(x, y float64)
	onWheel  func(x, y, dx, dy float64)
	onRPick  func(x, y float64)
	onRDrag  func(x, y float64)
	onRDrop  func(x, y float64)

	onColResize func(key string, width float64)
	lastStart   int
	lastEnd     int
	hasRange    bool

	term *termHandlers

	contextHandlers   map[int]func(row int, key string)
	popMenuHandlers   map[int]func(row int, key string)
	selectionHandlers map[int]func(start, end int)

	tail text.Appender
}

var noHooks hooks

func (b *Base) own() *hooks {
	if b.hooks == &noHooks {
		b.hooks = &hooks{}
	}
	return b.hooks
}

type base = Base

type node[T any] struct {
	base
	typed T
}

func (n *node[T]) init(k *nodeKind, self T) T {
	n.kind, n.props, n.hooks = k, map[string]any{}, &noHooks
	n.self, n.typed = any(self).(Node), self
	return self
}

func mk[N any, P interface {
	*N
	init(*nodeKind, P) P
}](k *nodeKind) P {
	p := P(new(N))
	return p.init(k, p)
}

func (n *node[T]) put(k string, v any) T {
	n.base.set(k, v)
	return n.typed
}

func (n *node[T]) on(ev wire.Event) T {
	n.base.subscribe(ev)
	return n.typed
}

type pressable[T any] struct{ node[T] }

func (n *pressable[T]) OnClick(fn func()) T { n.onClick = fn; return n.on(wire.EvClick) }

func flag(on []bool) bool { return len(on) == 0 || on[0] }

func baseOf(n Node) *Base {
	if n == nil {
		return nil
	}
	if v := reflect.ValueOf(n); v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}
	return n.Base()
}

func (b *Base) set(k string, v any) *Base {
	old, ok := b.props[k]
	if ok && !clientOwned[k] && !b.kind.owned[k] && same(old, v) {
		return b
	}
	if !ok {
		b.check(k)
	}
	b.props[k] = v
	if b.sess != nil {
		b.sess.queueSet(b.id, k, v)
	}
	return b
}

func (b *Base) unset(k string) {
	if _, ok := b.props[k]; !ok {
		return
	}
	delete(b.props, k)
	if b.sess != nil {
		b.sess.queueSet(b.id, k, nil)
	}
}

func (b *Base) echo(k string, v any) { b.props[k] = v }

// the client changes these itself, so props may not match what it shows
var clientOwned = map[string]bool{
	wire.PropChecked: true, wire.PropValue: true, wire.PropSelected: true, wire.PropSelectedKey: true,
	wire.PropSortBy: true, wire.PropPos: true,
}

// pointers, slices and maps may have been changed in place since the last set
func same(old, v any) bool {
	switch v := v.(type) {
	case string:
		o, ok := old.(string)
		return ok && o == v
	case bool:
		o, ok := old.(bool)
		return ok && o == v
	case int:
		o, ok := old.(int)
		return ok && o == v
	case float64:
		o, ok := old.(float64)
		return ok && o == v
	}
	t := reflect.TypeOf(v)
	if t == nil || t != reflect.TypeOf(old) || !reflect.ValueOf(v).Comparable() || !reflect.ValueOf(old).Comparable() {
		return false
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.UnsafePointer, reflect.Chan:
		return false
	}
	return old == v
}

func (b *Base) Base() *Base     { return b }
func (b *Base) Type() wire.Type { return b.kind.typ }
func (b *Base) NumKids() int    { return len(b.kids) }
func (b *Base) Kid(i int) Node  { return b.kids[i].self }

func (b *Base) Parent() Node {
	if b.parent == nil {
		return nil
	}
	return b.parent.self
}

func (b *Base) Prop(k string) any {
	if a, ok := b.props[k].(floatArrays); ok {
		return map[string][]float32(a)
	}
	return b.props[k]
}

func (b *Base) PropKeys() []string {
	keys := make([]string, 0, len(b.props))
	for k := range b.props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (b *Base) SetProp(k string, v any) *Base { return b.set(k, v) }
func (n *node[T]) SetProp(k string, v any) T  { return n.put(k, v) }
func (n *node[T]) Focus() T                   { n.base.Focus(); return n.typed }
func (n *node[T]) Reveal() T                  { n.base.Reveal(); return n.typed }

func (b *Base) subscribe(ev wire.Event) *Base {
	on, _ := b.props[wire.PropOn].([]wire.Event)
	if slices.Contains(on, ev) {
		return b
	}
	b.check(handler(ev))
	return b.set(wire.PropOn, append(on, ev))
}

func (b *Base) Focus() *Base {
	if b.sess == nil {
		b.wantsFocus = true
		return b
	}
	b.sess.focus = b
	b.sess.focusPending = true
	return b
}

func (b *Base) Bounds(fn func(x, y, w, h float64)) {
	b.own().onBounds = fn
	if b.sess != nil {
		b.sess.queueCmd(b.id, wire.CmdBounds, nil)
	}
}

func (b *Base) Reveal() *Base {
	if b.sess != nil {
		b.sess.queueCmd(b.id, wire.CmdReveal, nil)
	}
	return b
}

type nodeJSON struct {
	ID   int            `json:"id"`
	Type wire.Type      `json:"type"`
	P    map[string]any `json:"p,omitempty"`
	Kids []nodeJSON     `json:"kids,omitempty"`
}

func (b *Base) toJSON() nodeJSON {
	j := nodeJSON{ID: b.id, Type: b.kind.typ, P: b.wireProps()}
	for _, k := range b.kids {
		j.Kids = append(j.Kids, k.toJSON())
	}
	return j
}

func (b *Base) wireProps() map[string]any {
	p, cloned := b.props, false
	for k, need := range b.kind.gated {
		if _, ok := p[k]; ok && (b.sess == nil || !b.sess.caps.has(need)) {
			if !cloned {
				p, cloned = maps.Clone(b.props), true
			}
			delete(p, k)
		}
	}
	return p
}

func mustBeOneOf[T ~string](what string, v T, allowed ...T) {
	if !slices.Contains(allowed, v) {
		panic(fmt.Sprintf("caution: %s %q is not one of %q", what, v, allowed))
	}
}
