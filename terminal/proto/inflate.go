package proto

import (
	"time"

	"github.com/nullentropy/caution/terminal/gfx"
	"github.com/nullentropy/caution/terminal/ui"
	"github.com/nullentropy/caution/wire"

	"github.com/rs/zerolog/log"
)

type props = map[string]any

type nodeJSON struct {
	ID   int        `json:"id"`
	Type wire.Type  `json:"type"`
	P    props      `json:"p"`
	Kids []nodeJSON `json:"kids"`
}

type EventSink interface {
	Event(id int, ev wire.Event, value any)
	Debounce(id int, ev wire.Event, value any, d time.Duration)
}

func num(v any) (float32, bool) {
	f, ok := v.(float64)
	return float32(f), ok
}

func numP(v any) *float32 {
	if f, ok := num(v); ok {
		return &f
	}
	return nil
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func boolean(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func set[T propType](p props, key string, dst *T) {
	var zero T
	setOr(p, key, dst, zero)
}

func setOr[T propType](p props, key string, dst *T, def T) {
	v, ok := p[key]
	if !ok {
		return
	}
	*dst = def
	f, isNum := num(v)
	switch d := any(dst).(type) {
	case *string:
		if s, ok := str(v); ok {
			*d = s
		}
	case *bool:
		if b, ok := boolean(v); ok {
			*d = b
		}
	case *float32:
		if isNum {
			*d = f
		}
	case **float32:
		if isNum {
			*d = &f
		}
	case *int:
		if isNum {
			*d = int(f)
		}
	}
}

type propType interface {
	string | bool | float32 | *float32 | int
}

func setOptions(p props, dst *[]string) {
	v, ok := p[wire.PropOptions].([]any)
	if !ok {
		return
	}
	*dst = (*dst)[:0]
	for _, o := range v {
		s, _ := str(o)
		*dst = append(*dst, s)
	}
}

func strOf(v any) string {
	s, _ := str(v)
	return s
}

func color(v any) *gfx.Color {
	s, ok := str(v)
	if !ok || s == "" {
		return nil
	}
	if s[0] == '$' {
		c := ui.Tok(s[1:])
		if c == nil {
			ui.WarnOnce("unknown theme token", s)
		}
		return c
	}
	if !gfx.ValidHex(s) {
		ui.WarnOnce("malformed hex color", s)
	}
	c := gfx.Hex(s)
	return &c
}

func radius(v any) (gfx.Corners, bool) {
	if f, ok := num(v); ok {
		return gfx.CornerRadius(f), true
	}
	if o, ok := v.(props); ok {
		g := func(k string) float32 {
			f, _ := num(o[k])
			return f
		}
		return gfx.Corners{TL: g("tl"), TR: g("tr"), BR: g("br"), BL: g("bl")}, true
	}
	return gfx.Corners{}, false
}

func anchors(v any) *ui.Anchors {
	o, ok := v.(props)
	if !ok {
		return nil
	}
	return &ui.Anchors{
		Left: numP(o["left"]), Right: numP(o["right"]),
		Top: numP(o["top"]), Bottom: numP(o["bottom"]),
		CenterX: numP(o["centerX"]), CenterY: numP(o["centerY"]),
	}
}

func frame(v any) *gfx.Rect {
	arr, ok := v.([]any)
	if !ok || len(arr) != 4 {
		return nil
	}
	var f [4]float32
	for i, n := range arr {
		val, ok := num(n)
		if !ok {
			return nil
		}
		f[i] = val
	}
	r := gfx.R(f[0], f[1], f[2], f[3])
	return &r
}

func floatMap(v any) map[string]float32 {
	out := map[string]float32{}
	if o, ok := v.(props); ok {
		for k, val := range o {
			if f, ok := num(val); ok {
				out[k] = f
			}
		}
	}
	return out
}

func effectSpec(v any) *ui.Effect {
	o, ok := v.(props)
	if !ok {
		return nil
	}
	frag, ok := str(o["frag"])
	if !ok || frag == "" {
		return nil
	}
	animate, _ := boolean(o["animate"])
	return &ui.Effect{Frag: frag, Uniforms: floatMap(o["uniforms"]), Animate: animate}
}

func stackSize(v any) (ui.StackSize, bool) {
	o, ok := v.(props)
	if !ok {
		return ui.StackSize{}, false
	}
	switch ui.SizeKind(strOf(o["kind"])) {
	case ui.SizeFixed:
		if px, ok := num(o["px"]); ok {
			return ui.StackSize{Kind: ui.SizeFixed, Px: px}, true
		}
	case ui.SizeFill:
		w, ok := num(o["weight"])
		if !ok {
			w = 1
		}
		return ui.StackSize{Kind: ui.SizeFill, Weight: w}, true
	case ui.SizeContent:
		return ui.StackSize{Kind: ui.SizeContent}, true
	}
	return ui.StackSize{}, false
}

func applyCommon(w ui.Widget, p props) {
	b := w.Base()
	if v, ok := p[wire.PropFrame]; ok {
		b.Frame = frame(v)
	}
	if v, ok := p[wire.PropAnchors]; ok {
		b.Anchors = anchors(v)
	}
	if v, ok := p[wire.PropDock]; ok {
		s, _ := str(v)
		b.Dock = s
	}
	if v, ok := p[wire.PropStack]; ok {
		ss, valid := stackSize(v)
		if !valid {
			ss = ui.StackSize{Kind: ui.SizeContent}
		}
		b.StackSize = ss
	}
	if v, ok := p[wire.PropEffect]; ok {
		b.Effect = effectSpec(v)
	}
	set(p, wire.PropWindowDrag, &b.WindowDrag)
	setOr(p, wire.PropSpan, &b.GridSpan, 1)
	set(p, wire.PropWidth, &b.Width)
	set(p, wire.PropHeight, &b.Height)
	set(p, wire.PropClips, &b.Clips)
	set(p, wire.PropNoFade, &b.NoFade)
	if f, ok := num(p[wire.PropFadeIn]); ok {
		b.FadeIn = time.Duration(f) * time.Millisecond
	}
	if f, ok := num(p[wire.PropFadeOut]); ok {
		b.StartFadeOut(time.Duration(f) * time.Millisecond)
	}
	if f, ok := num(p[wire.PropSlideIn]); ok {
		b.SlideIn = time.Duration(f) * time.Millisecond
	}
	if f, ok := num(p[wire.PropSlideOut]); ok {
		b.StartSlideOut(time.Duration(f) * time.Millisecond)
	}
	set(p, wire.PropTip, &b.Tip)
	set(p, wire.PropMouseCursor, &b.MouseCursor)
	set(p, wire.PropSound, &b.SoundToken)
}

func contextItems(v any) []ui.ContextItem {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]ui.ContextItem, 0, len(arr))
	for _, iv := range arr {
		o, _ := iv.(props)
		var it ui.ContextItem
		if f, ok := num(o["id"]); ok {
			it.ID = int(f)
		}
		it.Title, _ = str(o["title"])
		it.Sep, _ = boolean(o["sep"])
		it.Checked, _ = boolean(o["checked"])
		it.Disabled, _ = boolean(o["disabled"])
		out = append(out, it)
	}
	return out
}

