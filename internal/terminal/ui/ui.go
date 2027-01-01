package ui

import (
	"fmt"
	"math"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

var warned atomic.Pointer[func(msg string)]

func ForwardWarnings(fn func(msg string)) { warned.Store(&fn) }

func WarnOnce(what, value string) {
	if !clog.First([2]string{what, value}) {
		return
	}
	msg := fmt.Sprintf("caution: %s %q", what, value)
	clog.L.Warn().Msg(msg)
	if fn := warned.Load(); fn != nil && *fn != nil {
		(*fn)(msg)
	}
}

type TextSelection struct {
	Owner      selectionOwner
	Start, End int
}

type selectionOwner interface {
	Widget
	GlyphText(start, end int) string
}

type UI struct {
	Root         Widget
	Overlay      Widget
	overlayOwner Widget
	Banner       Widget
	Menubar      *MenuBar
	MenuAutoHide bool
	Effect       *Effect

	Measure        func(f gfx.Font, s string) *text.Run
	Join           func(f gfx.Font, text string, head *text.Run, glyphs int, tail *text.Run, x float32)
	TextSize       func(f gfx.Font) float32
	OnInvalidate   func()
	SetCursor      func(name string)
	WriteClipboard func(s string)
	SaveFile       func(name string, data []byte)
	ReadClipboard  func() string
	PasteImage     func(x, y float32) bool
	ImageReady     func(src string) bool
	HostText       bool

	hovered        Widget
	ptrX, ptrY     float32
	ptrSeen        bool
	active         Widget
	focused        Widget
	focusRing      bool
	clickFocus     bool
	windowInactive bool
	sel            *TextSelection
	edgeScroll     *ScrollView
	rangeOwed      []*TableView
	dragX, dragY   float32
	rightGlass     *Glass
	buttonDown     Widget

	tipW       Widget
	tipText    string
	tipX, tipY float32
	tipAt      time.Time

	KeyCombos  map[string]int
	OnKeyCombo func(id int)

	Beep        func()
	CaptureKeys func(on bool)
	capture     func(chord string)

	OnAux func(button int)

	OnInput        func()
	veils          []*Veil
	eatUp, eatChar bool

	Sounds    map[string]string
	PlaySound func(src string)

	tween *themeTween

	structural      bool
	lastTop         [3]Widget
	open, wasOpen   []*Dialog
	structSeq       int
	damageSeq       int
	shifted         []*Core
	animating       bool
	sliding         bool
	frameAt         time.Time
	inNew           bool
	inNoFade        bool
	inPlaced        bool
	inHidden        bool
	walkAll         bool
	trackGen        uint32
	selfWas, selfAt int

	win         *measureWin
	estimates   int
	corrections int
	inView      bool
	menuRow     int
	menuKey     string

	motion        Motion
	systemReduced bool

	// the window system only reports individual presses
	lastDown struct {
		t      time.Time
		x, y   float32
		count  int
		target Widget
	}

	lastW, lastH float32

	prev, reuse *gfx.DisplayList
	full        bool
	reused      int

	layoutAll bool

	dpr          float32
	measureEpoch int
	imageWaiters map[*ImageView]struct{}
	volatile     int

	semSeq   int
	semDirty bool
	sem      semState
}

type TextState struct {
	Value, Placeholder string
	SelStart, SelEnd   int
	Multiline          bool
	Bounds             gfx.Rect
}

func (u *UI) FocusedText() (TextState, bool) {
	var t *TextField
	multiline := false
	switch f := u.focused.(type) {
	case *TextField:
		t = f
	case *TextArea:
		t = &f.TextField
		multiline = true
	default:
		return TextState{}, false
	}
	return TextState{
		Value: t.Value, Placeholder: t.Placeholder,
		SelStart: t.runeOf(t.selStart), SelEnd: t.runeOf(t.selEnd),
		Multiline: multiline, Bounds: ScreenBounds(u.focused),
	}, true
}

func (u *UI) SyncText(value string, selStart, selEnd int, typed bool) {
	switch f := u.focused.(type) {
	case *TextField:
		f.SyncFromHost(value, selStart, selEnd, typed)
	case *TextArea:
		f.SyncFromHost(value, selStart, selEnd, typed)
	}
}

func (u *UI) MeasureEpoch() int { return u.measureEpoch }

func (u *UI) textSize(f gfx.Font) float32 {
	if u == nil || u.TextSize == nil {
		return f.Size
	}
	return u.TextSize(f)
}

type measureWin struct{ y0, y1, cy0, cy1 float32 }

func (u *UI) offWindow(b *Core) bool {
	if u == nil || u.win == nil {
		return false
	}
	return !b.laidOut || b.Bounds.Y >= u.win.y1 || b.Bounds.Y+b.Bounds.H <= u.win.y0
}

func (u *UI) NoteDPR(dpr float32) {
	if dpr > 0 && dpr != u.dpr {
		u.dpr = dpr
		u.measureEpoch++
		u.full = true
	}
}

func (u *UI) Reused() int { return u.reused }

func (u *UI) DPR() float32 {
	if u.dpr > 0 {
		return u.dpr
	}
	return 1
}

func New() *UI { return &UI{} }

func (u *UI) InvalidateAll() {
	u.full = true
	u.changed()
}

func (u *UI) Repaint(w Widget) {
	u.repaint(w)
	u.changed()
}

func (u *UI) repaint(w Widget) {
	if w != nil {
		w.Base().markRepaint()
	}
}

func (u *UI) ImagesChanged() {
	for v := range u.imageWaiters {
		v.markRepaint()
	}
	clear(u.imageWaiters)
	u.wake()
}

func (u *UI) Damage(w Widget) {
	u.damageSeq++
	if w != nil {
		b := w.Base()
		b.dirty = true
		b.InvalidateLayout()
	}
	u.changed()
}

func (u *UI) changed() {
	u.semDirty = true
	u.wake()
}

func (u *UI) wake() {
	if u.OnInvalidate != nil {
		u.OnInvalidate()
	}
}

const themeTweenDur = 180 * time.Millisecond

type themeTween struct {
	start    time.Time
	targets  []*gfx.Color
	from, to []gfx.Color
}

func (u *UI) AnimateTheme(tokens map[string]string) {
	if u.reducedMotion() {
		u.tween = nil
		ApplyTheme(tokens)
		u.InvalidateAll()
		return
	}
	tw := &themeTween{start: time.Now()}
	for k, v := range tokens {
		c := themeColor(v)
		if existing := Theme[k]; existing != nil {
			tw.targets = append(tw.targets, existing)
			tw.from = append(tw.from, *existing)
			tw.to = append(tw.to, c)
		} else {
			Theme[k] = &c
		}
	}
	if len(tw.targets) == 0 {
		u.tween = nil
		return
	}
	u.tween = tw
	u.InvalidateAll()
}

func (u *UI) ApplyMetrics(tokens map[string]float64) {
	applyMetricTokens(tokens)
	u.Remeasure()
}

func (u *UI) Remeasure() {
	u.measureEpoch++
	u.InvalidateAll()
}

func (u *UI) NoteStructural() {
	u.structural = true
	u.structSeq = u.damageSeq
	u.changed()
}

const (
	slideDur = 160 * time.Millisecond
	fadeDur  = 200 * time.Millisecond
)

type Motion uint8

const (
	MotionSystem Motion = iota
	MotionFull
	MotionReduced
)

func (u *UI) SetMotion(m Motion) { u.motion = m }

func (u *UI) SetSystemReducedMotion(on bool) { u.systemReduced = on }

func (u *UI) reducedMotion() bool {
	return u.motion == MotionReduced || u.motion == MotionSystem && u.systemReduced
}

func easeOut(t float32) float32 { return t * (2 - t) }

func (u *UI) animGeometry(dl *gfx.DisplayList) {
	now := time.Now()
	dt := float32(now.Sub(u.frameAt).Seconds())
	if dt <= 0 || dt > 0.05 {
		dt = 0.016
	}
	u.frameAt = now
	u.animating = false
	u.sliding = false
	if u.structural && u.reducedMotion() {
		u.structural = false
	}
	u.animWalk(u.Root, dt)
	u.structural = false
	if u.sliding {
		u.slideWalk(u.Root, 0)
	}
	if u.animating {
		dl.GeomAnimation = true
	}
}

func (u *UI) markPaint(w Widget) bool {
	b := w.Base()
	b.takeRequests()
	b.placed = false
	need := b.selfNeedsPaint()
	b.dirty = false
	outerHidden := u.inHidden
	u.noteVeil(w)
	kidsNeed, clean := u.walkKids(b, false, 0)
	need = need || kidsNeed
	u.inHidden = outerHidden
	b.needsPaint = need
	b.noteVisualBounds()
	b.walked(clean)
	return need
}

func (u *UI) mustWalk(b *Core) bool {
	return u.walkAll || !b.walkClean || b.Bounds != b.walkedAt
}

func (b *Core) walked(kidsClean bool) {
	b.walkedAt = b.Bounds
	b.walkClean = kidsClean && !b.moving() && !b.wantsFocus && !b.wantsReveal
}

func (u *UI) paintRoot(dl *gfx.DisplayList, w Widget) {
	b := w.Base()
	at := len(dl.Cmds)
	oldBase := -1
	if u.reuse != nil && b.cacheOK {
		oldBase = int(b.cacheOff)
	}
	w.PaintTree(dl, oldBase)
	b.cacheOff, b.cacheLen, b.cacheOK = int32(at), int32(len(dl.Cmds)-at), true
}

func (u *UI) animWalk(w Widget, dt float32) {
	b := w.Base()
	bb := &b.Bounds
	isNew := !b.hadFrame
	placed := u.inPlaced || b.placed
	b.placed = false
	if u.sem.on {
		u.noteSemantics(w, b, b.dirty || isNew || *bb != b.walkedAt)
	}
	if isNew {
		b.hadFrame = true
		m, x := b.still(), b.rare()
		if x.SlideIn > 0 && !m.slideOut {
			m = b.move()
			m.slideR, m.slideFor = 1, x.SlideIn
		}
		if x.FadeIn > 0 && !m.fadeOut {
			m = b.move()
			m.fadeR, m.fadeFor = 1, x.FadeIn
		} else if x.SlideIn == 0 && u.structural && !u.inNew && !u.inNoFade && !b.NoFade {
			b.move().fadeR = 1
		}
	} else if moved := bb.X != b.prevX || bb.Y != b.prevY; moved && placed {
		if m := b.motion; m != nil {
			m.animR, m.animDx, m.animDy = 0, 0, 0
		}
	} else if moved && u.structural {
		m := b.move()
		k := 1 - easeOut(1-m.animR)
		m.animDx = b.prevX + m.animDx*k - bb.X
		m.animDy = b.prevY + m.animDy*k - bb.Y
		m.animR = 1
	}
	b.prevX, b.prevY = bb.X, bb.Y
	if m := b.motion; m != nil {
		u.animate(b, m, dt, isNew)
	}
	b.takeRequests()
	need := b.selfNeedsPaint()
	b.dirty = false
	outer, outerNoFade, outerPlaced, outerHidden := u.inNew, u.inNoFade, u.inPlaced, u.inHidden
	u.noteVeil(w)
	u.inNew = outer || isNew
	u.inNoFade = outerNoFade || b.NoFade
	u.inPlaced = placed
	kidsNeed, clean := u.walkKids(b, true, dt)
	need = need || kidsNeed
	u.inNew, u.inNoFade, u.inPlaced, u.inHidden = outer, outerNoFade, outerPlaced, outerHidden
	b.needsPaint = need
	b.noteVisualBounds()
	b.walked(clean)
}

func (u *UI) animate(b *Core, m *motion, dt float32, isNew bool) {
	if m.animR > 0 {
		if m.animR -= dt / float32(slideDur.Seconds()); m.animR <= 0 {
			m.animR, m.animDx, m.animDy = 0, 0, 0
		}
		k := 1 - easeOut(1-m.animR)
		u.shift(b, m.animDx*k, m.animDy*k)
		if m.animR > 0 {
			u.animating = true
		}
	}
	if m.fadeR > 0 {
		dur := fadeDur
		if m.fadeFor > 0 {
			dur = m.fadeFor
		}
		if m.fadeR -= dt / float32(dur.Seconds()); m.fadeR <= 0 {
			m.fadeR, m.fadeFor = 0, 0
			b.dirty = true
		} else {
			u.animating = true
		}
	}
	if m.slideR > 0 {
		step := dt / float32(m.slideFor.Seconds())
		if isNew {
			step = 0
		}
		if m.slideR -= step; m.slideR <= 0 || u.reducedMotion() {
			m.slideR = 0
			b.dirty = true
		} else {
			u.animating, u.sliding = true, true
		}
	}
	if *m == (motion{}) {
		b.motion = nil
	}
}

func (u *UI) slideWalk(w Widget, dy float32) {
	b := w.Base()
	dy += b.slideDy()
	u.shift(b, 0, dy)
	if b.Bounds != b.cacheBounds {
		b.needsPaint = true
	}
	for _, c := range b.Kids {
		u.slideWalk(c, dy)
	}
	if t := b.track; t != nil {
		t.unionOK, t.reindex = false, true
	}
	b.noteVisualBounds()
}

func (u *UI) shift(b *Core, dx, dy float32) {
	if dx == 0 && dy == 0 {
		return
	}
	if m := b.move(); !m.shifted {
		m.shifted, m.baseX, m.baseY = true, b.Bounds.X, b.Bounds.Y
		u.shifted = append(u.shifted, b)
	}
	b.Bounds.X += dx
	b.Bounds.Y += dy
}

func (u *UI) unshift() {
	for _, b := range u.shifted {
		m := b.motion
		b.Bounds.X, b.Bounds.Y = m.baseX, m.baseY
		m.shifted, m.baseX, m.baseY = false, 0, 0
	}
	clear(u.shifted)
	u.shifted = u.shifted[:0]
}

func (u *UI) advanceTween() {
	tw := u.tween
	if tw == nil {
		return
	}
	t := float32(time.Since(tw.start)) / float32(themeTweenDur)
	if t >= 1 {
		for i, c := range tw.targets {
			*c = tw.to[i]
		}
		u.tween = nil
		return
	}
	e := easeOut(t)
	for i, c := range tw.targets {
		*c = gfx.Mix(tw.from[i], tw.to[i], e)
	}
}

func (u *UI) GlyphAvailable(f gfx.Font, s string) bool {
	run := u.Measure(f, s)
	return len(run.Glyphs) > 0 && run.Glyphs[0].GID != 0
}

func (u *UI) ViewH() float32 { return u.lastH }

func (u *UI) BuildFrame(dl *gfx.DisplayList, w, h float32) {
	if dl.Measure == nil {
		dl.Measure = func(f gfx.Font, s string) (float32, float32, float32) {
			r := u.Measure(f, s)
			return r.Width, r.Ascent, r.Descent
		}
	}

	tweening := u.tween != nil
	u.advanceTween()
	resized := w != u.lastW || h != u.lastH
	if resized {
		u.semDirty = true
		u.lastW, u.lastH = w, h
		u.Overlay, u.overlayOwner = nil, nil
		u.clearTip()
	}

	bare := u.structural && u.structSeq == u.damageSeq
	u.reuse = u.prev
	if u.full || resized || tweening || bare {
		u.reuse = nil
	}
	u.layoutAll = u.full || resized || bare
	u.walkAll = u.full || resized || bare
	u.sem.all = u.sem.all || u.walkAll
	u.full = false
	u.reused = 0
	if p := u.prev; p != nil && cap(dl.Cmds) < len(p.Cmds) {
		dl.Cmds = make([]gfx.Cmd, 0, len(p.Cmds)+len(p.Cmds)/8+16)
	}
	if u.Root == nil {
		u.lastTop = [3]Widget{}
		u.wasOpen = u.wasOpen[:0]
		u.prev = dl
		return
	}
	barH := float32(0)
	if u.bar() != nil {
		barH = MenubarH()
	}
	u.unshift()
	rb := u.Root.Base()
	rb.UI = u
	rb.Bounds = gfx.R(0, barH, w, h-barH)
	layoutSubtree(u.Root, rb)
	u.rehover()
	u.animGeometry(dl)
	if u.animating || u.sliding {
		u.semDirty = true
	}
	fx := u.Effect
	if fx != nil && fx.Frag != "" {
		dl.BeginLayer(gfx.R(0, 0, w, h))
	}
	u.paintRoot(dl, u.Root)
	u.open = u.openDialogs(u.open[:0])
	for i, d := range u.open {
		var last Widget
		if i < len(u.wasOpen) {
			last = u.wasOpen[i]
		}
		u.paintTop(dl, d, last)
	}
	u.open, u.wasOpen = u.wasOpen[:0], u.open
	if u.bar() != nil {
		u.Menubar.Base().UI = u
		u.Menubar.Base().Bounds = gfx.R(0, 0, w, barH)
		u.markPaint(u.Menubar)
		u.paintTop(dl, u.Menubar, u.lastTop[0])
	}
	if u.Overlay != nil {
		ob := u.Overlay.Base()
		ob.UI = u
		layoutSubtree(u.Overlay, ob)
		u.markPaint(u.Overlay)
		u.paintTop(dl, u.Overlay, u.lastTop[1])
	}
	u.paintTip(dl, w, h)
	if u.Banner != nil {
		bb := u.Banner.Base()
		bb.UI = u
		bb.Bounds = gfx.R(0, 0, w, h)
		layoutSubtree(u.Banner, bb)
		u.markPaint(u.Banner)
		u.paintTop(dl, u.Banner, u.lastTop[2])
	}
	if fx != nil && fx.Frag != "" {
		dl.EndLayerShader(fx.ref(), fx.Animate)
	}
	u.lastTop = [3]Widget{nil, u.Overlay, u.Banner}
	if b := u.bar(); b != nil {
		u.lastTop[0] = b
	}
	u.prev = dl
}

func (u *UI) SetEffect(fx *Effect) {
	toggled := (u.Effect == nil) != (fx == nil)
	u.Effect = fx
	if toggled {
		u.InvalidateAll()
		return
	}
	u.changed()
}

func (u *UI) paintTop(dl *gfx.DisplayList, w, last Widget) {
	if w == last {
		u.paintRoot(dl, w)
		return
	}
	reuse := u.reuse
	u.reuse = nil
	u.paintRoot(dl, w)
	u.reuse = reuse
}

func (u *UI) SetRoot(w Widget) {
	u.setFocus(nil, false)
	u.clearSelection()
	u.clearTip()
	u.hovered = nil
	u.active = nil
	u.Overlay, u.overlayOwner = nil, nil
	u.Root = w
	w.Base().UI = u
	u.InvalidateAll()
}

func (u *UI) OpenOverlay(w Widget) { u.openOverlayFor(w, nil) }

func (u *UI) openOverlayFor(w, owner Widget) {
	w.Base().UI = u
	u.Overlay = w
	u.overlayOwner = owner
	u.overlayChanged()
}

func (u *UI) overlayChanged() {
	if u.Menubar != nil {
		u.Menubar.markRepaint()
	}
	u.changed()
}

func (u *UI) CloseOverlay() {
	if u.Overlay != nil {
		u.Sound("close")
		u.dismissOverlay()
	}
}

func (u *UI) dismissOverlay() {
	if u.Overlay != nil {
		u.Overlay = nil
		u.overlayOwner = nil
		u.overlayChanged()
	}
}

func guardInput(what string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			clog.L.Error().Msgf("caution terminal: panic in %s input: %v\n%s", what, r, debug.Stack())
		}
	}()
	fn()
}

