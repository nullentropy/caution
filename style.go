package caution

import (
	"time"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type MouseCursor string

const (
	MouseArrow     MouseCursor = "arrow"
	MousePointer   MouseCursor = "pointer"
	MouseText      MouseCursor = "text"
	MouseColResize MouseCursor = "col-resize"
	MouseRowResize MouseCursor = "row-resize"
)

func (b *Base) MouseCursor(c MouseCursor) *Base {
	mustBeOneOf("mouse cursor", c, MouseArrow, MousePointer, MouseText, MouseColResize, MouseRowResize)
	return b.set(wire.PropMouseCursor, string(c))
}

func (b *Base) NoFade(on ...bool) *Base        { return b.set(wire.PropNoFade, flag(on)) }
func (b *Base) Disabled(on ...bool) *Base      { return b.set(wire.PropDisabled, flag(on)) }
func (b *Base) FadeIn(d time.Duration) *Base   { return b.set(wire.PropFadeIn, d.Milliseconds()) }
func (b *Base) FadeOut(d time.Duration) *Base  { return b.set(wire.PropFadeOut, d.Milliseconds()) }
func (b *Base) SlideIn(d time.Duration) *Base  { return b.set(wire.PropSlideIn, d.Milliseconds()) }
func (b *Base) SlideOut(d time.Duration) *Base { return b.set(wire.PropSlideOut, d.Milliseconds()) }
func (b *Base) Tip(s string) *Base             { return b.set(wire.PropTip, s) }
func (b *Base) Sound(token string) *Base       { return b.set(wire.PropSound, token) }

func (b *Base) BackdropBlur(px float64) *Base {
	var v any
	if px > 0 {
		v = px
	}
	if b.sess != nil {
		b.sess.warnBackdropCap(v)
	}
	return b.set(wire.PropBackdropBlur, v)
}

func (s *Session) warnBackdropCap(v any) {
	if v == nil || s.caps.has(wire.CapBackdrop) || s.warnedNamed[wire.CapBackdrop] {
		return
	}
	if s.warnedNamed == nil {
		s.warnedNamed = map[string]bool{}
	}
	s.warnedNamed[wire.CapBackdrop] = true
	clog.L.Warn().Msgf("caution: session %d: this client lacks the %s capability, so BackdropBlur draws unblurred there", s.sid, wire.CapBackdrop)
}

func (n *node[T]) BackdropBlur(px float64) T   { n.base.BackdropBlur(px); return n.typed }
func (n *node[T]) MouseCursor(c MouseCursor) T { n.base.MouseCursor(c); return n.typed }
func (n *node[T]) NoFade(on ...bool) T         { return n.put(wire.PropNoFade, flag(on)) }
func (n *node[T]) Disabled(on ...bool) T       { return n.put(wire.PropDisabled, flag(on)) }
func (n *node[T]) FadeIn(d time.Duration) T    { return n.put(wire.PropFadeIn, d.Milliseconds()) }
func (n *node[T]) FadeOut(d time.Duration) T   { return n.put(wire.PropFadeOut, d.Milliseconds()) }
func (n *node[T]) SlideIn(d time.Duration) T   { return n.put(wire.PropSlideIn, d.Milliseconds()) }
func (n *node[T]) SlideOut(d time.Duration) T  { return n.put(wire.PropSlideOut, d.Milliseconds()) }
func (n *node[T]) Tip(s string) T              { return n.put(wire.PropTip, s) }
func (n *node[T]) Sound(token string) T        { return n.put(wire.PropSound, token) }