func spans(v any) []ui.Span {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]ui.Span, 0, len(arr))
	for _, iv := range arr {
		o, _ := iv.(props)
		var s ui.Span
		s.Text, _ = str(o["text"])
		s.Bold, _ = boolean(o["bold"])
		s.Italic, _ = boolean(o["italic"])
		s.Mono, _ = boolean(o["mono"])
		s.Color = color(o["color"])
		s.Bg = color(o["bg"])
		s.Action, _ = str(o["action"])
		s.Font, _ = str(o["font"])
		s.Underline, _ = boolean(o["underline"])
		s.Tip, _ = str(o["tip"])
		out = append(out, s)
	}
	return out
}

func applyLabelFont(l *ui.Label, p props) {
	prev := l.Font
	size := prev.Size
	if f, ok := num(p[wire.PropSize]); ok {
		size = f
	}
	weight := prev.Weight
	if f, ok := num(p[wire.PropWeight]); ok {
		weight = int(f)
	}
	italic := prev.Italic
	if b, ok := boolean(p[wire.PropItalic]); ok {
		italic = b
	}
	mono := prev.Mono
	if b, ok := boolean(p[wire.PropMono]); ok {
		mono = b
	}
	family := prev.Family
	if v, ok := str(p[wire.PropFont]); ok {
		family = v
	}
	l.Font = gfx.NewFont(size, gfx.FontOpts{Weight: weight, Italic: italic, Mono: mono, Family: family})
}

