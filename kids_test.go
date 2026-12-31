package caution

import (
	"fmt"
	"math/rand"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func replayKids(t *testing.T, kids map[int][]int, ops []any) {
	t.Helper()
	drop := func(id int) {
		for p, list := range kids {
			if i := slices.Index(list, id); i >= 0 {
				kids[p] = slices.Delete(list, i, i+1)
			}
		}
	}
	for _, op := range ops {
		switch o := op.(type) {
		case idOp:
			if o.Op == wire.OpClear {
				kids[o.ID] = nil
				continue
			}
			drop(o.ID)
		case moveOp:
			drop(o.ID)
			kids[o.Parent] = slices.Insert(kids[o.Parent], min(o.Index, len(kids[o.Parent])), o.ID)
		case insertOp:
			kids[o.Parent] = slices.Insert(kids[o.Parent], min(o.Index, len(kids[o.Parent])), o.Node.b.id)
		default:
			t.Fatalf("unexpected op %T", op)
		}
	}
}

func TestSetKidsReplay(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for round := range 400 {
		n := rng.Intn(24)
		var have []Node
		for range n {
			have = append(have, Label("x"))
		}
		side := Panel().Kids(Label("s1"), Label("s2"), Label("s3"))
		list := Panel().Kids(have...)
		s := liveSession(Panel().Kids(list, side))

		want := slices.Clone(have)
		rng.Shuffle(len(want), func(i, j int) { want[i], want[j] = want[j], want[i] })
		want = want[:len(want)-rng.Intn(len(want)+1)]
		for range rng.Intn(4) {
			want = slices.Insert(want, rng.Intn(len(want)+1), Node(Label("new")))
		}
		if rng.Intn(3) == 0 {
			want = slices.Insert(want, rng.Intn(len(want)+1), side.Kid(rng.Intn(3)))
		}
		if round%5 == 0 {
			want = slices.Clone(have)
			slices.Reverse(want)
		}

		client := map[int][]int{}
		for _, p := range []*PanelNode{list, side} {
			for i := range p.NumKids() {
				client[p.id] = append(client[p.id], p.Kid(i).Base().id)
			}
		}
		list.SetKids(want...)
		replayKids(t, client, s.ops)

		var ids []int
		for i, k := range want {
			if list.Kid(i) != k || k.Parent() != list || s.nodes[k.Base().id] != k.Base() {
				t.Fatalf("round %d: server child %d is wrong", round, i)
			}
			ids = append(ids, k.Base().id)
		}
		if list.NumKids() != len(want) || !slices.Equal(client[list.id], ids) {
			t.Fatalf("round %d: the client would show %v; want %v", round, client[list.id], ids)
		}
		moved := 0
		for _, op := range s.ops {
			if _, ok := op.(moveOp); ok {
				moved++
			}
		}
		if round%5 == 0 && moved != max(0, n-1) {
			t.Fatalf("round %d: reversing %d kids took %d moves", round, n, moved)
		}
	}
}

func TestNilKids(t *testing.T) {
	var none *LabelNode
	stack := VStack().Kids(nil, Label("a"), none)
	stack.SetKids(Label("b"), nil, none)
	if stack.NumKids() != 1 {
		t.Errorf("Kids and SetKids kept %d children; want 1", stack.NumKids())
	}
}

func TestClearOp(t *testing.T) {
	a := Label("a")
	inner := Panel().Kids(Label("deep"))
	list := Panel().Kids(a, inner, Label("b"))
	s := liveSession(Panel().Kids(list))
	s.caps.clear = true
	list.Clear()
	list.Clear()
	if got := opsJSON(t, s); got != `[{"id":2,"op":"clear"}]` {
		t.Fatalf("ops for a client that listed clear = %s", got)
	}
	if list.NumKids() != 0 || a.Parent() != nil || len(s.nodes) != 2 || inner.NumKids() != 1 {
		t.Fatalf("after Clear: %d kids, %d live nodes", list.NumKids(), len(s.nodes))
	}
}

func TestCapsClear(t *testing.T) {
	mounts := make(chan *Session, 1)
	list := Panel().Kids(Label("a"), Panel().Kids(Label("deep")), Label("c"))
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		mounts <- s
		return Panel().Kids(list)
	}, Options{}))
	t.Cleanup(srv.Close)
	u := ui.New()
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	shown := func() string {
		if u.Root == nil || len(u.Root.Base().Kids) == 0 {
			return "unmounted"
		}
		out := ""
		for _, k := range u.Root.Base().Kids[0].Base().Kids {
			if l, ok := k.(*ui.Label); ok {
				out += l.Text
			} else {
				out += "?"
			}
		}
		return out
	}
	await := func(want string) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); shown() != want; {
			if time.Now().After(deadline) {
				t.Fatalf("client shows %q; want %q", shown(), want)
			}
			c.Pump()
			time.Sleep(2 * time.Millisecond)
		}
	}
	await("a?c")
	sess := <-mounts
	queued := make(chan string, 1)
	sess.Update(func() {
		list.Clear()
		list.Add(Label("z"))
		queued <- fmt.Sprint(sess.caps.clear, len(sess.ops))
	})
	if got := <-queued; got != "true 2" {
		t.Fatalf("clear capability and op count = %s", got)
	}
	await("z")
}

func TestHooksPerNode(t *testing.T) {
	for _, n := range everyNode() {
		v := reflect.ValueOf(n)
		for i := range v.NumMethod() {
			m := v.Type().Method(i)
			if m.Type.NumIn() != 2 || m.Type.In(1).Kind() != reflect.Func || m.Type.IsVariadic() {
				continue
			}
			arg := m.Type.In(1)
			fn := reflect.MakeFunc(arg, func([]reflect.Value) []reflect.Value {
				out := make([]reflect.Value, arg.NumOut())
				for j := range out {
					out[j] = reflect.Zero(arg.Out(j))
				}
				return out
			})
			v.Method(i).Call([]reflect.Value{fn})
			if !reflect.ValueOf(noHooks).IsZero() {
				t.Fatalf("%T.%s set a handler on every node", n, m.Name)
			}
		}
	}
	a, b := Tree(nil, nil), Tree(nil, nil)
	a.Context(ContextItem{Title: "x", OnPick: func() {}})
	a.Expand("k")
	if len(b.contextHandlers) != 0 || b.treeOpen["k"] || !reflect.ValueOf(noHooks).IsZero() {
		t.Fatal("menu items or open rows leaked to another node")
	}
}

func everyNode() []Node {
	return []Node{Panel(), Label(""), RichText(), Button(""), Checkbox("", false), TextField(""), TextArea(""),
		VStack(), HStack(), Dock(), Flow(), Scroll(), Grid(nil), HSplit(), Table(nil, 0), Tree(nil, nil),
		Select(nil, 0), Radio(nil, 0), TabBar(nil, 0), Progress(0), Slider(0, 1, 0), Dialog(""), Image(""),
		Shader(FX{}), Glass(), Veil(), TermGrid()}
}
