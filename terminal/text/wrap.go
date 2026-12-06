package text

import (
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
	s     string
	maxW  float32
	lines []Line
	reach []int
}

func (c *WrapCache) Wrap(measure func(string) float32, s string, maxW float32) []Line {
	if c.lines != nil && c.s == s && c.maxW == maxW {
		return c.lines
	}
	old, oldLines, oldReach := c.s, c.lines, c.reach
	if c.maxW != maxW {
		oldLines, oldReach = nil, nil
	}
	p := 0
	for p < len(old) && p < len(s) && old[p] == s[p] {
		p++
	}
	q := 0
	for q < len(old)-p && q < len(s)-p && old[len(old)-1-q] == s[len(s)-1-q] {
		q++
	}
	// lines that never read past the first changed byte are still valid
	j := 0
	for j < len(oldLines) && oldReach[j] <= p {
		j++
	}
	lines := append([]Line(nil), oldLines[:j]...)
	reach := append([]int(nil), oldReach[:j]...)
	w := wrapper{measure: func(a, b int) float32 { return measure(s[a:b]) }, s: s, maxW: maxW}
	if j > 0 {
		w.seek(oldLines[j].Start)
	} else {
		w.seek(0)
	}
	delta := len(s) - len(old)
	k := j
	for !w.done {
		if pos := w.pos(); pos >= len(s)-q {
			for k < len(oldLines) && oldLines[k].Start < pos-delta {
				k++
			}
			if k < len(oldLines) && oldLines[k].Start == pos-delta {
				for i := k; i < len(oldLines); i++ {
					lines = append(lines, Line{oldLines[i].Start + delta, oldLines[i].End + delta})
					reach = append(reach, oldReach[i]+delta)
				}
				break
			}
		}
		ln, r := w.step()
		lines = append(lines, ln)
		reach = append(reach, r)
	}
	c.s, c.maxW, c.lines, c.reach = s, maxW, lines, reach
	return lines
}

type wrapper struct {
	measure func(start, end int) float32
	s       string
	maxW    float32

	bounds []int
	n, i   int
	end    int
	reach  int
	done   bool
}

func (w *wrapper) seek(pos int) {
	w.end = len(w.s)
	if nl := strings.IndexByte(w.s[pos:], '\n'); nl >= 0 {
		w.end = pos + nl
	}
	w.bounds = w.bounds[:0]
	for i := pos; i < w.end; {
		w.bounds = append(w.bounds, i)
		_, sz := utf8.DecodeRuneInString(w.s[i:w.end])
		i += sz
	}
	w.bounds = append(w.bounds, w.end)
	w.n, w.i = len(w.bounds)-1, 0
}

func (w *wrapper) pos() int { return w.bounds[w.i] }

// decoding a rune peeks up to UTFMax bytes past the bound
func (w *wrapper) at(x int) int {
	b := w.bounds[x]
	r := b + utf8.UTFMax
	if x == w.n || r > w.end {
		r = w.end + 1
	}
	w.reach = max(w.reach, r)
	return b
}

func (w *wrapper) step() (Line, int) {
	w.reach = 0
	s, n, i := w.s, w.n, w.i
	var ln Line
	if n == 0 {
		ln = Line{w.bounds[0], w.bounds[0]}
	} else {
		lo, hi := i+1, n
		for step := 1; lo < hi; step *= 2 {
			k := min(lo+step, hi)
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
		if brk < n {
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
		for brk < n && lineEnd > i && s[w.at(lineEnd)-1] == ' ' {
			lineEnd--
		}
		le := w.at(lineEnd)
		if lineEnd == i {
			le = w.at(brk)
		}
		ln = Line{w.at(i), le}
		i = brk
		for i < n && s[w.at(i)] == ' ' {
			i++
		}
	}
	if i < n {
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
