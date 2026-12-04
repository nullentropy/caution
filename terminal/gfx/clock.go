package gfx

import "math"

const maxClockStep = 0.1

type Clock struct {
	at, rate, value float64
	running         bool
}

func (c *Clock) Advance(now, target, ease float32) float32 {
	t := float64(now)
	if !c.running {
		c.at, c.rate, c.running = t, float64(target), true
		return float32(c.value)
	}
	dt := math.Min(t-c.at, maxClockStep)
	c.at = t
	if dt <= 0 {
		return float32(c.value)
	}
	from := c.rate
	k := 1.0
	if ease > 0 {
		k = 1 - math.Exp(-dt/float64(ease))
	}
	c.rate += (float64(target) - from) * k
	c.value += dt * (from + c.rate) / 2
	return float32(c.value)
}
