package text

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"unicode/utf8"
)

func meas(s string) float32 { return float32(len([]rune(s))) * 7 }

func TestWrap(t *testing.T) {
	cases := []struct {
		name string
		s    string
		maxW float32
		want []Line
	}{
		{"fits", "ab cd", 100, []Line{{0, 5}}},
		{"trailing spaces", "ab \ncd  ", 100, []Line{{0, 3}, {4, 8}}},
		{"word break", "aaaa aaaa aaaa aaaa", 100, []Line{{0, 14}, {15, 19}}},
		{"break spaces", "aa   bb", 30, []Line{{0, 2}, {5, 7}}},
		{"long word", "aaaaaaaaaaaaaaa", 70, []Line{{0, 10}, {10, 15}}},
		{"newlines", "ab\n\ncd", 100, []Line{{0, 2}, {3, 3}, {4, 6}}},
		{"trailing newline", "ab\n", 100, []Line{{0, 2}, {3, 3}}},
		{"empty", "", 100, []Line{{0, 0}}},
		{"multibyte", "éé éé", 30, []Line{{0, 4}, {5, 9}}},
		{"advances", "abc", 1, []Line{{0, 1}, {1, 2}, {2, 3}}},
	}
	for _, c := range cases {
		if got := Wrap(meas, c.s, c.maxW); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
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
	pieces := []string{"a", "bb", " ", "  ", "\n", "\n\n", "é", "word ", "lorem ipsum dolor ", "x", "x\n", "tail\n"}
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
