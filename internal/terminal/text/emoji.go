package text

import (
	_ "embed"
	"sync"

	"github.com/go-text/typesetting/font"
)

//go:embed fonts/NotoEmoji.ttf
var notoEmojiTTF []byte

var emojiFace = sync.OnceValue(func() *font.Face { return mustParse(notoEmojiTTF) })

const emojiFloor = 0x2000
