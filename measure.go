package caution

import (
	"math"
	"strings"
	"sync"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/wire"

	"github.com/nullentropy/caution/internal/clog"
)

type TextOpts struct {
	Family string
	Weight int
	Italic bool
	Mono   bool
}

type measureSrc struct{ family, src string }

var measurer struct {
	sync.Mutex
	reg     *text.Registry
	shapers map[float64]*text.Shaper
	seen    map[measureSrc]bool
	pending []measureSrc
}

func noteMeasureFont(family string, srcs []string) {
	measurer.Lock()
	defer measurer.Unlock()
	if measurer.seen == nil {
		measurer.seen = map[measureSrc]bool{}
	}
	for _, src := range srcs {
		k := measureSrc{family, src}
		if !measurer.seen[k] {
			measurer.seen[k] = true
			measurer.pending = append(measurer.pending, k)
		}
	}
}

func measurerInit() {
	if measurer.reg == nil {
		measurer.reg = text.NewRegistry()
		measurer.shapers = map[float64]*text.Shaper{}
	}
}

func measureFontBytes(src string) []byte {
	if strings.HasPrefix(src, "data:") {
		b, _ := wire.DataURI(src)
		return b
	}
	if key, ok := strings.CutPrefix(src, "/fonts/"); ok {
		if v, ok := fontStore.Load(key); ok {
			return v.([]byte)
		}
	}
	return nil
}

// the client rounds glyph advances to device pixels, so widths only match at
// the client's own scale, and retina is the common case before one connects
const fallbackDPR = 2

func MeasureText(s string, size float64, opts TextOpts) (w, h float64) {
	return measureAt(fallbackDPR, "", "", nil, s, size, opts)
}

func (s *Session) MeasureText(str string, size float64, opts TextOpts) (w, h float64) {
	dpr := s.dpr
	if dpr <= 0 {
		dpr = fallbackDPR
	}
	return measureAt(dpr, s.fontUI, s.fontMono, s.fontFallback, str, s.textSize(size, opts.Mono), opts)
}

func measureAt(dpr float64, ui, mono string, fallback []string, s string, size float64, opts TextOpts) (w, h float64) {
	measurer.Lock()
	defer measurer.Unlock()
	measurerInit()
	for _, p := range measurer.pending {
		file, face := wire.FontFace(p.src)
		data := measureFontBytes(file)
		if data == nil {
			clog.L.Warn().Msgf("caution: MeasureText cannot load %s for %q, so it measures with the fallback face", p.src, p.family)
			continue
		}
		if ff, err := text.ParseFont(data, face); err == nil {
			measurer.reg.Add(p.family, ff)
		}
	}
	measurer.pending = nil
	measurer.reg.SetDefaults(ui, mono, fallback)
	f := gfx.NewFont(float32(size), gfx.FontOpts{Weight: opts.Weight, Italic: opts.Italic, Mono: opts.Mono, Family: opts.Family})
	// the shaper caches by dpr rounded to quarters, so nearby scales need their own
	sh := measurer.shapers[dpr]
	if sh == nil {
		if len(measurer.shapers) >= 8 {
			clear(measurer.shapers)
		}
		sh = text.NewShaper(measurer.reg)
		measurer.shapers[dpr] = sh
	}
	r := sh.Shape(f, float32(dpr), s)
	return math.Ceil(float64(r.Width)), math.Ceil(float64(r.Ascent + r.Descent))
}
