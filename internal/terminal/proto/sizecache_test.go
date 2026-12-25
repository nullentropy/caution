package proto

import (
	"slices"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func allBounds(w ui.Widget, out []gfx.Rect) []gfx.Rect {
	out = append(out, w.Base().Bounds)
	for _, c := range w.Base().Kids {
		out = allBounds(c, out)
	}
	return out
}

func TestSizeCache(t *testing.T) {
	u := ui.New()
	sh := text.NewShaper(text.NewRegistry())
	u.Measure = func(f gfx.Font, s string) *text.Run { return sh.Shape(f, 2, s) }
	u.SetMotion(ui.MotionReduced)
	s := &Session{ui: u}
	s.store = NewNodeStore(nullSink{})
	s.mounted = true
	root := s.store.Build(nodeJSON{ID: 1, Type: wire.VStack, Kids: []nodeJSON{
		{ID: 2, Type: wire.VStack, Kids: []nodeJSON{
			{ID: 3, Type: wire.VStack, Kids: []nodeJSON{
				{ID: 4, Type: wire.Label, P: props{"text": "short", "wrap": true}},
			}},
			{ID: 5, Type: wire.Label, P: props{"text": "below"}},
		}},
	}})
	u.SetRoot(root)
	long := strings.Repeat("several words that wrap ", 40)
	steps := []patchOp{
		{Op: wire.OpSet, ID: 4, P: props{"text": long}},
		{Op: wire.OpInsert, Parent: 3, Index: 0, Node: &nodeJSON{ID: 6, Type: wire.Label, P: props{"text": long, "wrap": true}}},
		{Op: wire.OpSet, ID: 6, P: props{"wrap": false}},
		{Op: wire.OpMove, ID: 5, Parent: 3, Index: 0},
		{Op: wire.OpRemove, ID: 6},
		{Op: wire.OpSet, ID: 4, P: props{"text": "short again"}},
	}
	prev := allBounds(root, nil)
	drawFrame(s)
	for i, op := range steps {
		s.handle(&serverMsg{T: wire.MsgPatch, Ops: []patchOp{op}})
		drawFrame(s)
		cached := allBounds(root, nil)
		u.InvalidateAll()
		drawFrame(s)
		fresh := allBounds(root, nil)
		if !slices.Equal(cached, fresh) {
			t.Fatalf("step %d: cached layout %v, remeasured %v", i, cached, fresh)
		}
		if slices.Equal(cached, prev) {
			t.Fatalf("step %d changed no bounds, so it tests nothing", i)
		}
		prev = cached
	}
}
