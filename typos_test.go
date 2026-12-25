package caution

import (
	"strings"
	"testing"
)

func mustPanicWith(t *testing.T, what, want string, fn func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if r == nil {
			t.Fatalf("%s did not panic", what)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("%s panicked with %v; want it to name %s", what, r, want)
		}
	}()
	fn()
}

func TestComboNormalize(t *testing.T) {
	if got := normalizeCombo("command+option+backspace"); got != "cmd+alt+backspace" {
		t.Errorf("normalizeCombo = %q; want cmd+alt+backspace", got)
	}
	for _, bad := range []string{"cmmd+k", "k+j", "cmd", "cmd+", "", "+k"} {
		mustPanicWith(t, "normalizeCombo("+bad+")", `"`+bad+`"`, func() { normalizeCombo(bad) })
	}
}

func TestEnumGuards(t *testing.T) {
	VStack().Dock(DockFill).Align(AlignStretch).MouseCursor(MousePointer)
	Image("/a.png").Fit(FitCover)
	Table([]Col{{Key: "k", Kind: ColProgress}}, 0)
	Grid([]GridCol{{Grow: 1, Align: AlignEnd}, {Fixed: 10}})
	(&Session{}).SetStatusItem(&StatusItem{Spans: []StatusSpan{{Text: "ok"}, {Text: "x", Tone: ToneCrit}}})

	mustPanicWith(t, "DockSide", `"botom"`, func() { Panel().Dock("botom") })
	mustPanicWith(t, "Align", `"centre"`, func() { VStack().Align("centre") })
	mustPanicWith(t, "Fit", `"stretch"`, func() { Image("/a.png").Fit("stretch") })
	mustPanicWith(t, "Col.Kind", `"Button"`, func() { Table([]Col{{Key: "k", Kind: "Button"}}, 0) })
	mustPanicWith(t, "GridCol.Align", `"middle"`, func() { Grid([]GridCol{{Align: "middle"}}) })
	mustPanicWith(t, "MouseCursor", `"hand"`, func() { Panel().MouseCursor("hand") })
	mustPanicWith(t, "StatusSpan.Tone", `"warning"`, func() {
		(&Session{}).SetStatusItem(&StatusItem{Spans: []StatusSpan{{Text: "x", Tone: "warning"}}})
	})
}
