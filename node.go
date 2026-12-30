package caution

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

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
	props  props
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
	n.kind, n.hooks = k, &noHooks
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
	old, ok := b.props.lookup(k)
	if ok && !clientOwned[k] && !b.kind.owned[k] && same(old, v) {
		return b
	}
	if !ok {
		b.check(k)
	}
	b.props.put(k, v)
	if b.sess != nil {
		b.sess.queueSet(b.id, k, v)
	}
	return b
}

func (b *Base) unset(k string) {
	if !b.props.del(k) {
		return
	}
	if b.sess != nil {
		b.sess.queueSet(b.id, k, nil)
	}
}

func (b *Base) echo(k string, v any) { b.props.put(k, v) }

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
	v := b.props.get(k)
	if a, ok := v.(floatArrays); ok {
		return map[string][]float32(a)
	}
	return v
}

func (b *Base) PropKeys() []string {
	keys := make([]string, len(b.props))
	for i, e := range b.props {
		keys[i] = e.k
	}
	return keys
}

func (b *Base) SetProp(k string, v any) *Base { return b.set(k, v) }
func (n *node[T]) SetProp(k string, v any) T  { return n.put(k, v) }
func (n *node[T]) Focus() T                   { n.base.Focus(); return n.typed }
func (n *node[T]) Reveal() T                  { n.base.Reveal(); return n.typed }

func (b *Base) subscribe(ev wire.Event) *Base {
	on, _ := b.props.get(wire.PropOn).([]wire.Event)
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
	id   int
	typ  wire.Type
	b    *Base
	kids []nodeJSON
}

func (b *Base) toJSON() nodeJSON {
	j := nodeJSON{id: b.id, typ: b.kind.typ, b: b}
	if len(b.kids) > 0 {
		j.kids = make([]nodeJSON, len(b.kids))
		for i, k := range b.kids {
			j.kids[i] = k.toJSON()
		}
	}
	return j
}

func (j nodeJSON) MarshalJSON() ([]byte, error) {
	var w patchWriter
	return j.appendTo(nil, &w)
}

func (j *nodeJSON) appendTo(b []byte, w *patchWriter) ([]byte, error) {
	b, err := w.node(b, j.id, j.typ, j.b)
	if err != nil {
		return nil, err
	}
	if len(j.kids) > 0 {
		b = append(b, `,"kids":[`...)
		for i := range j.kids {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = j.kids[i].appendTo(b, w); err != nil {
				return nil, err
			}
		}
		b = append(b, ']')
	}
	return append(b, '}'), nil
}

func (w *patchWriter) tree(b []byte, n *Base) ([]byte, error) {
	b, err := w.node(b, n.id, n.kind.typ, n)
	if err != nil {
		return nil, err
	}
	if len(n.kids) > 0 {
		b = append(b, `,"kids":[`...)
		for i, k := range n.kids {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = w.tree(b, k); err != nil {
				return nil, err
			}
		}
		b = append(b, ']')
	}
	return append(b, '}'), nil
}

func (w *patchWriter) node(b []byte, id int, typ wire.Type, n *Base) ([]byte, error) {
	b = append(b, `{"id":`...)
	b = strconv.AppendInt(b, int64(id), 10)
	b = append(b, `,"type":`...)
	b = appendString(b, string(typ))
	p := n.wireProps()
	if len(p) == 0 {
		return b, nil
	}
	b = append(b, `,"p":{`...)
	var err error
	for i, e := range p {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendString(b, e.k)
		b = append(b, ':')
		if b, err = w.value(b, e.v); err != nil {
			return nil, err
		}
	}
	return append(b, '}'), nil
}

func (b *Base) wireProps() props {
	p, cloned := b.props, false
	for k, need := range b.kind.gated {
		if _, ok := p.lookup(k); ok && (b.sess == nil || !b.sess.caps.has(need)) {
			if !cloned {
				p, cloned = slices.Clone(b.props), true
			}
			p.del(k)
		}
	}
	return p
}

type prop struct {
	k string
	v any
}

type props []prop

func (p props) find(k string) (int, bool) {
	for i := range p {
		if p[i].k >= k {
			return i, p[i].k == k
		}
	}
	return len(p), false
}

func (p props) lookup(k string) (any, bool) {
	if i, ok := p.find(k); ok {
		return p[i].v, true
	}
	return nil, false
}

func (p props) get(k string) any {
	v, _ := p.lookup(k)
	return v
}

func (p *props) put(k string, v any) {
	i, ok := p.find(k)
	if ok {
		(*p)[i].v = v
		return
	}
	*p = slices.Insert(*p, i, prop{k, v})
}

func (p *props) del(k string) bool {
	i, ok := p.find(k)
	if ok {
		*p = slices.Delete(*p, i, i+1)
	}
	return ok
}

func mustBeOneOf[T ~string](what string, v T, allowed ...T) {
	if !slices.Contains(allowed, v) {
		panic(fmt.Sprintf("caution: %s %q is not one of %q", what, v, allowed))
	}
}
