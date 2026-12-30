package text

import (
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func clustersOf(r *Run) []int {
	out := make([]int, len(r.Glyphs))
	for i, g := range r.Glyphs {
		out[i] = g.Cluster
	}
	return out
}

func intsEqual(a, b []int) bool {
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

func TestShapeLatin(t *testing.T) {
	s := NewShaper(NewRegistry())
	run := s.Shape(gfx.NewFont(14, gfx.FontOpts{}), 2, "Hello, world")
	if len(run.Glyphs) == 0 || run.Width <= 0 {
		t.Fatalf("empty shape: %+v", run)
	}
	for i := 1; i < len(run.Glyphs); i++ {
		if run.Glyphs[i].Cluster < run.Glyphs[i-1].Cluster {
			t.Fatalf("latin clusters must ascend: %v", clustersOf(run))
		}
		if run.Glyphs[i].X < run.Glyphs[i-1].X {
			t.Fatalf("x positions must ascend: glyph %d", i)
		}
	}
}

func TestShapeHebrew(t *testing.T) {
	s := NewShaper(NewRegistry())
	run := s.Shape(gfx.NewFont(14, gfx.FontOpts{}), 2, "שלום")
	if len(run.Glyphs) != 4 {
		t.Fatalf("got %d glyphs, want 4: %v", len(run.Glyphs), clustersOf(run))
	}
	if !intsEqual(clustersOf(run), []int{3, 2, 1, 0}) {
		t.Fatalf("hebrew clusters = %v, want [3 2 1 0]", clustersOf(run))
	}
	for i := 1; i < len(run.Glyphs); i++ {
		if run.Glyphs[i].X < run.Glyphs[i-1].X {
			t.Fatalf("x positions must still ascend visually: glyph %d", i)
		}
	}
}

func TestShapeBidi(t *testing.T) {
	s := NewShaper(NewRegistry())
	run := s.Shape(gfx.NewFont(14, gfx.FontOpts{}), 2, "abc אבג def")
	want := []int{0, 1, 2, 3, 6, 5, 4, 7, 8, 9, 10}
	if !intsEqual(clustersOf(run), want) {
		t.Fatalf("mixed clusters = %v, want %v", clustersOf(run), want)
	}
	if run.Width <= 0 {
		t.Fatal("mixed run has no width")
	}
}

func TestShapeScripts(t *testing.T) {
	s := NewShaper(NewRegistry())
	text := "abc αβγ абв"
	run := s.Shape(gfx.NewFont(14, gfx.FontOpts{}), 2, text)
	if len(run.Glyphs) != len([]rune(text)) {
		t.Fatalf("got %d glyphs, want %d", len(run.Glyphs), len([]rune(text)))
	}
	for i, g := range run.Glyphs {
		if g.Cluster != i {
			t.Fatalf("LTR multi-script clusters must stay identity: %v", clustersOf(run))
		}
		if g.GID == 0 {
			t.Fatalf("glyph %d (%q) is .notdef - Go fonts should cover it", i, string([]rune(text)[i]))
		}
	}
}

func visualOrderForTest(rtl []bool, baseRTL bool) []int {
	inputs := make([]shaping.Input, len(rtl))
	for i, r := range rtl {
		if r {
			inputs[i].Direction = di.DirectionRTL
		} else {
			inputs[i].Direction = di.DirectionLTR
		}
	}
	base := di.DirectionLTR
	if baseRTL {
		base = di.DirectionRTL
	}
	return visualOrder(inputs, base)
}

func TestVisualOrder(t *testing.T) {
	cases := []struct {
		name string
		rtl  []bool
		want []int
	}{
		{"all LTR", []bool{false, false, false}, []int{0, 1, 2}},
		{"one RTL between", []bool{false, true, false}, []int{0, 1, 2}},
		{"two adjacent RTL swap", []bool{false, true, true, false}, []int{0, 2, 1, 3}},
		{"leading RTL pair", []bool{true, true, false}, []int{1, 0, 2}},
		{"all RTL", []bool{true, true, true}, []int{2, 1, 0}},
	}
	for _, c := range cases {
		if got := visualOrderForTest(c.rtl, false); !intsEqual(got, c.want) {
			t.Fatalf("%s: order = %v, want %v", c.name, got, c.want)
		}
	}
	if got := visualOrderForTest([]bool{true, false, false, true}, true); !intsEqual(got, []int{3, 1, 2, 0}) {
		t.Fatalf("rtl base: order = %v, want [3 1 2 0]", got)
	}
}

func TestStyleFaces(t *testing.T) {
	seen := map[*font.Face]string{}
	for _, mono := range []bool{false, true} {
		for _, w := range []int{400, 500, 700} {
			if mono && w == 500 {
				continue
			}
			for _, italic := range []bool{false, true} {
				name := fmt.Sprintf("mono=%v weight=%d italic=%v", mono, w, italic)
				face := goFace(gfx.NewFont(13, gfx.FontOpts{Mono: mono, Weight: w, Italic: italic}))
				if prev, ok := seen[face]; ok {
					t.Fatalf("%s renders with the %s face", name, prev)
				}
				seen[face] = name
			}
		}
	}
}

func TestShapeTab(t *testing.T) {
	s := NewShaper(NewRegistry())
	f := gfx.NewFont(14, gfx.FontOpts{})
	space := s.Shape(f, 2, " ")
	stop := space.Width * TabSize
	for _, tc := range []struct {
		text  string
		after int
		want  float32
	}{
		{"a\tb", 2, stop},
		{"abc\td", 4, stop},
		{"\tx", 1, stop},
		{"a\t\tb", 3, 2 * stop},
	} {
		run := s.Shape(f, 2, tc.text)
		var got float32 = -1
		for _, g := range run.Glyphs {
			if g.Cluster == tc.after {
				got = g.X
			}
			if []rune(tc.text)[g.Cluster] == '\t' && g.GID != space.Glyphs[0].GID {
				t.Fatalf("%q: tab drew glyph %d, want the blank space glyph %d", tc.text, g.GID, space.Glyphs[0].GID)
			}
		}
		if abs(got-tc.want) > 0.01 {
			t.Fatalf("%q: rune %d at x=%v, want %v", tc.text, tc.after, got, tc.want)
		}
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestShaperEvict(t *testing.T) {
	s := NewShaper(NewRegistry())
	f := gfx.NewFont(14, gfx.FontOpts{})
	keep := s.Shape(f, 2, "keep")
	for i := range cacheGen {
		s.Shape(f, 2, fmt.Sprint(i))
	}
	if s.Shape(f, 2, "keep") != keep {
		t.Fatal("entry from the previous generation was dropped")
	}
	for i := range 2 * cacheGen {
		s.Shape(f, 2, fmt.Sprint("x", i))
	}
	if s.Shape(f, 2, "keep") == keep {
		t.Fatal("entry unused for two generations was kept")
	}
}

func TestTextScale(t *testing.T) {
	sh := NewShaper(NewRegistry())
	body := gfx.NewFont(14, gfx.FontOpts{})
	code := gfx.NewFont(14, gfx.FontOpts{Mono: true})
	b0, c0 := sh.Shape(body, 2, "Mg").Width, sh.Shape(code, 2, "Mg").Width
	if !sh.SetScale(1.5, 2) || sh.SetScale(1.5, 2) {
		t.Fatal("SetScale should report only a change")
	}
	b1, c1 := sh.Shape(body, 2, "Mg").Width, sh.Shape(code, 2, "Mg").Width
	if r := b1 / b0; r < 1.45 || r > 1.55 {
		t.Errorf("ui scale 1.5 grew body text %.3fx", r)
	}
	if r := c1 / c0; r < 2.9 || r > 3.1 {
		t.Errorf("ui 1.5 times mono 2 grew mono text %.3fx", r)
	}
}

func TestPlainInput(t *testing.T) {
	var faces []*font.Face
	for _, ttf := range faceTTFs {
		faces = append(faces, mustParse(ttf))
	}
	faces = append(faces, mustParse(gosmallcaps.TTF), emojiFace(), variableTestFont(t).at(700))
	var system []*font.Face
	for _, path := range []string{
		"/System/Library/Fonts/Menlo.ttc",
		"/System/Library/Fonts/Helvetica.ttc",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/TTF/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
		`C:\Windows\Fonts\arial.ttf`,
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		system = append(system, parseTestFont(t, data).at(400))
	}
	if len(system) == 0 {
		t.Log("no system font found")
	}
	faces = append(faces, system...)

	var all []rune
	for r := rune(' '); r <= '~'; r++ {
		all = append(all, r)
	}
	strs := []string{
		"Hello, world", " ", "   ", "2026-12-29 21:26", "!?#", "(a)", "a)b(", "[1] {x}",
		"drwxr-xr-x  12 user  staff   384 internal/terminal", "x\ty", "héllo", "a\u05e9b", string(all),
	}
	var seg shaping.Segmenter
	fast := 0
	for _, face := range faces {
		chains := [][]*font.Face{{face, goFace(gfx.Font{})}}
		for _, sys := range system {
			chains = append(chains, []*font.Face{face, sys})
		}
		for _, chain := range chains {
			for _, str := range strs {
				runes := []rune(str)
				in := shaping.Input{
					Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR, Face: face,
					Size: 28 * 64, Script: language.Latin, Language: language.NewLanguage("en"),
				}
				got := in
				ok := plainInput(&got)
				want := seg.Split(in, fallbackFontmap{chain: chain, force: emojiForced(runes)})
				if !ok {
					continue
				}
				fast++
				if len(want) != 1 || !reflect.DeepEqual(want[0], got) {
					t.Fatalf("%q: plain input %+v, segmenter %+v", str, got, want)
				}
			}
		}
	}
	if fast == 0 {
		t.Fatal("no string took the plain path")
	}

	if len(system) > 0 {
		runes := []rune("Hello 123")
		in := shaping.Input{Text: runes, RunEnd: len(runes), Face: emojiFace(), Size: 28 * 64}
		if plainInput(&in) {
			t.Fatal("plain path taken for letters the emoji font lacks")
		}
		var used bool
		for _, run := range seg.Split(in, fallbackFontmap{chain: []*font.Face{emojiFace(), system[0]}}) {
			used = used || run.Face == system[0]
		}
		if !used {
			t.Fatal("letters missing from the emoji font did not fall back to the system font")
		}
	}
}
