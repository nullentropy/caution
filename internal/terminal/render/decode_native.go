//go:build !js

package render

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/nullentropy/caution/wire"
)

func (s *ImageStore) fetchAndDecode(src string) (decodedImage, error) {
	var raw []byte
	var err error
	if strings.HasPrefix(src, "data:") {
		raw, err = wire.DataURI(src)
	} else if s.Fetch != nil {
		raw, err = s.Fetch(src)
	} else {
		err = errors.New("no fetcher configured")
	}
	if err != nil {
		return decodedImage{}, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return decodedImage{}, err
	}
	if err := checkImageSize(cfg.Width, cfg.Height); err != nil {
		return decodedImage{}, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return decodedImage{}, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if rgba, ok := img.(*image.RGBA); ok && rgba.Stride == w*4 && len(rgba.Pix) == w*h*4 {
		return decodedImage{pix: rgba.Pix, w: w, h: h}, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return decodedImage{pix: dst.Pix, w: w, h: h}, nil
}
