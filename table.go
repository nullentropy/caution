package caution

import (
	"math"
	"slices"

	"github.com/nullentropy/caution/wire"
)

type ColKind string

const (
	ColText     ColKind = ""
	ColButton   ColKind = "button"
	ColCheckbox ColKind = "checkbox"
	ColProgress ColKind = "progress"
)

type Col struct {
	Key, Title    string
	Weight, Width float64
	Kind          ColKind
}

func colSpecs(cols []Col) []map[string]any {
	arr := make([]map[string]any, 0, len(cols))
	for _, c := range cols {
		m := map[string]any{"key": c.Key, "title": c.Title}
		if c.Width > 0 {
			m["width"] = c.Width
		} else if c.Weight > 0 {
			m["weight"] = c.Weight
		}
		if c.Kind != "" {
			mustBeOneOf("column kind", c.Kind, ColButton, ColCheckbox, ColProgress)
			m["kind"] = string(c.Kind)
		}
		arr = append(arr, m)
	}
	return arr
}

type SortDir string

const (
	SortAsc  SortDir = "asc"
	SortDesc SortDir = "desc"
)

type rows[T any] struct{ pressable[T] }

func (n *rows[T]) SortBy(key string, dir SortDir) T {
	mustBeOneOf("sort direction", dir, SortAsc, SortDesc)
	n.forgetRows()
	return n.put(wire.PropSortBy, map[string]any{"key": key, "dir": string(dir)})
}

func (n *rows[T]) OnSort(fn func(key string, asc bool)) T {
	n.own().onSort = fn
	return n.on(wire.EvSort)
}

func (n *rows[T]) OnRowSelect(fn func(row int)) T {
	n.own().onRowSelect = fn
	return n.on(wire.EvRowSelect)
}

func (n *rows[T]) OnRowSelectKey(fn func(row int, key string)) T {
	n.own().onRowSelectKey = fn
	return n.on(wire.EvRowSelect)
}

func (n *rows[T]) OnRowActivate(fn func(row int)) T {
	n.own().onRowActivate = fn
	return n.on(wire.EvRowActivate)
}

func (n *rows[T]) OnRowActivateKey(fn func(row int, key string)) T {
	n.own().onRowActivateKey = fn
	return n.on(wire.EvRowActivate)
}

func (n *rows[T]) OnCellActivate(fn func(row int, key, col, value string)) T {
	n.own().onCellActivate = fn
	return n.on(wire.EvCellActivate)
}

func (n *rows[T]) OnColResize(fn func(key string, width float64)) T {
	n.own().onColResize = fn
	return n.on(wire.EvColResize)
}

func (n *rows[T]) RowHeight(h float64) T       { return n.put(wire.PropRowHeight, h) }
func (n *rows[T]) SetSelected(row int) T       { return n.put(wire.PropSelected, row) }
func (n *rows[T]) SetSelectedKey(key string) T { return n.put(wire.PropSelectedKey, key) }
func (n *rows[T]) Selected() int               { return selected(n.props) }

type TableNode struct{ rows[*TableNode] }

func Table(cols []Col, rowCount int) *TableNode {
	n := mk[TableNode](kTable).put(wire.PropColumns, colSpecs(cols)).put(wire.PropRowCount, rowCount)
	return n.on(wire.EvVisibleRange)
}

func (n *TableNode) RowsFunc(fn func(start, end int) [][]string) *TableNode {
	n.own().rowsFn = fn
	return n
}

func (n *TableNode) RowKey(col int) *TableNode { return n.put(wire.PropRowKey, col) }

func (n *TableNode) SetRowCount(c int) *TableNode {
	n.set(wire.PropRowCount, c)
	return n.RefreshRows()
}

func (n *TableNode) RefreshRows() *TableNode {
	n.refreshRows()
	return n
}

func (b *Base) refreshRows() {
	if b.sess != nil && b.hasRange {
		b.sess.sendRows(b, b.lastStart, b.lastEnd, true)
	}
}

type rowSpan struct{ start, end, count int }

func (b *Base) forgetRows() {
	if b.sess != nil {
		delete(b.sess.rowsSent, b.id)
	}
}

