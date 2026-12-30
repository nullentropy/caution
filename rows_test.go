package caution

import (
	"fmt"
	"testing"

	"github.com/nullentropy/caution/wire"
)

func rowSession(t *testing.T, caps ...string) (*Session, *TableNode, *[][2]int) {
	t.Helper()
	var calls [][2]int
	table := Table([]Col{{Key: "n", Title: "N"}}, 1000).RowsFunc(func(start, end int) [][]string {
		calls = append(calls, [2]int{start, end})
		var rows [][]string
		for i := start; i <= end; i++ {
			rows = append(rows, []string{fmt.Sprint(i)})
		}
		return rows
	})
	s := liveSession(Panel().Kids(table))
	s.caps = clientCaps{names: map[string]bool{}}
	for _, c := range caps {
		s.caps.names[c] = true
	}
	return s, table, &calls
}

func sentRows(s *Session) (spans [][2]int, reset bool) {
	for _, o := range s.ops {
		if r, ok := o.(rowsOp); ok {
			spans = append(spans, [2]int{r.Start, r.Start + len(r.Rows) - 1})
			reset = reset || r.Reset
		}
	}
	return spans, reset
}

func TestRowDelta(t *testing.T) {
	s, table, calls := rowSession(t, wire.CapRowDelta)
	view := func(start, end int) {
		s.dispatch(clientMsg{T: "ev", ID: table.id, Ev: wire.EvVisibleRange,
			Value: map[string]any{"start": float64(start), "end": float64(end)}, Seq: 1})
	}
	steps := []struct {
		name  string
		do    func()
		want  [][2]int
		reset bool
	}{
		{"first", func() { view(0, 40) }, [][2]int{{0, 40}}, false},
		{"scroll", func() { view(1, 41) }, [][2]int{{41, 41}}, false},
		{"back", func() { view(0, 40) }, [][2]int{{0, 0}}, false},
		{"same", func() { view(0, 40) }, nil, false},
		{"grow", func() { view(0, 60) }, [][2]int{{41, 60}}, false},
		{"shrink", func() { view(10, 50) }, nil, false},
		{"jump", func() { view(500, 540) }, [][2]int{{500, 540}}, false},
		{"near", func() { view(495, 535) }, [][2]int{{495, 499}}, false},
		{"refresh", func() { table.RefreshRows() }, [][2]int{{495, 535}}, true},
		{"after", func() { view(496, 536) }, [][2]int{{536, 536}}, false},
		{"sort", func() {
			s.dispatch(clientMsg{T: "ev", ID: table.id, Ev: wire.EvSort,
				Value: map[string]any{"key": "n", "asc": true}, Seq: 1})
			view(497, 537)
		}, [][2]int{{497, 537}}, false},
		{"sortby", func() { table.SortBy("n", SortDesc); view(497, 537) }, [][2]int{{497, 537}}, false},
		{"count", func() { table.SetRowCount(520) }, [][2]int{{497, 519}}, true},
		{"clip", func() { view(498, 538) }, nil, false},
		{"remount", func() { s.sendMount(); view(498, 538) }, [][2]int{{498, 519}}, false},
		{"up", func() { view(490, 530) }, [][2]int{{490, 497}}, false},
		{"inner", func() { view(495, 500) }, nil, false},
		{"both", func() { view(490, 510) }, [][2]int{{490, 494}, {501, 510}}, false},
	}
	for _, st := range steps {
		s.ops, *calls = nil, nil
		st.do()
		got, reset := sentRows(s)
		if fmt.Sprint(got) != fmt.Sprint(st.want) || reset != st.reset {
			t.Fatalf("%s: sent %v reset=%v; want %v reset=%v", st.name, got, reset, st.want, st.reset)
		}
		if fmt.Sprint(*calls) != fmt.Sprint(st.want) {
			t.Fatalf("%s: RowsFunc called for %v; want %v", st.name, *calls, st.want)
		}
	}
}

func TestRowDeltaOld(t *testing.T) {
	s, table, _ := rowSession(t)
	for _, r := range [][2]int{{0, 40}, {1, 41}} {
		s.ops = nil
		s.dispatch(clientMsg{T: "ev", ID: table.id, Ev: wire.EvVisibleRange,
			Value: map[string]any{"start": float64(r[0]), "end": float64(r[1])}, Seq: 1})
		if got, _ := sentRows(s); fmt.Sprint(got) != fmt.Sprint([][2]int{r}) {
			t.Fatalf("client without %s got %v; want %v", wire.CapRowDelta, got, r)
		}
	}
}