func (u *UI) PointerDown(x, y float32) {
	u.endCapture("")
	if u.input() {
		u.eatUp = true
		return
	}
	guardInput("pointer-down", func() { u.pointerDown(x, y) })
}

func (u *UI) PointerMove(x, y float32) {
	if u.input() {
		return
	}
	guardInput("pointer-move", func() { u.pointerMove(x, y) })
}

func (u *UI) PointerUp(x, y float32) {
	if u.eatUp {
		u.eatUp = false
		return
	}
	if u.input() {
		return
	}
	guardInput("pointer-up", func() { u.pointerUp(x, y) })
}

func (u *UI) Wheel(x, y, dx, dy float32) {
	if u.input() {
		return
	}
	guardInput("wheel", func() { u.wheel(x, y, dx, dy) })
}

func (u *UI) CharInput(r rune) {
	if u.eatChar {
		u.eatChar = false
		return
	}
	if u.capture != nil {
		u.beep()
		return
	}
	if u.input() {
		return
	}
	guardInput("char", func() { u.charInput(r) })
}

func (u *UI) KeyDown(k Key) bool {
	u.eatChar = false
	if u.capture != nil {
		u.eatChar = true
		u.captureKey(k)
		return true
	}
	if u.input() {
		u.eatChar = true
		return true
	}
	handled := false
	guardInput("key", func() { handled = u.keyDown(k) })
	return handled
}