func (s *Session) sendRows(n *Base, start, end int, reset bool) {
	count, counted := n.props.get(wire.PropRowCount).(int)
	if counted {
		end = max(min(end, count-1), start-1)
	}
	have, ok := s.rowsSent[n.id]
	delete(s.rowsSent, n.id)
	segs := [][2]int{{start, end}}
	if !reset && ok && have.count == count && s.caps.has(wire.CapRowDelta) {
		segs = [][2]int{{start, min(end, have.start-1)}, {max(start, have.end+1), end}}
	}
	full := true
	for _, g := range segs {
		if g[1] < g[0] && !reset {
			continue
		}
		rows, meta := n.rowsWindow(g[0], g[1])
		if rows == nil {
			full = false
			continue
		}
		s.queueRows(n.id, g[0], rows, meta, reset)
		full = full && len(rows) == max(0, g[1]-g[0]+1)
	}
	if full {
		if s.rowsSent == nil {
			s.rowsSent = map[int]rowSpan{}
		}
		s.rowsSent[n.id] = rowSpan{start, end, count}
	}
}

const maxRowWindow = 4096

func rowWindow(start, end int) (int, int) {
	start = min(max(start, 0), math.MaxInt32-maxRowWindow)
	return start, min(max(end, start-1), start+maxRowWindow-1)
}

func (n *Base) rowsWindow(start, end int) ([][]string, []map[string]any) {
	if count, ok := n.props.get(wire.PropRowCount).(int); ok {
		end = max(min(end, count-1), start-1)
	}
	if n.kind.typ == wire.Tree {
		return n.treeRowsWindow(start, end)
	}
	if n.rowsFn == nil {
		return nil, nil
	}
	return n.rowsFn(start, end), nil
}

type TreeItem struct {
	Key   string
	Cells []string
	Kids  []TreeItem
}

type flatRow struct {
	key        string
	cells      []string
	depth      int
	expandable bool
	expanded   bool
}

type TreeNode struct{ rows[*TreeNode] }

func Tree(cols []Col, items []TreeItem) *TreeNode {
	n := mk[TreeNode](kTree).put(wire.PropColumns, colSpecs(cols))
	n.own().treeOpen = map[string]bool{}
	return n.SetItems(items).on(wire.EvVisibleRange).on(wire.EvToggle)
}

func (n *TreeNode) SetItems(items []TreeItem) *TreeNode {
	n.own().treeItems = items
	n.reflatten()
	n.refreshRows()
	return n
}

func (n *TreeNode) OnRowToggle(fn func(key string, expanded bool)) *TreeNode {
	n.own().onTreeToggle = fn
	return n
}

func (n *TreeNode) Expand(keys ...string) *TreeNode {
	for _, k := range keys {
		n.own().treeOpen[k] = true
	}
	n.reflatten()
	n.refreshRows()
	return n
}

func (n *TreeNode) Collapse(keys ...string) *TreeNode {
	for _, k := range keys {
		delete(n.treeOpen, k)
	}
	n.reflatten()
	n.refreshRows()
	return n
}

func (n *Base) toggleTreeRow(key string) {
	if !slices.ContainsFunc(n.treeFlat, func(r flatRow) bool { return r.key == key && r.expandable }) {
		return
	}
	if n.treeOpen[key] {
		delete(n.treeOpen, key)
	} else {
		n.own().treeOpen[key] = true
	}
	n.reflatten()
	n.refreshRows()
	if n.onTreeToggle != nil {
		n.onTreeToggle(key, n.treeOpen[key])
	}
}

func (n *Base) reflatten() {
	n.own().treeFlat = n.treeFlat[:0]
	var walk func(items []TreeItem, depth int)
	walk = func(items []TreeItem, depth int) {
		for _, it := range items {
			open := n.treeOpen[it.Key] && len(it.Kids) > 0
			n.own().treeFlat = append(n.treeFlat, flatRow{
				key: it.Key, cells: it.Cells, depth: depth,
				expandable: len(it.Kids) > 0, expanded: open,
			})
			if open {
				walk(it.Kids, depth+1)
			}
		}
	}
	walk(n.treeItems, 0)
	n.set(wire.PropRowCount, len(n.treeFlat))
}

func (n *Base) treeRowsWindow(start, end int) ([][]string, []map[string]any) {
	if start < 0 {
		start = 0
	}
	rows := make([][]string, 0, max(0, end-start+1))
	meta := make([]map[string]any, 0, cap(rows))
	for i := start; i <= end && i < len(n.treeFlat); i++ {
		f := n.treeFlat[i]
		rows = append(rows, f.cells)
		m := map[string]any{"key": f.key, "d": f.depth}
		if f.expandable {
			m["k"] = true
			if f.expanded {
				m["x"] = true
			}
		}
		meta = append(meta, m)
	}
	return rows, meta
}
