//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
void  caution_status_remove(void);
void *caution_status_set(const char *title, double size, const void *image, long imageLen, int imageTemplate);
void  caution_status_add_span(const char *text, int tone);
void  caution_status_commit_spans(void);
void  caution_status_add_item(void *menu, const char *title, long tag, int checked);
void *caution_menu_add_submenu(void *menu, const char *title);
void  caution_menu_add_sep(void *menu);
void  caution_window_order_out(void *nswindow);
int   caution_app_active(void);
void  caution_app_hide(void);
void  caution_app_set_accessory(int on);
void  caution_app_background(void);
void  caution_window_show(void *nswindow);
int   caution_quitting(void);
void  caution_mark_quitting(void);
*/
import "C"

import (
	"unsafe"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/nullentropy/caution/internal/terminal/proto"
)

const canHideToStatus = true

var statusOnPick func(id int)

//export cautionStatusPicked
func cautionStatusPicked(tag C.long) {
	if statusOnPick != nil {
		statusOnPick(int(tag))
	}
}

func installStatus(st *proto.StatusSpec, onPick func(id int)) {
	if st == nil {
		C.caution_status_remove()
		return
	}
	statusOnPick = onPick
	ct := C.CString(st.Title)
	var img unsafe.Pointer
	if len(st.Image) > 0 {
		img = unsafe.Pointer(&st.Image[0])
	}
	tmpl := 0
	if st.Template {
		tmpl = 1
	}
	menu := C.caution_status_set(ct, C.double(st.Size), img, C.long(len(st.Image)), C.int(tmpl))
	C.free(unsafe.Pointer(ct))
	if len(st.Spans) > 0 {
		for _, sp := range st.Spans {
			cs := C.CString(sp.Text)
			C.caution_status_add_span(cs, C.int(statusTone(sp.Tone)))
			C.free(unsafe.Pointer(cs))
		}
		C.caution_status_commit_spans()
	}
	var add func(m unsafe.Pointer, items []proto.MenuItem)
	add = func(m unsafe.Pointer, items []proto.MenuItem) {
		for _, it := range items {
			ct := C.CString(it.Title)
			switch {
			case it.Sep:
				C.caution_menu_add_sep(m)
			case len(it.Items) > 0:
				add(C.caution_menu_add_submenu(m, ct), it.Items)
			default:
				C.caution_status_add_item(m, ct, C.long(it.ID), cbool(it.Checked))
			}
			C.free(unsafe.Pointer(ct))
		}
	}
	add(menu, st.Items)
}

func statusTone(tone string) int {
	switch tone {
	case "dim":
		return 1
	case "warn":
		return 2
	case "crit":
		return 3
	}
	return 0
}

type dockHider struct {
	active       func() bool
	hideApp      func()
	setAccessory func(on bool)
	pending      bool
}

var dock = &dockHider{
	active:  func() bool { return C.caution_app_active() != 0 },
	hideApp: func() { C.caution_app_hide() },
	setAccessory: func(on bool) {
		v := 0
		if on {
			v = 1
		}
		C.caution_app_set_accessory(C.int(v))
	},
}

func (d *dockHider) hide() {
	if !d.active() {
		d.setAccessory(true)
		return
	}
	d.pending = true
	d.hideApp()
}

func (d *dockHider) resigned() {
	if d.pending {
		d.pending = false
		d.setAccessory(true)
	}
}

func (d *dockHider) show() {
	d.pending = false
	d.setAccessory(false)
}

func appBackground() { C.caution_app_background() }

//export cautionAppResigned
func cautionAppResigned() { dock.resigned() }

func hideWindow(win *glfw.Window) {
	C.caution_window_order_out(unsafe.Pointer(win.GetCocoaWindow()))
	dock.hide()
}

func showWindow(win *glfw.Window) {
	dock.show()
	C.caution_window_show(unsafe.Pointer(win.GetCocoaWindow()))
}

func quitting() bool { return C.caution_quitting() != 0 }

func markQuitting() { C.caution_mark_quitting() }
