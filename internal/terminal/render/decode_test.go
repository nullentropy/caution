//go:build !js

package render

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gpu/gputest"
)

func TestDecodePixels(t *testing.T) {
	const w, h = 37, 23
	at := func(x, y int) color.NRGBA {
		return color.NRGBA{uint8(x * 6), uint8(y * 11), uint8(x*y + 3), uint8(40 + (x*5+y*7)%216)}
	}
	seeThrough, solid := image.NewNRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(image.Rect(0, 0, w, h))
	deep, gray := image.NewNRGBA64(image.Rect(0, 0, w, h)), image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := at(x, y)
			seeThrough.SetNRGBA(x, y, c)
			solid.SetRGBA(x, y, color.RGBA{c.R, c.G, c.B, 255})
			deep.SetNRGBA64(x, y, color.NRGBA64{uint16(c.R) * 257, uint16(c.G) * 201, uint16(c.B) * 99, uint16(c.A) * 257})
			gray.SetGray(x, y, color.Gray{c.G})
		}
	}
	encode := func(enc func(*bytes.Buffer) error) []byte {
		var buf bytes.Buffer
		if err := enc(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	files := map[string][]byte{
		"png with alpha": encode(func(b *bytes.Buffer) error { return png.Encode(b, seeThrough) }),
		"opaque png":     encode(func(b *bytes.Buffer) error { return png.Encode(b, solid) }),
		"16 bit png":     encode(func(b *bytes.Buffer) error { return png.Encode(b, deep) }),
		"gray png":       encode(func(b *bytes.Buffer) error { return png.Encode(b, gray) }),
		"gif":            encode(func(b *bytes.Buffer) error { return gif.Encode(b, seeThrough, nil) }),
		"jpeg":           encode(func(b *bytes.Buffer) error { return jpeg.Encode(b, solid, nil) }),
	}
	for name, raw := range files {
		s := newImageStore(gputest.New())
		s.Fetch = func(string) ([]byte, error) { return raw, nil }
		d, err := s.fetchAndDecode("/x")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pix, gw, gh := d.pix, d.w, d.h
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if gw != w || gh != h || len(pix) != w*h*4 {
			t.Fatalf("%s: decoded to %dx%d with %d bytes", name, gw, gh, len(pix))
		}
		for y := range h {
			for x := range w {
				r, g, b, a := img.At(x, y).RGBA()
				want := [4]byte{byte(r >> 8), byte(g >> 8), byte(b >> 8), byte(a >> 8)}
				if got := [4]byte(pix[(y*w+x)*4:]); got != want {
					t.Fatalf("%s: pixel (%d,%d) is %v, want the premultiplied %v", name, x, y, got, want)
				}
			}
		}
	}
}
