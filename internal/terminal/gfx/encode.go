package gfx

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
)

func Encode(dl *DisplayList, bg Color, buf []byte) []byte {
	e := encoder{buf: buf, strs: map[string]uint32{}}
	var flags byte
	if dl.GeomAnimation {
		flags |= 1
	}
	e.u8(flags)
	e.color(bg)

	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		switch c.Kind {
		case CmdText:
			t := dl.TextOf(c)
			e.intern(t.Text)
			e.intern(t.Font.Family)
		case CmdImage:
			e.intern(dl.ImageOf(c).Src)
		case CmdLayerEnd, CmdShaderQuad:
			sh := dl.ShaderOf(c)
			e.intern(sh.Frag)
			for k := range sh.Uniforms {
				e.intern(k)
			}
			if sh.Data != nil {
				for i := range sh.Data.Arrays {
					e.intern(sh.Data.Arrays[i].Name)
				}
			}
		}
	}
	e.u32(uint32(len(e.table)))
	for _, s := range e.table {
		e.u32(uint32(len(s)))
		e.buf = append(e.buf, s...)
	}

	e.u32(uint32(len(dl.Cmds)))
	for i := range dl.Cmds {
		c := &dl.Cmds[i]
		e.u8(byte(c.Kind))
		switch c.Kind {
		case CmdRect:
			st := dl.StrokeOf(c)
			e.rect(c.Rect)
			e.corners(c.Radii)
			e.color(c.Color)
			e.color(st.Border)
			e.f32(st.Width)
			e.bool(c.Crisp)
			e.rect(c.Clip)
			e.f32(c.ClipR)
		case CmdShadow:
			e.rect(c.Rect)
			e.corners(c.Radii)
			e.color(c.Color)
			e.f32(dl.StrokeOf(c).Blur)
			e.rect(c.Clip)
			e.f32(c.ClipR)
		case CmdBackdrop:
			e.rect(c.Rect)
			e.corners(c.Radii)
			e.color(c.Color)
			e.f32(dl.StrokeOf(c).Blur)
			e.rect(c.Clip)
			e.f32(c.ClipR)
		case CmdText:
			t := dl.TextOf(c)
			e.f32(t.X)
			e.f32(t.Y)
			e.rect(c.Rect)
			e.str(t.Text)
			e.font(t.Font)
			e.color(c.Color)
			e.rect(c.Clip)
			e.f32(c.ClipR)
		case CmdLayerBegin:
			e.rect(c.Rect)
		case CmdLayerEnd:
			sh := dl.ShaderOf(c)
			e.rect(c.Rect)
			e.str(sh.Frag)
			e.bool(c.Animated)
			e.f32(sh.FPS)
			e.uniforms(sh.Uniforms)
			e.arrays(sh.Data)
		case CmdShaderQuad:
			sh := dl.ShaderOf(c)
			e.rect(c.Rect)
			for _, v := range sh.UV {
				e.f32(v)
			}
			e.str(sh.Frag)
			e.bool(c.Animated)
			e.f32(sh.FPS)
			e.uniforms(sh.Uniforms)
			e.arrays(sh.Data)
		case CmdImage:
			im := dl.ImageOf(c)
			e.rect(c.Rect)
			e.str(im.Src)
			e.u8(fitCode(im.Fit))
			e.corners(c.Radii)
			e.rect(c.Clip)
			e.f32(c.ClipR)
		}
	}
	return e.buf
}

type encoder struct {
	buf   []byte
	strs  map[string]uint32
	table []string
}

func (e *encoder) intern(s string) {
	if _, ok := e.strs[s]; !ok {
		e.strs[s] = uint32(len(e.table))
		e.table = append(e.table, s)
	}
}

