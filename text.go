package caution

import (
	"strings"
	"time"

	"github.com/nullentropy/caution/wire"
)

type LabelNode struct{ pressable[*LabelNode] }

func Label(text string) *LabelNode { return mk[LabelNode](kLabel).SetText(text) }

func (n *LabelNode) SetText(s string) *LabelNode      { return n.put(wire.PropText, s) }
func (n *LabelNode) FontSize(s float64) *LabelNode    { return n.put(wire.PropFontSize, s) }
func (n *LabelNode) Weight(w int) *LabelNode          { return n.put(wire.PropWeight, w) }
func (n *LabelNode) Italic(on ...bool) *LabelNode     { return n.put(wire.PropItalic, flag(on)) }
func (n *LabelNode) Mono(on ...bool) *LabelNode       { return n.put(wire.PropMono, flag(on)) }
func (n *LabelNode) Font(family string) *LabelNode    { return n.put(wire.PropFont, family) }
func (n *LabelNode) Color(c string) *LabelNode        { return n.put(wire.PropColor, c) }
func (n *LabelNode) Selectable(on ...bool) *LabelNode { return n.put(wire.PropSelectable, flag(on)) }
func (n *LabelNode) Wrap(on ...bool) *LabelNode       { return n.put(wire.PropWrap, flag(on)) }

func (n *LabelNode) Text() string {
	s, _ := n.props.get(wire.PropText).(string)
	return s
}

