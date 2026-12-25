//go:build js && wasm

package render

import (
	"errors"
	"syscall/js"
)

func (s *ImageStore) fetchAndDecode(src string) (decodedImage, error) {
	if _, ok := s.dev.(frameWriter); !ok {
		return decodedImage{}, errors.New("the device takes no browser images")
	}
	img := js.Global().Get("Image").New()
	img.Set("crossOrigin", "anonymous")
	done := make(chan js.Value, 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) > 0 {
			done <- a[0]
		} else {
			done <- js.Null()
		}
		return nil
	})
	failed := js.FuncOf(func(js.Value, []js.Value) any { done <- js.Undefined(); return nil })
	defer ok.Release()
	defer failed.Release()
	img.Set("onload", ok)
	img.Set("onerror", failed)
	img.Set("src", src)
	if (<-done).IsUndefined() {
		return decodedImage{}, errors.New("image failed to load")
	}
	w, h := img.Get("naturalWidth").Int(), img.Get("naturalHeight").Int()
	if w == 0 || h == 0 {
		return decodedImage{}, errors.New("image has no size")
	}
	if err := checkImageSize(w, h); err != nil {
		return decodedImage{}, err
	}
	opts := map[string]any{"premultiplyAlpha": "premultiply"}
	js.Global().Call("createImageBitmap", img, opts).Call("then", ok, failed)
	bitmap := <-done
	if !bitmap.Truthy() {
		return decodedImage{}, errors.New("image failed to decode")
	}
	return decodedImage{frame: bitmap, w: bitmap.Get("width").Int(), h: bitmap.Get("height").Int()}, nil
}
