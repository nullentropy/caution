//go:build darwin

package terminal

/*
#cgo LDFLAGS: -framework Cocoa -framework UserNotifications
#include <stdint.h>
#include <stdlib.h>
void caution_notify(const char *title, const char *body);
void caution_set_badge(const char *text);
int  caution_dark(void);
void caution_watch_system(void);
void caution_file_dialog(void *nswindow, uintptr_t id, int save, const char *title, const char *name, const char *types, int folders, int multiple);
*/
import "C"

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/wire"
)

func notify(title, body string) {
	t, b := C.CString(title), C.CString(body)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(b))
	C.caution_notify(t, b)
}

func setBadge(text string) {
	t := C.CString(text)
	defer C.free(unsafe.Pointer(t))
	C.caution_set_badge(t)
}

func systemDark() bool { return C.caution_dark() != 0 }

var onSystem func()

//export cautionSystemChanged
func cautionSystemChanged() {
	if onSystem != nil {
		onSystem()
	}
}

func watchSystem(fn func()) {
	onSystem = fn
	C.caution_watch_system()
}

type pendingDialog struct {
	save  bool
	paths []string
	reply func(any, string)
}

var (
	dialogMu   sync.Mutex
	dialogNext uintptr
	dialogs    = map[uintptr]*pendingDialog{}
)

//export cautionDialogPath
func cautionDialogPath(id C.uintptr_t, path *C.char) {
	dialogMu.Lock()
	defer dialogMu.Unlock()
	if d := dialogs[uintptr(id)]; d != nil {
		d.paths = append(d.paths, C.GoString(path))
	}
}

//export cautionDialogDone
func cautionDialogDone(id C.uintptr_t, ok C.int) {
	dialogMu.Lock()
	d := dialogs[uintptr(id)]
	delete(dialogs, uintptr(id))
	dialogMu.Unlock()
	if d == nil {
		return
	}
	switch {
	case ok == 0 || len(d.paths) == 0:
		d.reply(nil, "")
	case d.save:
		d.reply(d.paths[0], "")
	default:
		d.reply(d.paths, "")
	}
}

func fileDialog(win platform.Window, req wire.ClientRequest, reply func(any, string)) {
	save := req.Kind == wire.ReqSaveDialog
	dialogMu.Lock()
	dialogNext++
	id := dialogNext
	dialogs[id] = &pendingDialog{save: save, reply: reply}
	dialogMu.Unlock()
	title, name, types := C.CString(req.Title), C.CString(req.Name), C.CString(strings.Join(req.Types, "\n"))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(types))
	C.caution_file_dialog(win.Native().Window, C.uintptr_t(id), cbool(save), title, name, types, cbool(req.Folders), cbool(req.Multiple))
}
