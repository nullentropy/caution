package ui

import "strconv"

func (u *UI) Capture(fn func(chord string)) {
	was := u.capture != nil
	u.capture = fn
	if was != (fn != nil) && u.CaptureKeys != nil {
		u.CaptureKeys(fn != nil)
	}
}

func (u *UI) Capturing() bool { return u.capture != nil }

func (u *UI) endCapture(chord string) {
	fn := u.capture
	if fn == nil {
		return
	}
	u.Capture(nil)
	fn(chord)
}

func (u *UI) captureKey(k Key) {
	switch {
	case k.Name == "Escape" && !k.Meta && !k.Ctrl && !k.Alt && !k.Shift:
		u.endCapture("")
	case k.Meta || k.Ctrl || k.Alt || functionKey(k.Name):
		u.endCapture(comboString(k))
	default:
		u.beep()
	}
}

func (u *UI) beep() {
	if u.Beep != nil {
		u.Beep()
	}
}

func functionKey(name string) bool {
	if len(name) < 2 || name[0] != 'F' && name[0] != 'f' || name[1] < '1' || name[1] > '9' {
		return false
	}
	n, err := strconv.Atoi(name[1:])
	return err == nil && n <= 24
}
