package caution

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"time"

	"github.com/nullentropy/caution/wire"
)

type Node struct {
	id     int
	typ    wire.Type
	props  map[string]any
	kids   []*Node
	parent *Node
	sess   *Session
	born   int

	onClick      func()
	onToggle     func(bool)
	onInput      func(string)
	onCommit     func(string)
	onSubmit     func(string)
	onTab        func(shift bool, value string, caret int) bool
	onLargePaste func(text string) string
	onNav        func(dir int)
	onHeight     func(h float64)
	onSpanClick  func(action string)

	onSelect      func(index int)
	onDismiss     func()
	onBounds      func(x, y, w, h float64)
	onSplitResize func(pos float64)

	rowsFn           func(start, end int) [][]string
	onSort           func(key string, asc bool)
	onRowSelect      func(row int)
	onRowSelectKey   func(key string, row int)
	onRowActivate    func(row int)
	onRowActivateKey func(key string, row int)

	treeItems    []TreeItem
	treeOpen     map[string]bool
	treeFlat     []flatRow
	onTreeToggle func(key string, expanded bool)

	onCellActivate func(row int, key, col, value string)

	onSlide    func(v float64)
	onSlideEnd func(v float64)

	onPick   func(x, y float64, target *Node)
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

	wantsFocus bool

	term *termHandlers

	contextHandlers   map[int]func()
	popMenuHandlers   map[int]func()
	selectionHandlers map[int]func(start, end int)
}

func newNode(typ wire.Type) *Node {
	return &Node{typ: typ, props: map[string]any{}}
}

func Panel() *Node              { return newNode(wire.Panel) }
func Label(text string) *Node   { return newNode(wire.Label).set(wire.PropText, text) }
func Button(label string) *Node { return newNode(wire.Button).set(wire.PropLabel, label) }
func VStack() *Node             { return newNode(wire.VStack) }
func HStack() *Node             { return newNode(wire.HStack) }
func DockPanel() *Node          { return newNode(wire.Dock) }
func Flow() *Node               { return newNode(wire.Flow) }
func Scroll() *Node             { return newNode(wire.Scroll) }
func Checkbox(label string, checked bool) *Node {
	return newNode(wire.Checkbox).set(wire.PropLabel, label).set(wire.PropChecked, checked)
}

type Icon string

const IconTrash Icon = "trash"

func IconButton(icon Icon, label string) *Node {
	return Button(label).set(wire.PropIcon, string(icon)).Tip(label)
}

func TextField(value string) *Node { return newNode(wire.TextField).set(wire.PropValue, value) }

func Textarea(value string) *Node { return newNode(wire.TextArea).set(wire.PropValue, value) }

func Image(src string) *Node { return newNode(wire.Image).set(wire.PropSrc, src) }

func Select(options []string, selected int) *Node {
	return newNode(wire.Select).set(wire.PropOptions, options).set(wire.PropSelected, selected)
}

func Progress(value float64) *Node { return newNode(wire.Progress).set(wire.PropValue, value) }

func Slider(min, max, value float64) *Node {
	return newNode(wire.Slider).set(wire.PropMin, min).set(wire.PropMax, max).set(wire.PropValue, value)
}

func Radio(options []string, selected int) *Node {
	return newNode(wire.Radio).set(wire.PropOptions, options).set(wire.PropSelected, selected)
}

func TabBar(options []string, selected int) *Node {
	return newNode(wire.Tabs).set(wire.PropOptions, options).set(wire.PropSelected, selected)
}

func (n *Node) Step(s float64) *Node { return n.set(wire.PropStep, s) }

func (n *Node) SetProgress(v float64) *Node { return n.set(wire.PropValue, v) }

func (n *Node) OnSlide(fn func(v float64)) *Node {
	n.onSlide = fn
	return n.subscribe(wire.EvInput)
}

func (n *Node) OnSlideEnd(fn func(v float64)) *Node {
	n.onSlideEnd = fn
	return n.subscribe(wire.EvCommit)
}

func Dialog(title string) *Node {
	return newNode(wire.Dialog).set(wire.PropTitle, title).
		Anchor(A{Left: Px(0), Right: Px(0), Top: Px(0), Bottom: Px(0)})
}

