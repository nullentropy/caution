package caution

import (
	"strconv"

	"github.com/nullentropy/caution/wire"
)

type TermGridNode struct{ box[*TermGridNode] }

func TermGrid() *TermGridNode { return mk[TermGridNode](kTermGrid) }

func (n *TermGridNode) FontSize(s float64) *TermGridNode { return n.put(wire.PropFontSize, s) }
func (n *TermGridNode) Font(family string) *TermGridNode { return n.put(wire.PropFont, family) }
func (n *TermGridNode) Pad(p float64) *TermGridNode      { return n.put(wire.PropPad, p) }
func (n *TermGridNode) Fg(c string) *TermGridNode        { return n.put(wire.PropFg, c) }
func (n *TermGridNode) Bg(c string) *TermGridNode        { return n.put(wire.PropBg, c) }

type TermRun struct {
	X          int        `json:"x"`
	Text       string     `json:"t"`
	Cells      int        `json:"w,omitempty"`
	Fg         string     `json:"f,omitempty"`
	Bg         string     `json:"b,omitempty"`
	Bold       bool       `json:"bo,omitempty"`
	Italic     bool       `json:"it,omitempty"`
	Faint      bool       `json:"fa,omitempty"`
	Under      bool       `json:"u,omitempty"`
	UnderStyle UnderStyle `json:"us,omitempty"`
	UnderColor string     `json:"uc,omitempty"`
	Strike     bool       `json:"s,omitempty"`
}

type UnderStyle string

const (
	UnderSingle UnderStyle = "single"
	UnderDouble UnderStyle = "double"
	UnderCurly  UnderStyle = "curly"
	UnderDotted UnderStyle = "dotted"
	UnderDashed UnderStyle = "dashed"
)

type TermCursor struct {
	X       int         `json:"x"`
	Y       int         `json:"y"`
	Cells   int         `json:"w,omitempty"`
	Visible bool        `json:"v"`
	Blink   bool        `json:"blink,omitempty"`
	Shape   CursorShape `json:"shape,omitempty"`
	Ch      string      `json:"ch,omitempty"`
	Fg      string      `json:"f,omitempty"`
	Bg      string      `json:"b,omitempty"`
}

type CursorShape string

const (
	CursorBlock     CursorShape = "block"
	CursorBar       CursorShape = "bar"
	CursorUnderline CursorShape = "underline"
)

type TermInput struct {
	Key                    string
	Text                   string
	Paste                  bool
	Ctrl, Alt, Shift, Meta bool
}

type MouseKind string

const (
	MousePress   MouseKind = "press"
	MouseRelease MouseKind = "release"
	MouseDrag    MouseKind = "drag"
	MouseWheel   MouseKind = "wheel"
	MouseMotion  MouseKind = "motion"
)

type TermMouse struct {
	Kind             MouseKind
	X, Y, Button     int
	Dx, Dy           int
	Count            int
	Shift, Ctrl, Alt bool
}

type termHandlers struct {
	input func(TermInput)
	mouse func(TermMouse)
	size  func(cols, rows int)
	focus func(focused bool)
}

func (n *TermGridNode) termH() *termHandlers {
	if n.term == nil {
		n.own().term = &termHandlers{}
	}
	return n.term
}

func (n *TermGridNode) OnTermInput(fn func(TermInput)) *TermGridNode {
	n.termH().input = fn
	return n.on(wire.EvTermInput)
}

func (n *TermGridNode) OnTermMouse(fn func(TermMouse)) *TermGridNode {
	n.termH().mouse = fn
	return n.on(wire.EvTermMouse)
}

func (n *TermGridNode) OnTermFocus(fn func(focused bool)) *TermGridNode {
	n.termH().focus = fn
	return n.on(wire.EvTermFocus)
}

func (n *TermGridNode) OnGridSize(fn func(cols, rows int)) *TermGridNode {
	n.termH().size = fn
	return n.on(wire.EvGridSize)
}

func (n *TermGridNode) SetLines(lines map[int][]TermRun) *TermGridNode {
	p := make(map[string]any, len(lines))
	for y, runs := range lines {
		if runs == nil {
			runs = []TermRun{}
		}
		p[wire.PropLinePrefix+strconv.Itoa(y)] = runs
	}
	return n.setMany(p)
}

func (n *TermGridNode) SetTermCursor(c TermCursor) *TermGridNode { return n.put(wire.PropCursor, c) }

func (n *TermGridNode) setMany(p map[string]any) *TermGridNode {
	if len(p) == 0 {
		return n
	}
	for k, v := range p {
		n.props.put(k, v)
	}
	if n.sess != nil {
		n.sess.offLoop()
		n.sess.ops = append(n.sess.ops, n.sess.newSet(setOp{id: n.id, p: p}))
	}
	return n
}

func (n *Base) dispatchTerm(ev wire.Event, value any) {
	h := n.term
	if h == nil {
		return
	}
	v, _ := value.(map[string]any)
	b := func(k string) bool { x, _ := v[k].(bool); return x }
	s := func(k string) string { x, _ := v[k].(string); return x }
	switch ev {
	case wire.EvTermFocus:
		if f, ok := value.(bool); ok && h.focus != nil {
			h.focus(f)
		}
	case wire.EvTermInput:
		if h.input != nil {
			h.input(TermInput{
				Key: s("k"), Text: s("t"), Paste: b("paste"),
				Ctrl: b("ctrl"), Alt: b("alt"), Shift: b("shift"), Meta: b("meta"),
			})
		}
	case wire.EvTermMouse:
		if h.mouse != nil {
			h.mouse(TermMouse{
				Kind: MouseKind(s("kind")), X: toInt(v["x"]), Y: toInt(v["y"]),
				Button: toInt(v["button"]), Dx: toInt(v["dx"]), Dy: toInt(v["dy"]), Count: toInt(v["count"]),
				Shift: b("shift"), Ctrl: b("ctrl"), Alt: b("alt"),
			})
		}
	case wire.EvGridSize:
		if h.size != nil {
			if c, r := toInt(v["cols"]), toInt(v["rows"]); c > 0 && r > 0 {
				h.size(c, r)
			}
		}
	}
}