func (u *UI) ContextClick(x, y float32) {
	u.endCapture("")
	if u.input() {
		return
	}
	guardInput("context-click", func() { u.contextClick(x, y) })
}

func (u *UI) RightDown(x, y float32) bool {
	u.endCapture("")
	if u.input() {
		return true
	}
	captured := false
	guardInput("right-down", func() {
		if g := u.glassRightAt(u.Root, x, y); g != nil {
			u.rightGlass = g
			g.RPickAt(toLocal(g, x, y))
			captured = true
		}
	})
	return captured
}

func (u *UI) AuxDown(button int) {
	if u.input() {
		return
	}
	u.clearTip()
	if u.Overlay != nil {
		u.CloseOverlay()
		return
	}
	if u.OnAux != nil {
		guardInput("aux-down", func() { u.OnAux(button) })
	}
}

func (u *UI) SetSounds(tokens map[string]string) { u.Sounds = tokens }

var builtinSounds = map[string]bool{
	"press": true, "toggle": true, "select": true, "open": true, "close": true, "type": true,
}

func (u *UI) Sound(token string) {
	if token == "" {
		return
	}
	src, ok := u.Sounds[token]
	if !ok && !builtinSounds[token] {
		WarnOnce("unknown sound token", token)
	}
	if u.PlaySound != nil && src != "" {
		u.PlaySound(src)
	}
}

