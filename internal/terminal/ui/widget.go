package ui

import (
	"maps"
	"math"
	"sort"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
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
	Bleed    float32
	Blur     float32
	data     gfx.ShaderData
}

func (e *Effect) Update(frag string, uniforms map[string]float32, animate bool, bleed, blur float32) bool {
	if e.Frag == frag && e.Animate == animate && e.Bleed == bleed && e.Blur == blur && maps.Equal(e.Uniforms, uniforms) {
		return false
	}
	if len(e.Uniforms) != len(uniforms) {
		e.data.Shape++
	} else {
		for k := range uniforms {
			if _, ok := e.Uniforms[k]; !ok {
				e.data.Shape++
				break
			}
		}
	}
	e.Frag, e.Uniforms, e.Animate, e.Bleed, e.Blur = frag, uniforms, animate, bleed, blur
	e.data.Rev++
	return true
}

func (e *Effect) SetUniforms(u map[string]float32) bool {
	merged := maps.Clone(e.Uniforms)
	if merged == nil {
		merged = make(map[string]float32, len(u))
	}
	maps.Copy(merged, u)
	return e.Update(e.Frag, merged, e.Animate, e.Bleed, e.Blur)
}

func (e *Effect) ref() gfx.ShaderRef {
	return gfx.ShaderRef{Frag: e.Frag, Uniforms: e.Uniforms, FPS: e.Uniforms[wire.UFPS], Data: &e.data, Rev: e.data.Rev, Bleed: e.Bleed, Blur: e.Blur}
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

	ID     int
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

	Effect   *Effect
	Backdrop float32
	OnClick  func()
	extras   *Extras

	Bounds gfx.Rect

	Clips      bool
	NoFade     bool
	WindowDrag bool
	Disabled   bool
	Hidden     bool

	hadFrame    bool
	placed      bool
	dirty       bool
	needsPaint  bool
	cacheOK     bool
	layoutDirty bool
	laidOut     bool
	wantsFocus  bool
	wantsReveal bool
	culled      bool
	visualOK    bool
	walkClean   bool
	sizeOK      bool
	sizeEst     bool
	estimated   bool
	usedEst     bool
	approx      bool
	semNoted    bool
	modal       bool
	revealTries uint8
	hfwAt       uint8
	caps        uint8

	prevX, prevY float32
	motion       *motion

	cacheOff, cacheLen     int32
	cacheBounds, cacheClip gfx.Rect
	cacheClipR             float32
	cacheDX, cacheDY       float32

	laidOutAt gfx.Rect

	visual   gfx.Rect
	visualAt gfx.Rect
	walkedAt gfx.Rect
	kidsByY  int32
	kidIdx   int32
	touchGen uint32
	estH     float32
	track    *kidTrack
	sizeUI   *UI
	sizeEp   int
	size     Size
	hfw      [2]hfwEntry

	semID int
}

type Extras struct {
	FadeIn  time.Duration
	SlideIn time.Duration

	Tip             string
	MouseCursor     string
	SoundToken      string
	ContextItems    []ContextItem
	OnContextPick   func(id int)
	PopMenuItems    []ContextItem
	OnPopMenuPick   func(id int)
	SelectionItems  []ContextItem
	OnSelectionPick func(id, start, end int)
}

var noExtras Extras

func (b *Core) rare() *Extras {
	if b.extras == nil {
		return &noExtras
	}
	return b.extras
}

func (b *Core) Extra() *Extras {
	if b.extras == nil {
		b.extras = &Extras{}
	}
	return b.extras
}

type motion struct {
	fadeFor, slideFor    time.Duration
	fadeR, slideR, animR float32
	animDx, animDy       float32
	baseX, baseY         float32
	fadeOut, slideOut    bool
	shifted              bool
}

var atRest motion

func (b *Core) still() *motion {
	if b.motion == nil {
		return &atRest
	}
	return b.motion
}

