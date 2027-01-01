package terminal

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

type pointer struct{ x, y float32 }

type input struct {
	win    platform.Window
	u      *ui.UI
	toView func() float32
	p      pointer
	tap    altTap

	inputExits func() bool
	moveExits  func(x, y float32) bool

	moving    bool
	lastPress time.Time
}

func newInput(win platform.Window, u *ui.UI, exitOnInput bool, toView func() float32) *input {
	in := &input{win: win, u: u, toView: toView}
	in.inputExits, in.moveExits = exitTriggers(win, exitOnInput)
	return in
}

func (in *input) event(e platform.Event) {
	u := in.u
	switch e.Kind {
	case platform.EvMove:
		if in.moveExits(float32(e.X), float32(e.Y)) {
			return
		}
		k := in.toView()
		in.p.x, in.p.y = float32(e.X)*k, float32(e.Y)*k
		u.PointerMove(in.p.x, in.p.y)
	case platform.EvButton:
		in.button(e.Button, e.Action, e.Mods)
	case platform.EvScroll:
		if in.inputExits() {
			return
		}
		in.tap.cancel()
		u.Wheel(in.p.x, in.p.y, float32(e.X), float32(e.Y))
	case platform.EvChar:
		if in.inputExits() {
			return
		}
		u.CharInput(e.Char)
	case platform.EvKey:
		if in.tap.key(e.Key, e.Action, e.Mods) && !u.Capturing() {
			u.ToggleMenubar()
		}
		if e.Action == platform.Release || in.inputExits() {
			return
		}
		noteGesture()
		if k, ok := uiKey(e.Key, e.Name, e.Mods); ok {
			u.KeyDown(k)
		}
	}
}

func (in *input) button(b platform.Button, a platform.Action, mods platform.Mods) {
	u := in.u
	if in.inputExits() {
		return
	}
	press := a == platform.Press
	if press {
		in.tap.cancel()
		noteGesture()
		if b == platform.ButtonLeft {
			in.moving = false
		}
	}
	x, y := in.p.x, in.p.y
	bk := modKey(mods)
	switch {
	case b == platform.ButtonRight:
		if press {
			if !u.Button(3, true, x, y, bk) && !u.RightDown(x, y) {
				u.ContextClick(x, y)
			}
		} else if !u.Button(3, false, x, y, bk) {
			u.RightUp(x, y)
		}
	case b == platform.ButtonMiddle:
		u.Button(2, press, x, y, bk)
	case b == platform.Button4 || b == platform.Button5:
		if press {
			u.AuxDown(int(b))
		}
	case b == platform.ButtonLeft && mods&platform.ModCtrl != 0:
		if press && !u.Button(1, true, x, y, bk) {
			u.ContextClick(x, y)
		} else if !press {
			u.Button(1, false, x, y, bk)
		}
	case b != platform.ButtonLeft:
	case press && mods&(platform.ModShift|platform.ModAlt) != 0 && u.Button(1, true, x, y, bk):
	case press:
		if !u.WindowDragAt(x, y) {
			u.PointerDown(x, y)
			return
		}
		if time.Since(in.lastPress) < 350*time.Millisecond {
			in.lastPress = time.Time{}
			if in.win.Maximized() {
				in.win.Restore()
			} else {
				in.win.Maximize()
			}
			return
		}
		in.lastPress = time.Now()
		in.moving = true
		in.win.StartMove()
	default:
		if in.moving {
			in.moving = false
			return
		}
		if !u.Button(1, false, x, y, bk) {
			u.PointerUp(x, y)
		}
	}
}

func exitTriggers(win platform.Window, enabled bool) (inputExits func() bool, moveExits func(x, y float32) bool) {
	if !enabled {
		return func() bool { return false }, func(x, y float32) bool { return false }
	}
	armed := time.Now().Add(500 * time.Millisecond)
	inputExits = func() bool {
		if time.Now().Before(armed) {
			return false
		}
		win.SetShouldClose(true)
		return true
	}
	var lastX, lastY, traveled float32
	tracking := false
	moveExits = func(x, y float32) bool {
		if !tracking {
			lastX, lastY, tracking = x, y, true
			return false
		}
		dx := float64(x - lastX)
		dy := float64(y - lastY)
		lastX, lastY = x, y
		if time.Now().Before(armed) {
			return false
		}
		traveled += float32(math.Abs(dx) + math.Abs(dy))
		if traveled < 12 {
			return false
		}
		win.SetShouldClose(true)
		return true
	}
	return inputExits, moveExits
}

func modKey(mods platform.Mods) ui.Key {
	return ui.Key{
		Meta:  mods&platform.ModSuper != 0,
		Ctrl:  mods&platform.ModCtrl != 0,
		Shift: mods&platform.ModShift != 0,
		Alt:   mods&platform.ModAlt != 0,
	}
}

var keyNames = map[platform.Key]string{
	platform.KeyTab:       "Tab",
	platform.KeyEnter:     "Enter",
	platform.KeySpace:     " ",
	platform.KeyEscape:    "Escape",
	platform.KeyBackspace: "Backspace",
	platform.KeyDelete:    "Delete",
	platform.KeyLeft:      "Left",
	platform.KeyRight:     "Right",
	platform.KeyUp:        "Up",
	platform.KeyDown:      "Down",
	platform.KeyHome:      "Home",
	platform.KeyEnd:       "End",
	platform.KeyPageUp:    "PageUp",
	platform.KeyPageDown:  "PageDown",
	platform.KeyInsert:    "Insert",
}

func uiKey(key platform.Key, name string, mods platform.Mods) (ui.Key, bool) {
	k := modKey(mods)
	if n, ok := keyNames[key]; ok {
		k.Name = n
		return k, true
	}
	// bare presses insert text through EvChar
	chord := mods&(platform.ModSuper|platform.ModCtrl|platform.ModAlt) != 0
	letter := key >= platform.KeyA && key <= platform.KeyZ
	digit := key >= platform.Key0 && key <= platform.Key9
	switch {
	case chord && (letter || digit):
		k.Name = layoutName(key, name)
	case key >= platform.KeyF1 && key <= platform.KeyF12:
		k.Name = "F" + strconv.Itoa(int(key-platform.KeyF1)+1)
	case chord:
		k.Name = name
	}
	return k, k.Name != ""
}

// keys are us physical positions, the layout name falls back to them
func layoutName(key platform.Key, name string) string {
	if n := strings.ToLower(name); len(n) == 1 && (n[0] >= 'a' && n[0] <= 'z' || n[0] >= '0' && n[0] <= '9') {
		return n
	}
	if key >= platform.KeyA && key <= platform.KeyZ {
		return string(rune('a' + (key - platform.KeyA)))
	}
	return string(rune('0' + (key - platform.Key0)))
}
