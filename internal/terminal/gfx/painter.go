package gfx

import (
	"math"

	"github.com/nullentropy/caution/internal/terminal/gpu"
)

type CmdKind uint8

const (
	CmdRect CmdKind = iota
	CmdShadow
	CmdText
	CmdLayerBegin
	CmdLayerEnd
	CmdShaderQuad
	CmdImage
	CmdBackdrop
)

type Fit string

const (
	FitFill    Fit = "fill"
	FitContain Fit = "contain"
	FitCover   Fit = "cover"
)

type Cmd struct {
	Kind     CmdKind
	Crisp    bool
	Animated bool
	Ext      int32
	Rect     Rect
	Clip     Rect
	ClipR    float32
	Radii    Corners
	Color    Color
}

type TextRun struct {
	X, Y float32
	Text string
	Font Font
}

type ImageRef struct {
	Src  string
	Fit  Fit
	Live LiveSource
}

type LiveSource interface {
	Frame(dev gpu.Device) (tex gpu.Texture, w, h int)
}

type ShaderRef struct {
	Frag     string
	Uniforms map[string]float32
	UV       [4]float32
	Clock    *Clock
	FPS      float32
	Data     *ShaderData
	Rev      uint32
	Bleed    float32
	Blur     float32
}

type Stroke struct {
	Border Color
	Width  float32
	Blur   float32
}

type DisplayList struct {
	Cmds          []Cmd
	Texts         []TextRun
	Images        []ImageRef
	Shaders       []ShaderRef
	Strokes       []Stroke
	GeomAnimation bool
	Measure       func(f Font, s string) (w, ascent, descent float32)

	clips   []clipRect
	layers  []Rect
	offsets []offset
	ox, oy  float32
	src     *DisplayList
	mixed   bool
	spans   []copySpan
}

type copySpan struct {
	at, from, n int
	layers      bool
}

type offset struct{ x, y float32 }

var (
	noText   TextRun
	noImage  ImageRef
	noShader ShaderRef
)

func (dl *DisplayList) TextOf(c *Cmd) *TextRun {
	if c.Kind != CmdText || c.Ext == 0 {
		return &noText
	}
	return &dl.Texts[c.Ext-1]
}

func (dl *DisplayList) ImageOf(c *Cmd) *ImageRef {
	if c.Kind != CmdImage || c.Ext == 0 {
		return &noImage
	}
	return &dl.Images[c.Ext-1]
}

func (dl *DisplayList) ShaderOf(c *Cmd) *ShaderRef {
	if (c.Kind != CmdShaderQuad && c.Kind != CmdLayerEnd) || c.Ext == 0 {
		return &noShader
	}
	return &dl.Shaders[c.Ext-1]
}

func (dl *DisplayList) StrokeOf(c *Cmd) Stroke {
	if (c.Kind != CmdRect && c.Kind != CmdShadow && c.Kind != CmdBackdrop) || c.Ext == 0 {
		return Stroke{Border: c.Color}
	}
	return dl.Strokes[c.Ext-1]
}

func (dl *DisplayList) fresh() {
	if len(dl.Cmds) == 0 {
		dl.src, dl.mixed, dl.spans = nil, false, dl.spans[:0]
	}
	if len(dl.Cmds) == 0 && (len(dl.Texts)|len(dl.Images)|len(dl.Shaders)|len(dl.Strokes)) != 0 {
		clear(dl.Texts)
		clear(dl.Images)
		clear(dl.Shaders)
		dl.Texts, dl.Images, dl.Shaders, dl.Strokes = dl.Texts[:0], dl.Images[:0], dl.Shaders[:0], dl.Strokes[:0]
	}
}

func (dl *DisplayList) add(c Cmd) {
	dl.fresh()
	dl.Cmds = append(dl.Cmds, c)
}

func (dl *DisplayList) AddText(c Cmd, t TextRun) {
	dl.fresh()
	dl.Texts = append(dl.Texts, t)
	c.Kind, c.Ext = CmdText, int32(len(dl.Texts))
	dl.Cmds = append(dl.Cmds, c)
}

func (dl *DisplayList) AddImage(c Cmd, im ImageRef) {
	dl.fresh()
	dl.Images = append(dl.Images, im)
	c.Kind, c.Ext = CmdImage, int32(len(dl.Images))
	dl.Cmds = append(dl.Cmds, c)
}

