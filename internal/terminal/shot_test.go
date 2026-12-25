package terminal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu/gputest"
	"github.com/nullentropy/caution/internal/terminal/render"
)

func TestShotLostDevice(t *testing.T) {
	dev := gputest.New()
	target, capture, err := shotTarget(dev, 40, 30)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := target.Size(); w != 80 || h != 60 {
		t.Fatalf("shot target %dx%d, want 80x60", w, h)
	}
	dev.LoseAtCall = dev.Calls + 1
	path := filepath.Join(t.TempDir(), "shot.png")
	if err := capture(path); err == nil {
		t.Fatal("capture from a lost device succeeded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("capture from a lost device wrote %s", path)
	}
}

func TestShotTooLarge(t *testing.T) {
	dev := gputest.New()
	if _, _, err := shotTarget(dev, dev.MaxTexture, 10); err == nil {
		t.Fatal("2x shot past the texture limit was accepted")
	}
}

func TestShotRendererStops(t *testing.T) {
	dev := gputest.New()
	r, err := render.New(dev)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	dev.FailTexture = func(w, h int) bool {
		if w == 80 && h == 60 {
			seen++
			return seen == 2
		}
		return false
	}
	path := filepath.Join(t.TempDir(), "shot.png")
	if err := RenderPNG(dev, r, &gfx.DisplayList{}, gfx.Hex("#000000"), 40, 30, path); err == nil {
		t.Fatal("shot succeeded after the scene texture failed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("failed shot wrote %s", path)
	}
}

func TestShot(t *testing.T) {
	dev := gputest.New()
	r, err := render.New(dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := RenderPNG(dev, r, &gfx.DisplayList{}, gfx.Hex("#000000"), 40, 30, filepath.Join(t.TempDir(), "shot.png")); err != nil {
		t.Fatal(err)
	}
}
