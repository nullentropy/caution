package text

import (
	"strings"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/gfx"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

type Placed struct {
	GID     font.GID
	X       float32
	Cluster int
	Face    *font.Face
}

const TabSize = 8

func NextTabStop(x, stop float32) float32 {
	if stop <= 0 {
		return x
	}
	return (float32(int(x/stop)) + 1) * stop
}

type Run struct {
	Glyphs  []Placed
	Width   float32
	Ascent  float32
	Descent float32
	Quads   *Quads
}

const QuadRunMax = 256

type Quads struct {
	X, DPR float32
	Epoch  int
	Items  []Quad
}

type Quad struct {
	X            float32
	BY           int16
	X0, Y0, W, H uint16
}

type Shaper struct {
	reg *Registry
	gen int
	seg shaping.Segmenter
	// go-text caches its harfbuzz font per parsed *font.Font, so faces that
	// share a file but differ in variation coords each need their own shaper
	hbs   map[*font.Face]*shaping.HarfbuzzShaper
	cache map[runKey]*Run
	old   map[runKey]*Run
	bytes int
	big   []bigRun

	uiScale, monoScale float32
}

type bigRun struct {
	key runKey
	run *Run
}

type runKey struct {
	font string
	dpr  int
	text string
}

const (
	cacheGen   = 4000
	cacheBytes = 8 << 20
	bigText    = 1024
	bigKeep    = 4
)

type fallbackFontmap struct {
	chain []*font.Face
	force map[rune]bool
}

func (m fallbackFontmap) ResolveFace(r rune) *font.Face {
	if m.force[r] {
		if _, ok := emojiFace().NominalGlyph(r); ok {
			return emojiFace()
		}
	}
	for _, face := range m.chain {
		if _, ok := face.NominalGlyph(r); ok {
			return face
		}
	}
	if r >= emojiFloor {
		if _, ok := emojiFace().NominalGlyph(r); ok {
			return emojiFace()
		}
	}
	return m.chain[0]
}

func emojiForced(runes []rune) map[rune]bool {
	var m map[rune]bool
	mark := func(r rune) {
		if m == nil {
			m = make(map[rune]bool)
		}
		m[r] = true
	}
	for i, r := range runes {
		if r != 0xFE0F && r != 0x20E3 {
			continue
		}
		if i > 0 {
			mark(runes[i-1])
			if runes[i-1] == 0xFE0F && i > 1 {
				mark(runes[i-2])
			}
		}
	}
	return m
}

func NewShaper(reg *Registry) *Shaper {
	return &Shaper{reg: reg, hbs: map[*font.Face]*shaping.HarfbuzzShaper{}, cache: map[runKey]*Run{}, uiScale: 1, monoScale: 1}
}

func (s *Shaper) SetScale(ui, mono float32) bool {
	if ui == s.uiScale && mono == s.monoScale {
		return false
	}
	s.uiScale, s.monoScale = ui, mono
	s.reset()
	return true
}

func (s *Shaper) Size(f gfx.Font) float32 {
	if f.Mono {
		return f.Size * s.uiScale * s.monoScale
	}
	return f.Size * s.uiScale
}

func fixed2f(v fixed.Int26_6) float32 { return float32(v) / 64 }

func (s *Shaper) sync() {
	if s.gen != s.reg.gen {
		s.gen = s.reg.gen
		s.reset()
		clear(s.hbs)
	}
}

func (s *Shaper) reset() {
	clear(s.cache)
	s.old = nil
	s.bytes = 0
	s.big = nil
}

func (s *Shaper) hb(face *font.Face) *shaping.HarfbuzzShaper {
	h, ok := s.hbs[face]
	if !ok {
		h = &shaping.HarfbuzzShaper{}
		s.hbs[face] = h
	}
	return h
}

func (s *Shaper) cached(key runKey) *Run {
	if hit, ok := s.cache[key]; ok {
		return hit
	}
	if hit, ok := s.old[key]; ok {
		s.put(key, hit)
		return hit
	}
	for i, b := range s.big {
		if b.key == key {
			copy(s.big[1:i+1], s.big[:i])
			s.big[0] = b
			return b.run
		}
	}
	return nil
}

func (s *Shaper) Join(f gfx.Font, dpr float32, textStr string, head *Run, glyphs int, tail *Run, x float32) *Run {
	s.sync()
	key := runKey{f.Key, int(dpr * 4), textStr}
	if hit := s.cached(key); hit != nil {
		return hit
	}
	run := &Run{Glyphs: make([]Placed, 0, glyphs+len(tail.Glyphs)), Width: x + tail.Width, Ascent: tail.Ascent, Descent: tail.Descent}
	run.Glyphs = append(run.Glyphs, head.Glyphs[:glyphs]...)
	for _, g := range tail.Glyphs {
		g.X += x
		g.Cluster += glyphs
		run.Glyphs = append(run.Glyphs, g)
	}
	s.put(key, run)
	return run
}

func (s *Shaper) Shape(f gfx.Font, dpr float32, textStr string) *Run {
	s.sync()
	key := runKey{f.Key, int(dpr * 4), textStr}
	if hit := s.cached(key); hit != nil {
		return hit
	}

	chain := s.reg.chain(f)
	face := chain[0]
	size := s.Size(f)
	sizeDev := fixed.Int26_6(size*dpr*64 + 0.5)

	runes := []rune(textStr)
	run := &Run{}
	if len(runes) == 0 {
		if ext, ok := face.FontHExtents(); ok {
			scale := size * dpr / float32(face.Upem())
			run.Ascent = ext.Ascender * scale / dpr
			run.Descent = -ext.Descender * scale / dpr
		}
		s.put(key, run)
		return run
	}

	in := shaping.Input{
		Text:      runes,
		RunStart:  0,
		RunEnd:    len(runes),
		Direction: di.DirectionLTR,
		Face:      face,
		Size:      sizeDev,
		Script:    language.Latin,
		Language:  language.NewLanguage("en"),
	}
	var one [1]shaping.Input
	inputs := one[:]
	if plainInput(&in) {
		one[0] = in
	} else {
		inputs = s.seg.Split(in, fallbackFontmap{chain: chain, force: emojiForced(runes)})
	}

	outs := make([]shaping.Output, len(inputs))
	total := 0
	for i := range inputs {
		outs[i] = s.hb(inputs[i].Face).Shape(inputs[i])
		total += len(outs[i].Glyphs)
		a := fixed2f(outs[i].LineBounds.Ascent) / dpr
		d := fixed2f(outs[i].LineBounds.Descent) / dpr
		if d < 0 {
			// go-text is y-up, descenders are negative
			d = -d
		}
		run.Ascent = max(run.Ascent, a)
		run.Descent = max(run.Descent, d)
	}

	var space *Run
	pen := fixed.Int26_6(0)
	run.Glyphs = make([]Placed, 0, total)
	for _, li := range visualOrder(inputs, di.DirectionLTR) {
		for _, g := range outs[li].Glyphs {
			if runes[g.TextIndex()] == '\t' {
				// fonts have no tab glyph and harfbuzz would draw .notdef
				if space == nil {
					space = s.Shape(f, dpr, " ")
				}
				x := fixed2f(pen) / dpr
				run.Glyphs = append(run.Glyphs, Placed{
					GID:     space.Glyphs[0].GID,
					X:       x,
					Cluster: g.TextIndex(),
					Face:    space.Glyphs[0].Face,
				})
				pen = fixed.Int26_6(NextTabStop(x, space.Width*TabSize)*dpr*64 + 0.5)
				continue
			}
			run.Glyphs = append(run.Glyphs, Placed{
				GID:     g.GlyphID,
				X:       fixed2f(pen+g.XOffset) / dpr,
				Cluster: g.TextIndex(),
				Face:    inputs[li].Face,
			})
			pen += g.Advance
		}
	}
	run.Width = fixed2f(pen) / dpr

	s.put(key, run)
	return run
}

func (s *Shaper) put(key runKey, run *Run) {
	key.text = strings.Clone(key.text)
	if len(key.text) > bigText {
		if len(s.big) < bigKeep {
			s.big = append(s.big, bigRun{})
		}
		copy(s.big[1:], s.big)
		s.big[0] = bigRun{key, run}
		return
	}
	size := len(key.text) + len(run.Glyphs)*int(unsafe.Sizeof(Placed{})) + 64
	if len(run.Glyphs) <= QuadRunMax {
		size += len(run.Glyphs) * int(unsafe.Sizeof(Quad{}))
	}
	if len(s.cache) >= cacheGen || s.bytes+size > cacheBytes {
		s.old = s.cache
		s.cache = make(map[runKey]*Run, cacheGen)
		s.bytes = 0
	}
	s.cache[key] = run
	s.bytes += size
}

func plainInput(in *shaping.Input) bool {
	script := language.Common
	for _, r := range in.Text {
		if r < ' ' || r > '~' {
			return false
		}
		if _, ok := in.Face.NominalGlyph(r); !ok {
			return false
		}
		if l := r | 0x20; l >= 'a' && l <= 'z' {
			script = language.Latin
		}
	}
	in.Script = script
	return true
}

var firstOnly = []int{0}

func visualOrder(inputs []shaping.Input, base di.Direction) []int {
	n := len(inputs)
	if n == 1 {
		return firstOnly
	}
	vi := make([]int, n)
	for i := range vi {
		if base.Progression() == di.TowardTopLeft {
			vi[i] = n - 1 - i
		} else {
			vi[i] = i
		}
	}
	swap := func(lo, hi int) {
		for ; lo < hi; lo, hi = lo+1, hi-1 {
			vi[lo], vi[hi] = vi[hi], vi[lo]
		}
	}
	start := -1
	for i := range inputs {
		if inputs[i].Direction.Progression() == base.Progression() {
			if start != -1 {
				swap(start, i-1)
				start = -1
			}
		} else if start == -1 {
			start = i
		}
	}
	if start != -1 {
		swap(start, n-1)
	}
	order := make([]int, n)
	for logical, visual := range vi {
		order[visual] = logical
	}
	return order
}
