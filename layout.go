package caution

import "github.com/nullentropy/caution/wire"

type A struct {
	Left, Right, Top, Bottom, CenterX, CenterY *float64
}

func Px(v float64) *float64 { return &v }

func Edges(inset float64) A {
	return A{Left: Px(inset), Right: Px(inset), Top: Px(inset), Bottom: Px(inset)}
}

func (b *Base) Anchor(a A) *Base {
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
	return b.set(wire.PropAnchor, m)
}

func (b *Base) Frame(x, y, w, h float64) *Base { return b.set(wire.PropFrame, []float64{x, y, w, h}) }

type DockSide string

const (
	DockTop    DockSide = "top"
	DockBottom DockSide = "bottom"
	DockLeft   DockSide = "left"
	DockRight  DockSide = "right"
	DockFill   DockSide = "fill"
)

func (b *Base) Dock(side DockSide) *Base {
	mustBeOneOf("dock side", side, DockTop, DockBottom, DockLeft, DockRight, DockFill)
	return b.set(wire.PropDock, string(side))
}

func (b *Base) Grow(weight float64) *Base {
	b.unset(wire.PropFixed)
	return b.set(wire.PropGrow, weight)
}

func (b *Base) Fixed(px float64) *Base {
	b.unset(wire.PropGrow)
	return b.set(wire.PropFixed, px)
}

func (b *Base) Width(w float64) *Base       { return b.set(wire.PropWidth, w) }
func (b *Base) Height(h float64) *Base      { return b.set(wire.PropHeight, h) }
func (b *Base) Span(cols int) *Base         { return b.set(wire.PropSpan, cols) }
func (b *Base) Clips(on ...bool) *Base      { return b.set(wire.PropClips, flag(on)) }
func (b *Base) WindowDrag(on ...bool) *Base { return b.set(wire.PropWindowDrag, flag(on)) }

func (b *Base) Hidden(on ...bool) *Base { return b.set(wire.PropHidden, flag(on)) }

func (n *node[T]) Anchor(a A) T               { n.base.Anchor(a); return n.typed }
func (n *node[T]) Frame(x, y, w, h float64) T { n.base.Frame(x, y, w, h); return n.typed }
func (n *node[T]) Dock(side DockSide) T       { n.base.Dock(side); return n.typed }
func (n *node[T]) Grow(weight float64) T      { n.base.Grow(weight); return n.typed }
func (n *node[T]) Fixed(px float64) T         { n.base.Fixed(px); return n.typed }
func (n *node[T]) Width(w float64) T          { return n.put(wire.PropWidth, w) }
func (n *node[T]) Height(h float64) T         { return n.put(wire.PropHeight, h) }
func (n *node[T]) Span(cols int) T            { return n.put(wire.PropSpan, cols) }
func (n *node[T]) Clips(on ...bool) T         { return n.put(wire.PropClips, flag(on)) }
func (n *node[T]) WindowDrag(on ...bool) T    { return n.put(wire.PropWindowDrag, flag(on)) }
func (n *node[T]) Hidden(on ...bool) T        { return n.put(wire.PropHidden, flag(on)) }

type Align string

const (
	AlignStart   Align = "start"
	AlignCenter  Align = "center"
	AlignEnd     Align = "end"
	AlignStretch Align = "stretch"
)

var aligns = []Align{AlignStart, AlignCenter, AlignEnd, AlignStretch}

type StackNode struct{ box[*StackNode] }

func VStack() *StackNode { return mk[StackNode](kVStack) }
func HStack() *StackNode { return mk[StackNode](kHStack) }

func (n *StackNode) Pad(p float64) *StackNode { return n.put(wire.PropPad, p) }
func (n *StackNode) Gap(g float64) *StackNode { return n.put(wire.PropGap, g) }

func (n *StackNode) Align(a Align) *StackNode {
	mustBeOneOf("align", a, aligns...)
	return n.put(wire.PropAlign, string(a))
}

type FlowNode struct{ box[*FlowNode] }

func Flow() *FlowNode { return mk[FlowNode](kFlow) }

func (n *FlowNode) Pad(p float64) *FlowNode    { return n.put(wire.PropPad, p) }
func (n *FlowNode) Gap(g float64) *FlowNode    { return n.put(wire.PropGap, g) }
func (n *FlowNode) RowGap(g float64) *FlowNode { return n.put(wire.PropRowGap, g) }

func (n *FlowNode) Align(a Align) *FlowNode {
	mustBeOneOf("align", a, aligns...)
	return n.put(wire.PropAlign, string(a))
}

type DockNode struct{ box[*DockNode] }

func Dock() *DockNode { return mk[DockNode](kDock) }

func (n *DockNode) Pad(p float64) *DockNode { return n.put(wire.PropPad, p) }
func (n *DockNode) Gap(g float64) *DockNode { return n.put(wire.PropGap, g) }

type ScrollNode struct{ holder[*ScrollNode] }

func Scroll() *ScrollNode { return mk[ScrollNode](kScroll) }

func (n *ScrollNode) InsetBottom(v float64) *ScrollNode { return n.put(wire.PropInsetBottom, v) }

func (n *ScrollNode) StickBottom(on ...bool) *ScrollNode {
	return n.put(wire.PropStickBottom, flag(on))
}

type GridCol struct {
	Fixed float64
	Grow  float64
	Align Align
}

type GridNode struct{ box[*GridNode] }

func Grid(cols []GridCol) *GridNode { return mk[GridNode](kGrid).SetColumns(cols) }

func (n *GridNode) SetColumns(cols []GridCol) *GridNode {
	arr := make([]map[string]any, 0, len(cols))
	for _, c := range cols {
		m := map[string]any{}
		switch {
		case c.Fixed > 0:
			m["fixed"] = c.Fixed
		case c.Grow > 0:
			m["grow"] = c.Grow
		}
		if c.Align != "" {
			mustBeOneOf("grid column align", c.Align, aligns...)
			m["align"] = string(c.Align)
		}
		arr = append(arr, m)
	}
	return n.put(wire.PropColumns, arr)
}

func (n *GridNode) ColGap(g float64) *GridNode { return n.put(wire.PropColGap, g) }
func (n *GridNode) RowGap(g float64) *GridNode { return n.put(wire.PropRowGap, g) }