func (e *encoder) u8(v byte)    { e.buf = append(e.buf, v) }
func (e *encoder) u16(v uint16) { e.buf = binary.LittleEndian.AppendUint16(e.buf, v) }
func (e *encoder) u32(v uint32) { e.buf = binary.LittleEndian.AppendUint32(e.buf, v) }
func (e *encoder) f32(v float32) {
	e.buf = binary.LittleEndian.AppendUint32(e.buf, math.Float32bits(v))
}
func (e *encoder) bool(v bool) {
	if v {
		e.u8(1)
	} else {
		e.u8(0)
	}
}
func (e *encoder) str(s string) { e.u32(e.strs[s]) }
func (e *encoder) rect(r Rect) {
	e.f32(r.X)
	e.f32(r.Y)
	e.f32(r.W)
	e.f32(r.H)
}
func (e *encoder) corners(c Corners) {
	e.f32(c.TL)
	e.f32(c.TR)
	e.f32(c.BR)
	e.f32(c.BL)
}
func (e *encoder) color(c Color) {
	e.f32(c.R)
	e.f32(c.G)
	e.f32(c.B)
	e.f32(c.A)
}
func (e *encoder) font(f Font) {
	e.f32(f.Size)
	e.u16(uint16(f.Weight))
	var flags byte
	if f.Italic {
		flags |= 1
	}
	if f.Mono {
		flags |= 2
	}
	e.u8(flags)
	e.str(f.Family)
}

