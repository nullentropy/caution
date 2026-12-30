package caution

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func bigTree() Node {
	rows := make([]Node, 2000)
	for i := range rows {
		n := strconv.Itoa(i)
		rows[i] = HStack().Gap(8).Kids(
			Label("row "+n+" <&> \u2028").Wrap().Weight(600).Tip("tip\n"+n).FadeIn(120*time.Millisecond),
			Label("a longer description for item number "+n).Color("$inkDim"),
			Button("Edit").Width(40.5).Grow(1).Disabled().MouseCursor(MousePointer).OnClick(func() {}),
			Checkbox("c", i%2 == 0),
			Slider(0, 1e-7, float64(i)/3),
		)
	}
	return Scroll().Anchor(Edges(0)).Kids(VStack().Gap(4).Pad(12).Kids(
		RichText(Span{Text: "x", Bold: true}, Span{Text: "y", Action: "go"}),
		Shader(FX{Frag: "void main(){}", Uniforms: map[string]float64{"u_b": 2, "u_a": 1.5}, Arrays: map[string][]float32{"pts": {1, 2}}}),
		TermGrid().FontSize(12).Fg("#fff").SetLines(map[int][]TermRun{0: {{Text: "hi", Bold: true}}, 2: nil}),
		Select([]string{"a", "b"}, 1),
		TextField("v").SetProp("placeholder", "type…"),
		Label("z").SetProp("custom", map[string]any{"k": []any{1, "<", 2.5, nil}}),
	).Kids(rows...))
}

func bigMountSession(tb testing.TB) *Session {
	tb.Helper()
	h := bundleHash
	bundleHash = "bundle"
	tb.Cleanup(func() { bundleHash = h })
	s := liveSession(bigTree())
	s.token, s.title, s.zoom, s.maxDropBytes = "tok", "a <title>", 1.25, 1<<20
	s.theme = map[string]string{"ink": "#fff", "bg": "#000"}
	s.metrics = map[string]float64{"pad": 4, "gap": 0.5}
	s.idleAfter = 1500 * time.Millisecond
	s.fontUI, s.fontFallback = "Inter", []string{"Noto"}
	s.preloads = []string{"a.png"}
	return s
}

func TestMountBytes(t *testing.T) {
	b, err := bigMountSession(t).mountJSON()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	if got, want := hex.EncodeToString(sum[:]), "6ec4a6574c6b031001e83e2ed52ab6ba9ee6734b89db0c2b3cfc3a7c88b1b23e"; got != want {
		t.Fatalf("mount is %d bytes, sha256 %s; want %s", len(b), got, want)
	}
	root := Panel()
	s := liveSession(root)
	root.Add(bigTree())
	if b, err = s.patch.patch(s.seq+1, s.ops); err != nil {
		t.Fatal(err)
	}
	sum = sha256.Sum256(b)
	if got, want := hex.EncodeToString(sum[:]), "6a4bb4b26db1c35325e398c659eaedfc657b58b8eaf018b40884f4a97446f8c2"; got != want {
		t.Fatalf("insert is %d bytes, sha256 %s; want %s", len(b), got, want)
	}
}

func BenchmarkMount(b *testing.B) {
	s := bigMountSession(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.mountJSON(); err != nil {
			b.Fatal(err)
		}
	}
}
