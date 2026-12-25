package proto

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func fades(dl *gfx.DisplayList) bool {
	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		if _, ok := dl.ShaderOf(c).Uniforms["u_fade"]; ok && c.Kind == gfx.CmdLayerEnd {
			return true
		}
	}
	return false
}

func drawFrame(s *Session) *gfx.DisplayList {
	dl := &gfx.DisplayList{}
	s.ui.BuildFrame(dl, 400, 400)
	return dl
}

func TestMove(t *testing.T) {
	u := ui.New()
	u.Measure = func(gfx.Font, string) *text.Run { return &text.Run{} }
	s := &Session{ui: u}
	s.store = NewNodeStore(nullSink{})
	s.mounted = true
	root := s.store.Build(nodeJSON{ID: 1, Type: wire.VStack, Kids: []nodeJSON{
		{ID: 2, Type: wire.Scroll, P: props{"height": 100.0}, Kids: []nodeJSON{
			{ID: 3, Type: wire.Panel, P: props{"height": 1000.0}},
		}},
		{ID: 4, Type: wire.TextField},
		{ID: 5, Type: wire.VStack},
	}})
	s.ui.SetRoot(root)
	drawFrame(s)

	sv := s.store.ByID[2].(*ui.ScrollView)
	tf := s.store.ByID[4].(*ui.TextField)
	sv.ScrollY = 300
	tf.ForceValue("typed")

	s.applyOp(&patchOp{Op: wire.OpInsert, Parent: 5, Index: 0, Node: &nodeJSON{ID: 6, Type: wire.Panel, P: props{"height": 10.0}}})
	if !fades(drawFrame(s)) {
		t.Fatal("an inserted widget did not fade, so this test cannot see a fade")
	}
	s.applyOp(&patchOp{Op: wire.OpRemove, ID: 6})
	drawFrame(s)

	s.applyOp(&patchOp{Op: wire.OpMove, ID: 2, Parent: 5, Index: 0})
	s.applyOp(&patchOp{Op: wire.OpMove, ID: 4, Parent: 1, Index: 0})
	if fades(drawFrame(s)) {
		t.Fatal("a moved widget faded in")
	}
	if s.store.ByID[2] != sv || s.store.ByID[4] != tf {
		t.Fatal("move rebuilt the widget")
	}
	if sv.Parent != s.store.ByID[5] || sv.Parent.Base().Kids[0] != sv || root.Base().Kids[0] != tf {
		t.Fatal("moved widget is not at its new parent and index")
	}
	if sv.ScrollY != 300 || tf.Value != "typed" {
		t.Fatalf("scroll %g, value %q; want 300 and typed", sv.ScrollY, tf.Value)
	}
}
