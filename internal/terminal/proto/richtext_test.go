package proto

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func TestAppendOp(t *testing.T) {
	s := &Session{ui: ui.New(), mounted: true}
	s.store = NewNodeStore(nullSink{})
	s.store.Build(nodeJSON{ID: 1, Type: wire.Panel, Kids: []nodeJSON{
		{ID: 2, Type: wire.Label, P: props{"text": "a"}},
		{ID: 3, Type: wire.RichText, P: props{"spans": []any{props{"text": "x"}}}},
	}})
	s.applyOp(&patchOp{Op: wire.OpAppend, ID: 2, rareOp: &rareOp{Text: "bc"}})
	s.applyOp(&patchOp{Op: wire.OpAppend, ID: 3, rareOp: &rareOp{Spans: []any{props{"text": "yz", "bold": true}}}})
	if l := s.store.ByID[2].(*ui.Label); l.Text != "abc" {
		t.Fatalf("label text = %q", l.Text)
	}
	if r := s.store.ByID[3].(*ui.RichText); r.Text() != "xyz" {
		t.Fatalf("rich text = %q", r.Text())
	}
}