type buttonTaker interface {
	OnButton(button int, down bool, x, y float32, k Key) bool
}

func (u *UI) Button(button int, down bool, x, y float32, k Key) bool {
	if down && u.input() {
		u.eatUp = true
		return true
	}
	if !down && u.eatUp {
		u.eatUp = false
		return true
	}
	handled := false
	guardInput("button", func() { handled = u.button(button, down, x, y, k) })
	return handled
}

func (u *UI) button(button int, down bool, x, y float32, k Key) bool {
	if !down {
		w := u.buttonDown
		u.buttonDown = nil
		if bt, ok := w.(buttonTaker); ok {
			lx, ly := toLocal(w, x, y)
			bt.OnButton(button, false, lx, ly, k)
			return true
		}
		return false
	}
	if u.Overlay != nil || u.dialog() != nil || u.Root == nil {
		return false
	}
	hit := u.Root.HitTest(x, y)
	if Blocked(hit) {
		return false
	}
	bt, ok := hit.(buttonTaker)
	lx, ly := toLocal(hit, x, y)
	if !ok || !bt.OnButton(button, true, lx, ly, k) {
		return false
	}
	u.clearTip()
	u.buttonDown = hit
	if hit.Focusable() {
		u.setFocus(hit, false)
	}
	return true
}

func (u *UI) RightUp(x, y float32) {
	guardInput("right-up", func() {
		if u.rightGlass != nil {
			u.rightGlass.RDropAt(toLocal(u.rightGlass, x, y))
			u.rightGlass = nil
		}
	})
}

func (u *UI) glassRightAt(w Widget, x, y float32) *Glass {
	if w == nil {
		return nil
	}
	b := w.Base()
	if b.Disabled || b.Clips && !Contains(b.Bounds, x, y) {
		return nil
	}
	kx, ky := intoContent(w, x, y)
	lo, hi := b.kidsAt(ky)
	for i := hi - 1; i >= lo; i-- {
		if b.Kids[i].Base().misses(kx, ky) {
			continue
		}
		if found := u.glassRightAt(b.Kids[i], kx, ky); found != nil {
			return found
		}
	}
	if g, ok := w.(*Glass); ok && g.OnRPick != nil && Contains(b.Bounds, x, y) {
		return g
	}
	return nil
}

