package gpu

import "unsafe"

type Texture interface {
	Size() (w, h int)
}

type Pipeline interface {
	Set(name string, v ...float32)
}

const InstanceFloats = 28

const MaxTextures = 2

type Textures [MaxTextures]Texture

func SamplerName(slot int) string {
	if slot == 0 {
		return "u_tex"
	}
	return "u_tex" + string(rune('0'+slot))
}

type Filter int

const (
	Linear Filter = iota
	Nearest
)

type Format int

const (
	RGBA8 Format = iota
	R8
)

func (f Format) Bytes() int {
	if f == R8 {
		return 1
	}
	return 4
}

type Device interface {
	MaxTextureSize() int
	NewTexture(w, h int, f Filter, fm Format) (Texture, error)
	WriteTexture(t Texture, y0 int, rows []byte) error
	DeleteTexture(t Texture)

	NewPipeline(vert, frag string, instanced bool) (Pipeline, error)
	DeletePipeline(p Pipeline)

	SetTarget(t Texture, devW, devH int)
	Clear(r, g, b, a float32)
	SetScissor(r *[4]int32)
	Draw(p Pipeline, tex Textures, inst []float32, count int)
	Copy(src Texture)

	FlipY(layer bool) float32

	ReadPixels(t Texture) ([]byte, error)
	Present() bool
	Lost() bool
}

type Native interface {
	Native() unsafe.Pointer
	WrapTexture(handle unsafe.Pointer, w, h int) (Texture, error)
	Retire(obj unsafe.Pointer)
}