func (e *encoder) uniforms(u map[string]float32) {
	keys := make([]string, 0, len(u))
	for k := range u {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	e.u16(uint16(len(keys)))
	for _, k := range keys {
		e.str(k)
		e.f32(u[k])
	}
}

func (e *encoder) arrays(d *ShaderData) {
	if d == nil {
		e.u16(0)
		return
	}
	e.u16(uint16(len(d.Arrays)))
	for i := range d.Arrays {
		e.str(d.Arrays[i].Name)
		e.u32(uint32(len(d.Arrays[i].Values)))
		for _, v := range d.Arrays[i].Values {
			e.f32(v)
		}
	}
}

func fitCode(fit Fit) byte {
	switch fit {
	case FitCover:
		return 1
	case FitFill:
		return 2
	}
	return 0
}

func fitName(code byte) Fit {
	switch code {
	case 1:
		return FitCover
	case 2:
		return FitFill
	}
	return FitContain
}

func Decode(data []byte) (*DisplayList, Color, error) {
	d := decoder{buf: data}
	flags := d.u8()
	bg := d.color()
	n := d.u32()
	table := make([]string, n)
	for i := range table {
		l := d.u32()
		if d.err == nil && int(l) > len(d.buf)-d.pos {
			d.err = errShort
		}
		if d.err != nil {
			return nil, Color{}, d.err
		}
		table[i] = string(d.buf[d.pos : d.pos+int(l)])
		d.pos += int(l)
	}
	d.table = table
	dl := &DisplayList{GeomAnimation: flags&1 != 0}
	count := d.u32()
	for i := uint32(0); i < count && d.err == nil; i++ {
		c := Cmd{Kind: CmdKind(d.u8())}
		switch c.Kind {
		case CmdRect:
			c.Rect = d.rect()
			c.Radii = d.corners()
			c.Color = d.color()
			st := Stroke{Border: d.color(), Width: d.f32()}
			c.Crisp = d.bool()
			c.Clip = d.rect()
			c.ClipR = d.f32()
			if st.Width != 0 || st.Border != c.Color {
				dl.AddStroke(c, st)
			} else {
				dl.add(c)
			}
		case CmdShadow, CmdBackdrop:
			c.Rect = d.rect()
			c.Radii = d.corners()
			c.Color = d.color()
			st := Stroke{Blur: d.f32()}
			c.Clip = d.rect()
			c.ClipR = d.f32()
			dl.AddStroke(c, st)
		case CmdText:
			var t TextRun
			t.X = d.f32()
			t.Y = d.f32()
			c.Rect = d.rect()
			t.Text = d.str()
			t.Font = d.font()
			c.Color = d.color()
			c.Clip = d.rect()
			c.ClipR = d.f32()
			dl.AddText(c, t)
		case CmdLayerBegin:
			c.Rect = d.rect()
			dl.add(c)
		case CmdLayerEnd:
			var sh ShaderRef
			c.Rect = d.rect()
			sh.Frag = d.str()
			c.Animated = d.bool()
			sh.FPS = d.f32()
			sh.Uniforms = d.uniforms()
			sh.Data = d.arrays()
			dl.AddShader(c, sh)
		case CmdShaderQuad:
			var sh ShaderRef
			c.Rect = d.rect()
			for j := range sh.UV {
				sh.UV[j] = d.f32()
			}
			sh.Frag = d.str()
			c.Animated = d.bool()
			sh.FPS = d.f32()
			sh.Uniforms = d.uniforms()
			sh.Data = d.arrays()
			dl.AddShader(c, sh)
		case CmdImage:
			var im ImageRef
			c.Rect = d.rect()
			im.Src = d.str()
			im.Fit = fitName(d.u8())
			c.Radii = d.corners()
			c.Clip = d.rect()
			c.ClipR = d.f32()
			dl.AddImage(c, im)
		default:
			return nil, Color{}, errors.New("gfx: unknown command kind")
		}
	}
	if d.err != nil {
		return nil, Color{}, d.err
	}
	return dl, bg, nil
}

var errShort = errors.New("gfx: truncated frame")

type decoder struct {
	buf   []byte
	pos   int
	err   error
	table []string
}

func (d *decoder) need(n int) bool {
	if d.err != nil {
		return false
	}
	if d.pos+n > len(d.buf) {
		d.err = errShort
		return false
	}
	return true
}

func (d *decoder) u8() byte {
	if !d.need(1) {
		return 0
	}
	v := d.buf[d.pos]
	d.pos++
	return v
}

func (d *decoder) u16() uint16 {
	if !d.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(d.buf[d.pos:])
	d.pos += 2
	return v
}

func (d *decoder) u32() uint32 {
	if !d.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(d.buf[d.pos:])
	d.pos += 4
	return v
}

func (d *decoder) f32() float32 { return math.Float32frombits(d.u32()) }
func (d *decoder) bool() bool   { return d.u8() != 0 }

func (d *decoder) str() string {
	i := d.u32()
	if d.err == nil && int(i) >= len(d.table) {
		d.err = errors.New("gfx: string index out of range")
	}
	if d.err != nil {
		return ""
	}
	return d.table[i]
}

func (d *decoder) rect() Rect       { return Rect{d.f32(), d.f32(), d.f32(), d.f32()} }
func (d *decoder) corners() Corners { return Corners{d.f32(), d.f32(), d.f32(), d.f32()} }
func (d *decoder) color() Color     { return Color{d.f32(), d.f32(), d.f32(), d.f32()} }

func (d *decoder) font() Font {
	size := d.f32()
	weight := int(d.u16())
	flags := d.u8()
	family := d.str()
	return NewFont(size, FontOpts{Weight: weight, Italic: flags&1 != 0, Mono: flags&2 != 0, Family: family})
}

func (d *decoder) arrays() *ShaderData {
	n := d.u16()
	if n == 0 {
		return nil
	}
	out := &ShaderData{}
	for i := 0; i < int(n) && d.err == nil; i++ {
		name := d.str()
		count := int(d.u32())
		if count > (len(d.buf)-d.pos)/4 {
			d.err = errShort
			break
		}
		values := make([]float32, count)
		for j := range values {
			values[j] = d.f32()
		}
		out.SetArray(name, values)
	}
	return out
}

func (d *decoder) uniforms() map[string]float32 {
	n := d.u16()
	if n == 0 {
		return nil
	}
	out := make(map[string]float32, n)
	for i := 0; i < int(n) && d.err == nil; i++ {
		k := d.str()
		out[k] = d.f32()
	}
	return out
}
