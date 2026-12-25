package caution

import "github.com/nullentropy/caution/wire"

type PanelNode struct{ box[*PanelNode] }

func Panel() *PanelNode { return mk[PanelNode](kPanel) }

func (n *PanelNode) Bg(c string) *PanelNode      { return n.put(wire.PropBg, c) }
func (n *PanelNode) Radius(r float64) *PanelNode { return n.put(wire.PropRadius, r) }

func (n *PanelNode) Border(c string, width float64) *PanelNode {
	return n.put(wire.PropBorder, map[string]any{"color": c, "width": width})
}

func (n *PanelNode) RadiusCorners(tl, tr, br, bl float64) *PanelNode {
	return n.put(wire.PropRadius, map[string]any{"tl": tl, "tr": tr, "br": br, "bl": bl})
}

func (n *PanelNode) Shadow(blur, dx, dy float64, c string) *PanelNode {
	return n.put(wire.PropShadow, map[string]any{"blur": blur, "dx": dx, "dy": dy, "color": c})
}

type ButtonNode struct{ pressable[*ButtonNode] }

func Button(label string) *ButtonNode { return mk[ButtonNode](kButton).SetLabel(label) }

type Icon string

const IconTrash Icon = "trash"

func IconButton(icon Icon, label string) *ButtonNode {
	return Button(label).put(wire.PropIcon, string(icon)).Tip(label)
}

func (n *ButtonNode) SetLabel(s string) *ButtonNode  { return n.put(wire.PropLabel, s) }
func (n *ButtonNode) Primary(on ...bool) *ButtonNode { return n.put(wire.PropPrimary, flag(on)) }
func (n *ButtonNode) Radius(r float64) *ButtonNode   { return n.put(wire.PropRadius, r) }
func (n *ButtonNode) Color(c string) *ButtonNode     { return n.put(wire.PropColor, c) }

func (n *ButtonNode) Default(on ...bool) *ButtonNode { return n.put(wire.PropDefault, flag(on)) }

type CheckboxNode struct{ pressable[*CheckboxNode] }

func Checkbox(label string, checked bool) *CheckboxNode {
	return mk[CheckboxNode](kCheckbox).SetLabel(label).SetChecked(checked).on(wire.EvToggle)
}

func (n *CheckboxNode) SetLabel(s string) *CheckboxNode { return n.put(wire.PropLabel, s) }
func (n *CheckboxNode) SetChecked(b bool) *CheckboxNode { return n.put(wire.PropChecked, b) }

func (n *CheckboxNode) Checked() bool {
	b, _ := n.props[wire.PropChecked].(bool)
	return b
}

func (n *CheckboxNode) OnToggle(fn func(bool)) *CheckboxNode {
	n.own().onToggle = fn
	return n.on(wire.EvToggle)
}

type ImageNode struct{ box[*ImageNode] }

func Image(src string) *ImageNode { return mk[ImageNode](kImage).SetSrc(src) }

type Fit string

const (
	FitContain Fit = "contain"
	FitCover   Fit = "cover"
	FitFill    Fit = "fill"
)

func (n *ImageNode) Fit(mode Fit) *ImageNode {
	mustBeOneOf("fit", mode, FitContain, FitCover, FitFill)
	return n.put(wire.PropFit, string(mode))
}

func (n *ImageNode) Alt(s string) *ImageNode     { return n.put(wire.PropAlt, s) }
func (n *ImageNode) SetSrc(s string) *ImageNode  { return n.put(wire.PropSrc, s) }
func (n *ImageNode) Radius(r float64) *ImageNode { return n.put(wire.PropRadius, r) }

type choice[T any] struct{ pressable[T] }

func (n *choice[T]) SetOptions(options []string) T { return n.put(wire.PropOptions, options) }
func (n *choice[T]) SetSelected(i int) T           { return n.put(wire.PropSelected, i) }
func (n *choice[T]) Selected() int                 { return selected(n.props) }

func (n *choice[T]) OnSelect(fn func(index int)) T {
	n.own().onSelect = fn
	return n.on(wire.EvSelect)
}

func selected(props map[string]any) int {
	if i, ok := props[wire.PropSelected].(int); ok {
		return i
	}
	return -1
}

type SelectNode struct{ choice[*SelectNode] }
type RadioNode struct{ choice[*RadioNode] }
type TabBarNode struct{ choice[*TabBarNode] }

func Select(options []string, selected int) *SelectNode {
	return mk[SelectNode](kSelect).SetOptions(options).SetSelected(selected).on(wire.EvSelect)
}

func Radio(options []string, selected int) *RadioNode {
	return mk[RadioNode](kRadio).SetOptions(options).SetSelected(selected).on(wire.EvSelect)
}

