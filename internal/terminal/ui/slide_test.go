package ui

import (
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func slidePanel(u *UI) (*Panel, *Panel) {
	sheet := NewPanel()
	sheet.Frame = &gfx.Rect{X: 0, Y: 100, W: 200, H: 100}
	sheet.Extra().SlideIn = 160 * time.Millisecond
	kid := NewPanel()
	kid.Frame = &gfx.Rect{X: 0, Y: 10, W: 50, H: 20}
	sheet.Add(kid)
	root := NewPanel()
	u.Root = root
	frames(u, 1)
	root.Add(sheet)
	u.NoteStructural()
	return sheet, kid
}

func frames(u *UI, n int) *gfx.DisplayList {
	var dl *gfx.DisplayList
	for range n {
		u.frameAt = time.Now().Add(-16 * time.Millisecond)
		dl = &gfx.DisplayList{}
		u.BuildFrame(dl, 400, 300)
	}
	return dl
}

func TestSlide(t *testing.T) {
	u := fakeUi()
	sheet, kid := slidePanel(u)
	dl := frames(u, 1)
	if y := sheet.Bounds.Y; y < 190 {
		t.Fatalf("first frame drew the sheet at y=%v, want near 200", y)
	}
	if kid.Bounds.Y-sheet.Bounds.Y != 10 {
		t.Fatal("the sheet's kids did not move with it")
	}
	if n := count(dl, gfx.CmdLayerBegin); n != 0 {
		t.Fatalf("the sheet faded through %d layers", n)
	}
	frames(u, 30)
	if sheet.Bounds.Y != 100 || kid.Bounds.Y != 110 {
		t.Fatalf("settled at y=%v,%v", sheet.Bounds.Y, kid.Bounds.Y)
	}
	sheet.StartSlideOut(160 * time.Millisecond)
	frames(u, 3)
	if y := sheet.Bounds.Y; y <= 100 || y >= 200 || sheet.SlidOut() {
		t.Fatalf("mid slide-out y=%v", y)
	}
	frames(u, 30)
	if !sheet.SlidOut() || u.Root.HitTest(10, 120) != nil {
		t.Fatal("a slid-out sheet still shows or takes input")
	}
}

func TestSlideReduced(t *testing.T) {
	u := fakeUi()
	u.SetMotion(MotionReduced)
	sheet, _ := slidePanel(u)
	frames(u, 1)
	if sheet.Bounds.Y != 100 {
		t.Fatalf("reduced motion drew the sheet at y=%v", sheet.Bounds.Y)
	}
	sheet.StartSlideOut(160 * time.Millisecond)
	frames(u, 1)
	if !sheet.SlidOut() {
		t.Fatal("reduced motion still slid out")
	}
}
