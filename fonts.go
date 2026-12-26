package caution

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/nullentropy/caution/internal/terminal/text"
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

func (s *Session) AddFontFile(family string, paths ...string) error {
	var srcs []string
	for _, path := range paths {
		got, err := fileFaces(path, family, true)
		if err != nil {
			return err
		}
		srcs = append(srcs, got...)
	}
	s.addFaces(family, srcs)
	return nil
}

func (s *Session) addFaces(family string, srcs []string) {
	for _, src := range srcs {
		if file, _ := wire.FontFace(src); file != src {
			s.clientHas(wire.CapFontFaces, "a font collection")
			break
		}
	}
	s.AddFont(family, srcs...)
}

func (s *Session) AddInstalledFont(family string) error {
	paths, err := installedFontPaths(family)
	if err != nil {
		return err
	}
	var srcs []string
	for _, orAll := range []bool{false, true} {
		for _, path := range paths {
			got, err := fileFaces(path, family, orAll)
			if err != nil {
				return err
			}
			srcs = append(srcs, got...)
		}
		if len(srcs) > 0 {
			s.addFaces(family, srcs)
			return nil
		}
	}
	return fmt.Errorf("caution: no installed font family %q", family)
}

func fileFaces(path, family string, orAll bool) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	names, err := text.FaceFamilies(data)
	if err != nil {
		return nil, fmt.Errorf("caution: font %s: %w", path, err)
	}
	src := "/fonts/" + fontKey(data)
	if len(names) == 1 {
		if orAll || strings.EqualFold(names[0], family) {
			return []string{src}, nil
		}
		return nil, nil
	}
	var srcs []string
	for i, name := range names {
		if strings.EqualFold(name, family) {
			srcs = append(srcs, wire.FaceSrc(src, i))
		}
	}
	if len(srcs) == 0 && orAll {
		for i := range names {
			srcs = append(srcs, wire.FaceSrc(src, i))
		}
	}
	return srcs, nil
}

type InstalledFont struct {
	Family string
	Mono   bool
}

type installedFace struct {
	family, path string
	mono         bool
}

var errNoInstalledFonts = errors.New("caution: installed fonts are only looked up on macOS")

var installed struct {
	sync.Mutex
	fonts []InstalledFont
	paths map[string][]string
}

func InstalledFonts() []InstalledFont {
	installed.Lock()
	defer installed.Unlock()
	if installed.paths == nil && readInstalledLocked() != nil {
		return nil
	}
	return slices.Clone(installed.fonts)
}

func installedFontPaths(family string) ([]string, error) {
	installed.Lock()
	defer installed.Unlock()
	key := strings.ToLower(family)
	if p := installed.paths[key]; len(p) > 0 {
		return p, nil
	}
	if err := readInstalledLocked(); err != nil {
		return nil, err
	}
	return installed.paths[key], nil
}

func readInstalledLocked() error {
	faces, err := installedFaces()
	if err != nil {
		return err
	}
	at := map[string]int{}
	paths := map[string][]string{}
	var fonts []InstalledFont
	for _, f := range faces {
		key := strings.ToLower(f.family)
		if !slices.Contains(paths[key], f.path) {
			paths[key] = append(paths[key], f.path)
		}
		if strings.HasPrefix(f.family, ".") {
			continue
		}
		if i, ok := at[f.family]; ok {
			fonts[i].Mono = fonts[i].Mono || f.mono
			continue
		}
		at[f.family] = len(fonts)
		fonts = append(fonts, InstalledFont{Family: f.family, Mono: f.mono})
	}
	slices.SortFunc(fonts, func(a, b InstalledFont) int {
		return cmp.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family))
	})
	installed.fonts, installed.paths = fonts, paths
	return nil
}

func (s *Session) SetFonts(ui, mono string, fallback ...string) {
	s.fontUI, s.fontMono, s.fontFallback = ui, mono, fallback
	if s.mounted {
		s.ops = append(s.ops, fontsOp{Op: wire.OpFonts, UI: ui, Mono: mono, Fallback: fallback})
	}
}