func (u *UI) pointerDown(x, y float32) {
	u.clearSelection()
	u.clearTip()
	u.edgeScroll = nil
	if u.Overlay != nil {
		hit := u.Overlay.HitTest(x, y)
		if hit == nil {
			u.CloseOverlay()
			if b := u.bar(); b != nil {
				if bar := b.HitTest(x, y); bar != nil {
					bar.OnPointerDown(x, y, 1)
					return
				}
			}
			u.HideMenubar()
			return
		}
		if Blocked(hit) {
			return
		}
		u.active = hit
		lx, ly := toLocal(hit, x, y)
		hit.OnPointerDown(lx, ly, 1)
		return
	}
	var hit Widget
	if b := u.bar(); b != nil {
		hit = b.HitTest(x, y)
	}
	if hit == nil {
		u.HideMenubar()
	}
	if hit == nil {
		hit = u.hitAt(x, y)
	}
	d := &u.lastDown
	now := time.Now()
	if now.Sub(d.t) < 450*time.Millisecond && hypot32(x-d.x, y-d.y) < 6 && hit == d.target {
		d.count++
	} else {
		d.count = 1
	}
	d.t, d.x, d.y, d.target = now, x, y, hit
	if Blocked(hit) {
		u.setFocus(nil, false)
		return
	}
	if hit != nil && len(hit.Base().rare().PopMenuItems) > 0 {
		u.active = nil
		u.openPopMenu(hit)
		return
	}
	u.active = hit
	var focusTarget Widget
	if hit != nil && hit.Focusable() {
		focusTarget = hit
	}
	u.setFocus(focusTarget, false)
	u.clickFocus = focusTarget != nil
	if hit != nil {
		lx, ly := toLocal(hit, x, y)
		hit.OnPointerDown(lx, ly, d.count)
	}
}

func (u *UI) pointerMove(x, y float32) {
	u.ptrX, u.ptrY, u.ptrSeen = x, y, true
	if u.rightGlass != nil {
		u.rightGlass.RDragAt(toLocal(u.rightGlass, x, y))
		return
	}
	if u.buttonDown != nil {
		u.buttonDown.OnPointerDrag(toLocal(u.buttonDown, x, y))
		return
	}
	if u.active != nil {
		u.active.OnPointerDrag(toLocal(u.active, x, y))
		u.dragX, u.dragY = x, y
		u.edgeScroll = u.selectionEdgeScroll()
		return
	}
	u.hoverAt(x, y)
}

func (u *UI) rehover() {
	if u.ptrSeen && u.rightGlass == nil && u.buttonDown == nil && u.active == nil {
		u.hoverAt(u.ptrX, u.ptrY)
	}
}

func (u *UI) hoverAt(x, y float32) {
	var hit Widget
	if u.Overlay != nil {
		hit = u.Overlay.HitTest(x, y)
	}
	if b := u.bar(); hit == nil && b != nil {
		hit = b.HitTest(x, y)
	}
	if hit == nil {
		hit = u.hitAt(x, y)
	}
	lx, ly := toLocal(hit, x, y)
	u.tipCandidate(hit, x, y, lx, ly)
	if Blocked(hit) {
		hit = nil
	}
	if hit != u.hovered {
		if u.hovered != nil {
			u.hovered.OnHoverChange(false)
		}
		u.hovered = hit
		if hit != nil {
			hit.OnHoverChange(true)
		}
	}
	if hit != nil {
		hit.OnPointerHover(lx, ly)
	}
	if u.SetCursor != nil {
		cur := ""
		if hit != nil {
			cur = cursorOf(hit)
		}
		u.SetCursor(cur)
	}
}

func cursorOf(w Widget) string {
	switch c := w.Base().rare().MouseCursor; c {
	case "":
		return w.Cursor()
	case "arrow":
		return ""
	default:
		return c
	}
}

func (u *UI) pointerUp(x, y float32) {
	u.edgeScroll = nil
	if w := u.active; w != nil {
		x, y := toLocal(w, x, y)
		w.OnPointerUp(x, y)
		u.active = nil
		if b := w.Base(); b.OnClick != nil && Contains(b.Bounds, x, y) {
			b.OnClick()
		}
	}
}

func (u *UI) wheel(x, y, dx, dy float32) {
	u.clearTip()
	if u.Overlay != nil {
		if st, ok := u.Overlay.HitTest(x, y).(ScrollTarget); ok {
			st.ScrollBy(dy)
			u.rehover()
			return
		}
	}
	var scope Widget = u.Root
	if d := u.dialog(); d != nil {
		scope = d
	}
	if g := u.glassWheelAt(scope, x, y); g != nil {
		lx, ly := toLocal(g, x, y)
		g.WheelAt(lx, ly, dx, dy)
		return
	}
	sv := u.scrollTargetAt(scope, x, y)
	if sv == nil {
		return
	}
	if dy != 0 {
		sv.ScrollBy(dy)
	}
	if dx != 0 {
		if h, ok := sv.(HScrollTarget); ok {
			h.ScrollByX(dx)
		}
	}
}

const tipDelay = 600 * time.Millisecond

type PointTipper interface {
	TipAt(x, y float32) string
}

func tipFor(hit Widget, x, y float32) string {
	if pt, ok := hit.(PointTipper); ok {
		if tip := pt.TipAt(x, y); tip != "" {
			return tip
		}
	}
	return hit.Base().rare().Tip
}

func (u *UI) tipCandidate(hit Widget, x, y, lx, ly float32) {
	if hit == nil {
		u.clearTip()
		return
	}
	tip := tipFor(hit, lx, ly)
	if tip == "" {
		u.clearTip()
		return
	}
	if u.tipW == hit && u.tipText == tip {
		if !u.tipShown() {
			u.tipX, u.tipY = x, y
		}
		return
	}
	u.clearTip()
	u.tipW, u.tipText = hit, tip
	u.tipX, u.tipY = x, y
	u.tipAt = time.Now().Add(tipDelay)
	u.wake()
}

func (u *UI) clearTip() {
	if u.tipW != nil {
		shown := u.tipShown()
		u.tipW = nil
		if shown {
			u.wake()
		}
	}
}

func (u *UI) tipShown() bool {
	return u.tipW != nil && !time.Now().Before(u.tipAt)
}

func (u *UI) paintTip(dl *gfx.DisplayList, vw, vh float32) {
	if !u.tipShown() {
		return
	}
	lines := strings.Split(u.tipText, "\n")
	f := gfx.NewFont(12, gfx.FontOpts{})
	_, adv := lineMetrics(u, f)
	var tw float32
	for _, ln := range lines {
		tw = max(tw, u.Measure(f, ln).Width)
	}
	const padX, padY = 8, 5
	w := ceil32(tw) + padX*2
	h := wrappedHeight(u, f, len(lines)) + padY*2
	x := max(4, min(u.tipX+12, vw-w-4))
	y := max(4, min(u.tipY+18, vh-h-4))
	box := gfx.R(x, y, w, h)
	dl.Shadow(box, gfx.WithAlpha(gfx.Black, 0.35), 10, gfx.CornerRadius(Metrics.RadiusControl), 0, 2)
	edge := Theme["edgeSoft"]
	dl.Rect(box, *Theme["panelAlt"], gfx.RectOpts{Radius: gfx.CornerRadius(Metrics.RadiusControl), BorderWidth: Metrics.BorderWidth, BorderColor: edge})
	for i, ln := range lines {
		dl.Text(ln, x+padX, y+padY+float32(i)*adv, f, *Theme["ink"])
	}
}

