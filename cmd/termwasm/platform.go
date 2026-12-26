//go:build js && wasm

package main

import (
	"syscall/js"

	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

var (
	title, badge string
	child        bool
)

func setTitle(t string) {
	title = t
	if badge != "" {
		t = "(" + badge + ") " + t
	}
	call("setTitle", t)
}

func window(cmd wire.Window) {
	if cmd == wire.WindowQuit && child {
		call("closeWindow")
		return
	}
	if cmd != wire.WindowFullscreen && cmd != wire.WindowWindowed {
		return
	}
	var done js.Func
	done = js.FuncOf(func(_ js.Value, a []js.Value) any {
		done.Release()
		if msg := a[0].String(); msg != "" {
			ui.WarnOnce("the browser refused fullscreen:", msg)
		}
		return nil
	})
	call("setFullscreen", cmd == wire.WindowFullscreen).Call("then", done)
}

func windowClosed(_ js.Value, a []js.Value) any {
	sess.Event(0, wire.EvWindowClosed, a[0].String())
	return nil
}

func frameChanged(js.Value, []js.Value) any {
	sess.NoteFrame()
	return nil
}

func clientRequest(req wire.ClientRequest, reply func(any, string)) {
	switch req.Kind {
	case wire.ReqClipboard:
		var done js.Func
		done = js.FuncOf(func(_ js.Value, a []js.Value) any {
			done.Release()
			reply(a[0].String(), "")
			return nil
		})
		call("readClipboard").Call("then", done)
	case wire.ReqOpenURL:
		if proto.OpenableURL(req.Text) {
			call("openURL", req.Text)
		}
	case wire.ReqNotify:
		call("notify", req.Title, req.Text)
	case wire.ReqBadge:
		if req.Text != badge {
			badge = req.Text
			setTitle(title)
		}
	default:
		reply(nil, wire.ReplyUnsupported)
	}
}

func system(rm, dark bool) proto.System {
	scheme := wire.SchemeLight
	if dark {
		scheme = wire.SchemeDark
	}
	return proto.System{ReducedMotion: rm, ColorScheme: scheme}
}

func watchSystem() proto.System {
	now := call("watchSystem", js.FuncOf(func(_ js.Value, a []js.Value) any {
		sess.NoteSystem(system(a[0].Bool(), a[1].Bool()))
		return nil
	}))
	return system(now.Index(0).Bool(), now.Index(1).Bool())
}
