package terminal

import (
	"log"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/wire"
)

const gestureWindow = 5 * time.Second

var lastGesture atomic.Int64

func noteGesture() { lastGesture.Store(time.Now().UnixNano()) }

func clientRequest(win platform.Window) func(wire.ClientRequest, func(any, string)) {
	return func(req wire.ClientRequest, reply func(any, string)) {
		switch req.Kind {
		case wire.ReqClipboard:
			// like a browser, only hand the clipboard over right after the user acts
			if time.Since(time.Unix(0, lastGesture.Load())) > gestureWindow {
				reply("", "")
				return
			}
			reply(platform.Clipboard(), "")
		case wire.ReqOpenURL:
			openURL(req.Text)
		case wire.ReqNotify:
			notify(req.Title, req.Text)
		case wire.ReqBadge:
			setBadge(req.Text)
		case wire.ReqOpenDialog, wire.ReqSaveDialog:
			fileDialog(win, req, reply)
		default:
			reply(nil, wire.ReplyUnsupported)
		}
	}
}

func systemState() proto.System {
	scheme := wire.SchemeLight
	if systemDark() {
		scheme = wire.SchemeDark
	}
	return proto.System{ReducedMotion: systemReducedMotion(), ColorScheme: scheme}
}

func openURL(raw string) {
	if !proto.OpenableURL(raw) {
		log.Printf("caution: open url %q refused", raw)
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", raw)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", raw)
	default:
		cmd = exec.Command("xdg-open", raw)
	}
	run(cmd)
}

func run(cmd *exec.Cmd) {
	if err := cmd.Start(); err != nil {
		log.Printf("caution: %s: %v", cmd.Path, err)
		return
	}
	go cmd.Wait()
}