func (n *LabelNode) AppendText(s string) *LabelNode {
	if s == "" {
		return n
	}
	n.props.put(wire.PropText, n.own().tail.Append(n.Text(), s))
	if n.sess != nil {
		n.sess.queueAppend(&n.base, s, nil)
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

type RichTextNode struct{ pressable[*RichTextNode] }

func RichText(spans ...Span) *RichTextNode {
	return mk[RichTextNode](kRichText).put(wire.PropSpans, spans)
}

func (n *RichTextNode) FontSize(s float64) *RichTextNode { return n.put(wire.PropFontSize, s) }
func (n *RichTextNode) Font(family string) *RichTextNode { return n.put(wire.PropFont, family) }
func (n *RichTextNode) Color(c string) *RichTextNode     { return n.put(wire.PropColor, c) }
func (n *RichTextNode) Selectable(on ...bool) *RichTextNode {
	return n.put(wire.PropSelectable, flag(on))
}
func (n *RichTextNode) ClickThrough(on ...bool) *RichTextNode {
	return n.put(wire.PropClickThrough, flag(on))
}
func (n *RichTextNode) SingleLine(on ...bool) *RichTextNode {
	return n.put(wire.PropSingleLine, flag(on))
}

func (n *RichTextNode) Text() string {
	spans, _ := n.props.get(wire.PropSpans).([]Span)
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func (n *RichTextNode) SetSpans(spans ...Span) *RichTextNode {
	n.spansOwned = false
	return n.put(wire.PropSpans, spans)
}

func (n *RichTextNode) AppendText(s string) *RichTextNode {
	if s == "" {
		return n
	}
	return n.AppendSpans(Span{Text: s})
}

func (n *RichTextNode) AppendSpans(spans ...Span) *RichTextNode {
	if len(spans) == 0 {
		return n
	}
	old, _ := n.props.get(wire.PropSpans).([]Span)
	if !n.spansOwned {
		old = append(make([]Span, 0, len(old)+len(spans)+8), old...)
		n.spansOwned = true
	}
	for _, sp := range spans {
		if k := len(old); k > 0 && mergeableSpan(&old[k-1], &sp) {
			old[k-1].Text = n.own().tail.Append(old[k-1].Text, sp.Text)
		} else {
			old = append(old, sp)
		}
	}
	n.props.put(wire.PropSpans, old)
	if n.sess != nil {
		n.sess.queueAppend(&n.base, "", spans)
	}
	return n
}

func mergeableSpan(a, b *Span) bool {
	return a.Bold == b.Bold && a.Italic == b.Italic && a.Mono == b.Mono && a.Font == b.Font && a.Color == b.Color &&
		a.Bg == "" && b.Bg == "" && !a.Underline && !b.Underline && a.Action == "" && b.Action == "" && a.Tip == "" && b.Tip == ""
}

func (n *RichTextNode) OnSpanClick(fn func(action string)) *RichTextNode {
	n.own().onSpanClick = fn
	return n.on(wire.EvSpanClick)
}

type textInput[T any] struct{ pressable[T] }

type TextFieldNode struct{ textInput[*TextFieldNode] }
type TextAreaNode struct{ textInput[*TextAreaNode] }

func TextField(value string) *TextFieldNode {
	return mk[TextFieldNode](kTextField).SetValue(value).on(wire.EvInput)
}

func TextArea(value string) *TextAreaNode {
	return mk[TextAreaNode](kTextArea).SetValue(value).on(wire.EvInput)
}

func (n *textInput[T]) SetValue(s string) T    { return n.put(wire.PropValue, s) }
func (n *textInput[T]) Placeholder(s string) T { return n.put(wire.PropPlaceholder, s) }
func (n *textInput[T]) FontSize(s float64) T   { return n.put(wire.PropFontSize, s) }
func (n *textInput[T]) Mono(on ...bool) T      { return n.put(wire.PropMono, flag(on)) }
func (n *textInput[T]) Font(family string) T   { return n.put(wire.PropFont, family) }
func (n *textInput[T]) Radius(r float64) T     { return n.put(wire.PropRadius, r) }
func (n *textInput[T]) NavKeys(on ...bool) T   { return n.put(wire.PropNavKeys, flag(on)) }

func (n *textInput[T]) Secret(on ...bool) T { return n.put(wire.PropSecret, flag(on)) }

func (n *textInput[T]) Value() string {
	s, _ := n.props.get(wire.PropValue).(string)
	return s
}

func (n *textInput[T]) ClearValue() T {
	n.props.put(wire.PropValue, "")
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdClear, nil)
	}
	return n.typed
}

func (n *textInput[T]) SetValueNow(v string) T {
	n.props.put(wire.PropValue, v)
	if n.sess != nil {
		n.sess.queueCmd(n.id, wire.CmdValue, v)
	}
	return n.typed
}

func (n *textInput[T]) Debounce(d time.Duration) T {
	return n.put(wire.PropDebounce, float64(d)/float64(time.Millisecond))
}

func (n *textInput[T]) OnInput(fn func(string)) T {
	n.own().onInput = fn
	return n.on(wire.EvInput)
}

func (n *textInput[T]) OnCommit(fn func(string)) T {
	n.own().onCommit = fn
	return n.on(wire.EvCommit)
}

func (n *textInput[T]) OnSubmit(fn func(string)) T {
	n.own().onSubmit = fn
	return n.on(wire.EvSubmit)
}

func (n *textInput[T]) OnNav(fn func(dir int)) T {
	n.own().onNav = fn
	return n.on(wire.EvNav)
}

func (n *textInput[T]) OnDismiss(fn func()) T {
	n.own().onDismiss = fn
	return n.on(wire.EvDismiss)
}

func (n *textInput[T]) OnTab(fn func(shift bool, value string, caret int) bool) T {
	n.own().onTab = fn
	return n.on(wire.EvTab)
}

func (n *textInput[T]) OnLargePaste(fn func(text string) string) T {
	n.own().onLargePaste = fn
	return n.on(wire.EvLargePaste)
}

func (n *TextAreaNode) Rows(lines int) *TextAreaNode    { return n.put(wire.PropRows, lines) }
func (n *TextAreaNode) MaxRows(lines int) *TextAreaNode { return n.put(wire.PropMaxRows, lines) }
func (n *TextAreaNode) EnterSends(on ...bool) *TextAreaNode {
	return n.put(wire.PropEnterSends, flag(on))
}

func (n *TextAreaNode) OnHeight(fn func(h float64)) *TextAreaNode {
	n.own().onHeight = fn
	return n.on(wire.EvHeight)
}
