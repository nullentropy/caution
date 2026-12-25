package caution

import (
	"slices"

	"github.com/nullentropy/caution/wire"
)

type fontFamily struct {
	Family string   `json:"family"`
	Srcs   []string `json:"srcs"`
}

func (s *Session) AddFont(family string, srcs ...string) {
	noteMeasureFont(family, srcs)
	i := slices.IndexFunc(s.fonts, func(f fontFamily) bool { return f.Family == family })
	if i < 0 {
		i = len(s.fonts)
		s.fonts = append(s.fonts, fontFamily{Family: family})
	}
	var fresh []string
	for _, src := range srcs {
		if !slices.Contains(s.fonts[i].Srcs, src) {
			s.fonts[i].Srcs = append(s.fonts[i].Srcs, src)
			fresh = append(fresh, src)
		}
	}
	if s.mounted && len(fresh) > 0 {
		s.ops = append(s.ops, resourceOp{Op: wire.OpResource, Fonts: []fontFamily{{Family: family, Srcs: fresh}}})
	}
}

func (s *Session) AddFontData(family string, data ...[]byte) {
	srcs := make([]string, len(data))
	for i, d := range data {
		srcs[i] = "/fonts/" + fontKey(d)
	}
	s.AddFont(family, srcs...)
}

func (s *Session) SetFonts(ui, mono string, fallback ...string) {
	s.fontUI, s.fontMono, s.fontFallback = ui, mono, fallback
	if s.mounted {
		s.ops = append(s.ops, fontsOp{Op: wire.OpFonts, UI: ui, Mono: mono, Fallback: fallback})
	}
}
