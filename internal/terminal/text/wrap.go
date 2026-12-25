package text

import (
	"sort"
	"strings"
	"unicode/utf8"
)

type Line struct{ Start, End int }

func Wrap(measure func(string) float32, s string, maxW float32) []Line {
	return WrapRanges(func(start, end int) float32 { return measure(s[start:end]) }, s, maxW)
}

func WrapRanges(measure func(start, end int) float32, s string, maxW float32) []Line {
	w := wrapper{measure: measure, s: s, maxW: maxW}
	w.seek(0)
	var out []Line
	for !w.done {
		ln, _ := w.step()
		out = append(out, ln)
	}
	return out
}

type WrapCache struct {
	s          string
	maxW       float32
	lines      []Line
	reach      []int
	spareLines []Line
	spareReach []int
	marks      []int
	kept       int
	stale      int
}

const marksKept = 4096

func (c *WrapCache) Wrap(measure func(string) float32, s string, maxW float32) []Line {
	return c.WrapRanges(func(a, b int) float32 { return measure(s[a:b]) }, s, maxW)
}

func (c *WrapCache) Kept() int { return c.kept }

func (c *WrapCache) Remeasured(from int) {
	if c.stale == 0 || from < c.stale-1 {
		c.stale = from + 1
	}
}

func (c *WrapCache) WrapRanges(measure func(start, end int) float32, s string, maxW float32) []Line {
	if c.lines != nil && c.stale == 0 && c.s == s && c.maxW == maxW {
		c.kept = len(c.lines)
		return c.lines
	}
	old, oldLines, oldReach := c.s, c.lines, c.reach
	if c.maxW != maxW {
		oldLines, oldReach = nil, nil
	}
	p := samePrefix(old, s)
	q := 0
	if c.stale > 0 {
		p, c.stale = min(p, c.stale-1), 0
	} else {
		q = sameSuffix(old, s, min(len(old), len(s))-p)
	}
	// lines that never read past the first changed byte are still valid
	j := sort.Search(len(oldReach), func(i int) bool { return oldReach[i] > p })
	w := wrapper{measure: measure, s: s, maxW: maxW, bounds: c.marks[:0]}
	if j > 0 {
		w.seek(oldLines[j].Start)
	} else {
		w.seek(0)
	}
	lines, reach := oldLines[:j], oldReach[:j]
	if q > 0 {
		lines = append(c.spareLines[:0], lines...)
		reach = append(c.spareReach[:0], reach...)
		c.spareLines, c.spareReach = oldLines[:0], oldReach[:0]
	}
	top := 0
	if j > 0 {
		top = reach[j-1]
	}
	delta := len(s) - len(old)
	k := j
	for !w.done {
		if pos := w.pos(); q > 0 && pos >= len(s)-q {
			for k < len(oldLines) && oldLines[k].Start < pos-delta {
				k++
			}
			if k < len(oldLines) && oldLines[k].Start == pos-delta {
				for i := k; i < len(oldLines); i++ {
					lines = append(lines, Line{oldLines[i].Start + delta, oldLines[i].End + delta})
					top = max(top, oldReach[i]+delta)
					reach = append(reach, top)
				}
				break
			}
		}
		ln, r := w.step()
		top = max(top, r)
		lines = append(lines, ln)
		reach = append(reach, top)
	}
	c.s, c.maxW, c.lines, c.reach, c.kept = s, maxW, lines, reach, j
	c.marks = nil
	if cap(w.bounds) <= marksKept {
		c.marks = w.bounds[:0]
	}
	return lines
}

type wrapper struct {
	measure func(start, end int) float32
	s       string
	maxW    float32

	bounds []int
	i      int
	end    int
	reach  int
	done   bool
}

func (w *wrapper) seek(pos int) {
	w.end = len(w.s)
	if nl := strings.IndexByte(w.s[pos:], '\n'); nl >= 0 {
		w.end = pos + nl
	}
	w.bounds = append(w.bounds[:0], pos)
	w.i = 0
}

func (w *wrapper) pos() int { return w.bounds[w.i] }

func (w *wrapper) has(x int) bool {
	for len(w.bounds) <= x {
		last := w.bounds[len(w.bounds)-1]
		if last >= w.end {
			return false
		}
		_, sz := utf8.DecodeRuneInString(w.s[last:w.end])
		w.bounds = append(w.bounds, last+sz)
	}
	return true
}

// decoding a rune peeks up to UTFMax bytes past the bound
func (w *wrapper) at(x int) int {
	b := w.bounds[x]
	r := b + utf8.UTFMax
	if r > w.end {
		r = w.end + 1
	}
	w.reach = max(w.reach, r)
	return b
}

func (w *wrapper) step() (Line, int) {
	w.reach = 0
	if w.i > 0 {
		w.bounds = w.bounds[:copy(w.bounds, w.bounds[w.i:])]
		w.i = 0
	}
	s, i := w.s, 0
	var ln Line
	if !w.has(1) {
		ln = Line{w.at(0), w.at(0)}
	} else {
		lo, hi := 1, 1
		for step := 1; ; step *= 2 {
			k := lo + step
			if !w.has(k) {
				k = len(w.bounds) - 1
			}
			hi = k
			if k == lo {
				break
			}
			if w.measure(w.at(i), w.at(k)) > w.maxW {
				hi = k - 1
				break
			}
			lo = k
		}
		for lo < hi {
			mid := (lo + hi + 1) >> 1
			if w.measure(w.at(i), w.at(mid)) <= w.maxW {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		brk := lo
		more := w.has(brk + 1)
		if more {
			sp := -1
			for j := brk; j > i; j-- {
				if s[w.at(j)-1] == ' ' || s[w.at(j)] == ' ' {
					sp = j
					break
				}
			}
			if sp > i {
				brk = sp
			}
		}
		lineEnd := brk
		for more && lineEnd > i && s[w.at(lineEnd)-1] == ' ' {
			lineEnd--
		}
		le := w.at(lineEnd)
		if lineEnd == i {
			le = w.at(brk)
		}
		ln = Line{w.at(i), le}
		i = brk
		for w.has(i+1) && s[w.at(i)] == ' ' {
			i++
		}
	}
	if w.has(i + 1) {
		w.i = i
		return ln, w.reach
	}
	r := w.end + 1
	if w.end >= len(s) {
		w.done = true
	} else {
		w.seek(w.end + 1)
	}
	return ln, r
}
