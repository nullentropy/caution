package caution

import (
	"strings"
	"testing"
)

func TestReparent(t *testing.T) {
	a, b, c := Panel(), Panel(), Panel()
	a.Add(c)
	b.Add(c)
	a.Clear()
	if len(a.Children()) != 0 || len(b.Children()) != 1 || c.Parent() != b {
		t.Fatalf("a has %d, b has %d, c's parent is b: %v", len(a.Children()), len(b.Children()), c.Parent() == b)
	}
}

func TestReAddMove(t *testing.T) {
	a, b, c := Label("a"), Label("b"), Label("c")
	s := liveSession(Panel().Kids(a, b, c))
	s.root.Add(a)
	want := `[{"id":2,"index":2,"op":"move","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if k := s.root.Children(); k[0] != b || k[1] != c || k[2] != a {
		t.Fatal("children not reordered to b, c, a")
	}
	if s.nodes[2] != a {
		t.Fatal("moved node lost its id")
	}
}

func TestMoveKeepsBirth(t *testing.T) {
	x := Label("x")
	p1, p2 := Panel().Kids(x), Panel()
	s := liveSession(Panel().Kids(p1, p2))
	born := x.born
	s.seq += 5
	p2.Add(x)
	want := `[{"id":3,"index":0,"op":"move","parent":4}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if x.Parent() != p2 || len(p1.Children()) != 0 || x.born != born {
		t.Fatalf("parent is p2: %v, p1 has %d, born %d want %d", x.Parent() == p2, len(p1.Children()), x.born, born)
	}
}

func TestInsertIndex(t *testing.T) {
	a, c := Label("a"), Label("c")
	s := liveSession(Panel().Kids(a, c))
	b := Label("b")
	s.root.Insert(1, b)
	want := `[{"index":1,"node":{"id":4,"type":"label","p":{"text":"b"}},"op":"insert","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if k := s.root.Children(); k[0] != a || k[1] != b || k[2] != c {
		t.Fatal("children not a, b, c")
	}
}

func TestInsertMove(t *testing.T) {
	a, b, c := Label("a"), Label("b"), Label("c")
	s := liveSession(Panel().Kids(a, b, c))
	s.root.Insert(0, c)
	want := `[{"id":4,"index":0,"op":"move","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
	if k := s.root.Children(); k[0] != c || k[1] != a || k[2] != b {
		t.Fatal("children not c, a, b")
	}
}

func TestInsertClamp(t *testing.T) {
	a := Label("a")
	s := liveSession(Panel().Kids(a))
	b, c := Label("b"), Label("c")
	s.root.Insert(9, b)
	s.root.Insert(-1, c)
	if k := s.root.Children(); k[0] != c || k[1] != a || k[2] != b {
		t.Fatal("children not c, a, b")
	}
	want := `[{"index":1,"node":{"id":3,"type":"label","p":{"text":"b"}},"op":"insert","parent":1},` +
		`{"index":0,"node":{"id":4,"type":"label","p":{"text":"c"}},"op":"insert","parent":1}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestMoveAfterInsert(t *testing.T) {
	s := liveSession(Panel())
	box, x := Panel(), Label("x")
	s.root.Add(box)
	s.root.Add(x)
	box.Add(x)
	want := `[{"index":0,"node":{"id":2,"type":"panel"},"op":"insert","parent":1},` +
		`{"index":1,"node":{"id":3,"type":"label","p":{"text":"x"}},"op":"insert","parent":1},` +
		`{"id":3,"index":0,"op":"move","parent":2}]`
	if got := opsJSON(t, s); got != want {
		t.Fatalf("ops = %s; want %s", got, want)
	}
}

func TestCyclePanics(t *testing.T) {
	inner := Panel()
	outer := Panel().Kids(inner)
	liveSession(Panel().Kids(outer))
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	inner.Add(outer)
}

func TestCrossSession(t *testing.T) {
	x := Label("x")
	liveSession(Panel().Kids(x))
	s := liveSession(Panel())
	s.root.Add(x)
	if got := opsJSON(t, s); !strings.Contains(got, `"op":"insert"`) || strings.Contains(got, `"op":"move"`) {
		t.Fatalf("ops = %s; want an insert", got)
	}
}

func TestSetKids(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		ops      int
	}{
		{"abc", "abc", 0},
		{"abc", "bca", 1},
		{"abcde", "aecdb", 2},
		{"abcd", "dcba", 3},
		{"abc", "xbyc", 3},
		{"abc", "", 3},
		{"", "ab", 2},
		{"abcdef", "fbxda", 5},
	} {
		nodes := map[rune]*Node{}
		get := func(r rune) *Node {
			if nodes[r] == nil {
				nodes[r] = Label(string(r))
			}
			return nodes[r]
		}
		var from, to []*Node
		for _, r := range tc.from {
			from = append(from, get(r))
		}
		for _, r := range tc.to {
			to = append(to, get(r))
		}
		s := liveSession(Panel().Kids(from...))
		s.root.SetKids(to...)
		got := ""
		for _, k := range s.root.Children() {
			got += k.Prop("text").(string)
		}
		if got != tc.to || len(s.ops) != tc.ops {
			t.Errorf("%s to %s: got %s with %d ops; want %d ops", tc.from, tc.to, got, len(s.ops), tc.ops)
		}
	}
}
