package caution

import (
	"encoding/json"
	"strings"
	"testing"
)

func liveSession(root Node) *Session {
	s := &Session{nodes: map[int]*Base{}}
	s.root = root.Base()
	s.attach(s.root)
	s.mounted = true
	s.seq++
	return s
}

func opsJSON(t *testing.T, s *Session) string {
	t.Helper()
	b, err := json.Marshal(s.ops)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSetOp(t *testing.T) {
	lbl := Label("a")
	s := liveSession(Panel().Kids(lbl))
	lbl.SetText("b")
	want := `[{"id":2,"op":"set","p":{"text":"b"}}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestAddInsert(t *testing.T) {
	root := Panel()
	s := liveSession(root)
	child := VStack().Kids(Label("x"))
	root.Add(child)

	if child.id != 2 || child.kids[0].id != 3 {
		t.Fatalf("subtree ids = %d,%d; want 2,3", child.id, child.kids[0].id)
	}
	if s.nodes[2] != child.Base() || s.nodes[3] != child.kids[0] {
		t.Fatal("subtree not registered in the id map")
	}
	if child.born != s.seq+1 || child.kids[0].born != s.seq+1 {
		t.Fatalf("born = %d,%d; want %d (the next message sent)", child.born, child.kids[0].born, s.seq+1)
	}
	want := `[{"index":0,"node":{"id":2,"type":"vstack","kids":[{"id":3,"type":"label","p":{"text":"x"}}]},"op":"insert","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestRemove(t *testing.T) {
	lbl := Label("a")
	s := liveSession(Panel().Kids(lbl))
	lbl.Remove()
	if _, ok := s.nodes[2]; ok {
		t.Fatal("removed node still registered")
	}
	if len(s.root.kids) != 0 {
		t.Fatal("removed node still parented")
	}
	want := `[{"id":2,"op":"remove"}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestInsertThenSet(t *testing.T) {
	root := Panel()
	s := liveSession(root)
	lbl := Label("old")
	root.Add(lbl)
	lbl.SetText("new")
	want := `[{"index":0,"node":{"id":2,"type":"label","p":{"text":"new"}},"op":"insert","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestClear(t *testing.T) {
	root := Panel().Kids(Label("a"), Label("b"))
	s := liveSession(root)
	root.Clear()
	want := `[{"id":2,"op":"remove"},{"id":3,"op":"remove"}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if len(s.nodes) != 1 {
		t.Fatalf("id map holds %d nodes; want just the root", len(s.nodes))
	}
}

func TestSetValueNow(t *testing.T) {
	f := TextField("a")
	s := liveSession(Panel().Kids(f))
	f.SetValueNow("$1,000")
	want := `[{"cmd":"value","id":2,"op":"cmd","value":"$1,000"}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if f.Prop("value") != "$1,000" {
		t.Fatalf("server copy of the value = %v", f.Prop("value"))
	}
}

func TestThemeTiming(t *testing.T) {
	tokens := map[string]string{"accent": "#ff0000"}

	pre := &Session{nodes: map[int]*Base{}}
	pre.SetTheme(tokens)
	if len(pre.ops) != 0 {
		t.Fatalf("pre-mount SetTheme queued %d ops; want 0", len(pre.ops))
	}
	if pre.theme == nil {
		t.Fatal("pre-mount SetTheme must store tokens for the mount")
	}

	s := liveSession(Panel())
	s.SetTheme(tokens)
	want := `[{"op":"theme","tokens":{"accent":"#ff0000"}}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestTreeFlatten(t *testing.T) {
	items := []TreeItem{
		{Key: "a", Cells: []string{"a"}, Kids: []TreeItem{
			{Key: "a1", Cells: []string{"a1"}},
			{Key: "a2", Cells: []string{"a2"}, Kids: []TreeItem{{Key: "a2x", Cells: []string{"a2x"}}}},
		}},
		{Key: "b", Cells: []string{"b"}},
	}
	tree := Tree([]Col{{Key: "n", Title: "N"}}, items)
	s := liveSession(Panel().Kids(tree))
	if rc, _ := tree.Prop("rowCount").(int); rc != 2 {
		t.Fatalf("collapsed rowCount = %v; want 2 (roots only)", tree.Prop("rowCount"))
	}

	tree.lastStart, tree.lastEnd, tree.hasRange = 0, 9, true
	s.ops = nil
	tree.Expand("a")
	if rc, _ := tree.Prop("rowCount").(int); rc != 4 {
		t.Fatalf("expanded rowCount = %v; want 4 (a, a1, a2, b)", tree.Prop("rowCount"))
	}
	want := `[{"id":2,"op":"set","p":{"rowCount":4}},` +
		`{"id":2,"meta":[{"d":0,"k":true,"key":"a","x":true},{"d":1,"key":"a1"},` +
		`{"d":1,"k":true,"key":"a2"},{"d":0,"key":"b"}],"op":"rows",` +
		`"reset":true,"rows":[["a"],["a1"],["a2"],["b"]],"start":0}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s\nwant %s", got, want)
	}

	var toggled string
	tree.OnRowToggle(func(key string, expanded bool) {
		toggled = key
		if expanded {
			t.Fatalf("toggle of open %q reported expanded=true", key)
		}
	})
	tree.toggleTreeRow("a")
	if rc, _ := tree.Prop("rowCount").(int); rc != 2 || toggled != "a" {
		t.Fatalf("after toggle: rowCount %v, callback key %q; want 2, a", tree.Prop("rowCount"), toggled)
	}
}

func TestUniformMerge(t *testing.T) {
	pane := Shader(FX{Frag: "vec4 effect(vec2 uv){return vec4(0.0);}",
		Uniforms: map[string]float64{"u_a": 1, "u_b": 2}})
	s := liveSession(Panel().Kids(pane))
	pane.SetUniform("u_a", 3)
	want := `[{"id":2,"op":"set","p":{"uniforms":{"u_a":3}}}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	u, _ := pane.Prop("uniforms").(map[string]float64)
	if u["u_a"] != 3 || u["u_b"] != 2 {
		t.Fatalf("stored uniforms = %v; want merged u_a:3 u_b:2", u)
	}
}

func TestPreloadDedup(t *testing.T) {
	s := liveSession(Panel())
	s.Preload("/a.png", "/b.png")
	s.Preload("/a.png")
	want := `[{"images":["/a.png","/b.png"],"op":"resource"}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestEventFlood(t *testing.T) {
	fired, drags := 0, 0
	btn := Button("x").OnClick(func() { fired++ })
	g := Glass().OnDragTo(func(x, y float64) { drags++ })
	s := liveSession(Panel().Kids(btn, g))
	for range 400 {
		s.dispatch(clientMsg{T: "ev", ID: g.id, Ev: "drag", Value: map[string]any{"x": 1.0, "y": 1.0}, Seq: 1})
	}
	for range 400 {
		s.dispatch(clientMsg{T: "ev", ID: btn.id, Ev: "click", Seq: 1})
	}
	if fired != 400 {
		t.Fatalf("clicks delivered %d; want all 400", fired)
	}
	if drags < 200 || drags > 300 {
		t.Fatalf("drag flood delivered %d; want ~240 (bucket burst)", drags)
	}
}

func TestMotionFlood(t *testing.T) {
	keys := 0
	g := TermGrid().OnTermInput(func(TermInput) { keys++ }).OnTermMouse(func(TermMouse) {})
	s := liveSession(Panel().Kids(g))
	for i := 0; i < 1000; i++ {
		s.dispatch(clientMsg{T: "ev", ID: g.id, Ev: "term-mouse", Value: map[string]any{"kind": "motion", "x": float64(i % 200)}, Seq: 1})
	}
	for i := 0; i < 10; i++ {
		s.dispatch(clientMsg{T: "ev", ID: g.id, Ev: "term-input", Value: map[string]any{"t": "a"}, Seq: 1})
	}
	if keys != 10 {
		t.Fatalf("keys after motion flood = %d; want 10", keys)
	}
}

func TestFocusCmd(t *testing.T) {
	b := Button("x")
	s := liveSession(Panel().Kids(b))
	b.Reveal()
	b.Focus()
	s.queuePendingFocus()
	want := `[{"cmd":"reveal","id":2,"op":"cmd"},{"cmd":"focus","id":2,"op":"cmd"}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if _, ok := b.props["focusSeq"]; ok {
		t.Fatal("focus leaked into the props")
	}
}

func TestFocusOrder(t *testing.T) {
	root := Panel()
	s := liveSession(root)
	f := TextField("")
	f.Focus()
	root.Add(f)
	s.queuePendingFocus()
	got := opsJSON(t, s)
	if !strings.HasPrefix(got, `[{"index":0,"node":`) || !strings.HasSuffix(got, `{"cmd":"focus","id":2,"op":"cmd"}]`) {
		t.Fatalf("ops = %s; want the insert first and the focus last", got)
	}
}

func TestAppendText(t *testing.T) {
	lbl := Label("a")
	rt := RichText(Span{Text: "x"})
	s := liveSession(Panel().Kids(lbl, rt))
	lbl.AppendText("b").AppendText("c")
	rt.AppendSpans(Span{Text: "y", Bold: true})
	want := `[{"id":2,"op":"append","text":"bc"},{"id":3,"op":"append","spans":[{"text":"y","bold":true}]}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if lbl.props["text"] != "abc" || len(rt.props["spans"].([]Span)) != 2 {
		t.Fatalf("props after append: %v %v", lbl.props["text"], rt.props["spans"])
	}
}

func TestAppendInserted(t *testing.T) {
	panel := Panel()
	s := liveSession(panel)
	lbl := Label("a")
	panel.Add(lbl)
	lbl.AppendText("b")
	got := opsJSON(t, s)
	if strings.Contains(got, `"append"`) || !strings.Contains(got, `"text":"ab"`) {
		t.Fatalf("ops = %s; want the insert to carry ab and no append", got)
	}
}

func TestGrowFixed(t *testing.T) {
	lbl := Label("a").Grow(2)
	s := liveSession(Panel().Kids(lbl))
	lbl.Fixed(30)
	want := `[{"id":2,"op":"set","p":{"grow":null}},{"id":2,"op":"set","p":{"fixed":30}}]`
	if got, _ := s.patch.patch(0, s.ops); !strings.Contains(string(got), want[1:len(want)-1]) {
		t.Fatalf("patch = %s; want it to hold %s", got, want)
	}
	if lbl.Prop("grow") != nil || lbl.Prop("fixed") != 30.0 {
		t.Fatalf("props = %v", lbl.PropKeys())
	}
}
