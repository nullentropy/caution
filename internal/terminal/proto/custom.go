package proto

import (
	"fmt"
	"slices"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type Host interface {
	Event(id int, ev wire.Event, value any)
	Post(fn func())
	Server() *Server
}

type Custom interface {
	ui.Widget
	Apply(id int, p map[string]any)
	Settle()
	Command(cmd wire.Cmd, value string)
	Release()
}

var (
	customs    = map[wire.Type]func(Host) Custom{}
	customCaps []string
)

func Register(typ wire.Type, build func(Host) Custom, caps ...string) {
	if _, ok := widgets[typ]; ok {
		panic(fmt.Sprintf("proto: %q is a built-in node type", typ))
	}
	if _, ok := customs[typ]; ok {
		panic(fmt.Sprintf("proto: node type %q is registered twice", typ))
	}
	customs[typ] = build
	customCaps = append(customCaps, caps...)
}

func Caps() []string { return slices.Concat(wire.Caps, customCaps) }

func Subscribed(p map[string]any, ev wire.Event) bool { return subscribed(p, ev) }

func Radius(v any) gfx.Corners { r, _ := radius(v); return r }
