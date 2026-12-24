package ui

import (
	"time"

	"github.com/nullentropy/caution/terminal/gfx"
	"github.com/nullentropy/caution/wire"
)

type Size struct{ W, H float32 }

type Anchors struct {
	Left, Right, Top, Bottom *float32
	CenterX, CenterY         *float32
}

type DockSide = string

type SizeKind string

const (
	SizeContent SizeKind = "content"
	SizeFixed   SizeKind = "fixed"
	SizeFill    SizeKind = "fill"
)

type StackSize struct {
	Kind   SizeKind
	Px     float32
	Weight float32
}

type Effect struct {
	Frag     string
	Uniforms map[string]float32
	Animate  bool
}

type Key struct {
	Name                   string
	Meta, Ctrl, Shift, Alt bool
	Text                   string
}

func Contains(r gfx.Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

type Widget interface {
	Base() *Core
	IntrinsicSize() Size
	HeightForWidth(w float32) (h float32, ok bool)
	LayoutChildren()
	PaintSelf(dl *gfx.DisplayList)
	PaintOverlay(dl *gfx.DisplayList)
	PaintTree(dl *gfx.DisplayList, oldBase int)
	Interactive() bool
	Focusable() bool
	OnKey(k Key) bool
	OnChar(r rune) bool
	OnFocusChange(focused bool)
	Activate()
	Semantics() *Semantic
	Cursor() string
	HitTest(x, y float32) Widget
	OnPointerDown(x, y float32, detail int)
	OnPointerDrag(x, y float32)
	OnPointerUp(x, y float32)
	OnHoverChange(hovered bool)
	OnPointerHover(x, y float32)
}

type Core struct {
	self Widget

	Parent Widget
	Kids   []Widget
	UI     *UI

	Frame     *gfx.Rect
	Anchors   *Anchors
	Dock      DockSide
	StackSize StackSize
	GridSpan  int
	Width     *float32
	Height    *float32

	Clips    bool
	NoFade   bool
	FadeIn   time.Duration
	fadeFor  time.Duration
	fadeOut  bool
	SlideIn  time.Duration
	slideFor time.Duration
	slideOut bool
	slideR   float32

	prevX, prevY    float32
	hadFrame        bool
	animDx, animDy  float32
	animR           float32
	fadeR           float32
	Effect          *Effect
	WindowDrag      bool
	Tip             string
	MouseCursor     string
	SoundToken      string
	ContextItems    []ContextItem
	OnContextPick   func(id int)
	PopMenuItems    []ContextItem
	OnPopMenuPick   func(id int)
	SelectionItems  []ContextItem
	OnSelectionPick func(id, start, end int)
	OnClick         func()
	Disabled        bool

	Bounds gfx.Rect

	dirty                  bool
	needsPaint             bool
	cacheOff, cacheLen     int32
	cacheOK                bool
	cacheBounds, cacheClip gfx.Rect
	cacheClipR             float32

	layoutDirty bool
	laidOut     bool
	laidOutAt   gfx.Rect

	wantsFocus  bool
	wantsReveal bool
	revealTries uint8
	culled      bool

	visual    gfx.Rect
	visualAt  gfx.Rect
	visualOK  bool
	walkClean bool
	walkedAt  gfx.Rect
	sizeUI    *UI
	sizeEp    [2]int
	sizeOK    bool
	sizeEst   bool
	estimated bool
	estH      float32
	size      Size
	hfw       [2]hfwEntry
	hfwAt     uint8

	semID int
}

func (b *Core) RequestFocus() {
	b.wantsFocus = true
	b.InvalidateWidget()
}

func (b *Core) RequestReveal() {
	b.wantsReveal = true
	b.InvalidateWidget()
}

func (b *Core) takeRequests() {
	if b.UI == nil {
		return
	}
	retry := false
	if b.wantsFocus {
		b.wantsFocus = false
		if b.self.Focusable() {
			b.UI.FocusWidget(b.self)
		}
		retry = b.UI.reveal(b.self)
	}
	if b.wantsReveal {
		b.wantsReveal = false
		retry = b.UI.reveal(b.self) || retry
	}
	if retry && b.revealTries < 3 {
		b.revealTries++
		b.wantsReveal = true
	} else if !b.wantsReveal {
		b.revealTries = 0
	}
}

func (b *Core) Base() *Core { return b }

func (b *Core) SetDisabled(on bool) {
	if b.Disabled == on {
		return
	}
	b.Disabled = on
	b.InvalidateWidget()
	if u := b.UI; on && u != nil {
		if u.focused == b.self {
			u.setFocus(nil, false)
		}
		if u.active == b.self {
			u.active = nil
		}
		if u.hovered == b.self {
			u.hovered = nil
			b.self.OnHoverChange(false)
		}
	}
}

func (b *Core) sound(token string) {
	if b.UI == nil {
		return
	}
	switch b.SoundToken {
	case "none":
		return
	case "":
	default:
		token = b.SoundToken
	}
	b.UI.Sound(token)
}

func (b *Core) Add(c Widget) {
	c.Base().Parent = b.self
	b.Kids = append(b.Kids, c)
	b.InvalidateLayout()
}

func (b *Core) IntrinsicSize() Size {
	var s Size
	if b.Width != nil {
		s.W = *b.Width
	}
	if b.Height != nil {
		s.H = *b.Height
	}
	return s
}

func (b *Core) HeightForWidth(_ float32) (float32, bool) { return 0, false }

func (b *Core) adopt() {
	for _, c := range b.Kids {
		c.Base().UI = b.UI
	}
}

type hfwEntry struct {
	w, h        float32
	ok, in, est bool
}

type volatileSize interface{ volatileSize() }

type estimator interface {
	canEstimate() bool
	estimateSize() Size
	estimateHeight(w float32) (float32, bool)
}

func (b *Core) sizeKeyed(u *UI) bool {
	ep := [2]int{u.sizeEpoch, u.measureEpoch}
	if b.sizeUI == u && b.sizeEp == ep {
		return true
	}
	b.sizeUI, b.sizeEp, b.sizeOK, b.hfw = u, ep, false, [2]hfwEntry{}
	return false
}

func measuring(c Widget) (u *UI, mark int) {
	u = c.Base().UI
	if u == nil {
		return nil, 0
	}
	if _, ok := c.(volatileSize); ok {
		u.volatile++
		return nil, 0
	}
	return u, u.volatile
}

func estimating(c Widget) (estimator, bool) {
	cb := c.Base()
	if !cb.UI.offWindow(cb) {
		return nil, false
	}
	e, ok := c.(estimator)
	return e, ok && e.canEstimate()
}

func (b *Core) exact(u *UI) {
	if b.estimated {
		b.estimated = false
		u.corrections++
	}
}

func sizeOf(c Widget) Size {
	cb := c.Base()
	if cb.Width != nil && cb.Height != nil {
		return Size{*cb.Width, *cb.Height}
	}
	u := cb.UI
	if u != nil && cb.sizeKeyed(u) && cb.sizeOK && (!cb.sizeEst || u.offWindow(cb)) {
		u.estimates += boolInt(cb.sizeEst)
		return cb.size
	}
	var s Size
	e, est := estimating(c)
	mu, mark := measuring(c)
	var est0 int
	if u != nil {
		est0 = u.estimates
	}
	if est {
		s = e.estimateSize()
		cb.estimated = true
		u.estimates++
	} else {
		s = c.IntrinsicSize()
		if _, ok := c.(estimator); ok && u != nil {
			cb.exact(u)
		}
	}
	if cb.Width != nil {
		s.W = *cb.Width
	}
	if cb.Height != nil {
		s.H = *cb.Height
	}
	if mu != nil && mu.volatile == mark && cb.sizeKeyed(mu) {
		cb.size, cb.sizeOK, cb.sizeEst = s, true, mu.estimates != est0
	}
	return s
}

func heightFor(c Widget, w float32) (float32, bool) {
	cb := c.Base()
	u := cb.UI
	if u != nil && cb.sizeKeyed(u) {
		for _, e := range cb.hfw {
			if e.in && e.w == w && (!e.est || u.offWindow(cb)) {
				u.estimates += boolInt(e.est)
				return e.h, e.ok
			}
		}
	}
	e, est := estimating(c)
	mu, mark := measuring(c)
	var est0 int
	if u != nil {
		est0 = u.estimates
	}
	var h float32
	var ok bool
	if est {
		h, ok = e.estimateHeight(w)
		cb.estimated, cb.estH = true, h
		u.estimates++
	} else {
		h, ok = c.HeightForWidth(w)
		if _, isEst := c.(estimator); isEst && u != nil {
			cb.exact(u)
		}
	}
	if mu != nil && mu.volatile == mark && cb.sizeKeyed(mu) {
		slot := cb.hfwAt
		for i, e := range cb.hfw {
			if e.in && e.w == w {
				slot = uint8(i)
			}
		}
		cb.hfw[slot] = hfwEntry{w: w, h: h, ok: ok, in: true, est: mu.estimates != est0}
		if slot == cb.hfwAt {
			cb.hfwAt ^= 1
		}
	}
	return h, ok
}

func (b *Core) sizedByEstimate() bool { return b.estimated && b.Bounds.H == b.estH }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (b *Core) LayoutChildren() {
	b.adopt()
	b.LayoutInto(b.Bounds)
}

func (b *Core) LayoutInto(p gfx.Rect) {
	for _, c := range b.Kids {
		cb := c.Base()
		sz := sizeOf(c)
		w, h := sz.W, sz.H
		var x, y float32
		if a := cb.Anchors; a != nil {
			switch {
			case a.Left != nil && a.Right != nil:
				x = p.X + *a.Left
				w = max(0, p.W-*a.Left-*a.Right)
			case a.Left != nil:
				x = p.X + *a.Left
				w = max(0, min(w, p.W-*a.Left))
			case a.Right != nil:
				w = max(0, min(w, p.W-*a.Right))
				x = p.X + p.W - *a.Right - w
			case a.CenterX != nil:
				x = p.X + (p.W-w)/2 + *a.CenterX
			default:
				x = p.X
			}
			if cb.Height == nil {
				if hh, ok := heightFor(c, w); ok {
					h = hh
				}
			}
			switch {
			case a.Top != nil && a.Bottom != nil:
				y = p.Y + *a.Top
				h = max(0, p.H-*a.Top-*a.Bottom)
			case a.Top != nil:
				y = p.Y + *a.Top
				h = max(0, min(h, p.H-*a.Top))
			case a.Bottom != nil:
				h = max(0, min(h, p.H-*a.Bottom))
				y = p.Y + p.H - *a.Bottom - h
			case a.CenterY != nil:
				y = p.Y + (p.H-h)/2 + *a.CenterY
			default:
				y = p.Y
			}
		} else if f := cb.Frame; f != nil {
			x, y, w, h = p.X+f.X, p.Y+f.Y, f.W, f.H
		} else {
			x, y = p.X, p.Y
		}
		cb.Bounds = gfx.R(x, y, w, h)
		layoutSubtree(c)
	}
}

func (b *Core) PaintSelf(_ *gfx.DisplayList)    {}
func (b *Core) PaintOverlay(_ *gfx.DisplayList) {}

func (b *Core) PaintTree(dl *gfx.DisplayList, oldBase int) {
	if u := b.UI; u != nil && u.reuse != nil && oldBase >= 0 && !b.needsPaint &&
		b.cacheClip == dl.Clip() && b.cacheClipR == dl.ClipRadius() && oldBase+int(b.cacheLen) <= len(u.reuse.Cmds) {
		dl.Cmds = append(dl.Cmds, u.reuse.Cmds[oldBase:oldBase+int(b.cacheLen)]...)
		u.reused += int(b.cacheLen)
		return
	}
	b.needsPaint = false
	start := len(dl.Cmds)
	b.cacheBounds, b.cacheClip, b.cacheClipR = b.Bounds, dl.Clip(), dl.ClipRadius()
	if b.FadedOut() || b.SlidOut() {
		return
	}
	fading := b.fadeR > 0
	if fading {
		dl.BeginLayer(gfx.Inflate(b.Bounds, 24))
	}
	fx := b.Effect
	if fx != nil && fx.Frag != "" {
		dl.BeginLayer(b.Bounds)
	}
	if b.Disabled {
		dl.BeginLayer(gfx.Inflate(b.Bounds, 4))
	}
	b.self.PaintSelf(dl)
	b.paintClickRing(dl)
	if b.Clips {
		var rad float32
		if rc, ok := b.self.(interface{ clipRadius() float32 }); ok {
			rad = rc.clipRadius()
		}
		dl.PushRoundClip(b.Bounds, rad)
	}
	for _, c := range b.Kids {
		cb := c.Base()
		at := len(dl.Cmds)
		if cb.offscreen(b.Clips, dl.Clip()) {
			cb.cacheBounds, cb.cacheClip, cb.cacheClipR, cb.culled = cb.Bounds, dl.Clip(), dl.ClipRadius(), true
		} else {
			oldChild := -1
			if oldBase >= 0 && cb.cacheOK && !cb.culled {
				oldChild = oldBase + int(cb.cacheOff)
			}
			cb.culled = false
			c.PaintTree(dl, oldChild)
		}
		cb.cacheOff = int32(at - start)
		cb.cacheLen = int32(len(dl.Cmds) - at)
		cb.cacheOK = true
	}
	b.self.PaintOverlay(dl)
	if b.Clips {
		dl.PopClip()
	}
	if b.Disabled {
		dl.EndLayer(fadeFrag, map[string]float32{"u_fade": 0.45}, false)
	}
	if fx != nil && fx.Frag != "" {
		dl.EndLayerAt(fx.Frag, fx.Uniforms, fx.Animate, fx.Uniforms[wire.UFPS])
	}
	if fading {
		t := 1 - b.fadeR
		if b.fadeOut {
			t = b.fadeR
		}
		dl.EndLayer(fadeFrag, map[string]float32{"u_fade": easeOut(t)}, false)
	}
}

const cullMargin = 64

type hasVisualBounds interface{ visualBounds() gfx.Rect }

func (b *Core) noteVisualBounds() {
	e := gfx.Inflate(b.Bounds, cullMargin)
	if p, ok := b.self.(hasVisualBounds); ok {
		e = gfx.Union(e, p.visualBounds())
	}
	if !b.Clips {
		for _, c := range b.Kids {
			cb := c.Base()
			if !cb.visualOK {
				b.visualOK = false
				return
			}
			e = gfx.Union(e, cb.visual)
		}
	}
	b.visual, b.visualAt, b.visualOK = e, b.Bounds, true
}

func (b *Core) offscreen(parentClips bool, view gfx.Rect) bool {
	if b.visualOK && b.visualAt == b.Bounds {
		return !gfx.Overlaps(b.visual, view)
	}
	return parentClips && !gfx.Overlaps(gfx.Inflate(b.Bounds, cullMargin), view)
}

const fadeFrag = `vec4 effect(vec2 uv) { return src(uv) * u_fade; }`

func (b *Core) Interactive() bool                 { return false }
func (b *Core) Focusable() bool                   { return b.OnClick != nil }
func (b *Core) OnChar(_ rune) bool                { return false }
func (b *Core) OnFocusChange(_ bool)              {}
func (b *Core) OnPointerDown(_, _ float32, _ int) {}
func (b *Core) OnPointerDrag(_, _ float32)        {}
func (b *Core) OnPointerUp(_, _ float32)          {}
func (b *Core) OnHoverChange(_ bool)              {}
func (b *Core) OnPointerHover(_, _ float32)       {}

func (b *Core) OnKey(k Key) bool {
	if b.OnClick == nil || !isPressKey(k) || b.UI.clickFocused(b.self) {
		return false
	}
	b.self.Activate()
	return true
}

func isPressKey(k Key) bool {
	return (k.Name == " " || k.Name == "Enter") && !k.Meta && !k.Ctrl && !k.Alt
}

func (b *Core) Activate() {
	if b.OnClick != nil {
		b.OnClick()
	}
}

func (b *Core) Semantics() *Semantic {
	if b.OnClick == nil {
		return nil
	}
	return &Semantic{Role: RoleButton, Label: b.Tip}
}

func (b *Core) Cursor() string { return "" }

func (b *Core) paintClickRing(dl *gfx.DisplayList) {
	if b.OnClick != nil && b.UI != nil && b.UI.ShowFocusRing(b.self) {
		PaintFocusRing(dl, b.Bounds, 0)
	}
}

func (b *Core) HitTest(x, y float32) Widget {
	if b.slideOut {
		return nil
	}
	inside := Contains(b.Bounds, x, y)
	if b.Clips && !inside {
		return nil
	}
	for i := len(b.Kids) - 1; i >= 0; i-- {
		if hit := b.Kids[i].HitTest(x, y); hit != nil {
			return hit
		}
	}
	if inside && (b.self.Interactive() || b.OnClick != nil || b.Tip != "" || len(b.ContextItems) > 0 || len(b.PopMenuItems) > 0 || len(b.SelectionItems) > 0) {
		return b.self
	}
	return nil
}

func (b *Core) selfNeedsPaint() bool {
	return b.dirty || !b.cacheOK || b.Bounds != b.cacheBounds || b.animR > 0 || b.fadeR > 0 || b.slideR > 0
}

func (b *Core) StartFadeOut(d time.Duration) {
	if b.fadeOut {
		return
	}
	b.fadeOut, b.fadeFor, b.fadeR = true, d, 1
	b.InvalidateWidget()
}

func (b *Core) FadedOut() bool { return b.fadeOut && b.fadeR == 0 }

func (b *Core) StartSlideOut(d time.Duration) {
	if b.slideOut {
		return
	}
	b.slideOut, b.slideFor, b.slideR = true, d, 1
	b.InvalidateWidget()
}

func (b *Core) SlidOut() bool { return b.slideOut && b.slideR == 0 }

func (b *Core) slideDy() float32 {
	if b.slideR <= 0 {
		return 0
	}
	t := 1 - b.slideR
	if b.slideOut {
		return b.Bounds.H * t * t
	}
	return b.Bounds.H * (1 - easeOut(t))
}

func (b *Core) InvalidateWidget() {
	b.markDirty()
	if b.UI != nil {
		b.UI.wake()
	}
}

func (b *Core) markDirty() {
	b.dirty = true
	b.InvalidateLayout()
}

func (b *Core) InvalidateLayout() {
	for w := b; ; w = w.Parent.Base() {
		w.sizeUI, w.walkClean = nil, false
		if w.Parent == nil {
			break
		}
	}
	for w := b; w != nil && !w.layoutDirty; {
		w.layoutDirty = true
		if w.Parent == nil {
			return
		}
		w = w.Parent.Base()
	}
}

func layoutSubtree(c Widget) {
	b := c.Base()
	if u := b.UI; u != nil && u.win != nil && b.estimated && b.Bounds.Y < u.win.cy1 && b.Bounds.Y+b.Bounds.H > u.win.cy0 {
		u.inView = true
	}
	if b.Bounds != b.walkedAt {
		b.unwalk()
	}
	if u := b.UI; u != nil && !u.layoutAll &&
		b.laidOut && !b.layoutDirty && b.laidOutAt == b.Bounds {
		return
	}
	c.LayoutChildren()
	b.laidOut, b.laidOutAt, b.layoutDirty = true, b.Bounds, false
	for _, k := range b.Kids {
		if kb := k.Base(); kb.Bounds != kb.walkedAt {
			kb.unwalk()
		}
	}
}

func (b *Core) unwalk() {
	for w := b; w != nil; {
		w.walkClean = false
		if w.Parent == nil {
			break
		}
		w = w.Parent.Base()
	}
}

func f32p(v float32) *float32 { return &v }