func (b *Core) move() *motion {
	if b.motion == nil {
		b.motion = &motion{}
	}
	return b.motion
}

func (b *Core) NotePlaced() { b.placed = true }

func (b *Core) moving() bool {
	m := b.motion
	return m != nil && (m.animR > 0 || m.fadeR > 0 || m.slideR > 0)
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
		if b.self.Focusable() && !Blocked(b.self) {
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

func (b *Core) Bind(self Widget) { b.self = self }

func (b *Core) SetDisabled(on bool) {
	if b.Disabled == on {
		return
	}
	b.Disabled = on
	b.InvalidateWidget()
	if u := b.UI; on && u != nil {
		if within(u.focused, b.self) {
			u.setFocus(nil, false)
		}
		if within(u.active, b.self) {
			u.active = nil
		}
		if within(u.buttonDown, b.self) {
			u.buttonDown = nil
		}
		if h := u.hovered; within(h, b.self) {
			u.hovered = nil
			h.OnHoverChange(false)
		}
	}
}

func Blocked(w Widget) bool {
	for ; w != nil; w = w.Base().Parent {
		if w.Base().Disabled {
			return true
		}
	}
	return false
}

func (b *Core) sound(token string) {
	if b.UI == nil {
		return
	}
	switch b.rare().SoundToken {
	case "none":
		return
	case "":
	default:
		token = b.rare().SoundToken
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

const (
	capKnown uint8 = 1 << iota
	capFills
	capDialog
	capStack
	capEstimator
	capVolatile
)

func capsOf(c Widget, b *Core) uint8 {
	if b.caps != 0 {
		return b.caps
	}
	k := capKnown
	switch c.(type) {
	case *ScrollView, *TableView, *ShaderPane:
		k |= capFills
	case *Dialog:
		k |= capDialog
	case *Stack:
		k |= capStack
	}
	if _, ok := c.(estimator); ok {
		k |= capEstimator
	}
	if _, ok := c.(volatileSize); ok {
		k |= capVolatile
	}
	b.caps = k
	return k
}

func (b *Core) sizeKeyed(u *UI) bool {
	ep := u.measureEpoch
	if b.sizeUI == u && b.sizeEp == ep {
		return true
	}
	b.sizeUI, b.sizeEp, b.sizeOK, b.hfw = u, ep, false, [2]hfwEntry{}
	return false
}

func measuring(b *Core, caps uint8) (u *UI, mark int) {
	u = b.UI
	if u == nil {
		return nil, 0
	}
	if caps&capVolatile != 0 {
		u.volatile++
		return nil, 0
	}
	return u, u.volatile
}

func estimating(c Widget, b *Core, caps uint8) (estimator, bool) {
	if caps&capEstimator == 0 || !b.UI.offWindow(b) {
		return nil, false
	}
	e := c.(estimator)
	return e, e.canEstimate()
}

func (b *Core) exact(u *UI) {
	if b.estimated {
		b.estimated = false
		u.corrections++
	}
}

func sizeOf(c Widget, cb *Core) Size {
	if cb.Width != nil && cb.Height != nil {
		return Size{*cb.Width, *cb.Height}
	}
	u := cb.UI
	if u != nil && cb.sizeKeyed(u) && cb.sizeOK && (!cb.sizeEst || u.offWindow(cb)) {
		u.estimates += boolInt(cb.sizeEst)
		cb.usedEst = cb.usedEst || cb.sizeEst
		return cb.size
	}
	var s Size
	caps := capsOf(c, cb)
	e, est := estimating(c, cb, caps)
	mu, mark := measuring(cb, caps)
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
		if caps&capEstimator != 0 && u != nil {
			cb.exact(u)
		}
	}
	if cb.Width != nil {
		s.W = *cb.Width
	}
	if cb.Height != nil {
		s.H = *cb.Height
	}
	if u != nil && u.estimates != est0 {
		cb.usedEst = true
	}
	if mu != nil && mu.volatile == mark && cb.sizeKeyed(mu) {
		cb.size, cb.sizeOK, cb.sizeEst = s, true, mu.estimates != est0
	}
	return s
}

func heightFor(c Widget, cb *Core, w float32) (float32, bool) {
	u := cb.UI
	if u != nil && cb.sizeKeyed(u) {
		for _, e := range cb.hfw {
			if e.in && e.w == w && (!e.est || u.offWindow(cb)) {
				u.estimates += boolInt(e.est)
				cb.usedEst = cb.usedEst || e.est
				return e.h, e.ok
			}
		}
	}
	caps := capsOf(c, cb)
	e, est := estimating(c, cb, caps)
	mu, mark := measuring(cb, caps)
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
		if caps&capEstimator != 0 && u != nil {
			cb.exact(u)
		}
	}
	if u != nil && u.estimates != est0 {
		cb.usedEst = true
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

func (b *Core) due(u *UI) bool { return b.approx && u.win != nil && !u.offWindow(b) }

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
		cb.Bounds = placeIn(c, cb, p)
		layoutSubtree(c, cb)
	}
}

func placeIn(c Widget, cb *Core, p gfx.Rect) gfx.Rect {
	var w, h, x, y float32
	if a := cb.Anchors; a != nil && a.Left != nil && a.Right != nil {
		x = p.X + *a.Left
		w = max(0, p.W-*a.Left-*a.Right)
		switch {
		case a.Top != nil && a.Bottom != nil:
			y = p.Y + *a.Top
			h = max(0, p.H-*a.Top-*a.Bottom)
			if cb.estimated {
				sizeOf(c, cb)
			}
		default:
			h = heightOr(c, cb, w)
			switch {
			case a.Top != nil:
				y = p.Y + *a.Top
				h = fitIn(h, p.H-*a.Top, cb.Height)
			case a.Bottom != nil:
				h = max(0, min(h, p.H-*a.Bottom))
				y = p.Y + p.H - *a.Bottom - h
			case a.CenterY != nil:
				y = p.Y + (p.H-h)/2 + *a.CenterY
			default:
				y = p.Y
			}
		}
	} else if a != nil {
		sz := sizeOf(c, cb)
		w, h = sz.W, sz.H
		switch {
		case a.Left != nil:
			x = p.X + *a.Left
			w = fitIn(w, p.W-*a.Left, cb.Width)
		case a.Right != nil:
			w = max(0, min(w, p.W-*a.Right))
			x = p.X + p.W - *a.Right - w
		case a.CenterX != nil:
			x = p.X + (p.W-w)/2 + *a.CenterX
		default:
			x = p.X
		}
		if cb.Height == nil {
			if hh, ok := heightFor(c, cb, w); ok {
				h = hh
			}
		}
		switch {
		case a.Top != nil && a.Bottom != nil:
			y = p.Y + *a.Top
			h = max(0, p.H-*a.Top-*a.Bottom)
		case a.Top != nil:
			y = p.Y + *a.Top
			h = fitIn(h, p.H-*a.Top, cb.Height)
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
		sz := sizeOf(c, cb)
		x, y, w, h = p.X, p.Y, sz.W, sz.H
	}
	return gfx.R(x, y, w, h)
}

func fitIn(size, room float32, fixed *float32) float32 {
	if fixed != nil {
		return size
	}
	return max(0, min(size, room))
}

func (b *Core) PaintSelf(_ *gfx.DisplayList)    {}
func (b *Core) PaintOverlay(_ *gfx.DisplayList) {}

func (b *Core) PaintTree(dl *gfx.DisplayList, oldBase int) {
	dx, dy := dl.Offset()
	if u := b.UI; u != nil && u.reuse != nil && oldBase >= 0 && !b.needsPaint &&
		b.cacheClip == dl.Clip() && b.cacheClipR == dl.ClipRadius() && b.cacheDX == dx && b.cacheDY == dy &&
		oldBase+int(b.cacheLen) <= len(u.reuse.Cmds) {
		dl.AppendFrom(u.reuse, oldBase, oldBase+int(b.cacheLen))
		u.reused += int(b.cacheLen)
		return
	}
	b.needsPaint = false
	start := len(dl.Cmds)
	b.cacheBounds, b.cacheClip, b.cacheClipR = b.Bounds, dl.Clip(), dl.ClipRadius()
	b.cacheDX, b.cacheDY = dx, dy
	if b.FadedOut() || b.SlidOut() {
		return
	}
	fade := b.still()
	fading := fade.fadeR > 0
	if b.Backdrop > 0 {
		b.paintBackdrop(dl, fade)
	}
	if fading {
		dl.BeginLayer(gfx.Inflate(b.Bounds, 24))
	}
	fx := b.Effect
	if fx != nil && fx.Frag != "" {
		dl.BeginLayer(gfx.Inflate(b.Bounds, fx.Bleed))
	}
	if b.Disabled {
		dl.BeginLayer(gfx.Inflate(b.Bounds, 4))
	}
	if u := b.UI; u != nil {
		u.selfWas, u.selfAt = -1, start
		if u.reuse != nil {
			u.selfWas = oldBase
		}
		b.self.PaintSelf(dl)
		u.selfWas = -1
	} else {
		b.self.PaintSelf(dl)
	}
	b.paintClickRing(dl)
	if b.Clips {
		var rad float32
		if rc, ok := b.self.(interface{ clipRadius() float32 }); ok {
			rad = rc.clipRadius()
		}
		dl.PushRoundClip(b.Bounds, rad)
	}
	shifter, shifts := b.self.(contentShifter)
	if shifts {
		dl.PushOffset(shifter.contentOffset())
	}
	kids := b.Kids
	lo, hi := 0, len(kids)
	if t := b.track; t != nil {
		if t.painted && b.kidsByY != 0 && int(b.kidsByY) == len(kids) {
			lo, hi = b.kidsIn(dl.Clip())
		}
		t.painted = true
		t.window(b, lo, hi)
	}
	for _, c := range kids[lo:hi] {
		cb := c.Base()
		if cb.modal {
			continue
		}
		at := len(dl.Cmds)
		if cb.offscreen(b.Clips, dl.Clip()) {
			if !cb.culled {
				leaveWindow(c)
			}
			cb.cacheBounds, cb.cacheClip, cb.cacheClipR, cb.culled = cb.Bounds, dl.Clip(), dl.ClipRadius(), true
			cb.cacheDX, cb.cacheDY = dl.Offset()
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
	if shifts {
		dl.PopOffset()
	}
	b.self.PaintOverlay(dl)
	if b.Clips {
		dl.PopClip()
	}
	if b.Disabled {
		dl.EndLayer(fadeFrag, disabledFade, false)
	}
	if fx != nil && fx.Frag != "" {
		dl.EndLayerShader(fx.ref(), fx.Animate)
	}
	if fading {
		t := 1 - fade.fadeR
		if fade.fadeOut {
			t = fade.fadeR
		}
		dl.EndLayer(fadeFrag, map[string]float32{"u_fade": easeOut(t)}, false)
	}
}

func (b *Core) paintBackdrop(dl *gfx.DisplayList, fade *motion) {
	var radii gfx.Corners
	if rc, ok := b.self.(interface{ radii() gfx.Corners }); ok {
		radii = rc.radii()
	}
	alpha := float32(1)
	if fade.fadeR > 0 {
		alpha = easeOut(1 - fade.fadeR)
		if fade.fadeOut {
			alpha = easeOut(fade.fadeR)
		}
	}
	dl.Backdrop(b.Bounds, radii, b.Backdrop, alpha)
}

const cullMargin = 64

type hasVisualBounds interface{ visualBounds() gfx.Rect }

func (b *Core) noteVisualBounds() {
	e := gfx.Inflate(b.Bounds, cullMargin)
	if fx := b.Effect; fx != nil && fx.Frag != "" && fx.Bleed > cullMargin {
		e = gfx.Inflate(b.Bounds, fx.Bleed)
	}
	if p, ok := b.self.(hasVisualBounds); ok {
		e = gfx.Union(e, p.visualBounds())
	}
	t := b.track
	if _, shifts := b.self.(contentShifter); !b.Clips && !shifts {
		if t != nil && t.unionOK {
			e = gfx.Union(e, t.union)
		} else {
			for _, c := range b.Kids {
				cb := c.Base()
				if cb.modal {
					continue
				}
				if !cb.visualOK {
					b.visualOK = false
					return
				}
				e = gfx.Union(e, cb.visual)
			}
			if t != nil {
				t.union, t.unionOK = e, true
			}
		}
	}
	b.visual, b.visualAt, b.visualOK = e, b.Bounds, true
	if t == nil || t.reindex {
		b.indexKids()
		if t != nil {
			t.reindex = b.kidsByY == 0
		}
	}
}

func (b *Core) indexKids() {
	b.kidsByY = 0
	if len(b.Kids) < 32 {
		return
	}
	var top, bot float32
	for i, c := range b.Kids {
		cb := c.Base()
		if !cb.visualOK || cb.visualAt != cb.Bounds {
			return
		}
		t, e := cb.visual.Y, cb.visual.Y+cb.visual.H
		if i > 0 && (t < top || e < bot) {
			return
		}
		top, bot = t, e
	}
	b.kidsByY = int32(len(b.Kids))
}

func (b *Core) kidsAt(y float32) (int, int) {
	n := len(b.Kids)
	if b.kidsByY == 0 || int(b.kidsByY) != n || b.Bounds != b.walkedAt {
		return 0, n
	}
	if !b.walkClean {
		t := b.track
		if t == nil || !t.walked {
			return 0, n
		}
		for _, c := range t.touched {
			if cb := c.Base(); cb.Bounds != cb.visualAt {
				return 0, n
			}
		}
	}
	lo := sort.Search(n, func(i int) bool {
		v := b.Kids[i].Base().visual
		return v.Y+v.H >= y
	})
	hi := sort.Search(n, func(i int) bool {
		return b.Kids[i].Base().visual.Y > y
	})
	return lo, hi
}

func (b *Core) offscreen(parentClips bool, view gfx.Rect) bool {
	if b.visualOK && b.visualAt == b.Bounds {
		return !gfx.Overlaps(b.visual, view)
	}
	return parentClips && !gfx.Overlaps(gfx.Inflate(b.Bounds, cullMargin), view)
}

var disabledFade = map[string]float32{"u_fade": 0.45}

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
	return &Semantic{Role: RoleButton, Label: b.rare().Tip}
}

func (b *Core) Cursor() string { return "" }

func (b *Core) paintClickRing(dl *gfx.DisplayList) {
	if b.OnClick != nil && b.UI != nil && b.UI.ShowFocusRing(b.self) {
		PaintFocusRing(dl, b.Bounds, 0)
	}
}

type windowLeaver interface{ leaveWindow() }

func leaveWindow(w Widget) {
	if l, ok := w.(windowLeaver); ok {
		l.leaveWindow()
	}
	for _, c := range w.Base().Kids {
		leaveWindow(c)
	}
}

func (b *Core) HitTest(x, y float32) Widget {
	if b.still().slideOut {
		return nil
	}
	inside := Contains(b.Bounds, x, y)
	if b.Clips && !inside {
		return nil
	}
	if hit := hitKids(b, x, y); hit != nil {
		return hit
	}
	if inside && (b.self.Interactive() || b.OnClick != nil || b.extras != nil && (b.extras.Tip != "" || len(b.extras.ContextItems) > 0 || len(b.extras.PopMenuItems) > 0 || len(b.extras.SelectionItems) > 0)) {
		return b.self
	}
	return nil
}

func (b *Core) misses(x, y float32) bool {
	return b.visualOK && b.visualAt == b.Bounds && !Contains(b.visual, x, y)
}

func hitKids(b *Core, x, y float32) Widget {
	kids := b.Kids
	lo, hi := b.kidsAt(y)
	for i := hi - 1; i >= lo; i-- {
		if kb := kids[i].Base(); kb.modal || kb.misses(x, y) {
			continue
		}
		if hit := kids[i].HitTest(x, y); hit != nil {
			return hit
		}
	}
	return nil
}

func (b *Core) selfNeedsPaint() bool {
	return b.dirty || !b.cacheOK || b.Bounds != b.cacheBounds || b.moving()
}

func (b *Core) StartFadeOut(d time.Duration) {
	m := b.move()
	if m.fadeOut {
		return
	}
	m.fadeOut, m.fadeFor, m.fadeR = true, d, 1
	b.InvalidateWidget()
}

func (b *Core) FadedOut() bool {
	m := b.motion
	return m != nil && m.fadeOut && m.fadeR == 0
}

func (b *Core) StartSlideOut(d time.Duration) {
	m := b.move()
	if m.slideOut {
		return
	}
	m.slideOut, m.slideFor, m.slideR = true, d, 1
	b.InvalidateWidget()
}

func (b *Core) SlidOut() bool {
	m := b.motion
	return m != nil && m.slideOut && m.slideR == 0
}

func (b *Core) slideDy() float32 {
	m := b.motion
	if m == nil || m.slideR <= 0 {
		return 0
	}
	t := 1 - m.slideR
	if m.slideOut {
		return b.Bounds.H * t * t
	}
	return b.Bounds.H * (1 - easeOut(t))
}

func (b *Core) InvalidateWidget() {
	b.markDirty()
	if b.UI != nil {
		b.UI.changed()
	}
}

func (b *Core) Repaint() {
	b.markRepaint()
	if b.UI != nil {
		b.UI.wake()
	}
}

func (b *Core) markRepaint() {
	b.dirty = true
	b.unwalk()
}

func (b *Core) markDirty() {
	b.dirty = true
	b.InvalidateLayout()
}

func (b *Core) InvalidateLayout() {
	if t := b.track; t != nil {
		t.forget()
	}
	for w := b; ; w = w.Parent.Base() {
		w.sizeUI, w.walkClean = nil, false
		w.touch()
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

func layoutSubtree(c Widget, b *Core) {
	u := b.UI
	caps := capsOf(c, b)
	if caps&capDialog != 0 {
		c.(*Dialog).cover()
	}
	if u != nil && u.win != nil && b.estimated && b.Bounds.Y < u.win.cy1 && b.Bounds.Y+b.Bounds.H > u.win.cy0 {
		u.inView = true
	}
	if b.Bounds != b.walkedAt {
		b.unwalk()
	}
	var est int
	if u != nil {
		if !u.layoutAll && b.laidOut && !b.layoutDirty && b.laidOutAt == b.Bounds && !b.due(u) {
			u.estimates += boolInt(b.approx)
			b.usedEst = false
			return
		}
		est = u.estimates
	}
	c.LayoutChildren()
	b.laidOut, b.laidOutAt, b.layoutDirty = true, b.Bounds, false
	b.approx, b.usedEst = u != nil && (b.usedEst || u.estimates != est), false
	if caps&capStack != 0 {
		return
	}
	for _, k := range b.Kids {
		if kb := k.Base(); kb.Bounds != kb.walkedAt {
			kb.unwalk()
		}
	}
}

func (b *Core) unwalk() {
	for w := b; w != nil; {
		w.walkClean = false
		w.touch()
		if w.Parent == nil {
			break
		}
		w = w.Parent.Base()
	}
}

func f32p(v float32) *float32  { return &v }
func ceil32(v float32) float32 { return float32(math.Ceil(float64(v))) }

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
