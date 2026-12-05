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

func TestBabelFishTranslatesCombos(t *testing.T) {
	for in, want := range map[string]string{
		"Shift+Cmd+A":              "cmd+shift+a",
		"command+option+backspace": "cmd+alt+backspace",
		"control+super+k":          "cmd+ctrl+k",
		"+":                        "+",
		"cmd++":                    "cmd++",
	} {
		if got := normalizeCombo(in); got != want {
			t.Errorf("normalizeCombo(%q) = %q; want %q", in, got, want)
		}
	}
	for _, bad := range []string{"cmmd+k", "k+j", "cmd", "cmd+", "", "+k"} {
		mustPanicWith(t, "normalizeCombo("+bad+")", `"`+bad+`"`, func() { normalizeCombo(bad) })
	}
}

func TestVogonGuardsTurnBackStrayValues(t *testing.T) {
	Panel().Dock(DockFill).Align(AlignStretch)
	Image("/a.png").Fit(FitCover)
	Table([]Col{{Key: "k", Kind: ColProgress}}, 0)
	Grid([]GridCol{{Weight: 1, Align: AlignEnd}, {Px: 10}})
	(&Session{}).SetStatusItem(&StatusItem{Spans: []StatusSpan{{Text: "ok"}, {Text: "x", Tone: ToneCrit}}})

	mustPanicWith(t, "Dock", `"botom"`, func() { Panel().Dock("botom") })
	mustPanicWith(t, "Align", `"centre"`, func() { Panel().Align("centre") })
	mustPanicWith(t, "Fit", `"stretch"`, func() { Image("/a.png").Fit("stretch") })
	mustPanicWith(t, "Col.Kind", `"Button"`, func() { Table([]Col{{Key: "k", Kind: "Button"}}, 0) })
	mustPanicWith(t, "GridCol.Align", `"middle"`, func() { Grid([]GridCol{{Align: "middle"}}) })
	mustPanicWith(t, "StatusSpan.Tone", `"warning"`, func() {
		(&Session{}).SetStatusItem(&StatusItem{Spans: []StatusSpan{{Text: "x", Tone: "warning"}}})
	})
}
