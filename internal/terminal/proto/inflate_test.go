package proto

import (
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type nullSink struct{}

func (nullSink) Event(int, wire.Event, any)                   {}
func (nullSink) Debounce(int, wire.Event, any, time.Duration) {}

func TestRemoveSubtree(t *testing.T) {
	ns := NewNodeStore(nullSink{})
	root := ns.Build(nodeJSON{ID: 1, Type: wire.Panel, Kids: []nodeJSON{
		{ID: 2, Type: wire.Panel, Kids: []nodeJSON{{ID: 3, Type: wire.Panel}}},
		{ID: 4, Type: wire.Glass, P: props{}},
	}})
	kept := ns.ByID[4]
	ns.Remove(2)
	for _, id := range []int{2, 3} {
		if _, ok := ns.ByID[id]; ok {
			t.Fatalf("node %d survived its subtree's removal", id)
		}
	}
	if kids := root.Base().Kids; len(kids) != 1 || kids[0] != kept {
		t.Fatalf("root kids = %v; want only node 4", kids)
	}
}

func TestSetReset(t *testing.T) {
	ns := NewNodeStore(nullSink{})
	w := ns.Build(nodeJSON{ID: 1, Type: wire.Split, P: props{"pos": 120.0, "pinEnd": true}})
	sv := w.(*ui.SplitView)

	ns.Apply(sv, 1, props{"min": []any{40.0, 80.0}})
	if sv.Pos != 120 || !sv.PinEnd || sv.MinA != 40 {
		t.Fatalf("after a min set: pos=%v pinEnd=%v minA=%v", sv.Pos, sv.PinEnd, sv.MinA)
	}
	ns.Apply(sv, 1, props{"pos": nil, "pinEnd": nil})
	if sv.Pos != 300 || sv.PinEnd {
		t.Fatalf("null should reset to defaults: pos=%v pinEnd=%v", sv.Pos, sv.PinEnd)
	}

	ns.Apply(sv, 1, props{"width": 200.0})
	if sv.Width == nil || *sv.Width != 200 {
		t.Fatalf("width = %v", sv.Width)
	}
	ns.Apply(sv, 1, props{"width": nil})
	if sv.Width != nil {
		t.Fatalf("null width should clear the override, got %v", *sv.Width)
	}
}

func TestUniformDamage(t *testing.T) {
	ns := NewNodeStore(nullSink{})
	w := ns.Build(nodeJSON{ID: 1, Type: wire.Shader, P: props{"frag": "f", "uniforms": props{"u_now": 1.0}}})
	sp := w.(*ui.ShaderPane)
	sp.Bounds = gfx.R(0, 0, 100, 100)
	view := gfx.R(0, 0, 200, 200)

	before := &gfx.DisplayList{}
	sp.PaintSelf(before)
	ns.Apply(sp, 1, props{"uniforms": props{"u_now": 2.0}})
	after := &gfx.DisplayList{}
	sp.PaintSelf(after)

	rects, partial := gfx.DiffDamage(before, after, view, nil)
	if partial && len(rects) == 0 {
		t.Fatal("a uniform set left the last frame's display list equal to the next, so the pane never repaints")
	}
}

type clickSink struct{ ids []int }

func (s *clickSink) Event(id int, ev wire.Event, _ any) {
	if ev == wire.EvClick {
		s.ids = append(s.ids, id)
	}
}
func (s *clickSink) Debounce(int, wire.Event, any, time.Duration) {}

func TestPanelClick(t *testing.T) {
	sink := &clickSink{}
	ns := NewNodeStore(sink)
	root := ns.Build(nodeJSON{ID: 1, Type: "panel", P: props{"on": []any{"click"}}, Kids: []nodeJSON{
		{ID: 2, Type: "label", P: props{"text": "hi"}},
	}})
	u := ui.New()
	u.Root = root
	root.Base().UI = u
	root.Base().Bounds = gfx.R(0, 0, 100, 50)
	label := root.Base().Kids[0]
	label.Base().UI = u
	label.Base().Bounds = gfx.R(10, 10, 40, 20)

	u.PointerDown(20, 15)
	u.PointerUp(20, 15)
	u.PointerDown(20, 15)
	u.PointerUp(200, 15)
	u.KeyDown(ui.Key{Name: "Tab"})
	u.KeyDown(ui.Key{Name: "Enter"})
	if len(sink.ids) != 2 || sink.ids[0] != 1 || sink.ids[1] != 1 {
		t.Fatalf("clicks = %v, want [1 1]", sink.ids)
	}

	ns.Apply(root, 1, props{"on": []any{}})
	u.PointerDown(20, 15)
	u.PointerUp(20, 15)
	if len(sink.ids) != 2 {
		t.Fatalf("click fired after unsubscribe: %v", sink.ids)
	}
}

func TestDisabled(t *testing.T) {
	sink := &clickSink{}
	ns := NewNodeStore(sink)
	root := ns.Build(nodeJSON{ID: 1, Type: "panel", Kids: []nodeJSON{
		{ID: 2, Type: "button", P: props{"label": "go", "on": []any{"click"}, "disabled": true}},
	}})
	u := ui.New()
	u.Root = root
	btn := root.Base().Kids[0]
	for _, w := range []ui.Widget{root, btn} {
		w.Base().UI = u
	}
	root.Base().Bounds = gfx.R(0, 0, 100, 50)
	btn.Base().Bounds = gfx.R(10, 10, 40, 20)

	u.PointerDown(20, 15)
	u.PointerUp(20, 15)
	u.KeyDown(ui.Key{Name: "Tab"})
	u.KeyDown(ui.Key{Name: "Enter"})
	if len(sink.ids) != 0 || u.IsFocused(btn) {
		t.Fatalf("disabled button fired %v, focused %v", sink.ids, u.IsFocused(btn))
	}
	if s := u.Semantics(); len(s) != 1 || !s[0].Disabled {
		t.Fatalf("semantics = %+v, want one disabled node", s)
	}

	ns.Apply(btn, 2, props{"disabled": false})
	u.PointerDown(20, 15)
	u.PointerUp(20, 15)
	if len(sink.ids) != 1 {
		t.Fatalf("enabled button clicks = %v, want [2]", sink.ids)
	}
}

func TestDisabledAny(t *testing.T) {
	sink := &clickSink{}
	ns := NewNodeStore(sink)
	root := ns.Build(nodeJSON{ID: 1, Type: wire.Panel, Kids: []nodeJSON{
		{ID: 2, Type: wire.Slider, P: props{"disabled": true}},
		{ID: 3, Type: wire.Panel, P: props{"disabled": true}, Kids: []nodeJSON{
			{ID: 4, Type: wire.Button, P: props{"label": "go", "on": []any{"click"}}},
		}},
	}})
	u := ui.New()
	u.Root = root
	slider, box := ns.ByID[2], ns.ByID[3]
	btn := ns.ByID[4]
	for _, w := range []ui.Widget{root, slider, box, btn} {
		w.Base().UI = u
	}
	root.Base().Bounds = gfx.R(0, 0, 200, 100)
	slider.Base().Bounds = gfx.R(0, 0, 100, 20)
	box.Base().Bounds = gfx.R(0, 40, 200, 60)
	btn.Base().Bounds = gfx.R(10, 50, 40, 20)

	u.PointerDown(50, 10)
	u.PointerUp(50, 10)
	if u.IsFocused(slider) {
		t.Fatal("disabled slider took focus from a click")
	}
	u.KeyDown(ui.Key{Name: "Tab"})
	if u.IsFocused(slider) || u.IsFocused(btn) {
		t.Fatal("Tab focused a disabled control")
	}
	u.PointerDown(20, 55)
	u.PointerUp(20, 55)
	if len(sink.ids) != 0 {
		t.Fatalf("button inside a disabled panel fired %v", sink.ids)
	}
}

func TestGrowFixed(t *testing.T) {
	ns := NewNodeStore(nullSink{})
	w := ns.Build(nodeJSON{ID: 1, Type: wire.Label, P: props{"grow": 2.0}})
	b := w.Base()
	for _, step := range []struct {
		p    props
		want ui.StackSize
	}{
		{nil, ui.StackSize{Kind: ui.SizeFill, Weight: 2}},
		{props{"grow": nil}, ui.StackSize{Kind: ui.SizeContent}},
		{props{"fixed": 30.0}, ui.StackSize{Kind: ui.SizeFixed, Px: 30}},
		{props{"grow": nil}, ui.StackSize{Kind: ui.SizeFixed, Px: 30}},
		{props{"fixed": nil, "grow": 1.0}, ui.StackSize{Kind: ui.SizeFill, Weight: 1}},
	} {
		ns.Apply(w, 1, step.p)
		if b.StackSize != step.want {
			t.Fatalf("after %v: %+v; want %+v", step.p, b.StackSize, step.want)
		}
	}
}
