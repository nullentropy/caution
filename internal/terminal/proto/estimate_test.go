package proto

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

const estRows, estW, estH = 400, 900, 600

func estSession() (*Session, *ui.ScrollView, []*ui.RichText) {
	u := ui.New()
	sh := text.NewShaper(text.NewRegistry())
	u.Measure = func(f gfx.Font, s string) *text.Run { return sh.Shape(f, 2, s) }
	u.SetMotion(ui.MotionReduced)
	s := &Session{ui: u}
	s.store = NewNodeStore(nullSink{})
	s.mounted = true
	var rows []nodeJSON
	for i := range estRows {
		id := 1000 + i*10
		body := strings.Repeat(fmt.Sprintf("entry %d has words ", i), 3+(i*37)%90)
		if i%3 == 0 {
			body += "\n\n" + strings.Repeat("WIDE GLYPHS ", 20+i%40)
		}
		rows = append(rows, nodeJSON{ID: id, Type: wire.HStack, P: props{"gap": 12.0}, Kids: []nodeJSON{
			{ID: id + 1, Type: wire.Label, P: props{"text": "you", "width": 72.0}},
			{ID: id + 2, Type: wire.VStack, P: props{"align": "stretch", "grow": 1.0}, Kids: []nodeJSON{
				{ID: id + 3, Type: wire.RichText, P: props{"size": 14.0, "spans": []any{props{"text": body}}}},
			}},
			{ID: id + 4, Type: wire.Label, P: props{"text": strings.Repeat("W", i%9) + fmt.Sprintf(" note %d", i)}},
			{ID: id + 5, Type: wire.Button, P: props{"text": fmt.Sprintf("Reply %d", i*i)}},
		}})
	}
	root := s.store.Build(nodeJSON{ID: 1, Type: wire.Scroll, P: props{"stickBottom": true}, Kids: []nodeJSON{
		{ID: 2, Type: wire.VStack, P: props{"align": "stretch", "anchor": props{"left": 0.0, "right": 0.0, "top": 0.0}}, Kids: []nodeJSON{
			{ID: 3, Type: wire.VStack, P: props{"pad": 28.0, "gap": 16.0, "align": "stretch"}, Kids: rows},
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
		if b := ui.ScreenBounds(rt); b.Y+b.H > sv.Bounds.Y {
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
	s.handle(&serverMsg{T: wire.MsgPatch, Ops: []patchOp{{Op: wire.OpCmd, ID: 1000 + (estRows/2+57)*10 + 3, rareOp: &rareOp{Cmd: wire.CmdReveal}}}})
	for range 6 {
		estFrame(s)
	}
	if b, v := ui.ScreenBounds(far), sv.Bounds; b.Y < v.Y || b.Y+b.H > v.Y+v.H || b.H != exactHeight(far) {
		t.Fatalf("revealed row at %v (exact height %v) is not fully inside %v", b, exactHeight(far), v)
	}

	for _, dir := range []float32{-1, 1} {
		for step := 0; dir < 0 && sv.ScrollY > 0 || dir > 0 && sv.Scrollable() && sv.ScrollY < sv.ContentH-sv.Bounds.H; step++ {
			i := topRow(sv, texts)
			before := ui.ScreenBounds(texts[i]).Y
			y0 := sv.ScrollY
			sv.ScrollBy(dir * 350)
			d := y0 - sv.ScrollY
			estFrame(s)
			if got := ui.ScreenBounds(texts[i]).Y; got != before+d {
				t.Fatalf("scroll %v step %d: row %d at the viewport top moved from %v to %v, want %v", dir, step, i, before, got, before+d)
			}
			for i, rt := range texts {
				b := ui.ScreenBounds(rt)
				if b.Y >= sv.Bounds.Y+sv.Bounds.H || b.Y+b.H <= sv.Bounds.Y {
					continue
				}
				if b.H != exactHeight(rt) {
					t.Fatalf("scroll %v step %d: visible row is %v tall, want %v", dir, step, b.H, exactHeight(rt))
				}
				if row := ui.ScreenBounds(rt.Base().Parent.Base().Parent); row.H < b.H {
					t.Fatalf("scroll %v step %d: visible row %d is %v tall, its text is %v", dir, step, i, row.H, b.H)
				}
				for _, id := range []int{1000 + i*10 + 4, 1000 + i*10 + 5} {
					w := s.store.ByID[id]
					if wb := ui.ScreenBounds(w); wb.Y < sv.Bounds.Y+sv.Bounds.H && wb.Y+wb.H > sv.Bounds.Y && wb.W != w.IntrinsicSize().W {
						t.Fatalf("scroll %v step %d: visible one-line widget %d is %v wide, want %v", dir, step, id, wb.W, w.IntrinsicSize().W)
					}
				}
			}
		}
	}
	for i := range estRows {
		for _, id := range []int{1000 + i*10 + 4, 1000 + i*10 + 5} {
			w := s.store.ByID[id]
			if got, want := w.Base().Bounds.W, w.IntrinsicSize().W; got != want {
				t.Fatalf("row %d: one-line widget %d is %v wide after every row was shown, want %v", i, id, got, want)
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
