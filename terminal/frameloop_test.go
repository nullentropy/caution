package terminal

import (
	"testing"
	"time"
)

func TestPacerDelay(t *testing.T) {
	cases := []struct {
		name  string
		w     loopWait
		want  time.Duration
		armed bool
	}{
		{"idle", loopWait{}, 0, false},
		{"animating", loopWait{animating: true}, pacerFloor, true},
		{"animating under a frame cap", loopWait{animating: true, minFrame: 50 * time.Millisecond, sinceDraw: 10 * time.Millisecond}, 40 * time.Millisecond, true},
		{"tick", loopWait{tick: time.Second}, time.Second, true},
		{"present retry", loopWait{retrying: true, retry: 200 * time.Millisecond}, 200 * time.Millisecond, true},
		{"retry before tick", loopWait{tick: time.Second, retrying: true, retry: 100 * time.Millisecond}, 100 * time.Millisecond, true},
		{"retry due now", loopWait{retrying: true}, pacerFloor, true},
		{"hidden tick", loopWait{hidden: true, tick: time.Second}, 0, false},
		{"hidden retry", loopWait{hidden: true, retrying: true, retry: time.Second}, 0, false},
	}
	for _, c := range cases {
		got, armed := pacerDelay(c.w)
		if armed != c.armed || armed && got != c.want {
			t.Errorf("%s: pacerDelay = %v, %v; want %v, %v", c.name, got, armed, c.want, c.armed)
		}
	}
}