type NodeStore struct {
	ByID map[int]ui.Widget
	idOf map[ui.Widget]int
	sink EventSink
}

func NewNodeStore(sink EventSink) *NodeStore {
	return &NodeStore{ByID: map[int]ui.Widget{}, idOf: map[ui.Widget]int{}, sink: sink}
}

func (ns *NodeStore) Reset() {
	clear(ns.ByID)
	clear(ns.idOf)
}

func (ns *NodeStore) Build(json nodeJSON) ui.Widget {
	w := construct(json.Type)
	ns.ByID[json.ID] = w
	ns.idOf[w] = json.ID
	ns.Apply(w, json.ID, json.P)
	for _, kid := range json.Kids {
		c := ns.Build(kid)
		c.Base().Parent = w
		w.Base().Kids = append(w.Base().Kids, c)
	}
	return w
}

func subscribed(p props, ev wire.Event) bool {
	arr, ok := p[wire.PropOn].([]any)
	if !ok {
		return false
	}
	for _, v := range arr {
		if s, _ := str(v); wire.Event(s) == ev {
			return true
		}
	}
	return false
}

func (ns *NodeStore) Apply(w ui.Widget, id int, p props) {
	if p == nil {
		return
	}
	applyCommon(w, p)
	if v, ok := p[wire.PropContext]; ok {
		w.Base().ContextItems = contextItems(v)
	}
	if subscribed(p, wire.EvContext) {
		w.Base().OnContextPick = func(cid int) { ns.sink.Event(id, wire.EvContext, cid) }
	}
	if v, ok := p[wire.PropPopMenu]; ok {
		w.Base().PopMenuItems = contextItems(v)
	}
	if subscribed(p, wire.EvPopMenu) {
		w.Base().OnPopMenuPick = func(cid int) { ns.sink.Event(id, wire.EvPopMenu, cid) }
	}
	if v, ok := p[wire.PropSelectionContext]; ok {
		w.Base().SelectionItems = contextItems(v)
	}
	if subscribed(p, wire.EvSelContext) {
		w.Base().OnSelectionPick = func(cid, start, end int) {
			ns.sink.Event(id, wire.EvSelContext, map[string]any{"id": cid, "start": start, "end": end})
		}
	}
	if _, ok := p[wire.PropOn]; ok {
		w.Base().OnClick = nil
	}
	if subscribed(p, wire.EvClick) {
		switch w.(type) {
		case *ui.Button:
		case *ui.ScrollView, *ui.SplitView, *ui.Veil:
			log.Warn().Msgf("caution: node %d is a %T, which has no pressable surface, so click never fires", id, w)
		default:
			w.Base().OnClick = func() { ns.sink.Event(id, wire.EvClick, nil) }
		}
	}
	switch w.(type) {
	case *ui.Button, *ui.Checkbox, *ui.TextField, *ui.TextArea:
		if v, ok := p[wire.PropDisabled]; ok {
			d, _ := boolean(v)
			w.Base().SetDisabled(d)
		}
	}
	switch t := w.(type) {
	case *ui.Panel:
		if v, ok := p[wire.PropBg]; ok {
			t.Bg = color(v)
		}
		if v, ok := p[wire.PropBorderColor]; ok {
			t.BorderColor = color(v)
		}
		setOr(p, wire.PropBorderWidth, &t.BorderWidth, 1)
		if v, ok := p[wire.PropRadius]; ok {
			t.Radius, _ = radius(v)
		}
		if v, ok := p[wire.PropShadow]; ok {
			t.DropShadow = nil
			if o, ok := v.(props); ok {
				blur := float32(10)
				if f, ok := num(o["blur"]); ok {
					blur = f
				}
				col := gfx.Hex("#00000080")
				if c := color(o["color"]); c != nil {
					col = *c
				}
				dx, _ := num(o["dx"])
				dy, _ := num(o["dy"])
				t.DropShadow = &ui.Shadow{Blur: blur, Color: col, Dx: dx, Dy: dy}
			}
		}
	case *ui.Label:
		set(p, wire.PropText, &t.Text)
		applyLabelFont(t, p)
		if v, ok := p[wire.PropColor]; ok {
			if c := color(v); c != nil {
				t.Color = c
			} else {
				t.Color = ui.Tok("ink")
			}
		}
		set(p, wire.PropSelectable, &t.Selectable)
		set(p, wire.PropWrap, &t.Wrap)
	case *ui.RichText:
		if v, ok := p[wire.PropSpans]; ok {
			t.SetSpans(spans(v))
		}
		size, family := t.Font.Size, t.Font.Family
		if f, ok := num(p[wire.PropSize]); ok {
			size = f
		}
		if v, ok := str(p[wire.PropFont]); ok {
			family = v
		}
		t.Font = gfx.NewFont(size, gfx.FontOpts{Family: family})
		if v, ok := p[wire.PropColor]; ok {
			if c := color(v); c != nil {
				t.Color = c
			} else {
				t.Color = ui.Tok("ink")
			}
		}
		set(p, wire.PropSelectable, &t.Selectable)
		set(p, wire.PropClickThrough, &t.ClickThrough)
		set(p, wire.PropSingleLine, &t.SingleLine)
		if subscribed(p, wire.EvSpanClick) {
			t.OnSpanClick = func(action string) { ns.sink.Event(id, wire.EvSpanClick, action) }
		}
	case *ui.Button:
		set(p, wire.PropLabel, &t.Label)
		set(p, wire.PropPrimary, &t.Primary)
		set(p, wire.PropDefault, &t.Default)
		set(p, wire.PropRadius, &t.Radius)
		set(p, wire.PropIcon, &t.Icon)
		if v, ok := p[wire.PropColor]; ok {
			t.Color = color(v)
		}
		if subscribed(p, wire.EvClick) {
			t.OnClick = func() { ns.sink.Event(id, wire.EvClick, nil) }
		}
	case *ui.Checkbox:
		set(p, wire.PropLabel, &t.Label)
		set(p, wire.PropChecked, &t.Checked)
		if subscribed(p, wire.EvToggle) {
			t.OnToggle = func(checked bool) { ns.sink.Event(id, wire.EvToggle, checked) }
		}
	case *ui.TextField:
		ns.applyText(t, id, p)
	case *ui.TextArea:
		ns.applyText(&t.TextField, id, p)
		setOr(p, wire.PropRows, &t.Rows, 4)
		set(p, wire.PropMaxRows, &t.MaxRows)
		if subscribed(p, wire.EvHeight) {
			t.OnHeight = func(h float32) { ns.sink.Event(id, wire.EvHeight, h) }
		}
		set(p, wire.PropEnterSends, &t.EnterSends)
	case *ui.Stack:
		set(p, wire.PropPadding, &t.Padding)
		setOr(p, wire.PropSpacing, &t.Spacing, 8)
		if v, ok := p[wire.PropAlign]; ok {
			s, _ := str(v)
			t.Align = ui.Align(s)
		}
	case *ui.Flow:
		set(p, wire.PropPadding, &t.Padding)
		setOr(p, wire.PropSpacing, &t.Gap, 8)
		set(p, wire.PropRowGap, &t.RowGap)
		if v, ok := p[wire.PropAlign]; ok {
			s, _ := str(v)
			t.Align = ui.Align(s)
		}
	case *ui.Dock:
		set(p, wire.PropPadding, &t.Padding)
		set(p, wire.PropGap, &t.Gap)
	case *ui.ScrollView:
		set(p, wire.PropInsetBottom, &t.ContentInsetBottom)
		set(p, wire.PropStickBottom, &t.StickBottom)
	case *ui.TableView:
		if v, ok := p[wire.PropColumns].([]any); ok {
			t.Columns = t.Columns[:0]
			for _, cv := range v {
				o, _ := cv.(props)
				col := ui.TableColumn{}
				col.Key, _ = str(o["key"])
				col.Title, _ = str(o["title"])
				col.Weight, _ = num(o["weight"])
				col.Width, _ = num(o["width"])
				kind, _ := str(o["kind"])
				col.Kind = ui.CellKind(kind)
				t.Columns = append(t.Columns, col)
			}
		}
		set(p, wire.PropRowCount, &t.RowCount)
		set(p, wire.PropRowHeight, &t.RowHeight)
		set(p, wire.PropSortKey, &t.SortKey)
		if v, ok := p[wire.PropSortDir]; ok {
			s, _ := str(v)
			t.SortDir = "asc"
			if s == "desc" {
				t.SortDir = "desc"
			}
		}
		setOr(p, wire.PropSelected, &t.Selected, -1)
		setOr(p, wire.PropRowKey, &t.KeyCol, -1)
		set(p, wire.PropSelectedKey, &t.SelectedKey)
		if subscribed(p, wire.EvVisibleRange) {
			t.OnVisibleRange = func(start, end int) {
				ns.sink.Event(id, wire.EvVisibleRange, map[string]any{"start": start, "end": end})
			}
		}
		if subscribed(p, wire.EvSort) {
			t.OnSort = func(key string, asc bool) {
				ns.sink.Event(id, wire.EvSort, map[string]any{"key": key, "asc": asc})
			}
		}
		if subscribed(p, wire.EvRowSelect) {
			t.OnRowSelect = func(row int, key string) {
				if key != "" {
					ns.sink.Event(id, wire.EvRowSelect, map[string]any{"row": row, "key": key})
				} else {
					ns.sink.Event(id, wire.EvRowSelect, row)
				}
			}
		}
		if subscribed(p, wire.EvRowActivate) {
			t.OnRowActivate = func(row int, key string) {
				if key != "" {
					ns.sink.Event(id, wire.EvRowActivate, map[string]any{"row": row, "key": key})
				} else {
					ns.sink.Event(id, wire.EvRowActivate, row)
				}
			}
		}
		if subscribed(p, wire.EvToggle) {
			t.OnToggle = func(row int, key string) {
				ns.sink.Event(id, wire.EvToggle, map[string]any{"row": row, "key": key})
			}
		}
		if subscribed(p, wire.EvCellActivate) {
			t.OnCellActivate = func(row int, key, col, value string) {
				ns.sink.Event(id, wire.EvCellActivate,
					map[string]any{"row": row, "key": key, "col": col, wire.PropValue: value})
			}
		}
		if subscribed(p, wire.EvColResize) {
			t.OnColResize = func(key string, width float32) {
				ns.sink.Event(id, wire.EvColResize, map[string]any{"key": key, wire.PropWidth: width})
			}
		}
	case *ui.Progress:
		set(p, wire.PropValue, &t.Value)
	case *ui.Slider:
		set(p, wire.PropMin, &t.Min)
		setOr(p, wire.PropMax, &t.Max, 1)
		set(p, wire.PropStep, &t.Step)
		if !t.Dragging {
			set(p, wire.PropValue, &t.Value)
		}
		if subscribed(p, wire.EvInput) {
			t.OnInput = func(v float32) { ns.sink.Debounce(id, wire.EvInput, v, 100*time.Millisecond) }
		}
		if subscribed(p, wire.EvCommit) {
			t.OnCommit = func(v float32) { ns.sink.Event(id, wire.EvCommit, v) }
		}
	case *ui.RadioGroup:
		setOptions(p, &t.Options)
		setOr(p, wire.PropSelected, &t.Selected, -1)
		if subscribed(p, wire.EvSelect) {
			t.OnSelect = func(i int) { ns.sink.Event(id, wire.EvSelect, i) }
		}
	case *ui.Tabs:
		setOptions(p, &t.Options)
		set(p, wire.PropSelected, &t.Selected)
		if subscribed(p, wire.EvSelect) {
			t.OnSelect = func(i int) { ns.sink.Event(id, wire.EvSelect, i) }
		}
	case *ui.Select:
		setOptions(p, &t.Options)
		setOr(p, wire.PropSelected, &t.Selected, -1)
		if subscribed(p, wire.EvSelect) {
			t.OnSelect = func(i int) { ns.sink.Event(id, wire.EvSelect, i) }
		}
	case *ui.Dialog:
		set(p, wire.PropTitle, &t.Title)
		setOr(p, wire.PropCardWidth, &t.CardW, 420)
		setOr(p, wire.PropCardHeight, &t.CardH, 200)
		if subscribed(p, wire.EvDismiss) {
			t.OnDismiss = func() { ns.sink.Event(id, wire.EvDismiss, nil) }
		}
	case *ui.SplitView:
		if v, ok := p[wire.PropAxis]; ok {
			s, _ := str(v)
			t.Axis = ui.AxisH
			if s == "v" {
				t.Axis = ui.AxisV
			}
		}
		setOr(p, wire.PropPos, &t.Pos, 300)
		set(p, wire.PropPinEnd, &t.PinEnd)
		setOr(p, wire.PropMinA, &t.MinA, 80)
		setOr(p, wire.PropMinB, &t.MinB, 80)
		if subscribed(p, wire.EvSplitResize) {
			t.OnResize = func(pos float32) { ns.sink.Event(id, wire.EvSplitResize, pos) }
		}
	case *ui.ImageView:
		set(p, wire.PropSrc, &t.Src)
		if v, ok := p[wire.PropFit]; ok {
			s, _ := str(v)
			t.Fit = gfx.FitContain
			if s == "cover" || s == "fill" {
				t.Fit = gfx.Fit(s)
			}
		}
		if v, ok := p[wire.PropRadius]; ok {
			t.Radius, _ = radius(v)
		}
		set(p, wire.PropAlt, &t.Alt)
	case *ui.ShaderPane:
		set(p, wire.PropFrag, &t.Frag)
		if v, ok := p[wire.PropUniforms]; ok {
			next := floatMap(v)
			for k, f := range t.Uniforms {
				if _, ok := next[k]; !ok {
					next[k] = f
				}
			}
			t.Uniforms = next
		}
		set(p, wire.PropAnimate, &t.Animate)
	case *ui.Veil:
		if subscribed(p, wire.EvDismiss) {
			t.OnDismiss = func() { ns.sink.Event(id, wire.EvDismiss, nil) }
		}
	case *ui.Glass:
		t.IdOf = func(w ui.Widget) int { return ns.idOf[w] }
		if v, ok := p[wire.PropHoverFill]; ok {
			t.HoverFill = color(v)
		}
		if subscribed(p, wire.EvPick) {
			t.OnPick = func(x, y float32, target int) {
				ns.sink.Event(id, wire.EvPick, map[string]any{"x": x, "y": y, "target": target})
			}
		}
		if subscribed(p, wire.EvDrag) {
			t.OnDragTo = func(x, y float32) {
				ns.sink.Event(id, wire.EvDrag, map[string]any{"x": x, "y": y})
			}
		}
		if subscribed(p, wire.EvDrop) {
			t.OnDropAt = func(x, y float32) {
				ns.sink.Event(id, wire.EvDrop, map[string]any{"x": x, "y": y})
			}
		}
		if subscribed(p, wire.EvWheel) {
			t.OnWheelAt = func(x, y, dx, dy float32) {
				ns.sink.Event(id, wire.EvWheel, map[string]any{"x": x, "y": y, "dx": dx, "dy": dy})
			}
		}
		if subscribed(p, wire.EvRPick) {
			t.OnRPick = func(x, y float32) {
				ns.sink.Event(id, wire.EvRPick, map[string]any{"x": x, "y": y})
			}
		}
		if subscribed(p, wire.EvRDrag) {
			t.OnRDragTo = func(x, y float32) {
				ns.sink.Event(id, wire.EvRDrag, map[string]any{"x": x, "y": y})
			}
		}
		if subscribed(p, wire.EvRDrop) {
			t.OnRDropAt = func(x, y float32) {
				ns.sink.Event(id, wire.EvRDrop, map[string]any{"x": x, "y": y})
			}
		}
	case *ui.TermGrid:
		applyTermGrid(t, id, p, ns.sink)
	case *ui.Grid:
		if v, ok := p[wire.PropColumns].([]any); ok {
			t.Columns = t.Columns[:0]
			for _, cv := range v {
				o, _ := cv.(props)
				track := ui.GridTrack{Kind: ui.SizeContent}
				if k := ui.SizeKind(strOf(o["kind"])); k == ui.SizeFixed || k == ui.SizeFill {
					track.Kind = k
				}
				track.Px, _ = num(o["px"])
				track.Weight, _ = num(o["weight"])
				track.Align = ui.Align(strOf(o["align"]))
				t.Columns = append(t.Columns, track)
			}
		}
		setOr(p, wire.PropColGap, &t.ColGap, 12)
		setOr(p, wire.PropRowGap, &t.RowGap, 10)
	}
}

