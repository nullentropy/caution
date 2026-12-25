package proto

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func TestMotionCrossfade(t *testing.T) {
	saved := *ui.Theme["accent"]
	defer func() { *ui.Theme["accent"] = saved }()
	s := &Session{ui: ui.New()}
	s.applyOp(&patchOp{Op: wire.OpMotion, rareOp: &rareOp{Motion: wire.MotionReduced}})
	s.applyOp(&patchOp{Op: wire.OpTheme, rareOp: &rareOp{Tokens: map[string]string{"accent": "#ff0000"}}})
	if *ui.Theme["accent"] != gfx.Hex("#ff0000") {
		t.Fatal("theme crossfaded after a reduced motion op")
	}
	s.applyOp(&patchOp{Op: wire.OpMotion, rareOp: &rareOp{Motion: wire.MotionFull}})
	s.applyOp(&patchOp{Op: wire.OpTheme, rareOp: &rareOp{Tokens: map[string]string{"accent": "#00ff00"}}})
	if *ui.Theme["accent"] == gfx.Hex("#00ff00") {
		t.Fatal("theme switched at once after a full motion op")
	}
}