func (dl *DisplayList) AddShader(c Cmd, sh ShaderRef) {
	dl.fresh()
	dl.Shaders = append(dl.Shaders, sh)
	c.Ext = int32(len(dl.Shaders))
	dl.Cmds = append(dl.Cmds, c)
}

func (dl *DisplayList) AddStroke(c Cmd, st Stroke) {
	dl.fresh()
	dl.Strokes = append(dl.Strokes, st)
	c.Ext = int32(len(dl.Strokes))
	dl.Cmds = append(dl.Cmds, c)
}

func (dl *DisplayList) AppendFrom(src *DisplayList, a, b int) {
	dl.fresh()
	n := len(dl.Cmds)
	dl.Cmds = append(dl.Cmds, src.Cmds[a:b]...)
	layers := false
	for i := n; i < len(dl.Cmds); i++ {
		c := &dl.Cmds[i]
		if c.Kind == CmdLayerBegin || c.Kind == CmdLayerEnd {
			layers = true
		}
		if c.Ext == 0 {
			continue
		}
		switch c.Kind {
		case CmdText:
			dl.Texts = append(dl.Texts, src.Texts[c.Ext-1])
			c.Ext = int32(len(dl.Texts))
		case CmdImage:
			dl.Images = append(dl.Images, src.Images[c.Ext-1])
			c.Ext = int32(len(dl.Images))
		case CmdShaderQuad, CmdLayerEnd:
			dl.Shaders = append(dl.Shaders, src.Shaders[c.Ext-1])
			c.Ext = int32(len(dl.Shaders))
		case CmdRect, CmdShadow, CmdBackdrop:
			dl.Strokes = append(dl.Strokes, src.Strokes[c.Ext-1])
			c.Ext = int32(len(dl.Strokes))
		}
	}
	dl.noteCopy(src, n, a, b-a, layers)
}

func (dl *DisplayList) noteCopy(src *DisplayList, at, from, n int, layers bool) {
	if dl.src == nil {
		dl.src = src
	}
	if dl.src != src {
		dl.mixed = true
	}
	if k := len(dl.spans); k > 0 {
		if l := &dl.spans[k-1]; l.at+l.n == at && l.from+l.n == from {
			l.n += n
			l.layers = l.layers || layers
			return
		}
	}
	dl.spans = append(dl.spans, copySpan{at, from, n, layers})
}

func (dl *DisplayList) copiedFrom(prev *DisplayList) []copySpan {
	if dl.src != prev || dl.mixed {
		return nil
	}
	return dl.spans
}

func (dl *DisplayList) PushOffset(dx, dy float32) {
	dl.offsets = append(dl.offsets, offset{dl.ox, dl.oy})
	dl.ox += dx
	dl.oy += dy
}

func (dl *DisplayList) PopOffset() {
	if n := len(dl.offsets); n > 0 {
		dl.ox, dl.oy = dl.offsets[n-1].x, dl.offsets[n-1].y
		dl.offsets = dl.offsets[:n-1]
	}
}

func (dl *DisplayList) Offset() (dx, dy float32) { return dl.ox, dl.oy }

func (dl *DisplayList) at(r Rect) Rect { return Rect{r.X + dl.ox, r.Y + dl.oy, r.W, r.H} }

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

func (dl *DisplayList) Clip() Rect {
	c := dl.clip()
	if c == NoClip {
		return c
	}
	return Rect{c.X - dl.ox, c.Y - dl.oy, c.W, c.H}
}

type RectOpts struct {
	Radius      Corners
	BorderWidth float32
	BorderColor *Color
}

func (dl *DisplayList) Rect(r Rect, color Color, opts RectOpts) {
	c := Cmd{Kind: CmdRect, Rect: dl.at(r), Radii: opts.Radius, Clip: dl.clip(), ClipR: dl.clipR(), Color: color}
	if opts.BorderWidth == 0 {
		dl.add(c)
		return
	}
	border := color
	if opts.BorderColor != nil {
		border = *opts.BorderColor
	}
	dl.AddStroke(c, Stroke{Border: border, Width: opts.BorderWidth})
}

func (dl *DisplayList) Fill(r Rect, color Color, radius Corners) {
	dl.Rect(r, color, RectOpts{Radius: radius})
}

// no antialiasing so rects sharing an edge tile with no seam
func (dl *DisplayList) FillCrisp(r Rect, color Color) {
	dl.add(Cmd{Kind: CmdRect, Rect: dl.at(r), Clip: dl.clip(), ClipR: dl.clipR(), Color: color, Crisp: true})
}