func (ns *NodeStore) applyText(t *ui.TextField, id int, p props) {
	set(p, wire.PropRadius, &t.Radius)
	if !t.Focused {
		set(p, wire.PropValue, &t.Value)
	}
	set(p, wire.PropPlaceholder, &t.Placeholder)
	setOr(p, wire.PropSize, &t.FontSize, 14)
	set(p, wire.PropMono, &t.Mono)
	set(p, wire.PropFont, &t.Family)
	set(p, wire.PropSensitive, &t.Sensitive)
	set(p, wire.PropNavKeys, &t.NavKeys)
	set(p, wire.PropDebounce, &t.Debounce)
	if subscribed(p, wire.EvInput) {
		t.OnInput = func(v string) {
			d := 150 * time.Millisecond
			if t.Debounce != nil {
				d = time.Duration(*t.Debounce * float32(time.Millisecond))
			}
			if d <= 0 {
				ns.sink.Event(id, wire.EvInput, v)
				return
			}
			ns.sink.Debounce(id, wire.EvInput, v, d)
		}
	}
	if subscribed(p, wire.EvCommit) {
		t.OnCommit = func(v string) { ns.sink.Event(id, wire.EvCommit, v) }
	}
	if subscribed(p, wire.EvSubmit) {
		t.OnSubmit = func(v string) { ns.sink.Event(id, wire.EvSubmit, v) }
	}
	if lp, ok := ns.sink.(interface{ LargePaste(int, string) }); ok && subscribed(p, wire.EvLargePaste) {
		t.OnLargePaste = func(v string) { lp.LargePaste(id, v) }
	}
	if subscribed(p, wire.EvNav) {
		t.OnNav = func(dir int) { ns.sink.Event(id, wire.EvNav, dir) }
	}
	if subscribed(p, wire.EvDismiss) {
		t.OnDismiss = func() { ns.sink.Event(id, wire.EvDismiss, nil) }
	}
	if subscribed(p, wire.EvTab) {
		t.OnTab = func(shift bool, v string, caret int) {
			ns.sink.Event(id, wire.EvTab, map[string]any{"shift": shift, wire.PropValue: v, "caret": caret})
		}
	}
}

