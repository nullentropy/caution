//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
void *caution_menu_new(void **appMenu);
void  caution_menu_app_tail(void *appMenu);
void *caution_menu_add_submenu(void *menu, const char *title);
void  caution_menu_add_item(void *menu, const char *title, const char *key, unsigned long mods, long tag, int checked, int disabled);
void  caution_menu_add_sep(void *menu);
void  caution_menu_install(void *root);
int   caution_menu_perform(long tag);
*/
import "C"

import (
	"strings"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/wire"
)

var menuOnPick func(id int)

//export cautionMenuPicked
func cautionMenuPicked(tag C.long) {
	if menuOnPick != nil {
		menuOnPick(int(tag))
	}
}

func installMenu(menus []proto.MenuSpec, onPick func(id int)) {
	menuOnPick = onPick
	var app unsafe.Pointer
	root := C.caution_menu_new(&app)
	var add func(m unsafe.Pointer, items []proto.MenuItem)
	add = func(m unsafe.Pointer, items []proto.MenuItem) {
		for _, it := range items {
			switch {
			case it.Sep:
				C.caution_menu_add_sep(m)
			case len(it.Items) > 0:
				ct := C.CString(it.Title)
				sub := C.caution_menu_add_submenu(m, ct)
				C.free(unsafe.Pointer(ct))
				add(sub, it.Items)
			default:
				key, mods := parseMenuKey(it.Shortcut)
				ct := C.CString(it.Title)
				ck := C.CString(key)
				C.caution_menu_add_item(m, ct, ck, C.ulong(mods), C.long(it.ID), cbool(it.Checked), cbool(it.Disabled))
				C.free(unsafe.Pointer(ct))
				C.free(unsafe.Pointer(ck))
			}
		}
	}
	appItems := false
	for _, menu := range menus {
		if menu.App && len(menu.Items) > 0 {
			add(app, menu.Items)
			appItems = true
		}
	}
	if appItems {
		C.caution_menu_add_sep(app)
	}
	C.caution_menu_app_tail(app)
	for _, menu := range menus {
		if menu.App {
			continue
		}
		ct := C.CString(menu.Title)
		sub := C.caution_menu_add_submenu(root, ct)
		C.free(unsafe.Pointer(ct))
		add(sub, menu.Items)
	}
	C.caution_menu_install(root)
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func menuPerform(id int) bool {
	return C.caution_menu_perform(C.long(id)) != 0
}

// these are NSEventModifierFlags bits
const (
	modShift   = 1 << 17
	modControl = 1 << 18
	modOption  = 1 << 19
	modCommand = 1 << 20
)

// appkit wants the character a named key types, with arrows and the like in the private use area
var menuKeyChars = map[string]string{
	"space": " ", "enter": "\r", "tab": "\t", "escape": "\x1b", "backspace": "\b",
	"delete": "\uf728", "up": "\uf700", "down": "\uf701", "left": "\uf702", "right": "\uf703",
	"home": "\uf729", "end": "\uf72b", "pageup": "\uf72c", "pagedown": "\uf72d",
	"f1": "\uf704", "f2": "\uf705", "f3": "\uf706", "f4": "\uf707", "f5": "\uf708", "f6": "\uf709",
	"f7": "\uf70a", "f8": "\uf70b", "f9": "\uf70c", "f10": "\uf70d", "f11": "\uf70e", "f12": "\uf70f",
}

func parseMenuKey(spec string) (string, uint) {
	combo, err := wire.MenuCombo(spec)
	if err != nil {
		return "", 0
	}
	key := combo
	var mods uint
	for _, m := range []struct {
		prefix string
		bit    uint
	}{{"cmd+", modCommand}, {"ctrl+", modControl}, {"alt+", modOption}, {"shift+", modShift}} {
		if rest, ok := strings.CutPrefix(key, m.prefix); ok {
			key, mods = rest, mods|m.bit
		}
	}
	if c, ok := menuKeyChars[key]; ok {
		key = c
	}
	return key, mods
}
