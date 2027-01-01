//go:build linux

package terminal

import (
	"errors"
	"os/exec"
	"strings"

	"github.com/nullentropy/caution/internal/terminal/platform"
	"github.com/nullentropy/caution/wire"
)

func notify(title, body string) {
	if body == "" {
		run(exec.Command("notify-send", "--", title))
		return
	}
	run(exec.Command("notify-send", "--", title, body))
}

func setBadge(string) {}

func systemDark() bool {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
	return err == nil && strings.Contains(string(out), "dark")
}

func watchSystem(func()) {}

func fileDialog(_ platform.Window, req wire.ClientRequest, reply func(any, string)) {
	args := []string{"--file-selection"}
	if req.Title != "" {
		args = append(args, "--title="+req.Title)
	}
	save := req.Kind == wire.ReqSaveDialog
	switch {
	case save:
		args = append(args, "--save", "--confirm-overwrite")
		if req.Name != "" {
			args = append(args, "--filename="+req.Name)
		}
	case req.Folders:
		args = append(args, "--directory")
	}
	if req.Multiple && !save {
		args = append(args, "--multiple", "--separator=\n")
	}
	if len(req.Types) > 0 && !req.Folders {
		globs := make([]string, len(req.Types))
		for i, t := range req.Types {
			globs[i] = "*." + strings.TrimPrefix(t, ".")
		}
		args = append(args, "--file-filter="+strings.Join(globs, " "))
	}
	go func() {
		out, err := exec.Command("zenity", args...).Output()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			reply(nil, "")
		case err != nil:
			reply(nil, wire.ReplyUnsupported)
		case save:
			reply(strings.TrimRight(string(out), "\n"), "")
		default:
			reply(strings.Split(strings.TrimRight(string(out), "\n"), "\n"), "")
		}
	}()
}