func (ns *NodeStore) Remove(id int) {
	w, ok := ns.ByID[id]
	if !ok {
		return
	}
	var prune func(n ui.Widget)
	prune = func(n ui.Widget) {
		if nid, ok := ns.idOf[n]; ok {
			if ns.ByID[nid] == n {
				delete(ns.ByID, nid)
			}
			delete(ns.idOf, n)
		}
		for _, c := range n.Base().Kids {
			prune(c)
		}
	}
	prune(w)
	if parent := w.Base().Parent; parent != nil {
		pk := parent.Base()
		for i, c := range pk.Kids {
			if c == w {
				pk.Kids = append(pk.Kids[:i], pk.Kids[i+1:]...)
				break
			}
		}
		w.Base().Parent = nil
	}
}

var widgets = map[wire.Type]func() ui.Widget{
	wire.Panel:     func() ui.Widget { return ui.NewPanel() },
	wire.Label:     func() ui.Widget { return ui.NewLabel("", gfx.NewFont(13, gfx.FontOpts{}), nil) },
	wire.RichText:  func() ui.Widget { return ui.NewRichText(gfx.NewFont(13, gfx.FontOpts{}), nil) },
	wire.Button:    func() ui.Widget { return ui.NewButton("") },
	wire.Checkbox:  func() ui.Widget { return ui.NewCheckbox("") },
	wire.TextField: func() ui.Widget { return ui.NewTextField() },
	wire.TextArea:  func() ui.Widget { return ui.NewTextArea() },
	wire.VStack:    func() ui.Widget { return ui.NewVStack() },
	wire.HStack:    func() ui.Widget { return ui.NewHStack() },
	wire.Dock:      func() ui.Widget { return ui.NewDock() },
	wire.Flow:      func() ui.Widget { return ui.NewFlow() },
	wire.Scroll:    func() ui.Widget { return ui.NewScrollView() },
	wire.Grid:      func() ui.Widget { return ui.NewGrid() },
	wire.Split:     func() ui.Widget { return ui.NewSplitView() },
	wire.Table:     func() ui.Widget { return ui.NewTableView() },
	wire.Tree: func() ui.Widget {
		t := ui.NewTableView()
		t.Tree = true
		return t
	},
	wire.Select:   func() ui.Widget { return ui.NewSelect() },
	wire.Progress: func() ui.Widget { return ui.NewProgress() },
	wire.Slider:   func() ui.Widget { return ui.NewSlider() },
	wire.Radio:    func() ui.Widget { return ui.NewRadioGroup() },
	wire.Tabs:     func() ui.Widget { return ui.NewTabs() },
	wire.Dialog:   func() ui.Widget { return ui.NewDialog() },
	wire.Image:    func() ui.Widget { return ui.NewImageView() },
	wire.Shader:   func() ui.Widget { return ui.NewShaderPane() },
	wire.Glass:    func() ui.Widget { return ui.NewGlass() },
	wire.Veil:     func() ui.Widget { return ui.NewVeil() },
	wire.TermGrid: func() ui.Widget { return ui.NewTermGrid() },
}

func construct(typ wire.Type) ui.Widget {
	if ctor, ok := widgets[typ]; ok {
		return ctor()
	}
	log.Error().Msgf("caution: unknown node type %q, using panel", typ)
	return ui.NewPanel()
}
