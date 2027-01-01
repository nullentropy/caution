package main

import (
	"flag"
	"fmt"
	"log"

	caution "github.com/nullentropy/caution"
	"github.com/nullentropy/caution/native"
)

const (
	panelW = 150.0
	panelH = 180.0
	gap    = 40.0
	barH   = 36.0
	fullW  = 4*(panelW+gap) + panelW
)

func card(i int, bg string, kids ...caution.Node) *caution.PanelNode {
	return caution.Panel().Bg(bg).Radius(12).Width(panelW).Height(panelH).
		Anchor(caution.A{Left: caution.Px(float64(i) * (panelW + gap)), Top: caution.Px(barH + gap)}).
		Kids(kids...)
}

func mount(s *caution.Session) caution.Node {
	s.OnShortcut("esc", s.Quit)

	root := caution.Panel()
	for i, a := range []struct {
		pct int
		hex string
	}{{100, "ff"}, {75, "bf"}, {50, "80"}, {25, "40"}} {
		root.Kids(card(i, "#2563eb"+a.hex,
			caution.Label(fmt.Sprintf("%d%%", a.pct)).FontSize(28).Weight(600).Color("#ffffff").
				Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)}),
		))
	}

	on := false
	toggle := caution.Label("click me: off").FontSize(15).Weight(600).Color("#ffffff").
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)})
	tp := card(4, "#16a34a", toggle)
	toggle.OnClick(func() {
		on = !on
		if on {
			toggle.SetText("click me: ON")
			tp.Bg("#dc2626")
		} else {
			toggle.SetText("click me: off")
			tp.Bg("#16a34a")
		}
	})

	bar := caution.Panel().Bg("#111827e6").Radius(8).WindowDrag().
		Width(fullW).Height(barH).
		Anchor(caution.A{Left: caution.Px(0), Top: caution.Px(0)}).
		Kids(
			caution.Label("drag here, Esc quits").FontSize(13).Color("#e5e7eb").
				Anchor(caution.A{Left: caution.Px(12), CenterY: caution.Px(0)}),
			caution.Button("close").OnClick(s.Quit).
				Anchor(caution.A{Right: caution.Px(4), CenterY: caution.Px(0)}),
		)

	return root.Kids(bar, tp)
}

func main() {
	shot := flag.String("shot", "", "render offscreen to this PNG and exit")
	decorated := flag.Bool("decorated", false, "normal decorated window with a translucent background instead of a shaped one")
	blur := flag.Bool("blur", false, "blur the desktop behind a -decorated window")
	flag.Parse()

	caution.ServeClient()
	err := native.Run(mount, native.Options{
		Title:       "translucent",
		W:           int(fullW),
		H:           int(barH + gap + panelH),
		Shaped:      !*decorated,
		Translucent: *decorated,
		BlurBehind:  *blur,
		Shot:        *shot,
	})
	if err != nil {
		log.Fatal(err)
	}
}
