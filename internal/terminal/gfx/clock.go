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
	if ease <= 0 {
		c.rate = float64(target)
		c.value += dt * c.rate
		return float32(c.value)
	}
	from := c.rate
	c.rate += (float64(target) - from) * (1 - math.Exp(-dt/float64(ease)))
	c.value += dt * (from + c.rate) / 2
	return float32(c.value)
}

func (c *Clock) Value() float64 { return c.value }

func (c *Clock) Set(v float64) { c.value = v }
