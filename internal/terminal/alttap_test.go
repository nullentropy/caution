package terminal

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/platform"
)

func TestAltTap(t *testing.T) {
	var a altTap
	a.key(platform.KeyLeftAlt, platform.Press, platform.ModAlt)
	if !a.key(platform.KeyLeftAlt, platform.Release, 0) {
		t.Fatal("alt alone must toggle")
	}
	a.key(platform.KeyRightAlt, platform.Press, 0)
	a.key(platform.KeyRightAlt, platform.Repeat, platform.ModAlt)
	if !a.key(platform.KeyRightAlt, platform.Release, platform.ModAlt) {
		t.Fatal("held alt alone must toggle")
	}
}

func TestAltChord(t *testing.T) {
	var a altTap
	a.key(platform.KeyLeftAlt, platform.Press, platform.ModAlt)
	k := platform.KeyA + 'k' - 'a'
	a.key(k, platform.Press, platform.ModAlt)
	a.key(k, platform.Release, platform.ModAlt)
	if a.key(platform.KeyLeftAlt, platform.Release, platform.ModAlt) {
		t.Fatal("alt+k must not toggle")
	}
	a.key(platform.KeyLeftAlt, platform.Press, platform.ModAlt|platform.ModCtrl)
	if a.key(platform.KeyLeftAlt, platform.Release, platform.ModCtrl) {
		t.Fatal("ctrl+alt must not toggle")
	}
	a.key(platform.KeyLeftAlt, platform.Press, platform.ModAlt)
	a.cancel()
	if a.key(platform.KeyLeftAlt, platform.Release, 0) {
		t.Fatal("alt+click must not toggle")
	}
	if a.key(platform.KeyLeftAlt, platform.Release, 0) {
		t.Fatal("a stray release must not toggle")
	}
}
