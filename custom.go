package caution

import (
	"fmt"
	"maps"

	"github.com/nullentropy/caution/wire"
)

type Kind struct {
	Type   wire.Type
	Props  []string
	Events []wire.Event
	Owned  []string
	Gated  map[string]string
	Cap    string

	kind *nodeKind
}

func Register(k Kind) *Kind {
	for _, have := range kinds {
		if have.typ == k.Type {
			panic(fmt.Sprintf("caution: node type %q is registered twice", k.Type))
		}
	}
	takes := keys(clickable, k.Props...)
	for _, ev := range k.Events {
		takes[handler(ev)] = true
	}
	nk := kind(k.Type, takes)
	nk.owned = map[string]bool{}
	for _, p := range k.Owned {
		nk.owned[p] = true
	}
	nk.gated, nk.cap = maps.Clone(k.Gated), k.Cap
	k.kind = nk
	return &k
}

type Custom[T any] struct{ box[T] }

func (n *Custom[T]) Init(k *Kind, self T) T { return n.init(k.kind, self) }

func (n *Custom[T]) On(ev wire.Event, fn func(value any)) T {
	h := n.own()
	if h.custom == nil {
		h.custom = map[wire.Event]func(any){}
	}
	h.custom[ev] = fn
	return n.on(ev)
}

func (n *Custom[T]) Command(c wire.Cmd, value string) bool {
	if n.sess == nil {
		return false
	}
	n.sess.queueCmd(n.id, c, value)
	return true
}

func (n *Custom[T]) Echo(k string, v any) { n.echo(k, v) }
