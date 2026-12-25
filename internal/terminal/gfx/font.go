package gfx

import (
	"fmt"
	"sync"
)

type Font struct {
	Size   float32
	Weight int
	Italic bool
	Mono   bool
	Family string
	Key    string
}

type FontOpts struct {
	Weight int
	Italic bool
	Mono   bool
	Family string
}

func NewFont(size float32, opts FontOpts) Font {
	w := opts.Weight
	if w == 0 {
		w = 400
	}
	suffix := ""
	if opts.Italic {
		suffix += "i"
	}
	if opts.Mono {
		suffix += "m"
	}
	return Font{
		Size:   size,
		Weight: w,
		Italic: opts.Italic,
		Mono:   opts.Mono,
		Family: opts.Family,
		Key:    fontKey(size, w, suffix, opts.Family),
	}
}

type fontKeyOf struct {
	size   float32
	weight int
	suffix string
	family string
}

var fontKeys struct {
	sync.Mutex
	m map[fontKeyOf]string
}

func fontKey(size float32, w int, suffix, family string) string {
	if size == 0 || size != size {
		return fmt.Sprintf("%d%s:%g|%s", w, suffix, size, family)
	}
	k := fontKeyOf{size, w, suffix, family}
	fontKeys.Lock()
	defer fontKeys.Unlock()
	if s, ok := fontKeys.m[k]; ok {
		return s
	}
	if fontKeys.m == nil || len(fontKeys.m) >= 4096 {
		fontKeys.m = map[fontKeyOf]string{}
	}
	s := fmt.Sprintf("%d%s:%g|%s", w, suffix, size, family)
	fontKeys.m[k] = s
	return s
}
