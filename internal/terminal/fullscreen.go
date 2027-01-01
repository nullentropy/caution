package terminal

import "github.com/go-gl/glfw/v3.4/glfw"

var windowedAt = map[*glfw.Window][4]int{}

func monitorFullscreen(win *glfw.Window, on bool, w, h int, report func(bool)) {
	if on == (win.GetMonitor() != nil) {
		return
	}
	m := monitorAt(win)
	mode := m.GetVideoMode()
	if on {
		x, y := win.GetPos()
		cw, ch := win.GetSize()
		windowedAt[win] = [4]int{x, y, cw, ch}
		win.SetMonitor(m, 0, 0, mode.Width, mode.Height, mode.RefreshRate)
	} else {
		r, ok := windowedAt[win]
		if !ok {
			mx, my := m.GetPos()
			r = [4]int{mx + (mode.Width-w)/2, my + (mode.Height-h)/2, w, h}
		}
		delete(windowedAt, win)
		win.SetMonitor(nil, r[0], r[1], r[2], r[3], 0)
	}
	report(on)
}

func monitorAt(win *glfw.Window) *glfw.Monitor {
	if m := win.GetMonitor(); m != nil {
		return m
	}
	if glfw.GetPlatform() == glfw.PlatformWayland {
		if m := surfaceMonitor(win); m != nil {
			return m
		}
		return glfw.GetPrimaryMonitor()
	}
	x, y := win.GetPos()
	w, h := win.GetSize()
	cx, cy := x+w/2, y+h/2
	for _, m := range glfw.GetMonitors() {
		mx, my := m.GetPos()
		mode := m.GetVideoMode()
		if cx >= mx && cx < mx+mode.Width && cy >= my && cy < my+mode.Height {
			return m
		}
	}
	return glfw.GetPrimaryMonitor()
}
