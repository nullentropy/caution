package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

const (
	cullRows = 300
	cullRowH = 40
	cullW    = 400
	cullH    = 300
)

func cullScene() (*UI, *ScrollView, []*Panel) {
	u := fakeUi()
	sv := NewScrollView()
	rows := make([]*Panel, cullRows)
	for i := range rows {
		row := NewPanel()
		row.Frame = &gfx.Rect{X: 0, Y: float32(i * cullRowH), W: cullW, H: cullRowH}
		label := NewLabel(fmt.Sprintf("row %d", i), gfx.NewFont(13, gfx.FontOpts{}), nil)
		label.Frame = &gfx.Rect{X: 8, Y: 10, W: 200, H: 18}
		row.Add(label)
		sv.Add(row)
		rows[i] = row
	}
	u.Root = sv
	return u, sv, rows
}

func count(dl *gfx.DisplayList, kind gfx.CmdKind) int {
	n := 0
	for _, c := range dl.Cmds {
		if c.Kind == kind {
			n++
		}
	}
	return n
}

func frame(u *UI) *gfx.DisplayList {
	dl := &gfx.DisplayList{}
	u.BuildFrame(dl, cullW, cullH)
	return dl
}

const maxPaintedRows = cullH/cullRowH + 2*cullMargin/cullRowH + 2

func TestCullPaint(t *testing.T) {
	u, _, _ := cullScene()
	if n := count(frame(u), gfx.CmdText); n == 0 || n > maxPaintedRows {
		t.Fatalf("painted %d labels of %d rows, want at most %d", n, cullRows, maxPaintedRows)
	}
}

func TestCullFade(t *testing.T) {
	u, sv, _ := cullScene()
	rows := sv.Kids
	sv.Kids = nil
	frame(u)
	sv.Kids = rows
	u.NoteStructural()
	if n := count(frame(u), gfx.CmdLayerBegin); n == 0 || n > maxPaintedRows {
		t.Fatalf("faded %d rows of %d, want at most %d", n, cullRows, maxPaintedRows)
	}
}

func TestCullSplice(t *testing.T) {
	u, sv, _ := cullScene()
	frame(u)
	for _, dy := range []float32{1000, 37, -400, 5000, -5000} {
		sv.ScrollBy(dy)
		spliced := frame(u)
		u.InvalidateAll()
		rebuilt := frame(u)
		if !sameCmds(spliced, rebuilt) {
			t.Fatalf("after scrolling %v: spliced %d cmds, rebuilt %d, contents differ",
				dy, len(spliced.Cmds), len(rebuilt.Cmds))
		}
		if count(spliced, gfx.CmdText) == 0 {
			t.Fatalf("after scrolling %v nothing is painted", dy)
		}
	}
}

func TestCullReveal(t *testing.T) {
	u, sv, rows := cullScene()
	frame(u)
	rows[200].RequestReveal()
	frame(u)
	if sv.ScrollY == 0 {
		t.Fatal("revealing an offscreen row did not scroll")
	}
	frame(u)
	if b := ScreenBounds(rows[200]); !gfx.Overlaps(b, sv.Bounds) {
		t.Fatalf("revealed row at %v is outside the viewport %v", b, sv.Bounds)
	}
}

func sameCmds(a, b *gfx.DisplayList) bool {
	if len(a.Cmds) != len(b.Cmds) {
		return false
	}
	for i := range a.Cmds {
		if !gfx.CmdEqual(a, &a.Cmds[i], b, &b.Cmds[i]) {
			return false
		}
	}
	return true
}

func fixedPanel(h float32) *Panel {
	p := NewPanel()
	p.Bg = Theme["panel"]
	p.StackSize = StackSize{Kind: SizeFixed, Px: h}
	return p
}

func overflowScene() (*UI, *ScrollView) {
	u := realUi()
	sv := NewScrollView()
	sv.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0), Bottom: f32p(0)}
	outer := NewVStack()
	outer.Spacing = 0
	outer.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(0)}
	sv.Add(outer)
	list := NewVStack()
	list.Spacing = 0
	outer.Add(list)

	list.Add(fixedPanel(700))
	tall := NewLabel(strings.Repeat("words that wrap down the page ", 200), gfx.NewFont(13, gfx.FontOpts{}), nil)
	tall.Wrap = true
	tall.StackSize = StackSize{Kind: SizeFixed, Px: 20}
	list.Add(tall)
	list.Add(fixedPanel(50))
	big := NewLabel("BIG", gfx.NewFont(120, gfx.FontOpts{}), nil)
	big.StackSize = StackSize{Kind: SizeFixed, Px: 150}
	list.Add(big)
	list.Add(fixedPanel(450))
	shadowed := fixedPanel(100)
	shadowed.DropShadow = &Shadow{Blur: 4, Color: gfx.Black, Dy: -150}
	list.Add(shadowed)
	host := fixedPanel(40)
	escaped := NewPanel()
	escaped.Bg = Theme["accent"]
	escaped.Height = f32p(40)
	escaped.Anchors = &Anchors{Left: f32p(0), Right: f32p(0), Top: f32p(-400)}
	host.Add(escaped)
	list.Add(host)
	veilHost := fixedPanel(40)
	veilHost.Add(NewVeil())
	list.Add(veilHost)
	for i := range 2000 {
		list.Add(NewLabel(fmt.Sprintf("filler %d", i), gfx.NewFont(13, gfx.FontOpts{}), nil))
	}
	u.Root = sv
	return u, sv
}

func cmdKey(dl *gfx.DisplayList, c *gfx.Cmd) string {
	return fmt.Sprint(c.Kind, c.Rect, dl.TextOf(c).Text, c.Color, dl.StrokeOf(c).Blur)
}

func TestCullVisible(t *testing.T) {
	const w, h = 400, 300
	u, sv := overflowScene()
	u.BuildFrame(&gfx.DisplayList{}, w, h)
	sv.ScrollY = 1000
	sv.InvalidateWidget()
	culled := &gfx.DisplayList{}
	u.BuildFrame(culled, w, h)
	if !u.KeyDown(Key{Name: "x"}) {
		t.Fatal("an offscreen veil did not register, so input no longer dismisses it")
	}

	u, sv = overflowScene()
	u.BuildFrame(&gfx.DisplayList{}, w, h)
	sv.ScrollY = 1000
	sv.Clips = false
	sv.InvalidateWidget()
	all := &gfx.DisplayList{}
	u.BuildFrame(all, w, h)

	have := map[string]int{}
	for i := range culled.Cmds {
		have[cmdKey(culled, &culled.Cmds[i])]++
	}
	view := gfx.R(0, 0, w, h)
	for i := range all.Cmds {
		c := &all.Cmds[i]
		if c.Kind == gfx.CmdLayerBegin || c.Kind == gfx.CmdLayerEnd || !gfx.Overlaps(gfx.PaintedBounds(all, c), view) {
			continue
		}
		k := cmdKey(all, c)
		if have[k] == 0 {
			t.Fatalf("culling dropped a visible command: %v %v %q", c.Kind, c.Rect, all.TextOf(c).Text)
		}
		have[k]--
	}
	if len(culled.Cmds) >= len(all.Cmds)/4 {
		t.Fatalf("painted %d of %d commands, so nothing offscreen was culled", len(culled.Cmds), len(all.Cmds))
	}
}
