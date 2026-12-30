//go:build js

package text

import (
	"bytes"
	"sync/atomic"

	"github.com/nullentropy/caution/internal/terminal/gfx"

	"github.com/go-text/typesetting/font"
)

var (
	emojiReady atomic.Pointer[font.Face]
	emojiWant  atomic.Pointer[func()]
	emojiAsked atomic.Bool
)

// until the font arrives emoji resolve to the fallback chain and draw as .notdef boxes
func emojiFace() *font.Face {
	if f := emojiReady.Load(); f != nil {
		return f
	}
	if fn := emojiWant.Load(); fn != nil && emojiAsked.CompareAndSwap(false, true) {
		(*fn)()
	}
	return goFace(gfx.Font{})
}

func WantEmoji(fn func()) { emojiWant.Store(&fn) }

func SetEmoji(data []byte) error {
	f, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return err
	}
	emojiReady.Store(f)
	return nil
}
