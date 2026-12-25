package text

import (
	"sort"
	"unicode/utf8"
)

const chunkMin = 256

type Measurer struct {
	s      string
	bounds []int
	styles []string
	style  func(seg int) string
	shape  func(seg int, sub string) *Run
	chunks []chunk
	summed int
}

type chunk struct {
	start, end            int
	owner                 int
	kind                  byte
	built                 bool
	style                 string
	table                 []float32
	asc, desc             float32
	sumW, sumAsc, sumDesc float32
}

const (
	textChunk byte = iota
	tabChunk
	lineChunk
)

func NewMeasurer(shape func(seg int, sub string) *Run, style func(seg int) string) *Measurer {
	return &Measurer{shape: shape, style: style}
}

func (m *Measurer) Reset(s string, bounds []int) {
	if len(bounds) < 2 {
		bounds = nil
	}
	if m.chunks != nil && s == m.s && slicesEqual(bounds, m.bounds) && m.restyled(len(m.styles)-1) < 0 {
		return
	}
	keep := m.kept(s, bounds)
	at, owner := 0, 0
	if keep > 0 {
		at, owner = m.chunks[keep-1].end, m.chunks[keep-1].owner
	}
	m.s = s
	m.bounds = append(m.bounds[:0], bounds...)
	if m.chunks == nil {
		m.chunks = []chunk{}
	}
	clear(m.chunks[keep:])
	m.chunks = m.chunks[:keep]
	m.summed = min(m.summed, keep)
	if bounds == nil {
		m.styles = m.styles[:0]
		m.split(at, len(s), 0)
		return
	}
	m.styles = m.styles[:min(len(m.styles), owner)]
	for i := owner; i+1 < len(bounds); i++ {
		m.split(max(at, bounds[i]), bounds[i+1], i)
	}
}

func (m *Measurer) kept(s string, bounds []int) int {
	old := m.chunks
	if len(old) == 0 || (bounds == nil) != (len(m.bounds) == 0) {
		return 0
	}
	p := samePrefix(m.s, s)
	if bounds == nil {
		if m.restyled(0) == 0 {
			return 0
		}
		return sort.Search(len(old), func(i int) bool { return old[i].end >= p })
	}
	same := 0
	for same < len(bounds) && same < len(m.bounds) && bounds[same] == m.bounds[same] {
		same++
	}
	limit := 0
	if same < len(bounds) && same < len(m.bounds) {
		limit = min(bounds[same], m.bounds[same])
	}
	n := sort.Search(len(old), func(i int) bool {
		c := &old[i]
		return c.end >= p || c.owner >= same || c.owner == same-1 && c.end >= limit
	})
	if n == 0 {
		return 0
	}
	if o := m.restyled(old[n-1].owner); o >= 0 {
		return sort.Search(n, func(i int) bool { return old[i].owner >= o })
	}
	return n
}

func (m *Measurer) restyled(last int) int {
	if m.style == nil {
		return -1
	}
	for o := 0; o <= last && o < len(m.styles); o++ {
		a, b := 0, len(m.s)
		if len(m.bounds) > 0 {
			a, b = m.bounds[o], m.bounds[o+1]
		}
		if a < b && m.style(o) != m.styles[o] {
			return o
		}
	}
	return -1
}

func slicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *Measurer) split(a, b, owner int) {
	var style string
	if m.style != nil {
		if a < b {
			style = m.style(owner)
		}
		if owner == len(m.styles) {
			m.styles = append(m.styles, style)
		}
	}
	s := m.s
	for a < b {
		switch s[a] {
		case '\n':
			m.chunks = append(m.chunks, chunk{start: a, end: a + 1, owner: owner, kind: lineChunk, style: style})
			a++
			continue
		case '\t':
			m.chunks = append(m.chunks, chunk{start: a, end: a + 1, owner: owner, kind: tabChunk, style: style})
			a++
			continue
		}
		e := a
		for e < b && s[e] != '\n' && s[e] != '\t' {
			if e-a >= chunkMin && s[e-1] == ' ' && s[e] != ' ' {
				break
			}
			e++
		}
		m.chunks = append(m.chunks, chunk{start: a, end: e, owner: owner, style: style})
		a = e
	}
}

func (m *Measurer) Width(a, b int) float32 {
	if a >= b {
		return 0
	}
	k := sort.Search(len(m.chunks), func(i int) bool { return m.chunks[i].end > a })
	var w float32
	for ; a < b && k < len(m.chunks); k++ {
		c := &m.chunks[k]
		e := min(b, c.end)
		switch c.kind {
		case lineChunk:
		case tabChunk:
			w = m.tab(c, w)
		default:
			if t := m.table(c); t != nil {
				w += t[e-c.start] - t[a-c.start]
			} else {
				w += m.shape(c.owner, m.s[a:e]).Width
			}
		}
		a = e
	}
	return w
}

func (m *Measurer) Trim() {
	for i := range m.chunks {
		m.chunks[i].table, m.chunks[i].built = nil, false
	}
}

func (m *Measurer) tab(c *chunk, x float32) float32 {
	return NextTabStop(x, m.shape(c.owner, " ").Width*TabSize)
}

func (m *Measurer) Natural() (w, asc, desc float32) {
	if len(m.chunks) == 0 {
		r := m.shape(0, "")
		return 0, r.Ascent, r.Descent
	}
	if m.summed > 0 {
		c := &m.chunks[m.summed-1]
		w, asc, desc = c.sumW, c.sumAsc, c.sumDesc
	}
	for i := m.summed; i < len(m.chunks); i++ {
		c := &m.chunks[i]
		switch c.kind {
		case tabChunk:
			w = m.tab(c, w)
			r := m.shape(c.owner, "\t")
			asc, desc = max(asc, r.Ascent), max(desc, r.Descent)
		case lineChunk:
			r := m.shape(c.owner, "\n")
			w += r.Width
			asc, desc = max(asc, r.Ascent), max(desc, r.Descent)
		default:
			if t := m.table(c); t != nil {
				w += t[len(t)-1]
			} else {
				w += m.shape(c.owner, m.s[c.start:c.end]).Width
			}
			asc, desc = max(asc, c.asc), max(desc, c.desc)
		}
		c.sumW, c.sumAsc, c.sumDesc = w, asc, desc
	}
	m.summed = len(m.chunks)
	return w, asc, desc
}

func (m *Measurer) table(c *chunk) []float32 {
	if c.built {
		return c.table
	}
	c.built = true
	sub := m.s[c.start:c.end]
	run := m.shape(c.owner, sub)
	c.asc, c.desc = run.Ascent, run.Descent
	n := utf8.RuneCountInString(sub)
	xs := make([]float32, n+1)
	have := make([]bool, n+1)
	last := float32(-1)
	for _, g := range run.Glyphs {
		if g.Cluster < 0 || g.Cluster >= n {
			return nil
		}
		if !have[g.Cluster] {
			if g.X < last {
				return nil
			}
			have[g.Cluster], xs[g.Cluster], last = true, g.X, g.X
		}
	}
	xs[n], have[n] = run.Width, true
	for r := n - 1; r >= 0; r-- {
		if !have[r] {
			xs[r] = xs[r+1]
		}
	}
	t := make([]float32, len(sub)+1)
	r := 0
	for i := range sub {
		t[i] = xs[r]
		r++
	}
	t[len(sub)] = run.Width
	for i := len(sub) - 1; i >= 0; i-- {
		if !utf8.RuneStart(sub[i]) {
			t[i] = t[i+1]
		}
	}
	c.table = t
	return t
}
