package caution

import (
	"slices"

	"github.com/nullentropy/caution/wire"
)

type holder[T any] struct{ node[T] }

type box[T any] struct{ holder[T] }

func (n *box[T]) OnClick(fn func()) T { n.onClick = fn; return n.on(wire.EvClick) }

func (n *holder[T]) Kids(kids ...Node) T {
	for _, k := range kids {
		if b := baseOf(k); b != nil {
			n.base.insert(len(n.kids), b)
		}
	}
	return n.typed
}

func (n *holder[T]) Add(child Node) Node { return n.Insert(len(n.kids), child) }

func (n *holder[T]) Insert(i int, child Node) Node {
	n.base.insert(i, child.Base())
	return child
}

func (n *holder[T]) Clear() T { n.base.clearKids(); return n.typed }

func (n *holder[T]) SetKids(want ...Node) T {
	kids := make([]*Base, 0, len(want))
	for _, k := range want {
		if b := baseOf(k); b != nil {
			kids = append(kids, b)
		}
	}
	n.base.setKids(kids)
	return n.typed
}

func (n *Base) insert(i int, child *Base) {
	moving := n.adopt(child)
	i = max(0, min(i, len(n.kids)))
	n.kids = slices.Insert(n.kids, i, child)
	n.announce(child, i, moving)
}

func (n *Base) adopt(child *Base) (moving bool) {
	for p := n; p != nil; p = p.parent {
		if p == child {
			panic("caution: cannot add a node under itself")
		}
	}
	moving = child.sess != nil && child.sess == n.sess
	if moving {
		child.unlink()
	} else if child.parent != nil {
		child.Remove()
	}
	child.parent = n
	return moving
}

func (n *Base) announce(child *Base, i int, moving bool) {
	switch {
	case moving:
		n.sess.queueMove(child.id, n.id, i)
	case n.sess != nil:
		n.sess.attach(child)
		n.sess.queueInsert(n.id, i, child)
	}
}

func (n *Base) unlink() {
	if p := n.parent; p != nil {
		if i := kidIndex(p.kids, n); i >= 0 {
			p.kids = slices.Delete(p.kids, i, i+1)
		}
		n.parent = nil
	}
}

func kidIndex(kids []*Base, n *Base) int {
	for i, j := 0, len(kids)-1; i <= j; i, j = i+1, j-1 {
		if kids[i] == n {
			return i
		}
		if kids[j] == n {
			return j
		}
	}
	return -1
}

func (n *Base) Remove() {
	n.unlink()
	if n.sess != nil {
		n.sess.queueRemove(n.id)
		n.sess.detach(n)
	}
}

func (n *Base) clearKids() {
	kids := n.kids
	if len(kids) == 0 {
		return
	}
	n.kids = nil
	s := n.sess
	for _, k := range kids {
		k.parent = nil
		if s != nil {
			s.detach(k)
		}
	}
	if s == nil {
		return
	}
	if s.caps.clear {
		s.ops = append(s.ops, idOp{Op: wire.OpClear, ID: n.id})
		return
	}
	for _, k := range kids {
		s.queueRemove(k.id)
	}
}

func (n *Base) setKids(want []*Base) {
	wantAt := make(map[*Base]int, len(want))
	for i, k := range want {
		if _, twice := wantAt[k]; twice {
			panic("caution: SetKids got the same node twice")
		}
		wantAt[k] = i
	}
	kept := n.kids[:0]
	for _, k := range n.kids {
		if _, ok := wantAt[k]; ok {
			kept = append(kept, k)
			continue
		}
		k.parent = nil
		if k.sess != nil {
			k.sess.queueRemove(k.id)
			k.sess.detach(k)
		}
	}
	clear(n.kids[len(kept):])

	at := make([]int, len(want))
	var seq, idx []int
	for i := range at {
		at[i] = -1
	}
	for p, k := range kept {
		at[wantAt[k]] = p
	}
	for i, p := range at {
		if p >= 0 {
			seq, idx = append(seq, p), append(idx, i)
		}
	}
	stays := make([]bool, len(want))
	for _, j := range increasingRun(seq) {
		stays[idx[j]] = true
	}
	movers := make(counts, len(kept)+1)
	for i, p := range at {
		if p >= 0 && !stays[i] {
			movers.add(p, 1)
		}
	}

	anchor := -1
	for i, k := range want {
		p := at[i]
		if stays[i] {
			anchor = p
			continue
		}
		pos := i
		if anchor >= 0 {
			pos += movers.before(anchor)
			if p >= 0 && p < anchor {
				pos--
			}
		}
		if p >= 0 {
			movers.add(p, -1)
			if n.sess != nil {
				n.sess.queueMove(k.id, n.id, pos)
			}
			continue
		}
		n.announce(k, pos, n.adopt(k))
	}
	n.kids = append(kept[:0], want...)
}

type counts []int

func (c counts) add(i, d int) {
	for i++; i < len(c); i += i & -i {
		c[i] += d
	}
}

func (c counts) before(i int) int {
	n := 0
	for ; i > 0; i -= i & -i {
		n += c[i]
	}
	return n
}

func increasingRun(seq []int) []int {
	var tails []int
	prev := make([]int, len(seq))
	for i, v := range seq {
		j, _ := slices.BinarySearchFunc(tails, v, func(t, v int) int { return seq[t] - v })
		prev[i] = -1
		if j > 0 {
			prev[i] = tails[j-1]
		}
		if j == len(tails) {
			tails = append(tails, i)
		} else {
			tails[j] = i
		}
	}
	out := make([]int, len(tails))
	if len(tails) > 0 {
		k := tails[len(tails)-1]
		for i := len(out) - 1; i >= 0; i-- {
			out[i] = k
			k = prev[k]
		}
	}
	return out
}
