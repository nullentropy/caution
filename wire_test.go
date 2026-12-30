package caution

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWireOutput(t *testing.T) {
	lbl := Label("a <b> & c").Wrap().Weight(600).Tip("tip").FadeIn(120 * time.Millisecond)
	btn := Button("go").Width(40).Grow(1).Disabled().MouseCursor(MousePointer).Sound("click").OnClick(func() {})
	field := TextField("v").SetProp("placeholder", "type…")
	rich := RichText(Span{Text: "x", Bold: true}, Span{Text: "y", Action: "go"})
	sh := Shader(FX{Frag: "void main(){}", Uniforms: map[string]float64{"u_b": 2, "u_a": 1.5}, Arrays: map[string][]float32{"pts": {1, 2}}})
	grid := TermGrid().FontSize(12).Fg("#fff").SetLines(map[int][]TermRun{0: {{Text: "hi"}}, 2: nil})
	root := VStack().Kids(
		lbl, btn, field, rich, sh, grid,
		Checkbox("c", true), Select([]string{"a", "b"}, 1), Slider(0, 10, 3),
		HStack().Kids(Label("z").SetProp("custom", map[string]any{"k": []any{1, "<"}})),
	).Context(ContextItem{Title: "Copy", OnPick: func() {}})

	s := liveSession(root)
	var out strings.Builder
	mount, err := json.Marshal(map[string]any{"t": "mount", "root": root.toJSON()})
	if err != nil {
		t.Fatal(err)
	}
	out.Write(mount)
	out.WriteByte('\n')
	flush := func() {
		b, err := s.patch.patch(s.seq, s.ops)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(b)
		out.WriteByte('\n')
		s.dropOps()
		s.seq++
	}

	lbl.SetText("changed").Wrap(false).Tip("")
	lbl.SetText("changed")
	btn.SetProp("width", nil).Grow(2)
	field.SetProp("value", "v")
	sh.SetUniform("u_a", 3).SetArray("pts", []float32{4})
	grid.SetLines(map[int][]TermRun{1: {{Text: "x", Fg: "#f00"}}}).SetTermCursor(TermCursor{X: 1, Y: 1})
	flush()

	root.Add(HStack().Kids(Label("new").Italic(), Button("b").Tip("t")))
	lbl.AppendText(" more")
	rich.AppendText("!")
	btn.Remove()
	flush()

	got := out.String()
	if os.Getenv("WIRE_UPDATE") != "" {
		if err := os.WriteFile("testdata/wire.txt", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/wire.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("wire output changed:\n got %s\nwant %s", got, want)
	}
}