func HSplit() *Node { return newNode(wire.Split).set(wire.PropAxis, "h") }
func VSplit() *Node { return newNode(wire.Split).set(wire.PropAxis, "v") }

type FX struct {
	Frag     string
	Animate  bool
	Uniforms map[string]float64
}

func fxProps(fx FX) map[string]any {
	m := map[string]any{"frag": fx.Frag}
	if fx.Animate {
		m["animate"] = true
	}
	if len(fx.Uniforms) > 0 {
		m["uniforms"] = fx.Uniforms
	}
	return m
}

func (n *Node) Effect(fx FX) *Node { return n.set(wire.PropEffect, fxProps(fx)) }

func (n *Node) ClearEffect() *Node { return n.set(wire.PropEffect, nil) }

func Shader(fx FX) *Node {
	sh := newNode(wire.Shader).set(wire.PropFrag, fx.Frag)
	if fx.Animate {
		sh.set(wire.PropAnimate, true)
	}
	if len(fx.Uniforms) > 0 {
		sh.set(wire.PropUniforms, fx.Uniforms)
	}
	return sh
}

func Glass() *Node { return newNode(wire.Glass) }

func Veil() *Node {
	return newNode(wire.Veil).Anchor(A{Left: Px(0), Right: Px(0), Top: Px(0), Bottom: Px(0)})
}

func (n *Node) HoverFill(c string) *Node { return n.set(wire.PropHoverFill, c) }

func (n *Node) OnPick(fn func(x, y float64, target *Node)) *Node {
	n.onPick = fn
	return n.subscribe(wire.EvPick)
}

func (n *Node) OnDragTo(fn func(x, y float64)) *Node {
	n.onDragTo = fn
	return n.subscribe(wire.EvDrag)
}

func (n *Node) OnWheel(fn func(x, y, dx, dy float64)) *Node {
	n.onWheel = fn
	return n.subscribe(wire.EvWheel)
}

func (n *Node) OnRightPick(fn func(x, y float64)) *Node {
	n.onRPick = fn
	return n.subscribe(wire.EvRPick)
}

func (n *Node) OnRightDragTo(fn func(x, y float64)) *Node {
	n.onRDrag = fn
	return n.subscribe(wire.EvRDrag)
}

func (n *Node) OnRightDrop(fn func(x, y float64)) *Node {
	n.onRDrop = fn
	return n.subscribe(wire.EvRDrop)
}

func (n *Node) OnDrop(fn func(x, y float64)) *Node {
	n.onDrop = fn
	return n.subscribe(wire.EvDrop)
}

const (
	URate     = wire.URate
	URateEase = wire.URateEase
	UFPS      = wire.UFPS
)

func (n *Node) SetUniforms(u map[string]float64) *Node {
	n.props[wire.PropUniforms] = mergedUniforms(n.props[wire.PropUniforms], u)
	if n.sess != nil {
		n.sess.queueSet(n.id, wire.PropUniforms, u)
	}
	return n
}

func (n *Node) SetUniform(k string, v float64) *Node {
	return n.SetUniforms(map[string]float64{k: v})
}

func mergedUniforms(old any, add map[string]float64) map[string]float64 {
	prev, _ := old.(map[string]float64)
	merged := make(map[string]float64, len(prev)+len(add))
	for k, v := range prev {
		merged[k] = v
	}
	for k, v := range add {
		merged[k] = v
	}
	return merged
}

type Align string

const (
	AlignStart   Align = "start"
	AlignCenter  Align = "center"
	AlignEnd     Align = "end"
	AlignStretch Align = "stretch"
)

var aligns = []Align{AlignStart, AlignCenter, AlignEnd, AlignStretch}

type GridCol struct {
	Px     float64
	Weight float64
	Align  Align
}

func Grid(cols []GridCol) *Node { return newNode(wire.Grid).SetColumns(cols) }

func (n *Node) SetColumns(cols []GridCol) *Node {
	arr := make([]map[string]any, 0, len(cols))
	for _, c := range cols {
		m := map[string]any{}
		switch {
		case c.Px > 0:
			m["kind"] = "fixed"
			m["px"] = c.Px
		case c.Weight > 0:
			m["kind"] = "fill"
			m["weight"] = c.Weight
		default:
			m["kind"] = "content"
		}
		if c.Align != "" {
			mustBeOneOf("grid column align", c.Align, aligns...)
			m["align"] = string(c.Align)
		}
		arr = append(arr, m)
	}
	return n.set(wire.PropColumns, arr)
}