func TabBar(options []string, selected int) *TabBarNode {
	return mk[TabBarNode](kTabs).SetOptions(options).SetSelected(selected).on(wire.EvSelect)
}

type ProgressNode struct{ pressable[*ProgressNode] }

func Progress(value float64) *ProgressNode { return mk[ProgressNode](kProgress).SetValue(value) }

func (n *ProgressNode) SetValue(v float64) *ProgressNode { return n.put(wire.PropValue, v) }
func (n *ProgressNode) Value() float64                   { return number(n.props) }

func number(props map[string]any) float64 {
	f, _ := props[wire.PropValue].(float64)
	return f
}

type SliderNode struct{ pressable[*SliderNode] }

func Slider(min, max, value float64) *SliderNode {
	n := mk[SliderNode](kSlider).put(wire.PropMin, min).put(wire.PropMax, max)
	return n.SetValue(value).on(wire.EvInput)
}

func (n *SliderNode) Step(s float64) *SliderNode     { return n.put(wire.PropStep, s) }
func (n *SliderNode) SetValue(v float64) *SliderNode { return n.put(wire.PropValue, v) }
func (n *SliderNode) Value() float64                 { return number(n.props) }

func (n *SliderNode) OnSlide(fn func(v float64)) *SliderNode {
	n.own().onSlide = fn
	return n.on(wire.EvInput)
}

func (n *SliderNode) OnSlideEnd(fn func(v float64)) *SliderNode {
	n.own().onSlideEnd = fn
	return n.on(wire.EvCommit)
}

type DialogNode struct{ box[*DialogNode] }

func Dialog(title string) *DialogNode {
	return mk[DialogNode](kDialog).put(wire.PropTitle, title).Anchor(Edges(0))
}

func (n *DialogNode) CardSize(w, h float64) *DialogNode {
	return n.put(wire.PropCardSize, []float64{w, h})
}

func (n *DialogNode) OnDismiss(fn func()) *DialogNode {
	n.own().onDismiss = fn
	return n.on(wire.EvDismiss)
}

type SplitNode struct{ holder[*SplitNode] }

func HSplit() *SplitNode { return mk[SplitNode](kSplit).put(wire.PropAxis, "h") }
func VSplit() *SplitNode { return mk[SplitNode](kSplit).put(wire.PropAxis, "v") }

func (n *SplitNode) Pos(px float64) *SplitNode    { return n.put(wire.PropPos, px) }
func (n *SplitNode) PinEnd(on ...bool) *SplitNode { return n.put(wire.PropPinEnd, flag(on)) }

func (n *SplitNode) Min(first, second float64) *SplitNode {
	return n.put(wire.PropMin, []float64{first, second})
}

func (n *SplitNode) OnResize(fn func(pos float64)) *SplitNode {
	n.own().onResize = fn
	return n.on(wire.EvSplitResize)
}

type GlassNode struct{ box[*GlassNode] }

func Glass() *GlassNode { return mk[GlassNode](kGlass) }

func (n *GlassNode) HoverFill(c string) *GlassNode { return n.put(wire.PropHoverFill, c) }

func (n *GlassNode) OnPick(fn func(x, y float64, target Node)) *GlassNode {
	n.own().onPick = fn
	return n.on(wire.EvPick)
}

func (n *GlassNode) OnDragTo(fn func(x, y float64)) *GlassNode {
	n.own().onDragTo = fn
	return n.on(wire.EvDrag)
}

func (n *GlassNode) OnDrop(fn func(x, y float64)) *GlassNode {
	n.own().onDrop = fn
	return n.on(wire.EvDrop)
}

func (n *GlassNode) OnWheel(fn func(x, y, dx, dy float64)) *GlassNode {
	n.own().onWheel = fn
	return n.on(wire.EvWheel)
}

func (n *GlassNode) OnRightPick(fn func(x, y float64)) *GlassNode {
	n.own().onRPick = fn
	return n.on(wire.EvRPick)
}

func (n *GlassNode) OnRightDragTo(fn func(x, y float64)) *GlassNode {
	n.own().onRDrag = fn
	return n.on(wire.EvRDrag)
}

func (n *GlassNode) OnRightDrop(fn func(x, y float64)) *GlassNode {
	n.own().onRDrop = fn
	return n.on(wire.EvRDrop)
}

type VeilNode struct{ holder[*VeilNode] }

func Veil() *VeilNode { return mk[VeilNode](kVeil).Anchor(Edges(0)) }

func (n *VeilNode) OnDismiss(fn func()) *VeilNode {
	n.own().onDismiss = fn
	return n.on(wire.EvDismiss)
}
