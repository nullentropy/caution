package gfx

import (
	"math"
	"testing"
)

func TestClockEasing(t *testing.T) {
	var c Clock
	const frame = float32(1.0 / 60)
	now := float32(10)
	prev := c.Advance(now, 30, 1)
	for i := 0; i < 120; i++ {
		now += frame
		prev = c.Advance(now, 30, 1)
	}
	speeds := []float64{}
	for i := 0; i < 240; i++ {
		now += frame
		v := c.Advance(now, 120, 1)
		step := float64(v - prev)
		if step > 120*float64(frame)+1e-3 {
			t.Fatalf("frame %d moved %.3f, more than the target rate allows", i, step)
		}
		speeds = append(speeds, step/float64(frame))
		prev = v
	}
	if s := speeds[0]; s > 33 {
		t.Fatalf("first frame after the change ran at %.1f, want close to 30", s)
	}
	for i := 1; i < len(speeds); i++ {
		if speeds[i] < speeds[i-1]-0.5 {
			t.Fatalf("speed fell from %.2f to %.2f while easing up", speeds[i-1], speeds[i])
		}
	}
	if s := speeds[len(speeds)-1]; math.Abs(s-120) > 3 {
		t.Fatalf("speed after 4s is %.1f, want about 120", s)
	}
}

func TestClockGap(t *testing.T) {
	var c Clock
	c.Advance(1, 50, 0)
	before := c.Advance(1.5, 50, 0)
	after := c.Advance(60, 50, 0)
	if d := after - before; d > 50*maxClockStep+1e-3 {
		t.Fatalf("clock moved %.2f across a pause, want at most one capped step", d)
	}
}

func TestClockStop(t *testing.T) {
	var c Clock
	const frame = float32(1.0 / 60)
	now := float32(3)
	for i := 0; i < 30; i++ {
		c.Advance(now, 30, 0)
		now += frame
	}
	read := c.Value()
	for i := 0; i < 5; i++ {
		c.Advance(now, 0, 0)
		now += frame
	}
	if c.Value() != read {
		t.Fatalf("clock reads %v after the rate went to 0, want %v", c.Value(), read)
	}
}