func (u *UI) charInput(r rune) {
	if u.OnKeyCombo != nil && u.focusedText() == nil && !u.rawFocused() && u.Overlay == nil && u.dialog() == nil {
		combo := string(r)
		if unicode.IsUpper(r) {
			combo = "shift+" + string(unicode.ToLower(r))
		}
		if id, ok := u.KeyCombos[combo]; ok {
			u.OnKeyCombo(id)
			return
		}
	}
	if u.focused != nil {
		u.focused.OnChar(r)
	}
}

func (u *UI) FocusWidget(w Widget) {
	if Blocked(w) {
		return
	}
	u.setFocus(w, false)
}

func (u *UI) TickIn() time.Duration {
	var tick time.Duration
	if tf := u.focusedText(); tf != nil && tf.Focused && tf.selStart == tf.selEnd {
		tick = tf.blinkTick()
	}
	if tg, ok := u.focused.(*TermGrid); ok {
		if d := tg.blinkTick(); d > 0 && (tick == 0 || d < tick) {
			tick = d
		}
	}
	if u.tipW != nil && !u.tipShown() {
		if d := max(time.Until(u.tipAt), time.Millisecond); tick == 0 || d < tick {
			tick = d
		}
	}
	if u.tween != nil {
		const frame = 8 * time.Millisecond
		if tick == 0 || frame < tick {
			tick = frame
		}
	}
	if u.edgeScroll != nil && (tick == 0 || edgeScrollTick < tick) {
		tick = edgeScrollTick
	}
	for _, t := range u.rangeOwed {
		if d := max(time.Until(t.rangeDue()), time.Millisecond); tick == 0 || d < tick {
			tick = d
		}
	}
	return tick
}

func (u *UI) sendOwedRanges() {
	now := time.Now()
	later := u.rangeOwed[:0]
	for _, t := range u.rangeOwed {
		if now.Before(t.rangeDue()) {
			later = append(later, t)
			continue
		}
		t.owes = false
		if t.owed != t.lastSent && t.OnVisibleRange != nil {
			t.sendRange(t.owed)
		}
	}
	clear(u.rangeOwed[len(later):])
	u.rangeOwed = later
}

func (u *UI) NoteTick() {
	if tf := u.focusedText(); tf != nil {
		tf.markRepaint()
	}
	if tg, ok := u.focused.(*TermGrid); ok && tg.blinks() {
		tg.markRepaint()
	}
	u.stepEdgeScroll()
	u.sendOwedRanges()
}

func (u *UI) SetWindowActive(active bool) {
	if !active {
		u.endCapture("")
	}
	if u.windowInactive != active {
		return
	}
	u.windowInactive = !active
	if tf := u.focusedText(); tf != nil {
		tf.touch()
		tf.InvalidateWidget()
	}
	if tg, ok := u.focused.(*TermGrid); ok {
		tg.Touch()
		tg.InvalidateWidget()
	}
}

func (u *UI) focusedText() *TextField {
	switch w := u.focused.(type) {
	case *TextField:
		return w
	case *TextArea:
		return &w.TextField
	}
	return nil
}

func (u *UI) navText() *TextField {
	switch w := u.focused.(type) {
	case *TextField:
		return w
	case *TextArea:
		if w.NavKeys {
			return &w.TextField
		}
	}
	return nil
}

type rawKeyer interface{ RawKeys() bool }

func (u *UI) rawFocused() bool {
	r, ok := u.focused.(rawKeyer)
	return ok && r.RawKeys() && u.Overlay == nil
}

func (u *UI) keyDown(k Key) bool {
	if k.Name == "Escape" && u.MenuAutoHide && u.bar() != nil {
		u.HideMenubar()
		return true
	}
	if u.rawFocused() && u.focused.OnKey(k) {
		return true
	}
	if b := u.defaultButton(k); b != nil {
		b.Activate()
		return true
	}
	if k.Name == "Tab" {
		if tf := u.focusedText(); tf != nil && tf.OnTab != nil && !k.Meta && !k.Ctrl && !k.Alt {
			tf.OnTab(k.Shift, tf.Value, tf.CaretRune())
			return true
		}
		dir := 1
		if k.Shift {
			dir = -1
		}
		u.moveFocus(dir)
		return true
	}
	if tf := u.navText(); tf != nil && tf.OnNav != nil && !k.Meta && !k.Ctrl && !k.Alt && !k.Shift {
		switch k.Name {
		case "Up":
			tf.OnNav(-1)
			return true
		case "Down":
			tf.OnNav(1)
			return true
		}
	}
	if tf := u.navText(); tf != nil && tf.NavKeys && tf.OnDismiss != nil && k.Name == "Escape" {
		tf.OnDismiss()
		return true
	}
	if u.focused != nil && u.focused.OnKey(k) {
		return true
	}
	// with the macOS menu bar, AppKit handles these key combinations before they reach the window
	if u.Menubar != nil && (k.Meta || k.Ctrl || k.Alt) {
		if id, ok := u.Menubar.Combos()[comboString(k)]; ok && u.Menubar.Perform(id) {
			return true
		}
	}
	bare := !k.Meta && !k.Ctrl && !k.Alt
	if u.OnKeyCombo != nil && (!bare || u.focusedText() == nil && u.Overlay == nil && u.dialog() == nil) {
		if id, ok := u.KeyCombos[comboString(k)]; ok {
			u.OnKeyCombo(id)
			return true
		}
	}
	if (k.Meta || k.Ctrl) && k.Name == "c" {
		if s := u.SelectedText(); s != "" && u.WriteClipboard != nil {
			u.WriteClipboard(s)
			return true
		}
		return false
	}
	if k.Name == "Escape" {
		if u.Overlay != nil {
			u.CloseOverlay()
			return true
		}
		if d := u.dialog(); d != nil && d.OnDismiss != nil {
			d.sound("close")
			d.OnDismiss()
			return true
		}
		if u.focusedText() != nil {
			u.setFocus(nil, false)
			return true
		}
		u.clearSelection()
		return true
	}
	return false
}