type ColKind string

const (
	ColText     ColKind = ""
	ColButton   ColKind = "button"
	ColCheckbox ColKind = "checkbox"
	ColProgress ColKind = "progress"
)

type Col struct {
	Key, Title    string
	Weight, Width float64
	Kind          ColKind
}

func Table(cols []Col, rowCount int) *Node {
	n := newNode(wire.Table).set(wire.PropColumns, colSpecs(cols)).set(wire.PropRowCount, rowCount)
	return n.subscribe(wire.EvVisibleRange)
}

func colSpecs(cols []Col) []map[string]any {
	arr := make([]map[string]any, 0, len(cols))
	for _, c := range cols {
		m := map[string]any{"key": c.Key, "title": c.Title}
		if c.Width > 0 {
			m["width"] = c.Width
		} else if c.Weight > 0 {
			m["weight"] = c.Weight
		}
		if c.Kind != "" {
			mustBeOneOf("column kind", c.Kind, ColButton, ColCheckbox, ColProgress)
			m["kind"] = string(c.Kind)
		}
		arr = append(arr, m)
	}
	return arr
}

func (n *Node) Add(child *Node) *Node { return n.Insert(len(n.kids), child) }

func (n *Node) Insert(i int, child *Node) *Node {
	for p := n; p != nil; p = p.parent {
		if p == child {
			panic("caution: cannot add a node under itself")
		}
	}
	moving := child.sess != nil && child.sess == n.sess
	if moving {
		child.unlink()
	} else if child.parent != nil {
		child.Remove()
	}
	i = max(0, min(i, len(n.kids)))
	child.parent = n
	n.kids = slices.Insert(n.kids, i, child)
	switch {
	case moving:
		n.sess.queueMove(child.id, n.id, i)
	case n.sess != nil:
		n.sess.attach(child)
		n.sess.queueInsert(n.id, i, child)
	}
	return child
}

func (n *Node) Kids(kids ...*Node) *Node {
	for _, k := range kids {
		n.Add(k)
	}
	return n
}

func (n *Node) SetKids(want ...*Node) *Node {
	wanted := make(map[*Node]bool, len(want))
	for _, k := range want {
		if wanted[k] {
			panic("caution: SetKids got the same node twice")
		}
		wanted[k] = true
	}
	for _, k := range n.Children() {
		if !wanted[k] {
			k.Remove()
		}
	}
	at := make(map[*Node]int, len(n.kids))
	for i, k := range n.kids {
		at[k] = i
	}
	var seq, idx []int
	for i, k := range want {
		if p, ok := at[k]; ok {
			seq, idx = append(seq, p), append(idx, i)
		}
	}
	stay := make(map[*Node]bool, len(seq))
	for _, j := range increasingRun(seq) {
		stay[want[idx[j]]] = true
	}
	for i, k := range want {
		if stay[k] {
			continue
		}
		pos := 0
		if i > 0 {
			pos = slices.Index(n.kids, want[i-1]) + 1
		}
		if c := slices.Index(n.kids, k); c >= 0 && c < pos {
			pos--
		}
		n.Insert(pos, k)
	}
	return n
}

func increasingRun(seq []int) []int {
	var tails []int
	prev := make([]int, len(seq))
	for i, v := range seq {
		j, _ := slices.BinarySearchFunc(tails, v, func(t, v int) int { return seq[t] - v })
		prev[i] = -1
		if j > 0 {
			prev[i] = tails[j-1]
		}
		if j == len(tails) {
			tails = append(tails, i)
		} else {
			tails[j] = i
		}
	}
	out := make([]int, len(tails))
	if len(tails) > 0 {
		k := tails[len(tails)-1]
		for i := len(out) - 1; i >= 0; i-- {
			out[i] = k
			k = prev[k]
		}
	}
	return out
}

func (n *Node) unlink() {
	if p := n.parent; p != nil {
		p.kids = slices.DeleteFunc(p.kids, func(k *Node) bool { return k == n })
		n.parent = nil
	}
}

