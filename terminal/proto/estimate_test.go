package proto

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nullentropy/caution/terminal/gfx"
	"github.com/nullentropy/caution/terminal/text"
	"github.com/nullentropy/caution/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

const estRows, estW, estH = 400, 900, 600

func estSession() (*Session, *ui.ScrollView, []*ui.RichText) {
	u := ui.New()
	sh := text.NewShaper(text.NewRegistry())
	u.Measure = func(f gfx.Font, s string) *text.Run { return sh.Shape(f, 2, s) }
	u.SetMotion(ui.MotionReduced)
	s := &Session{ui: u}
	s.store = NewNodeStore(&recordingSink{})
	s.mounted = true
	var rows []nodeJSON
	for i := range estRows {
		id := 1000 + i*10
		body := strings.Repeat(fmt.Sprintf("entry %d has words ", i), 3+(i*37)%90)
		if i%3 == 0 {
			body += "\n\n" + strings.Repeat("WIDE GLYPHS ", 20+i%40)
		}
		rows = append(rows, nodeJSON{ID: id, Type: wire.HStack, P: props{"spacing": 12.0}, Kids: []nodeJSON{
			{ID: id + 1, Type: wire.Label, P: props{"text": "you", "width": 72.0}},
			{ID: id + 2, Type: wire.VStack, P: props{"align": "stretch", "stack": props{"kind": "fill"}}, Kids: []nodeJSON{
				{ID: id + 3, Type: wire.RichText, P: props{"size": 14.0, "spans": []any{props{"text": body}}}},
			}},
		}})
	}
	root := s.store.Build(nodeJSON{ID: 1, Type: wire.Scroll, P: props{"stickBottom": true}, Kids: []nodeJSON{
		{ID: 2, Type: wire.VStack, P: props{"align": "stretch", "anchors": props{"left": 0.0, "right": 0.0, "top": 0.0}}, Kids: []nodeJSON{
			{ID: 3, Type: wire.VStack, P: props{"padding": 28.0, "spacing": 16.0, "align": "stretch"}, Kids: rows},
		}},
	}})
	u.SetRoot(root)
	var texts []*ui.RichText
	for i := range estRows {
		texts = append(texts, s.store.ByID[1000+i*10+3].(*ui.RichText))
	}
	return s, root.(*ui.ScrollView), texts
}

func estFrame(s *Session) { s.ui.BuildFrame(&gfx.DisplayList{}, estW, estH) }

func exactHeight(rt *ui.RichText) float32 {
	h, _ := rt.HeightForWidth(rt.Bounds.W)
	return h
}

func topRow(sv *ui.ScrollView, texts []*ui.RichText) int {
	for i, rt := range texts {
		if rt.Bounds.Y+rt.Bounds.H > sv.Bounds.Y {
			return i
		}
	}
	return -1
}

func TestEstimates(t *testing.T) {
	s, sv, texts := estSession()
	for range 3 {
		estFrame(s)
	}
	far := texts[estRows/2+57]
	s.handle(&serverMsg{T: wire.MsgPatch, Ops: []patchOp{{Op: wire.OpCmd, ID: 1000 + (estRows/2+57)*10 + 3, Cmd: wire.CmdReveal}}})
	for range 6 {
		estFrame(s)
	}
	if b, v := far.Bounds, sv.Bounds; b.Y < v.Y || b.Y+b.H > v.Y+v.H || b.H != exactHeight(far) {
		t.Fatalf("revealed row at %v (exact height %v) is not fully inside %v", b, exactHeight(far), v)
	}

	for _, dir := range []float32{-1, 1} {
		for step := 0; dir < 0 && sv.ScrollY > 0 || dir > 0 && sv.Scrollable() && sv.ScrollY < sv.ContentH-sv.Bounds.H; step++ {
			i := topRow(sv, texts)
			before := texts[i].Bounds.Y
			y0 := sv.ScrollY
			sv.ScrollBy(dir * 350)
			d := y0 - sv.ScrollY
			estFrame(s)
			if got := texts[i].Bounds.Y; got != before+d {
				t.Fatalf("scroll %v step %d: row %d at the viewport top moved from %v to %v, want %v", dir, step, i, before, got, before+d)
			}
			for _, rt := range texts {
				if b := rt.Bounds; b.Y < sv.Bounds.Y+sv.Bounds.H && b.Y+b.H > sv.Bounds.Y && b.H != exactHeight(rt) {
					t.Fatalf("scroll %v step %d: visible row is %v tall, want %v", dir, step, b.H, exactHeight(rt))
				}
			}
		}
	}
	for i, rt := range texts {
		if rt.Bounds.H != exactHeight(rt) {
			t.Fatalf("row %d is %v tall after every row was shown, want %v", i, rt.Bounds.H, exactHeight(rt))
		}
		if i > 0 {
			prev := texts[i-1].Base().Parent.Base().Parent.Base().Bounds
			row := rt.Base().Parent.Base().Parent.Base().Bounds
			if row.Y != prev.Y+prev.H+16 {
				t.Fatalf("row %d starts at %v, want %v", i, row.Y, prev.Y+prev.H+16)
			}
		}
	}
}
