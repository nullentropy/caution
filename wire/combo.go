package wire

import (
	"fmt"
	"strings"
)

var comboAliases = map[string]string{
	"esc":        "escape",
	"return":     "enter",
	"spacebar":   "space",
	"arrowup":    "up",
	"arrowdown":  "down",
	"arrowleft":  "left",
	"arrowright": "right",
}

func Combo(spec string) (string, error) {
	return parseCombo(spec, false)
}

func MenuCombo(spec string) (string, error) {
	return parseCombo(spec, true)
}

func parseCombo(spec string, menu bool) (string, error) {
	parts := strings.Split(strings.ToLower(spec), "+")
	// "cmd++" splits into two empty parts where the plus key was
	if n := len(parts); n >= 2 && parts[n-1] == "" && parts[n-2] == "" {
		parts = append(parts[:n-2], "+")
	}
	var meta, ctrl, alt, shift bool
	key := ""
	for _, part := range parts {
		if part != "" && strings.TrimSpace(part) == "" {
			part = "space"
		}
		part = strings.TrimSpace(part)
		switch part {
		case "cmd", "command", "meta", "super":
			meta = true
		case "ctrl", "control":
			ctrl = true
		case "alt", "opt", "option":
			alt = true
		case "shift":
			shift = true
		case "":
			return "", fmt.Errorf("key combo %q has an empty part", spec)
		default:
			if key != "" {
				return "", fmt.Errorf("key combo %q names two keys, %q and %q, besides the modifiers cmd, ctrl, alt and shift", spec, key, part)
			}
			key = part
			if a, ok := comboAliases[key]; ok {
				key = a
			}
		}
	}
	if key == "" {
		return "", fmt.Errorf("key combo %q has no key besides its modifiers", spec)
	}
	if menu && !meta && !ctrl && !alt && !shift {
		meta = true
	}
	out := ""
	if meta {
		out += "cmd+"
	}
	if ctrl {
		out += "ctrl+"
	}
	if alt {
		out += "alt+"
	}
	if shift {
		out += "shift+"
	}
	return out + key, nil
}