func (n *Node) Remove() {
	n.unlink()
	if n.sess != nil {
		n.sess.queueRemove(n.id)
		n.sess.detach(n)
	}
}

func (n *Node) set(k string, v any) *Node {
	if old, ok := n.props[k]; ok && !clientOwned[k] && same(old, v) {
		return n
	}
	n.props[k] = v
	if n.sess != nil {
		n.sess.queueSet(n.id, k, v)
	}
	return n
}

func (n *Node) echo(k string, v any) { n.props[k] = v }

// the client changes these itself, so props may not match what it shows
var clientOwned = map[string]bool{
	wire.PropChecked: true, wire.PropValue: true, wire.PropSelected: true, wire.PropSelectedKey: true,
	wire.PropSortKey: true, wire.PropSortDir: true, wire.PropPos: true,
}

// pointers, slices and maps may have been changed in place since the last set
func same(old, v any) bool {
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

func (n *Node) Type() wire.Type { return n.typ }

func (n *Node) Parent() *Node { return n.parent }

func (n *Node) Children() []*Node { return append([]*Node(nil), n.kids...) }

func (n *Node) Prop(k string) any { return n.props[k] }

func (n *Node) PropKeys() []string {
	keys := make([]string, 0, len(n.props))
	for k := range n.props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (n *Node) SetProp(k string, v any) *Node { return n.set(k, v) }

func (n *Node) Clear() *Node {
	for _, k := range n.Children() {
		k.Remove()
	}
	return n
}

type Span struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Mono      bool   `json:"mono,omitempty"`
	Color     string `json:"color,omitempty"`
	Bg        string `json:"bg,omitempty"`
	Action    string `json:"action,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Tip       string `json:"tip,omitempty"`
	Font      string `json:"font,omitempty"`
}

func RichText(spans ...Span) *Node { return newNode(wire.RichText).set(wire.PropSpans, spans) }

func (n *Node) OnClick(fn func()) *Node { n.onClick = fn; return n.subscribe(wire.EvClick) }

func (n *Node) OnSpanClick(fn func(action string)) *Node {
	n.onSpanClick = fn
	return n.subscribe(wire.EvSpanClick)
}
func (n *Node) OnToggle(fn func(bool)) *Node {
	n.onToggle = fn
	return n.subscribe(wire.EvToggle)
}

func (n *Node) OnInput(fn func(string)) *Node {
	n.onInput = fn
	return n.subscribe(wire.EvInput)
}

func (n *Node) OnCommit(fn func(string)) *Node {
	n.onCommit = fn
	return n.subscribe(wire.EvCommit)
}

func (n *Node) OnSubmit(fn func(string)) *Node {
	n.onSubmit = fn
	return n.subscribe(wire.EvSubmit)
}

func (n *Node) OnNav(fn func(dir int)) *Node {
	n.onNav = fn
	return n.subscribe(wire.EvNav)
}

func (n *Node) OnHeight(fn func(h float64)) *Node {
	n.onHeight = fn
	return n.subscribe(wire.EvHeight)
}

func (n *Node) OnTab(fn func(shift bool, value string, caret int) bool) *Node {
	n.onTab = fn
	return n.subscribe(wire.EvTab)
}

func (n *Node) OnLargePaste(fn func(text string) string) *Node {
	n.onLargePaste = fn
	return n.subscribe(wire.EvLargePaste)
}

func (n *Node) OnSelect(fn func(index int)) *Node {
	n.onSelect = fn
	return n.subscribe(wire.EvSelect)
}

func (n *Node) OnDismiss(fn func()) *Node {
	n.onDismiss = fn
	return n.subscribe(wire.EvDismiss)
}

func (n *Node) CardSize(w, h float64) *Node {
	return n.set(wire.PropCardWidth, w).set(wire.PropCardHeight, h)
}

func (n *Node) SplitPos(px float64) *Node { return n.set(wire.PropPos, px) }

func (n *Node) SplitPinEnd() *Node { return n.set(wire.PropPinEnd, true) }

func (n *Node) SplitMin(first, second float64) *Node {
	return n.set(wire.PropMinA, first).set(wire.PropMinB, second)
}

func (n *Node) OnSplitResize(fn func(pos float64)) *Node {
	n.onSplitResize = fn
	return n.subscribe(wire.EvSplitResize)
}

func (n *Node) subscribe(ev wire.Event) *Node {
	on, _ := n.props[wire.PropOn].([]wire.Event)
	for _, e := range on {
		if e == ev {
			return n
		}
	}
	return n.set(wire.PropOn, append(on, ev))
}

type A struct {
	Left, Right, Top, Bottom, CenterX, CenterY *float64
}

func Px(v float64) *float64 { return &v }

func (n *Node) Anchor(a A) *Node {
	m := map[string]any{}
	put := func(k string, v *float64) {
		if v != nil {
			m[k] = *v
		}
	}
	put("left", a.Left)
	put("right", a.Right)
	put("top", a.Top)
	put("bottom", a.Bottom)
	put("centerX", a.CenterX)
	put("centerY", a.CenterY)
	return n.set(wire.PropAnchors, m)
}

func (n *Node) Frame(x, y, w, h float64) *Node { return n.set(wire.PropFrame, []float64{x, y, w, h}) }

type Dock string

const (
	DockTop    Dock = "top"
	DockBottom Dock = "bottom"
	DockLeft   Dock = "left"
	DockRight  Dock = "right"
	DockFill   Dock = "fill"
)

func (n *Node) Dock(side Dock) *Node {
	mustBeOneOf("dock side", side, DockTop, DockBottom, DockLeft, DockRight, DockFill)
	return n.set(wire.PropDock, string(side))
}

func (n *Node) WindowDrag() *Node { return n.set(wire.PropWindowDrag, true) }
func (n *Node) W(w float64) *Node { return n.set(wire.PropWidth, w) }
func (n *Node) H(h float64) *Node { return n.set(wire.PropHeight, h) }
func (n *Node) Fill(weight float64) *Node {
	return n.set(wire.PropStack, map[string]any{"kind": "fill", "weight": weight})
}
func (n *Node) Fixed(px float64) *Node {
	return n.set(wire.PropStack, map[string]any{"kind": "fixed", "px": px})
}
func (n *Node) Clips() *Node { return n.set(wire.PropClips, true) }

func (n *Node) NoFade() *Node { return n.set(wire.PropNoFade, true) }

func (n *Node) FadeIn(d time.Duration) *Node { return n.set(wire.PropFadeIn, d.Milliseconds()) }

func (n *Node) FadeOut(d time.Duration) *Node { return n.set(wire.PropFadeOut, d.Milliseconds()) }

func (n *Node) SlideIn(d time.Duration) *Node { return n.set(wire.PropSlideIn, d.Milliseconds()) }

func (n *Node) SlideOut(d time.Duration) *Node { return n.set(wire.PropSlideOut, d.Milliseconds()) }

func (n *Node) Pad(p float64) *Node     { return n.set(wire.PropPadding, p) }
func (n *Node) Gap(g float64) *Node     { return n.set(wire.PropSpacing, g) }
func (n *Node) DockGap(g float64) *Node { return n.set(wire.PropGap, g) }
func (n *Node) Align(a Align) *Node {
	mustBeOneOf("align", a, aligns...)
	return n.set(wire.PropAlign, string(a))
}
func (n *Node) InsetBottom(v float64) *Node { return n.set(wire.PropInsetBottom, v) }
func (n *Node) ColGap(g float64) *Node      { return n.set(wire.PropColGap, g) }
func (n *Node) RowGap(g float64) *Node      { return n.set(wire.PropRowGap, g) }

func (n *Node) StickBottom() *Node { return n.set(wire.PropStickBottom, true) }

func (n *Node) Span(cols int) *Node { return n.set(wire.PropSpan, cols) }

func (n *Node) Bg(c string) *Node    { return n.set(wire.PropBg, c) }
func (n *Node) Color(c string) *Node { return n.set(wire.PropColor, c) }
func (n *Node) Border(c string, width float64) *Node {
	return n.set(wire.PropBorderColor, c).set(wire.PropBorderWidth, width)
}
func (n *Node) Radius(r float64) *Node { return n.set(wire.PropRadius, r) }
func (n *Node) RadiusCorners(tl, tr, br, bl float64) *Node {
	return n.set(wire.PropRadius, map[string]any{"tl": tl, "tr": tr, "br": br, "bl": bl})
}
func (n *Node) Shadow(blur, dx, dy float64, c string) *Node {
	return n.set(wire.PropShadow, map[string]any{"blur": blur, "dx": dx, "dy": dy, "color": c})
}

func (n *Node) FontSize(s float64) *Node { return n.set(wire.PropSize, s) }
func (n *Node) Weight(w int) *Node       { return n.set(wire.PropWeight, w) }
func (n *Node) Italic() *Node            { return n.set(wire.PropItalic, true) }
func (n *Node) Mono() *Node              { return n.set(wire.PropMono, true) }

func (n *Node) Font(family string) *Node { return n.set(wire.PropFont, family) }
func (n *Node) Sensitive() *Node         { return n.set(wire.PropSensitive, true) }
func (n *Node) Selectable() *Node        { return n.set(wire.PropSelectable, true) }
func (n *Node) ClickThrough() *Node      { return n.set(wire.PropClickThrough, true) }
func (n *Node) SingleLine() *Node        { return n.set(wire.PropSingleLine, true) }
func (n *Node) Primary() *Node           { return n.set(wire.PropPrimary, true) }
func (n *Node) Default() *Node           { return n.set(wire.PropDefault, true) }

func (n *Node) Wrap() *Node { return n.set(wire.PropWrap, true) }

func (n *Node) Tip(s string) *Node { return n.set(wire.PropTip, s) }

type MouseCursor string

const (
	MouseArrow     MouseCursor = "arrow"
	MousePointer   MouseCursor = "pointer"
	MouseText      MouseCursor = "text"
	MouseColResize MouseCursor = "col-resize"
	MouseRowResize MouseCursor = "row-resize"
)

func (n *Node) MouseCursor(c MouseCursor) *Node { return n.set(wire.PropMouseCursor, string(c)) }

func (n *Node) Sound(token string) *Node { return n.set(wire.PropSound, token) }

type ContextItem struct {
	Title    string
	Sep      bool
	Checked  bool
	Disabled bool
	OnPick   func()
}

func contextSpecs(items []ContextItem) ([]any, map[int]func()) {
	specs := make([]any, 0, len(items))
	handlers := map[int]func(){}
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
		handlers[id] = it.OnPick
	}
	return specs, handlers
}

func (n *Node) Context(items ...ContextItem) *Node {
	specs, handlers := contextSpecs(items)
	n.contextHandlers = handlers
	n.set(wire.PropContext, specs)
	return n.subscribe(wire.EvContext)
}

func (n *Node) PopMenu(items ...ContextItem) *Node {
	specs, handlers := contextSpecs(items)
	n.popMenuHandlers = handlers
	n.set(wire.PropPopMenu, specs)
	return n.subscribe(wire.EvPopMenu)
}

type SelectionItem struct {
	Title  string
	Sep    bool
	OnPick func(start, end int)
}

func (n *Node) SelectionContext(items ...SelectionItem) *Node {
	specs := make([]any, 0, len(items))
	n.selectionHandlers = map[int]func(int, int){}
	id := 0
	for _, it := range items {
		if it.Sep {
			specs = append(specs, map[string]any{"sep": true})
			continue
		}
		id++
		specs = append(specs, map[string]any{"id": id, "title": it.Title})
		n.selectionHandlers[id] = it.OnPick
	}
	n.set(wire.PropSelectionContext, specs)
	return n.subscribe(wire.EvSelContext)
}

func (n *Node) Rows(lines int) *Node    { return n.set(wire.PropRows, lines) }
func (n *Node) MaxRows(lines int) *Node { return n.set(wire.PropMaxRows, lines) }
func (n *Node) EnterSends() *Node       { return n.set(wire.PropEnterSends, true) }

func (n *Node) NavKeys(on bool) *Node { return n.set(wire.PropNavKeys, on) }

func (n *Node) Debounce(d time.Duration) *Node {
	return n.set(wire.PropDebounce, float64(d)/float64(time.Millisecond))
}

func (n *Node) SetText(s string) *Node       { return n.set(wire.PropText, s) }
func (n *Node) SetSpans(spans ...Span) *Node { return n.set(wire.PropSpans, spans) }
func (n *Node) SetLabel(s string) *Node      { return n.set(wire.PropLabel, s) }
func (n *Node) SetChecked(b bool) *Node      { return n.set(wire.PropChecked, b) }
func (n *Node) SetDisabled(b bool) *Node     { return n.set(wire.PropDisabled, b) }
func (n *Node) SetColor(c string) *Node      { return n.set(wire.PropColor, c) }
func (n *Node) Placeholder(s string) *Node   { return n.set(wire.PropPlaceholder, s) }

func (n *Node) SetValue(s string) *Node { return n.set(wire.PropValue, s) }

type Fit string

const (
	FitContain Fit = "contain"
	FitCover   Fit = "cover"
	FitFill    Fit = "fill"
)

func (n *Node) Fit(mode Fit) *Node {
	mustBeOneOf("fit", mode, FitContain, FitCover, FitFill)
	return n.set(wire.PropFit, string(mode))
}

func (n *Node) Alt(s string) *Node { return n.set(wire.PropAlt, s) }

func (n *Node) SetSrc(s string) *Node { return n.set(wire.PropSrc, s) }

func (n *Node) Focus() *Node {
	if n.sess == nil {
		n.wantsFocus = true
		return n
	}
	n.sess.focus = n
	n.sess.focusPending = true
	return n
}

func (n *Node) Bounds(fn func(x, y, w, h float64)) {
	n.onBounds = fn
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdBounds, nil)
	}
}

func (n *Node) Reveal() *Node {
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdReveal, nil)
	}
	return n
}

func (n *Node) ClearValue() *Node {
	n.props[wire.PropValue] = ""
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdClear, nil)
	}
	return n
}

func (n *Node) SetValueNow(v string) *Node {
	n.props[wire.PropValue] = v
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdValue, v)
	}
	return n
}

func (n *Node) RowsFunc(fn func(start, end int) [][]string) *Node {
	n.rowsFn = fn
	return n
}

type SortDir string

const (
	SortAsc  SortDir = "asc"
	SortDesc SortDir = "desc"
)

func (n *Node) SortBy(key string, dir SortDir) *Node {
	mustBeOneOf("sort direction", dir, SortAsc, SortDesc)
	return n.set(wire.PropSortKey, key).set(wire.PropSortDir, string(dir))
}

func (n *Node) OnSort(fn func(key string, asc bool)) *Node {
	n.onSort = fn
	return n.subscribe(wire.EvSort)
}

func (n *Node) OnRowSelect(fn func(row int)) *Node {
	n.onRowSelect = fn
	return n.subscribe(wire.EvRowSelect)
}

func (n *Node) RowKey(col int) *Node { return n.set(wire.PropRowKey, col) }

func (n *Node) OnRowSelectKey(fn func(key string, row int)) *Node {
	n.onRowSelectKey = fn
	return n.subscribe(wire.EvRowSelect)
}

func (n *Node) OnRowActivate(fn func(row int)) *Node {
	n.onRowActivate = fn
	return n.subscribe(wire.EvRowActivate)
}

func (n *Node) OnRowActivateKey(fn func(key string, row int)) *Node {
	n.onRowActivateKey = fn
	return n.subscribe(wire.EvRowActivate)
}

func (n *Node) OnColResize(fn func(key string, width float64)) *Node {
	n.onColResize = fn
	return n.subscribe(wire.EvColResize)
}

func (n *Node) RowHeight(h float64) *Node { return n.set(wire.PropRowHeight, h) }

func (n *Node) SetRowCount(c int) *Node {
	n.set(wire.PropRowCount, c)
	return n.RefreshRows()
}

func (n *Node) SetSelected(row int) *Node { return n.set(wire.PropSelected, row) }

func (n *Node) SetSelectedKey(key string) *Node { return n.set(wire.PropSelectedKey, key) }

func (n *Node) RefreshRows() *Node {
	if n.sess != nil && n.hasRange {
		if rows, meta := n.rowsWindow(n.lastStart, n.lastEnd); rows != nil {
			n.sess.queueRows(n.id, n.lastStart, rows, meta, true)
		}
	}
	return n
}

const maxRowWindow = 4096

func rowWindow(start, end int) (int, int) {
	start = min(max(start, 0), math.MaxInt32-maxRowWindow)
	return start, min(max(end, start-1), start+maxRowWindow-1)
}

func (n *Node) rowsWindow(start, end int) ([][]string, []map[string]any) {
	if count, ok := n.props[wire.PropRowCount].(int); ok {
		end = max(min(end, count-1), start-1)
	}
	if n.typ == wire.Tree {
		return n.treeRowsWindow(start, end)
	}
	if n.rowsFn == nil {
		return nil, nil
	}
	return n.rowsFn(start, end), nil
}

type TreeItem struct {
	Key   string
	Cells []string
	Kids  []TreeItem
}

type flatRow struct {
	key        string
	cells      []string
	depth      int
	expandable bool
	expanded   bool
}

func Tree(cols []Col, items []TreeItem) *Node {
	n := newNode(wire.Tree).set(wire.PropColumns, colSpecs(cols))
	n.treeOpen = map[string]bool{}
	n.SetTreeItems(items)
	n.subscribe(wire.EvVisibleRange)
	return n.subscribe(wire.EvToggle)
}

func (n *Node) SetTreeItems(items []TreeItem) *Node {
	n.treeItems = items
	n.reflatten()
	return n.RefreshRows()
}

func (n *Node) OnRowToggle(fn func(key string, expanded bool)) *Node {
	n.onTreeToggle = fn
	return n
}

func (n *Node) OnCellActivate(fn func(row int, key, col, value string)) *Node {
	n.onCellActivate = fn
	return n.subscribe(wire.EvCellActivate)
}

func (n *Node) Expand(keys ...string) *Node {
	for _, k := range keys {
		n.treeOpen[k] = true
	}
	n.reflatten()
	return n.RefreshRows()
}

func (n *Node) Collapse(keys ...string) *Node {
	for _, k := range keys {
		delete(n.treeOpen, k)
	}
	n.reflatten()
	return n.RefreshRows()
}

func (n *Node) toggleTreeRow(key string) {
	if !slices.ContainsFunc(n.treeFlat, func(r flatRow) bool { return r.key == key && r.expandable }) {
		return
	}
	if n.treeOpen[key] {
		delete(n.treeOpen, key)
	} else {
		n.treeOpen[key] = true
	}
	n.reflatten()
	n.RefreshRows()
	if n.onTreeToggle != nil {
		n.onTreeToggle(key, n.treeOpen[key])
	}
}

func (n *Node) reflatten() {
	n.treeFlat = n.treeFlat[:0]
	var walk func(items []TreeItem, depth int)
	walk = func(items []TreeItem, depth int) {
		for _, it := range items {
			open := n.treeOpen[it.Key] && len(it.Kids) > 0
			n.treeFlat = append(n.treeFlat, flatRow{
				key: it.Key, cells: it.Cells, depth: depth,
				expandable: len(it.Kids) > 0, expanded: open,
			})
			if open {
				walk(it.Kids, depth+1)
			}
		}
	}
	walk(n.treeItems, 0)
	n.set(wire.PropRowCount, len(n.treeFlat))
}

func (n *Node) treeRowsWindow(start, end int) ([][]string, []map[string]any) {
	if start < 0 {
		start = 0
	}
	rows := make([][]string, 0, max(0, end-start+1))
	meta := make([]map[string]any, 0, cap(rows))
	for i := start; i <= end && i < len(n.treeFlat); i++ {
		f := n.treeFlat[i]
		rows = append(rows, f.cells)
		m := map[string]any{"key": f.key, "d": f.depth}
		if f.expandable {
			m["k"] = true
			if f.expanded {
				m["x"] = true
			}
		}
		meta = append(meta, m)
	}
	return rows, meta
}

type nodeJSON struct {
	ID   int            `json:"id"`
	Type wire.Type      `json:"type"`
	P    map[string]any `json:"p,omitempty"`
	Kids []nodeJSON     `json:"kids,omitempty"`
}

func (n *Node) toJSON() nodeJSON {
	j := nodeJSON{ID: n.id, Type: n.typ, P: n.props}
	for _, k := range n.kids {
		j.Kids = append(j.Kids, k.toJSON())
	}
	return j
}

func mustBeOneOf[T ~string](what string, v T, allowed ...T) {
	if !slices.Contains(allowed, v) {
		panic(fmt.Sprintf("caution: %s %q is not one of %q", what, v, allowed))
	}
}