func (u *UI) defaultButton(k Key) *Button {
	if k.Name != "Enter" || k.Meta || k.Ctrl || k.Alt || k.Shift || u.Overlay != nil || u.focusedText() != nil {
		return nil
	}
	if b, ok := u.focused.(*Button); ok && u.focusRing && !b.Disabled {
		return nil
	}
	d := u.dialog()
	if d == nil {
		return nil
	}
	return findDefault(d)
}

func findDefault(w Widget) *Button {
	if w.Base().Disabled {
		return nil
	}
	if b, ok := w.(*Button); ok && b.Default {
		return b
	}
	for _, c := range w.Base().Kids {
		if b := findDefault(c); b != nil {
			return b
		}
	}
	return nil
}

func (u *UI) hitAt(x, y float32) Widget {
	if d := u.dialog(); d != nil {
		return d.HitTest(x, y)
	}
	if u.Root == nil {
		return nil
	}
	return u.Root.HitTest(x, y)
}

func (u *UI) openDialogs(out []*Dialog) []*Dialog {
	dialogs.Lock()
	for _, p := range dialogs.made {
		if d := p.Value(); d != nil && Widget(d) != u.Root && u.attached(d) {
			out = append(out, d)
		}
	}
	dialogs.Unlock()
	slices.SortFunc(out, func(a, b *Dialog) int {
		if after(a, b) {
			return 1
		}
		return -1
	})
	return out
}

func (u *UI) dialog() *Dialog {
	var found *Dialog
	dialogs.Lock()
	defer dialogs.Unlock()
	live := dialogs.made[:0]
	for _, p := range dialogs.made {
		d := p.Value()
		if d == nil {
			continue
		}
		live = append(live, p)
		if u.attached(d) && (found == nil || after(d, found)) {
			found = d
		}
	}
	clear(dialogs.made[len(live):])
	dialogs.made = live
	return found
}

func after(a, b Widget) bool {
	pa, pb := ancestry(a), ancestry(b)
	i := 0
	for i < len(pa) && i < len(pb) && pa[i] == pb[i] {
		i++
	}
	switch {
	case i == len(pb):
		return true
	case i == len(pa):
		return false
	}
	kids := pa[i-1].Base().Kids
	return slices.Index(kids, pa[i]) > slices.Index(kids, pb[i])
}

func ancestry(w Widget) []Widget {
	var up []Widget
	for ; w != nil; w = w.Base().Parent {
		up = append(up, w)
	}
	slices.Reverse(up)
	return up
}

func (u *UI) setFocus(w Widget, viaKeyboard bool) {
	if u.focused == w && u.focusRing == viaKeyboard {
		return
	}
	old := u.focused
	u.focused = w
	u.focusRing = viaKeyboard
	u.clickFocus = false
	if old != w {
		if old != nil {
			old.OnFocusChange(false)
		}
		if w != nil {
			w.OnFocusChange(true)
		}
	}
	u.repaint(old)
	u.repaint(w)
	u.changed()
}

func within(n, root Widget) bool {
	for ; n != nil; n = n.Base().Parent {
		if n == root {
			return true
		}
	}
	return false
}

func (u *UI) Moved(w Widget) { w.Base().cacheOK = false }

func (u *UI) Detached(w Widget) {
	if w == nil {
		return
	}
	u.detached(func(x Widget) bool { return within(x, w) })
	if u.sem.on {
		u.noteSemanticGone(w)
	}
}

func (u *UI) DetachedKids(parent Widget) {
	u.detached(func(x Widget) bool { return x != parent && within(x, parent) })
	if u.sem.on {
		for _, c := range parent.Base().Kids {
			u.noteSemanticGone(c)
		}
	}
}

func (u *UI) detached(gone func(Widget) bool) {
	if gone(u.focused) {
		u.setFocus(nil, false)
	}
	if gone(u.hovered) {
		u.hovered = nil
	}
	if gone(u.active) {
		u.active = nil
		u.edgeScroll = nil
	}
	if gone(u.buttonDown) {
		u.buttonDown = nil
	}
	if u.rightGlass != nil && gone(u.rightGlass) {
		u.rightGlass = nil
	}
	if u.edgeScroll != nil && gone(u.edgeScroll) {
		u.edgeScroll = nil
	}
	if gone(u.tipW) {
		u.clearTip()
	}
	if u.sel != nil && gone(u.sel.Owner) {
		u.clearSelection()
	}
	if gone(u.lastDown.target) {
		u.lastDown.target = nil
	}
	if u.overlayOwner != nil && gone(u.overlayOwner) {
		u.dismissOverlay()
	}
	for v := range u.imageWaiters {
		if gone(v) {
			delete(u.imageWaiters, v)
		}
	}
	u.rangeOwed = slices.DeleteFunc(u.rangeOwed, func(t *TableView) bool {
		if !gone(t) {
			return false
		}
		t.owes = false
		return true
	})
}

func (u *UI) IsFocused(w Widget) bool { return u.focused == w }

func (u *UI) clickFocused(w Widget) bool { return u != nil && u.clickFocus && u.focused == w }

func (u *UI) ShowFocusRing(w Widget) bool { return u.focused == w && u.focusRing }

func (u *UI) moveFocus(dir int) { u.moveFocusFrom(u.focused, dir) }

func (u *UI) TabOut(w Widget, dir int) {
	if u.focused == w {
		u.moveFocusFrom(w, dir)
	}
}

func (u *UI) moveFocusFrom(from Widget, dir int) {
	var order []Widget
	var collect func(w Widget)
	collect = func(w Widget) {
		if w.Base().Disabled {
			return
		}
		if w.Focusable() {
			order = append(order, w)
		}
		for _, c := range w.Base().Kids {
			collect(c)
		}
	}
	scope := u.Root
	if d := u.dialog(); d != nil {
		scope = d
	}
	if scope != nil {
		collect(scope)
	}
	if len(order) == 0 {
		return
	}
	idx := -1
	for i, w := range order {
		if w == from {
			idx = i
			break
		}
	}
	next := order[((idx+dir)%len(order)+len(order))%len(order)]
	u.setFocus(next, true)
	u.RevealWidget(next)
	switch tf := next.(type) {
	case *TextField:
		tf.SelectAll()
	case *TextArea:
		tf.SelectAll()
	}
}

