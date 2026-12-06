package proto

import (
	"testing"
	"time"

	"github.com/nullentropy/caution/terminal/gfx"
	"github.com/nullentropy/caution/terminal/text"
	"github.com/nullentropy/caution/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type nullSink struct{}

func (nullSink) Event(int, wire.Event, any)                   {}
func (nullSink) Debounce(int, wire.Event, any, time.Duration) {}

func TestFieldEcho(t *testing.T) {
	s := &Session{ui: ui.New()}
	s.store = NewNodeStore(nullSink{})
	w := s.store.Build(nodeJSON{ID: 1, Type: "textfield", P: props{"value": "draft"}})
	tf := w.(*ui.TextField)
	tf.Focused = true

	s.applyOp(&patchOp{Op: wire.OpSet, ID: 1, P: props{"value": "server"}})
	if tf.Value != "draft" {
		t.Fatalf("focused field took a plain value set: %q", tf.Value)
	}

	s.applyOp(&patchOp{Op: wire.OpCmd, ID: 1, Cmd: wire.CmdValue, Value: "$1,000"})
	if tf.Value != "$1,000" {
		t.Fatalf("value command did not apply: %q", tf.Value)
	}

	s.applyOp(&patchOp{Op: wire.OpCmd, ID: 1, Cmd: wire.CmdClear})
	if tf.Value != "" {
		t.Fatalf("clear command did not apply: %q", tf.Value)
	}
}

func TestTextareaEcho(t *testing.T) {
	s := &Session{ui: ui.New()}
	s.store = NewNodeStore(nullSink{})
	w := s.store.Build(nodeJSON{ID: 1, Type: "textarea", P: props{"value": "a\nb"}})
	ta := w.(*ui.TextArea)
	ta.Focused = true

	s.applyOp(&patchOp{Op: wire.OpSet, ID: 1, P: props{"value": "x"}})
	if ta.Value != "a\nb" {
		t.Fatalf("focused textarea took a plain value set: %q", ta.Value)
	}
	s.applyOp(&patchOp{Op: wire.OpCmd, ID: 1, Cmd: wire.CmdValue, Value: "x\ny"})
	if ta.Value != "x\ny" {
		t.Fatalf("value command did not apply: %q", ta.Value)
	}
}

func TestMountFocus(t *testing.T) {
	u := ui.New()
	u.Measure = func(gfx.Font, string) *text.Run { return &text.Run{} }
	s := &Session{ui: u}
	s.store = NewNodeStore(nullSink{})
	s.handle(&serverMsg{T: wire.MsgMount, Focus: 2, Root: &nodeJSON{
		ID: 1, Type: "panel", Kids: []nodeJSON{{ID: 2, Type: "textfield"}},
	}})
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	if !u.IsFocused(s.store.ByID[2]) {
		t.Fatal("mount did not focus node 2")
	}
}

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
	if id := kept.(*ui.Glass).IdOf(kept); id != 4 {
		t.Fatalf("IdOf(node 4) = %d", id)
	}
}

func TestSetReset(t *testing.T) {
	ns := NewNodeStore(nullSink{})
	w := ns.Build(nodeJSON{ID: 1, Type: wire.Split, P: props{"pos": 120.0, "pinEnd": true}})
	sv := w.(*ui.SplitView)

	ns.Apply(sv, 1, props{"minA": 40.0})
	if sv.Pos != 120 || !sv.PinEnd || sv.MinA != 40 {
		t.Fatalf("after a minA set: pos=%v pinEnd=%v minA=%v", sv.Pos, sv.PinEnd, sv.MinA)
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
