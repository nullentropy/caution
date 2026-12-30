//go:build !js

package text

import (
	_ "embed"
	"sync"

	"github.com/go-text/typesetting/font"
)

//go:embed fonts/NotoEmoji.ttf
var EmojiTTF []byte

var emojiFace = sync.OnceValue(func() *font.Face { return mustParse(EmojiTTF) })

func WantEmoji(func()) {}

func SetEmoji([]byte) error { return nil }
