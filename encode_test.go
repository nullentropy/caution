package caution

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nullentropy/caution/wire"
)

func jsonPatch(t *testing.T, seq int, ops []any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"t": wire.MsgPatch, "seq": seq, "ops": ops})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func jsonSet(id int, p map[string]any) any {
	return map[string]any{"id": id, "op": wire.OpSet, "p": p}
}

func randomText(r *rand.Rand) string { return strings.ToValidUTF8(randomBytes(r), "?") }

func randomBytes(r *rand.Rand) string {
	b := make([]byte, 0, 24)
	for n := r.Intn(12); n > 0; n-- {
		switch r.Intn(5) {
		case 0:
			b = append(b, byte(r.Intn(256)))
		case 1:
			b = append(b, byte(r.Intn(0x30)))
		case 2:
			b = append(b, `"\<>&/`[r.Intn(6)])
		case 3:
			b = append(b, string(rune(0x2020+r.Intn(16)))...)
		default:
			b = append(b, string(rune(r.Intn(0x11000)))...)
		}
	}
	return string(b)
}

func TestPatchBytes(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	var w patchWriter
	for i := 0; i < 20000; i++ {
		s := randomBytes(r)
		want, _ := json.Marshal(s)
		got := appendString(nil, s)
		if utf8.ValidString(s) && string(got) != string(want) {
			t.Fatalf("string %q: got %s, want %s", s, got, want)
		}
		var back string
		if err := json.Unmarshal(got, &back); err != nil || back != string([]rune(s)) {
			t.Fatalf("string %q: %s reads back as %q (%v)", s, got, back, err)
		}
		f := math.Float64frombits(r.Uint64())
		if i%3 == 0 {
			f = math.Round(r.NormFloat64()*1e4) / 100
		}
		if f-f != 0 {
			continue
		}
		want, _ = json.Marshal(f)
		if got := appendFloat(nil, f); string(got) != string(want) {
			t.Fatalf("float %v: got %s, want %s", f, got, want)
		}
	}

	runs := func() []TermRun {
		out := []TermRun{}
		for n := r.Intn(4); n > 0; n-- {
			run := TermRun{X: r.Intn(200), Text: randomText(r)}
			if r.Intn(2) == 0 {
				run.Cells, run.Fg, run.Bg = r.Intn(3), "#80c0ff", randomText(r)
				run.Bold, run.Italic, run.Faint = r.Intn(2) == 0, r.Intn(2) == 0, r.Intn(2) == 0
				run.Under, run.Strike = r.Intn(2) == 0, r.Intn(2) == 0
				run.UnderStyle, run.UnderColor = []UnderStyle{"", UnderCurly}[r.Intn(2)], []string{"", "#f00"}[r.Intn(2)]
			}
			out = append(out, run)
		}
		return out
	}
	cursors := []TermCursor{{}, {X: 3, Y: 9, Visible: true}, {X: 1, Cells: 2, Visible: true, Blink: true, Shape: CursorBar, Ch: "<", Fg: "#fff", Bg: "#000"}}
	values := []any{
		nil, true, false, 0, -7, 1 << 40, int64(250), 0.0, 1.5, -2.25e-9, 1e21, 123456789.125, float32(1.25),
		"", "a < b", wire.OpSet, []string{"x", "&"}, []float64{1, 2.5}, map[string]any{"kind": "fill", "weight": 2.0},
		map[string]float64{"u_b": 2, "u_a": 1e-7}, map[string]float64(nil), ownUniforms{"z": -1, "a": 0.5}, ownUniforms{},
		floatArrays{"h": {1, 2.5, 3}}, []TermRun(nil), cursors[0], cursors[1], cursors[2],
	}
	for i := 0; i < 300; i++ {
		var ops, ref []any
		for n := 1 + r.Intn(6); n > 0; n-- {
			id := r.Intn(5000)
			switch r.Intn(6) {
			case 0:
				p := map[string]any{}
				for k := r.Intn(12); k > 0; k-- {
					p[fmt.Sprint(wire.PropLinePrefix, r.Intn(30))] = runs()
				}
				p[randomText(r)] = values[r.Intn(len(values))]
				ops, ref = append(ops, &setOp{id: id, p: p}), append(ref, jsonSet(id, p))
			case 1:
				text := randomText(r)
				op := map[string]any{"id": id, "op": wire.OpAppend}
				if text != "" {
					op["text"] = text
				}
				ops, ref = append(ops, &appendOp{Op: wire.OpAppend, ID: id, Text: text}), append(ref, op)
			case 2:
				op := &appendOp{Op: wire.OpAppend, ID: id, Text: randomText(r), Spans: []Span{{Text: "s"}}}
				ops, ref = append(ops, op), append(ref, op)
			case 3:
				op := cmdOp{Op: wire.OpCmd, ID: id, Cmd: wire.CmdFocus, Value: randomText(r)}
				ops, ref = append(ops, op), append(ref, op)
			default:
				k, v := randomText(r), values[r.Intn(len(values))]
				ops, ref = append(ops, &setOp{id: id, k: k, v: v}), append(ref, jsonSet(id, map[string]any{k: v}))
			}
		}
		got, err := w.patch(i, ops)
		if err != nil {
			t.Fatal(err)
		}
		if want := jsonPatch(t, i, ref); string(got) != want {
			t.Fatalf("patch %d:\n got %s\nwant %s", i, got, want)
		}
	}

	if _, err := w.patch(1, []any{&setOp{id: 1, k: "value", v: math.NaN()}}); err == nil {
		t.Fatal("a NaN prop encoded without an error")
	}
}

func TestPatchReuse(t *testing.T) {
	var labels []*LabelNode
	root := VStack()
	for i := 0; i < 40; i++ {
		l := Label("")
		labels = append(labels, l)
		root.Add(l)
	}
	s := liveSession(root)
	for round := 0; round < 3; round++ {
		var ref []any
		for i, l := range labels[:40-15*round] {
			l.SetText("draft")
			text := fmt.Sprint("round ", round, " label ", i)
			l.SetText(text)
			ref = append(ref, jsonSet(l.id, map[string]any{"text": text}))
		}
		got, err := s.patch.patch(round, s.ops)
		if err != nil {
			t.Fatal(err)
		}
		if want := jsonPatch(t, round, ref); string(got) != want {
			t.Fatalf("round %d:\n got %s\nwant %s", round, got, want)
		}
		s.dropOps()
	}
}
