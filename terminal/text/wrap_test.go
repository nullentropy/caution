package text

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func meas(s string) float32 { return float32(len([]rune(s))) * 7 }

func TestWrapFits(t *testing.T) {
	got := Wrap(meas, "ab cd", 100)
	want := []Line{{0, 5}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapTrailingSpaces(t *testing.T) {
	got := Wrap(meas, "ab \ncd  ", 100)
	want := []Line{{0, 3}, {4, 8}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapWordBreak(t *testing.T) {
	got := Wrap(meas, "aaaa aaaa aaaa aaaa", 100)
	want := []Line{{0, 14}, {15, 19}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapBreakSpaces(t *testing.T) {
	got := Wrap(meas, "aa   bb", 30)
	want := []Line{{0, 2}, {5, 7}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapLongWord(t *testing.T) {
	got := Wrap(meas, "aaaaaaaaaaaaaaa", 70)
	want := []Line{{0, 10}, {10, 15}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapNewlines(t *testing.T) {
	got := Wrap(meas, "ab\n\ncd", 100)
	want := []Line{{0, 2}, {3, 3}, {4, 6}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapTrailingNewline(t *testing.T) {
	got := Wrap(meas, "ab\n", 100)
	want := []Line{{0, 2}, {3, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapEmpty(t *testing.T) {
	got := Wrap(meas, "", 100)
	want := []Line{{0, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapMultibyte(t *testing.T) {
	got := Wrap(meas, "éé éé", 30)
	want := []Line{{0, 4}, {5, 9}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapAdvances(t *testing.T) {
	got := Wrap(meas, "abc", 1)
	want := []Line{{0, 1}, {1, 2}, {2, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWrapCost(t *testing.T) {
	s := strings.Repeat("lorem ipsum dolor sit amet ", 4000)
	measured := 0
	lines := WrapRanges(func(start, end int) float32 {
		measured += end - start
		return float32(end-start) * 7
	}, s, 560)
	if len(lines) < len(s)/100 {
		t.Fatalf("got %d lines for %d bytes at 80 per line", len(lines), len(s))
	}
	if limit := 64 * len(s); measured > limit {
		t.Fatalf("measured %d bytes to wrap %d; want at most %d", measured, len(s), limit)
	}
}

func TestRewrap(t *testing.T) {
	bumpy := func(s string) float32 {
		h := 0
		for _, r := range s {
			h = h*31 + int(r)
		}
		return float32(len([]rune(s)))*7 + float32(h&7)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"a", "bb", " ", "  ", "\n", "\n\n", "é", "word ", "lorem ipsum dolor ", "x"}
	for _, maxW := range []float32{1, 30, 70, 140} {
		var c WrapCache
		s := ""
		for range 3000 {
			at := rng.IntN(len(s) + 1)
			for at < len(s) && !utf8.RuneStart(s[at]) {
				at++
			}
			if len(s) > 0 && rng.IntN(3) == 0 {
				end := min(len(s), at+rng.IntN(12))
				for end < len(s) && !utf8.RuneStart(s[end]) {
					end++
				}
				s = s[:at] + s[end:]
			} else {
				s = s[:at] + pieces[rng.IntN(len(pieces))] + s[at:]
			}
			got, want := c.Wrap(bumpy, s, maxW), Wrap(bumpy, s, maxW)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("maxW %v %q\ngot  %v\nwant %v", maxW, s, got, want)
			}
		}
	}
}

func TestRewrapCost(t *testing.T) {
	measured := 0
	m := func(s string) float32 {
		measured += len(s)
		return float32(len(s)) * 7
	}
	para := strings.Repeat("lorem ipsum dolor sit amet ", 40)
	s := strings.Repeat(para+"\n", 50)
	var c WrapCache
	c.Wrap(m, s, 560)
	full := measured
	mid := len(s) / 2
	for i := range 20 {
		measured = 0
		s = s[:mid+i] + "x" + s[mid+i:]
		c.Wrap(m, s, 560)
		if measured*25 > full {
			t.Fatalf("keystroke measured %d bytes, full wrap %d", measured, full)
		}
	}
}
