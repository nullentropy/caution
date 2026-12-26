package caution

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func TestMeasureText(t *testing.T) {
	s := &Session{}
	s.AddFontData("Caps", gosmallcaps.TTF)
	caps, err := text.ParseFont(gosmallcaps.TTF, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, dpr := range []float32{1, 1.25, 1.5, 2, 3} {
		s.dispatch(clientMsg{T: "ev", Ev: "resize", Value: map[string]any{"w": 800.0, "h": 600.0, "dpr": float64(dpr)}, Seq: 1})
		reg := text.NewRegistry()
		reg.Add("Caps", caps)
		sh := text.NewShaper(reg)
		u := ui.New()
		u.Measure = func(f gfx.Font, str string) *text.Run { return sh.Shape(f, dpr, str) }
		for _, family := range []string{"", "Caps"} {
			for _, str := range []string{"Goal done", "Right-click for Goal done · 12 sessions", "naïve café 😀"} {
				for _, size := range []float64{11, 13, 13.5} {
					opts := TextOpts{Family: family, Weight: 620}
					l := ui.NewLabel(str, gfx.NewFont(float32(size), gfx.FontOpts{Family: family, Weight: 620}), nil)
					l.UI = u
					want := l.IntrinsicSize()
					if w, h := s.MeasureText(str, size, opts); float32(w) != want.W || float32(h) != want.H {
						t.Errorf("dpr %v %q %q %v: server %vx%v, client %vx%v", dpr, family, str, size, w, h, want.W, want.H)
					}
				}
			}
		}
	}
}