func (u *UI) RevealWidget(w Widget) { u.reveal(w) }

func (u *UI) reveal(w Widget) (estimated bool) {
	for p := w.Base().Parent; p != nil; p = p.Base().Parent {
		st, ok := p.(ScrollTarget)
		if !ok || !st.Scrollable() {
			continue
		}
		v := p.Base().Bounds
		b := boundsIn(w, p)
		var dy float32
		if b.Y < v.Y {
			dy = b.Y - v.Y - 8
		} else if b.Y+b.H > v.Y+v.H {
			dy = b.Y + b.H - (v.Y + v.H) + 8
		}
		if dy == 0 {
			continue
		}
		st.ScrollBy(dy)
		if sv, ok := p.(*ScrollView); ok && sv.estimated {
			estimated = true
		}
	}
	return estimated
}

func (u *UI) WindowDragAt(x, y float32) bool {
	if u.Root == nil || u.Overlay != nil {
		return false
	}
	if u.bar() != nil && y < MenubarH() {
		return false
	}
	if d := u.dialog(); d != nil && Contains(d.cardRect(), x, y) || u.Root.HitTest(x, y) != nil {
		return false
	}
	return dragMarkAt(u.Root, x, y)
}

func dragMarkAt(w Widget, x, y float32) bool {
	b := w.Base()
	if b.Clips && !Contains(b.Bounds, x, y) {
		return false
	}
	if b.WindowDrag && Contains(b.Bounds, x, y) {
		return true
	}
	kx, ky := intoContent(w, x, y)
	lo, hi := b.kidsAt(ky)
	for i := hi - 1; i >= lo; i-- {
		if kb := b.Kids[i].Base(); kb.modal || kb.misses(kx, ky) {
			continue
		}
		if dragMarkAt(b.Kids[i], kx, ky) {
			return true
		}
	}
	return false
}

func (u *UI) glassWheelAt(w Widget, x, y float32) *Glass {
	if w == nil {
		return nil
	}
	b := w.Base()
	if b.Disabled || b.Clips && !Contains(b.Bounds, x, y) {
		return nil
	}
	kx, ky := intoContent(w, x, y)
	lo, hi := b.kidsAt(ky)
	for i := hi - 1; i >= lo; i-- {
		if b.Kids[i].Base().misses(kx, ky) {
			continue
		}
		if found := u.glassWheelAt(b.Kids[i], kx, ky); found != nil {
			return found
		}
	}
	if g, ok := w.(*Glass); ok && g.OnWheelAt != nil && Contains(b.Bounds, x, y) {
		return g
	}
	return nil
}

// trackpad inertia arrives baked into wheel events
func (u *UI) scrollTargetAt(w Widget, x, y float32) ScrollTarget {
	if w == nil {
		return nil
	}
	b := w.Base()
	if b.Clips && !Contains(b.Bounds, x, y) {
		return nil
	}
	kx, ky := intoContent(w, x, y)
	lo, hi := b.kidsAt(ky)
	for i := hi - 1; i >= lo; i-- {
		if b.Kids[i].Base().misses(kx, ky) {
			continue
		}
		if found := u.scrollTargetAt(b.Kids[i], kx, ky); found != nil {
			return found
		}
	}
	if st, ok := w.(ScrollTarget); ok && Contains(b.Bounds, x, y) {
		h, hok := w.(HScrollTarget)
		if st.Scrollable() || (hok && h.ScrollableX()) {
			return st
		}
	}
	return nil
}

func (u *UI) selectionFor(w selectionOwner) *TextSelection {
	if u.sel != nil && u.sel.Owner == w {
		return u.sel
	}
	return nil
}

func (u *UI) setSelection(w selectionOwner, start, end int) {
	if u.sel != nil {
		u.repaint(u.sel.Owner)
	}
	u.sel = &TextSelection{Owner: w, Start: start, End: end}
	u.repaint(w)
	u.wake()
}

func (u *UI) moveSelectionEnd(w selectionOwner, end int) {
	if u.sel != nil && u.sel.Owner == w && u.sel.End != end {
		u.sel.End = end
		u.repaint(w)
		u.wake()
	}
}

const edgeScrollTick = 16 * time.Millisecond

func (u *UI) selectionEdgeScroll() *ScrollView {
	if u.sel == nil || u.sel.Owner != u.active {
		return nil
	}
	for w := u.active.Base().Parent; w != nil; w = w.Base().Parent {
		sv, ok := w.(*ScrollView)
		if !ok || !sv.Scrollable() {
			continue
		}
		_, y := toLocal(sv, u.dragX, u.dragY)
		if b := sv.Bounds; y < b.Y || y > b.Y+b.H {
			return sv
		}
		return nil
	}
	return nil
}

func (u *UI) stepEdgeScroll() {
	sv := u.edgeScroll
	if sv == nil || u.active == nil {
		return
	}
	_, y := toLocal(sv, u.dragX, u.dragY)
	past := y - (sv.Bounds.Y + sv.Bounds.H)
	if y < sv.Bounds.Y {
		past = y - sv.Bounds.Y
	}
	step := min(max(abs32(past), 8), 80) / 4
	if past < 0 {
		step = -step
	}
	before := sv.ScrollY
	sv.ScrollBy(step)
	if sv.ScrollY != before {
		u.active.OnPointerDrag(toLocal(u.active, u.dragX, u.dragY))
	}
}

func (u *UI) clearSelection() {
	if u.sel != nil {
		u.repaint(u.sel.Owner)
		u.sel = nil
		u.wake()
	}
}

func (u *UI) SelectedText() string {
	if u.sel == nil {
		return ""
	}
	return u.sel.Owner.GlyphText(u.sel.Start, u.sel.End)
}

func hypot32(a, b float32) float32 {
	return float32(math.Hypot(float64(a), float64(b)))
}

func comboString(k Key) string {
	out := ""
	if k.Meta {
		out += "cmd+"
	}
	if k.Ctrl {
		out += "ctrl+"
	}
	if k.Alt {
		out += "alt+"
	}
	if k.Shift {
		out += "shift+"
	}
	name := strings.ToLower(k.Name)
	if name == " " {
		name = "space"
	}
	return out + name
}
