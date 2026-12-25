package proto

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func TestFocusRemoved(t *testing.T) {
	u := ui.New()
	u.Measure = func(gfx.Font, string) *text.Run { return &text.Run{} }
	s := &Session{ui: u, mounted: true}
	s.store = NewNodeStore(nullSink{})
	s.handle(&serverMsg{T: wire.MsgMount, Focus: 3, Root: &nodeJSON{
		ID: 1, Type: wire.VStack, Kids: []nodeJSON{
			{ID: 2, Type: wire.Panel, Kids: []nodeJSON{{ID: 3, Type: wire.TextField}}},
		},
	}})
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	tf := s.store.ByID[3].(*ui.TextField)
	if !u.IsFocused(tf) {
		t.Fatal("field not focused")
	}
	s.applyOp(&patchOp{Op: wire.OpRemove, ID: 2})
	u.CharInput('x')
	if _, ok := u.FocusedText(); ok || tf.Value != "" {
		t.Fatalf("removed field kept focus, value %q", tf.Value)
	}
	if u.TickIn() != 0 {
		t.Fatal("caret still blinking for a removed field")
	}
}

func TestPopupRemoved(t *testing.T) {
	u := ui.New()
	u.Measure = func(gfx.Font, string) *text.Run { return &text.Run{} }
	s := &Session{ui: u, mounted: true}
	s.store = NewNodeStore(nullSink{})
	s.handle(&serverMsg{T: wire.MsgMount, Root: &nodeJSON{
		ID: 1, Type: wire.VStack, Kids: []nodeJSON{
			{ID: 2, Type: wire.Select, P: props{wire.PropOptions: []any{"a", "b"}}},
		},
	}})
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	s.store.ByID[2].(*ui.Select).Activate()
	if u.Overlay == nil {
		t.Fatal("popup did not open")
	}
	s.applyOp(&patchOp{Op: wire.OpRemove, ID: 2})
	if u.Overlay != nil {
		t.Fatal("popup of a removed select stayed open")
	}
}

func TestClearKids(t *testing.T) {
	u := ui.New()
	u.Measure = func(gfx.Font, string) *text.Run { return &text.Run{} }
	s := &Session{ui: u, mounted: true}
	s.store = NewNodeStore(nullSink{})
	s.handle(&serverMsg{T: wire.MsgMount, Focus: 4, Root: &nodeJSON{
		ID: 1, Type: wire.VStack, Kids: []nodeJSON{
			{ID: 2, Type: wire.Label},
			{ID: 3, Type: wire.Panel, Kids: []nodeJSON{{ID: 4, Type: wire.TextField}}},
			{ID: 5, Type: wire.Label},
		},
	}})
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	tf := s.store.ByID[4].(*ui.TextField)
	if !u.IsFocused(tf) {
		t.Fatal("field not focused")
	}
	s.handle(&serverMsg{T: wire.MsgPatch, Seq: 2, Ops: []patchOp{
		{Op: wire.OpClear, ID: 1},
		{Op: wire.OpInsert, Parent: 1, Node: &nodeJSON{ID: 6, Type: wire.Label, P: props{"text": "after"}}},
	}})
	root := s.store.ByID[1].Base()
	if len(root.Kids) != 1 || root.Kids[0] != s.store.ByID[6] || len(s.store.ByID) != 2 {
		t.Fatalf("after clear and insert: %d kids, %d known nodes", len(root.Kids), len(s.store.ByID))
	}
	u.CharInput('x')
	if _, ok := u.FocusedText(); ok || tf.Value != "" || tf.Parent.Base().Parent != nil {
		t.Fatalf("cleared field kept focus or its place, value %q", tf.Value)
	}
	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	if s.resumeSeq() < 0 {
		t.Fatal("clear desynced the client")
	}
}