func (dl *DisplayList) Shadow(r Rect, color Color, blur float32, radius Corners, dx, dy float32) {
	dl.AddStroke(Cmd{
		Kind: CmdShadow, Rect: dl.at(Rect{r.X + dx, r.Y + dy, r.W, r.H}), Radii: radius,
		Clip: dl.clip(), ClipR: dl.clipR(), Color: color,
	}, Stroke{Blur: blur})
}

func (dl *DisplayList) Backdrop(r Rect, radius Corners, blur, alpha float32) {
	dl.AddStroke(Cmd{
		Kind: CmdBackdrop, Rect: dl.at(r), Radii: radius,
		Clip: dl.clip(), ClipR: dl.clipR(), Color: Color{1, 1, 1, alpha},
	}, Stroke{Blur: blur})
}

func (dl *DisplayList) Text(s string, x, y float32, f Font, color Color) {
	x, y = x+dl.ox, y+dl.oy
	var box Rect
	if dl.Measure != nil {
		w, ascent, descent := dl.Measure(f, s)
		box = Rect{x, y, w, ascent + descent}
	}
	dl.AddText(Cmd{Rect: box, Color: color, Clip: dl.clip(), ClipR: dl.clipR()}, TextRun{X: x, Y: y, Text: s, Font: f})
}

func (dl *DisplayList) Image(r Rect, src string, fit Fit, radius Corners) {
	dl.AddImage(Cmd{Rect: dl.at(r), Radii: radius, Clip: dl.clip(), ClipR: dl.clipR()}, ImageRef{Src: src, Fit: fit})
}

func (dl *DisplayList) LiveImage(r Rect, src LiveSource, fit Fit, radius Corners, animate bool) {
	dl.AddImage(Cmd{Rect: dl.at(r), Radii: radius, Clip: dl.clip(), ClipR: dl.clipR(), Animated: animate},
		ImageRef{Live: src, Fit: fit})
}

func (dl *DisplayList) PushClip(r Rect) { dl.PushRoundClip(r, 0) }

func (dl *DisplayList) PushRoundClip(r Rect, rad float32) {
	r = dl.at(r)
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
	r = dl.at(r)
	x := float32(math.Floor(float64(r.X)))
	y := float32(math.Floor(float64(r.Y)))
	snapped := Rect{
		x, y,
		float32(math.Ceil(float64(r.X+r.W))) - x,
		float32(math.Ceil(float64(r.Y+r.H))) - y,
	}
	dl.layers = append(dl.layers, snapped)
	dl.add(Cmd{Kind: CmdLayerBegin, Rect: snapped})
}

func (dl *DisplayList) EndLayer(frag string, uniforms map[string]float32, animate bool) {
	dl.EndLayerAt(frag, uniforms, animate, 0)
}

func (dl *DisplayList) EndLayerAt(frag string, uniforms map[string]float32, animate bool, fps float32) {
	dl.EndLayerShader(ShaderRef{Frag: frag, Uniforms: uniforms, FPS: fps}, animate)
}

func (dl *DisplayList) EndLayerShader(sh ShaderRef, animate bool) {
	n := len(dl.layers)
	if n == 0 {
		return
	}
	r := dl.layers[n-1]
	dl.layers = dl.layers[:n-1]
	dl.AddShader(Cmd{Kind: CmdLayerEnd, Rect: r, Animated: animate}, sh)
}

func (dl *DisplayList) ShaderQuad(r Rect, frag string, uniforms map[string]float32, animate bool) {
	dl.ClockedShaderQuad(r, frag, uniforms, animate, 0, nil)
}

func (dl *DisplayList) ClockedShaderQuad(r Rect, frag string, uniforms map[string]float32, animate bool, fps float32, clock *Clock) {
	dl.ShaderQuadOf(r, ShaderRef{Frag: frag, Uniforms: uniforms, FPS: fps, Clock: clock}, animate)
}

func (dl *DisplayList) ShaderQuadOf(r Rect, sh ShaderRef, animate bool) {
	r = dl.at(r)
	c := Intersect(dl.clip(), r)
	if c.W <= 0 || c.H <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	sh.UV = [4]float32{(c.X - r.X) / r.W, (c.Y - r.Y) / r.H, (c.X + c.W - r.X) / r.W, (c.Y + c.H - r.Y) / r.H}
	dl.AddShader(Cmd{Kind: CmdShaderQuad, Rect: c, Animated: animate}, sh)
}
