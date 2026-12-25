package ui

import (
	"encoding/binary"
	"hash/maphash"
	"math"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

type SemanticDiff struct {
	Set   []SemanticNode
	Gone  []int
	Focus int
}

type semSent struct {
	hash uint64
	w    Widget
}

type semState struct {
	on      bool
	all     bool
	touched []Widget
	trees   []Widget
	gone    []int
	sent    map[int]semSent
	seed    maphash.Seed
}

func (u *UI) noteSemantics(w Widget, b *Core, changed bool) {
	if changed && !b.semNoted {
		b.semNoted = true
		u.sem.touched = append(u.sem.touched, w)
	}
	if sv, ok := w.(*ScrollView); ok && (sv.ScrollX != sv.semX || sv.ScrollY != sv.semY) {
		sv.semX, sv.semY = sv.ScrollX, sv.ScrollY
		u.sem.trees = append(u.sem.trees, w)
	}
}

func (u *UI) noteSemanticGone(w Widget) {
	b := w.Base()
	if b.semID != 0 {
		u.sem.gone = append(u.sem.gone, b.semID)
	}
	for _, k := range b.Kids {
		u.noteSemanticGone(k)
	}
}

func (u *UI) SemanticWidget(id int) Widget { return u.sem.sent[id].w }

func (u *UI) SemanticChanges() (SemanticDiff, bool) {
	s := &u.sem
	if !s.on {
		s.on, s.all = true, true
		s.sent = map[int]semSent{}
		s.seed = maphash.MakeSeed()
	}
	u.semDirty = false
	var d SemanticDiff
	for _, id := range s.gone {
		u.semDrop(&d, id)
	}
	s.gone = s.gone[:0]
	switch {
	case s.all:
		seen := make(map[int]bool, len(s.sent))
		if u.Root != nil {
			u.semWalk(&d, u.Root, 0, 0, seen)
		}
		for id := range s.sent {
			if !seen[id] {
				u.semDrop(&d, id)
			}
		}
		for _, w := range s.touched {
			w.Base().semNoted = false
		}
	default:
		for _, w := range s.trees {
			if within(w, u.Root) {
				dx, dy := contentShift(w)
				u.semWalk(&d, w, dx, dy, nil)
			}
		}
		for _, w := range s.touched {
			w.Base().semNoted = false
			if within(w, u.Root) {
				dx, dy := contentShift(w)
				u.semEval(&d, w, dx, dy)
			}
		}
	}
	clear(s.touched)
	clear(s.trees)
	s.touched, s.trees, s.all = s.touched[:0], s.trees[:0], false
	if len(d.Set) == 0 && len(d.Gone) == 0 {
		return d, false
	}
	if f := u.focused; f != nil {
		if id := f.Base().semID; s.sent[id].w == f {
			if sem := f.Semantics(); sem != nil && sem.Role != RoleTextbox {
				d.Focus = id
			}
		}
	}
	return d, true
}

func contentShift(w Widget) (dx, dy float32) {
	for a := w.Base().Parent; a != nil && !w.Base().modal; w, a = a, a.Base().Parent {
		if sh, ok := a.(contentShifter); ok {
			ox, oy := sh.contentOffset()
			dx, dy = dx+ox, dy+oy
		}
	}
	return dx, dy
}

func (u *UI) semDrop(d *SemanticDiff, id int) {
	if _, ok := u.sem.sent[id]; ok {
		delete(u.sem.sent, id)
		d.Gone = append(d.Gone, id)
	}
}

func (u *UI) semWalk(d *SemanticDiff, w Widget, dx, dy float32, seen map[int]bool) {
	if w.Base().modal {
		dx, dy = 0, 0
	}
	if id := u.semEval(d, w, dx, dy); id != 0 && seen != nil {
		seen[id] = true
	}
	if sh, ok := w.(contentShifter); ok {
		ox, oy := sh.contentOffset()
		dx, dy = dx+ox, dy+oy
	}
	for _, k := range w.Base().Kids {
		u.semWalk(d, k, dx, dy, seen)
	}
}

func (u *UI) semEval(d *SemanticDiff, w Widget, dx, dy float32) int {
	b := w.Base()
	sem := w.Semantics()
	if sem == nil {
		if b.semID != 0 {
			u.semDrop(d, b.semID)
		}
		return 0
	}
	n := u.semNode(w, sem, dx, dy)
	h := u.semHash(&n)
	if old, ok := u.sem.sent[n.ID]; !ok || old.hash != h {
		u.sem.sent[n.ID] = semSent{hash: h, w: w}
		d.Set = append(d.Set, n)
	}
	return n.ID
}

func (u *UI) semNode(w Widget, sem *Semantic, dx, dy float32) SemanticNode {
	b := w.Base()
	if b.semID == 0 {
		u.semSeq++
		b.semID = u.semSeq
	}
	n := SemanticNode{
		ID: b.semID, Widget: w, Focused: u.focused == w, Semantic: *sem,
		Bounds: gfx.R(b.Bounds.X+dx, b.Bounds.Y+dy, b.Bounds.W, b.Bounds.H),
	}
	n.Disabled = b.Disabled
	return n
}

func (u *UI) semHash(n *SemanticNode) uint64 {
	var h maphash.Hash
	h.SetSeed(u.sem.seed)
	flag := func(on bool) {
		if on {
			h.WriteByte(1)
		} else {
			h.WriteByte(0)
		}
	}
	text := func(s string) {
		h.WriteString(s)
		h.WriteByte(0xff)
	}
	num := func(v int) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], uint64(v))
		h.Write(b[:])
	}
	rect := func(r gfx.Rect) {
		var b [16]byte
		for i, f := range [4]float32{r.X, r.Y, r.W, r.H} {
			binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(f))
		}
		h.Write(b[:])
	}
	text(string(n.Role))
	text(n.Label)
	text(n.Value)
	flag(n.Checked)
	flag(n.Disabled)
	flag(n.Focused)
	rect(n.Bounds)
	num(n.RowCount)
	num(len(n.Rows))
	for i := range n.Rows {
		r := &n.Rows[i]
		text(r.Label)
		flag(r.Selected)
		rect(r.Bounds)
		num(r.Index)
	}
	return h.Sum64()
}
