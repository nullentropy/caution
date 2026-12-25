package text

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestMeasureAppend(t *testing.T) {
	sh := NewShaper(NewRegistry())
	f := gfx.NewFont(13, gfx.FontOpts{})
	shape := func(_ int, sub string) *Run { return sh.Shape(f, 2, sub) }
	inc := NewMeasurer(shape, nil)
	s := ""
	for i := 0; i < 300; i++ {
		s += "word\tx "
		if i%40 == 0 {
			s += "\n"
		}
		if i%7 == 0 {
			s += "👍"
			inc.Reset(s, nil)
			inc.Width(0, len(s))
			s += "🏽"
		}
		inc.Reset(s, nil)
		inc.Width(0, len(s))
	}
	fresh := NewMeasurer(shape, nil)
	fresh.Reset(s, nil)
	for a := 0; a < len(s); a += 37 {
		for b := a; b <= len(s); b += 53 {
			if got, want := inc.Width(a, b), fresh.Width(a, b); got != want {
				t.Fatalf("%d %d: %v != %v", a, b, got, want)
			}
		}
	}
	line := s[:strings.IndexByte(s, '\n')]
	if got, want := fresh.Width(0, len(line)), sh.Shape(f, 2, line).Width; got != want {
		t.Fatalf("line %v != %v", got, want)
	}
	w, _, _ := fresh.Natural()
	if want := sh.Shape(f, 2, s).Width; w != want {
		t.Fatalf("natural %v != %v", w, want)
	}
}

func TestMeasureSpans(t *testing.T) {
	sh := NewShaper(NewRegistry())
	fonts := []gfx.Font{gfx.NewFont(13, gfx.FontOpts{}), gfx.NewFont(13, gfx.FontOpts{Weight: 700}), gfx.NewFont(13, gfx.FontOpts{Mono: true})}
	var spans []string
	var styles []int
	shape := func(i int, sub string) *Run { return sh.Shape(fonts[styles[i]], 2, sub) }
	style := func(i int) string { return fonts[styles[i]].Key }
	inc := NewMeasurer(shape, style)
	rng := rand.New(rand.NewPCG(3, 4))
	pieces := []string{"word ", "x", "\n", "\tcol", strings.Repeat("lorem ipsum dolor sit amet ", 14), "é ", "", "👍", "🏽"}
	var grown Appender
	text := ""
	for step := range 600 {
		switch op := rng.IntN(12); {
		case op < 4 && len(spans) > 0:
			spans[len(spans)-1] += pieces[rng.IntN(len(pieces))]
		case op < 7:
			spans = append(spans, pieces[rng.IntN(len(pieces))])
			styles = append(styles, rng.IntN(len(fonts)))
		case op < 8 && len(spans) > 0:
			styles[rng.IntN(len(spans))] = rng.IntN(len(fonts))
		case op < 9 && len(spans) > 0:
			i := rng.IntN(len(spans))
			spans[i] = pieces[rng.IntN(len(pieces))]
		case op < 10 && len(spans) > 1:
			i := rng.IntN(len(spans) - 1)
			if _, n := utf8.DecodeLastRuneInString(spans[i]); n > 0 {
				cut := len(spans[i]) - n
				spans[i], spans[i+1] = spans[i][:cut], spans[i][cut:]+spans[i+1]
			}
		case op < 11 && len(spans) > 0:
			i := rng.IntN(len(spans))
			at := rng.IntN(len(spans[i]) + 1)
			for at < len(spans[i]) && !utf8.RuneStart(spans[i][at]) {
				at++
			}
			spans[i] = spans[i][:at] + pieces[rng.IntN(len(pieces))] + spans[i][at:]
		default:
			if len(spans) > 2 {
				spans, styles = spans[:len(spans)-1], styles[:len(spans)-1]
			}
		}
		offs := make([]int, 0, len(spans)+1)
		joined := strings.Join(spans, "")
		for at, i := 0, 0; i < len(spans); i++ {
			offs = append(offs, at)
			at += len(spans[i])
		}
		offs = append(offs, len(joined))
		if strings.HasPrefix(joined, text) {
			text = grown.Append(text, joined[len(text):])
		} else {
			text = joined
		}
		if step%9 == 4 {
			inc.Trim()
		}
		inc.Reset(text, offs)
		if step%9 == 7 {
			inc.Trim()
		}
		fresh := NewMeasurer(shape, style)
		fresh.Reset(text, offs)
		if len(spans) == 0 {
			continue
		}
		gw, ga, gd := inc.Natural()
		ww, wa, wd := fresh.Natural()
		if gw != ww || ga != wa || gd != wd {
			t.Fatalf("step %d: natural %v %v %v, a fresh measurer gives %v %v %v", step, gw, ga, gd, ww, wa, wd)
		}
		for range 20 {
			a := rng.IntN(len(text) + 1)
			b := a + rng.IntN(len(text)-a+1)
			if got, want := inc.Width(a, b), fresh.Width(a, b); got != want {
				t.Fatalf("step %d: width of %d to %d is %v, a fresh measurer gives %v", step, a, b, got, want)
			}
		}
	}
}

func TestAppender(t *testing.T) {
	var a Appender
	s, want := "", ""
	var held []string
	for i := range 2000 {
		add := strings.Repeat("ab", i%7)
		s, want = a.Append(s, add), want+add
		held = append(held, s)
	}
	other := a.Append("fresh start ", "x")
	for i, h := range held {
		if h != want[:len(h)] {
			t.Fatalf("the string returned by append %d changed afterwards", i)
		}
	}
	if s != want || other != "fresh start x" {
		t.Fatal("appended text differs from plain concatenation")
	}
}
