package ui

import (
	"sort"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

const trackKids = 32

type kidTrack struct {
	touched, spare []Widget
	gen            uint32
	walked         bool
	painted        bool
	laid           bool
	reindex        bool
	unionOK        bool
	lo, hi         int32
	union          gfx.Rect
}

func (b *Core) tracking() *kidTrack {
	if b.track == nil && len(b.Kids) >= trackKids {
		b.track = &kidTrack{}
	}
	return b.track
}

func (t *kidTrack) forget() {
	clear(t.touched)
	*t = kidTrack{touched: t.touched[:0], spare: t.spare}
}

func (b *Core) touch() {
	if b.Parent == nil {
		return
	}
	t := b.Parent.Base().track
	if t == nil || !t.walked || b.touchGen == t.gen {
		return
	}
	b.touchGen = t.gen
	t.touched = append(t.touched, b.self)
}

func (u *UI) walk(c Widget, anim bool, dt float32) {
	if anim {
		u.animWalk(c, dt)
	} else {
		u.markPaint(c)
	}
}

func (u *UI) walkKids(b *Core, anim bool, dt float32) (need, clean bool) {
	clean = true
	t := b.tracking()
	if t == nil {
		for _, c := range b.Kids {
			cb := c.Base()
			if u.mustWalk(cb) {
				u.walk(c, anim, dt)
			}
			need = need || cb.needsPaint
			clean = clean && cb.walkClean
		}
		return need, clean
	}
	if !t.walked || u.walkAll {
		u.trackGen++
		clear(t.touched)
		t.touched, t.gen, t.walked = t.touched[:0], u.trackGen, true
		t.unionOK, t.reindex = false, true
		for i, c := range b.Kids {
			cb := c.Base()
			cb.kidIdx = int32(i)
			if u.mustWalk(cb) {
				u.walk(c, anim, dt)
			}
			need = need || cb.needsPaint
			if !cb.walkClean {
				clean = false
				cb.touch()
			}
		}
		return need, clean
	}
	work := t.touched
	t.touched = t.spare[:0]
	for _, c := range work {
		cb := c.Base()
		cb.touchGen = 0
		if cb.Parent != b.self {
			continue
		}
		was, wasOK := cb.visual, cb.visualOK
		if u.mustWalk(cb) {
			u.walk(c, anim, dt)
		}
		need = need || cb.needsPaint
		if !cb.walkClean {
			clean = false
			cb.touch()
		}
		if cb.visual != was || cb.visualOK != wasOK {
			t.kidMoved(b, cb)
		}
	}
	clear(work)
	t.spare = work[:0]
	return need, clean
}

func (t *kidTrack) kidMoved(b, cb *Core) {
	if cb.modal {
		return
	}
	kids := b.Kids
	i := int(cb.kidIdx)
	if !cb.visualOK || i >= len(kids) || kids[i].Base() != cb {
		t.unionOK, t.reindex = false, true
		return
	}
	if t.unionOK {
		t.union = gfx.Union(t.union, cb.visual)
	}
	top, bot := cb.visual.Y, cb.visual.Y+cb.visual.H
	if i > 0 {
		if p := kids[i-1].Base().visual; top < p.Y || bot < p.Y+p.H {
			t.reindex = true
		}
	}
	if i+1 < len(kids) {
		if n := kids[i+1].Base().visual; n.Y < top || n.Y+n.H < bot {
			t.reindex = true
		}
	}
}

func (b *Core) kidsIn(view gfx.Rect) (int, int) {
	kids := b.Kids
	lo := sort.Search(len(kids), func(i int) bool {
		v := kids[i].Base().visual
		return v.Y+v.H > view.Y
	})
	hi := sort.Search(len(kids), func(i int) bool {
		return kids[i].Base().visual.Y >= view.Y+view.H
	})
	return lo, max(lo, hi)
}

func (t *kidTrack) window(b *Core, lo, hi int) {
	for i := int(t.lo); i < int(t.hi) && i < len(b.Kids); i++ {
		if i >= lo && i < hi {
			continue
		}
		cb := b.Kids[i].Base()
		if !cb.culled {
			leaveWindow(b.Kids[i])
		}
		cb.culled, cb.cacheLen, cb.cacheBounds = true, 0, cb.Bounds
	}
	t.lo, t.hi = int32(lo), int32(hi)
}
