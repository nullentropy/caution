package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func TestMetricsRebuild(t *testing.T) {
	defer func() { Metrics = defaultMetrics() }()
	u := fakeUi()
	root := NewPanel()
	btn := NewButton("Save")
	btn.Frame = &gfx.Rect{X: 10, Y: 10, W: 96, H: 32}
	root.Add(btn)
	lbl := NewLabel("quiet", gfx.NewFont(13, gfx.FontOpts{}), nil)
	lbl.Frame = &gfx.Rect{X: 10, Y: 60, W: 120, H: 18}
	root.Add(lbl)
	u.Root = root

	u.BuildFrame(&gfx.DisplayList{}, 400, 300)
	second := &gfx.DisplayList{}
	u.BuildFrame(second, 400, 300)
	if u.Reused() == 0 {
		t.Fatal("the quiet frame spliced nothing, so this test proves nothing")
	}

	u.ApplyMetrics(map[string]float64{"radius.control": 0})
	third := &gfx.DisplayList{}
	u.BuildFrame(third, 400, 300)
	var rounded, square int
	for i := range third.Cmds {
		c := &third.Cmds[i]
		if c.Kind != gfx.CmdRect && c.Kind != gfx.CmdShadow {
			continue
		}
		if c.Radii.TL > 0 {
			rounded++
		} else {
			square++
		}
	}
	if rounded != 0 || square == 0 {
		t.Fatalf("after radius.control=0: %d rounded / %d square commands; want 0 rounded", rounded, square)
	}
}

func TestMetricsRelayout(t *testing.T) {
	defer func() { Metrics = defaultMetrics() }()
	u := fakeUi()
	root := NewPanel()
	btn := NewButton("Go")
	root.Add(btn)
	table := NewTableView()
	table.RowCount = 100
	table.Frame = &gfx.Rect{X: 0, Y: 40, W: 300, H: 200}
	root.Add(table)
	fixed := NewTableView()
	fixed.RowCount = 100
	fixed.RowHeight = 40
	fixed.Frame = &gfx.Rect{X: 0, Y: 260, W: 300, H: 100}
	root.Add(fixed)
	u.Root = root
	u.SetMenubar([]MenuSpec{{Title: "File", Items: []MenuItemSpec{{ID: 1, Title: "New"}}}}, func(int) {})

	u.BuildFrame(&gfx.DisplayList{}, 400, 400)
	u.ApplyMetrics(map[string]float64{
		"control.height": 26, "control.padX": 10, "row.height": 22,
	})
	u.BuildFrame(&gfx.DisplayList{}, 400, 400)
	if got := btn.Bounds; got.H != 26 || got.W != 14+2*10 {
		t.Fatalf("compact button = %gx%g; want %gx%g (stale size memo?)",
			got.W, got.H, float32(14+2*10), float32(26))
	}
	if root.Bounds.Y != 22 {
		t.Fatalf("compact menubar slot = %g; want 22", root.Bounds.Y)
	}
	if table.ContentH != 100*22 {
		t.Fatalf("compact table extent = %g; want %d", table.ContentH, 100*22)
	}
	if fixed.ContentH != 100*40 {
		t.Fatalf("rowHeight-prop table extent = %g; want %d - the prop must override the token",
			fixed.ContentH, 100*40)
	}
}

func TestUnknownMetric(t *testing.T) {
	defer func() { Metrics = defaultMetrics() }()
	applyMetricTokens(map[string]float64{"radius.control": 3, "no.such.token": 99})
	if Metrics.RadiusControl != 3 {
		t.Fatalf("radius.control = %g; want 3", Metrics.RadiusControl)
	}
	if Metrics == (MetricSet{RadiusControl: 3}) {
		t.Fatal("unknown token wiped the rest of the table")
	}
}

func TestCheckboxRadius(t *testing.T) {
	defer func() { Metrics = defaultMetrics() }()
	if got := Metrics.CheckboxRadius(); got != Metrics.RadiusControl {
		t.Fatalf("default checkbox radius = %g; want radius.control %g", got, Metrics.RadiusControl)
	}
	applyMetricTokens(map[string]float64{"checkbox.size": 14})
	want := float32(14) / 3
	if got := Metrics.CheckboxRadius(); got != want {
		t.Fatalf("checkbox radius at size 14 = %g; want %g", got, want)
	}
	applyMetricTokens(map[string]float64{"radius.control": 0})
	if got := Metrics.CheckboxRadius(); got != 0 {
		t.Fatalf("checkbox radius under a square theme = %g; want 0", got)
	}
}

func TestRadiusOverride(t *testing.T) {
	defer func() { Metrics = defaultMetrics() }()
	u := fakeUi()
	pill := float32(14)

	b := NewButton("x")
	b.Base().UI = u
	b.Bounds = gfx.R(0, 0, 72, 28)
	b.Radius = &pill
	dl := &gfx.DisplayList{}
	b.PaintSelf(dl)
	found := false
	for _, cmd := range dl.Cmds {
		if cmd.Rect.W == 72 {
			found = true
			if cmd.Radii != gfx.CornerRadius(pill) {
				t.Fatalf("button radii = %+v; want uniform %g", cmd.Radii, pill)
			}
		}
	}
	if !found {
		t.Fatal("no button rect painted")
	}

	f := NewTextField()
	f.Base().UI = u
	f.Bounds = gfx.R(0, 0, 200, 32)
	f.Radius = &pill
	dl = &gfx.DisplayList{}
	f.PaintSelf(dl)
	found = false
	for _, cmd := range dl.Cmds {
		if cmd.Rect.W == 200 {
			found = true
			if cmd.Radii != gfx.CornerRadius(pill) {
				t.Fatalf("field radii = %+v; want uniform %g", cmd.Radii, pill)
			}
		}
	}
	if !found {
		t.Fatal("no field rect painted")
	}
}
