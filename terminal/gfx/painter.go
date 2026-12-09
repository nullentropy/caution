package gfx

import "math"

type CmdKind uint8

const (
	CmdRect CmdKind = iota
	CmdShadow
	CmdText
	CmdLayerBegin
	CmdLayerEnd
	CmdShaderQuad
	CmdImage
)

type Fit string

const (
	FitFill    Fit = "fill"
	FitContain Fit = "contain"
	FitCover   Fit = "cover"
)

type Cmd struct {
	Kind  CmdKind
	Rect  Rect
	Radii Corners
	Clip  Rect
	ClipR float32

	Animated bool
	FPS      float32

	Color       Color
	Border      Color
	BorderWidth float32
	Blur        float32
	Crisp       bool

	X, Y float32
	Text string
	Font Font

	Src string
	Fit Fit

	Frag     string
	Uniforms map[string]float32
	UV       [4]float32
	Clock    *Clock
}

type DisplayList struct {
	Cmds          []Cmd
	GeomAnimation bool
	Measure       func(f Font, s string) (w, ascent, descent float32)

	clips  []clipRect
	layers []Rect
}

type clipRect struct {
	r   Rect
	rad float32
}

func (dl *DisplayList) clip() Rect {
	if n := len(dl.clips); n > 0 {
		return dl.clips[n-1].r
	}
	return NoClip
}

func (dl *DisplayList) clipR() float32 {
	if n := len(dl.clips); n > 0 {
		return dl.clips[n-1].rad
	}
	return 0
}

func (dl *DisplayList) ClipRadius() float32 { return dl.clipR() }

func (dl *DisplayList) WantsAnimation() bool {
	if dl.GeomAnimation {
		return true
	}
	for i := range dl.Cmds {
		if dl.Cmds[i].Animated {
			return true
		}
	}
	return false
}

func (dl *DisplayList) Clip() Rect { return dl.clip() }

type RectOpts struct {
	Radius      Corners
	BorderWidth float32
	BorderColor *Color
}

func (dl *DisplayList) Rect(r Rect, color Color, opts RectOpts) {
	border := color
	if opts.BorderColor != nil {
		border = *opts.BorderColor
	}
	dl.Cmds = append(dl.Cmds, Cmd{
		Kind: CmdRect, Rect: r, Radii: opts.Radius, Clip: dl.clip(), ClipR: dl.clipR(),
		Color: color, Border: border, BorderWidth: opts.BorderWidth,
	})
}

func (dl *DisplayList) Fill(r Rect, color Color, radius Corners) {
	dl.Rect(r, color, RectOpts{Radius: radius})
}

// no antialiasing so rects sharing an edge tile with no seam
func (dl *DisplayList) FillCrisp(r Rect, color Color) {
	dl.Cmds = append(dl.Cmds, Cmd{Kind: CmdRect, Rect: r, Clip: dl.clip(), ClipR: dl.clipR(), Color: color, Border: color, Crisp: true})
}

func (dl *DisplayList) Shadow(r Rect, color Color, blur float32, radius Corners, dx, dy float32) {
	dl.Cmds = append(dl.Cmds, Cmd{
		Kind: CmdShadow, Rect: Rect{r.X + dx, r.Y + dy, r.W, r.H}, Radii: radius,
		Clip: dl.clip(), ClipR: dl.clipR(), Color: color, Blur: blur,
	})
}

func (dl *DisplayList) Text(s string, x, y float32, f Font, color Color) {
	var box Rect
	if dl.Measure != nil {
		w, ascent, descent := dl.Measure(f, s)
		box = Rect{x, y, w, ascent + descent}
	}
	dl.Cmds = append(dl.Cmds, Cmd{
		Kind: CmdText, Rect: box, X: x, Y: y, Text: s, Font: f, Color: color, Clip: dl.clip(), ClipR: dl.clipR(),
	})
}

func (dl *DisplayList) Image(r Rect, src string, fit Fit, radius Corners) {
	dl.Cmds = append(dl.Cmds, Cmd{
		Kind: CmdImage, Rect: r, Src: src, Fit: fit, Radii: radius, Clip: dl.clip(), ClipR: dl.clipR(),
	})
}

func (dl *DisplayList) PushClip(r Rect) { dl.PushRoundClip(r, 0) }

func (dl *DisplayList) PushRoundClip(r Rect, rad float32) {
	outer, outerR := dl.clip(), dl.clipR()
	inside, covers := within(r, outer), within(outer, r)
	switch {
	case inside && covers:
		rad = max(rad, outerR)
	case covers:
		rad = outerR
	case !inside:
		rad = 0
	}
	dl.clips = append(dl.clips, clipRect{Intersect(outer, r), rad})
}

func within(in, out Rect) bool {
	const eps = 0.01
	return in.X >= out.X-eps && in.Y >= out.Y-eps &&
		in.X+in.W <= out.X+out.W+eps && in.Y+in.H <= out.Y+out.H+eps
}

func (dl *DisplayList) PopClip() {
	if n := len(dl.clips); n > 0 {
		dl.clips = dl.clips[:n-1]
	}
}

func (dl *DisplayList) BeginLayer(r Rect) {
	x := float32(math.Floor(float64(r.X)))
	y := float32(math.Floor(float64(r.Y)))
	snapped := Rect{
		x, y,
		float32(math.Ceil(float64(r.X+r.W))) - x,
		float32(math.Ceil(float64(r.Y+r.H))) - y,
	}
	dl.layers = append(dl.layers, snapped)
	dl.Cmds = append(dl.Cmds, Cmd{Kind: CmdLayerBegin, Rect: snapped})
}

func (dl *DisplayList) EndLayer(frag string, uniforms map[string]float32, animate bool) {
	dl.EndLayerAt(frag, uniforms, animate, 0)
}

func (dl *DisplayList) EndLayerAt(frag string, uniforms map[string]float32, animate bool, fps float32) {
	n := len(dl.layers)
	if n == 0 {
		return
	}
	r := dl.layers[n-1]
	dl.layers = dl.layers[:n-1]
	dl.Cmds = append(dl.Cmds, Cmd{Kind: CmdLayerEnd, Rect: r, Frag: frag, Uniforms: uniforms, Animated: animate, FPS: fps})
}

func (dl *DisplayList) ShaderQuad(r Rect, frag string, uniforms map[string]float32, animate bool) {
	dl.ClockedShaderQuad(r, frag, uniforms, animate, 0, nil)
}

func (dl *DisplayList) ClockedShaderQuad(r Rect, frag string, uniforms map[string]float32, animate bool, fps float32, clock *Clock) {
	c := Intersect(dl.clip(), r)
	if c.W <= 0 || c.H <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	dl.Cmds = append(dl.Cmds, Cmd{
		Kind: CmdShaderQuad, Rect: c, Frag: frag, Uniforms: uniforms, Animated: animate, FPS: fps, Clock: clock,
		UV: [4]float32{(c.X - r.X) / r.W, (c.Y - r.Y) / r.H, (c.X + c.W - r.X) / r.W, (c.Y + c.H - r.Y) / r.H},
	})
}
