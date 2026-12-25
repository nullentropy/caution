package proto

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func TestMountLoops(t *testing.T) {
	var log []string
	s := &Session{
		ui:   ui.New(),
		play: func(src string, loop bool) { log = append(log, fmt.Sprintf("play %s loop=%v", src, loop)) },
		stop: func(src string) { log = append(log, "stop "+src) },
	}
	s.store = NewNodeStore(s)
	s.handle(&serverMsg{T: wire.MsgMount, Loops: []string{"/alarm.wav", "/hum.wav"}})
	want := []string{"stop ", "play /alarm.wav loop=true", "play /hum.wav loop=true"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("mount drove %v; want %v", log, want)
	}
}
