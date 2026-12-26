package caution

import (
	"errors"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cfNumberSInt32   = 3
	cfStringUTF8     = 0x08000100
	ctMonoSpaceTrait = 1 << 10
)

type coreText struct {
	availableFonts  func(options uintptr) uintptr
	descriptors     func(collection uintptr) uintptr
	attribute       func(desc, name uintptr) uintptr
	count           func(array uintptr) int
	at              func(array uintptr, i int) uintptr
	lookup          func(dict, key uintptr) uintptr
	number          func(num uintptr, typ int, out unsafe.Pointer) bool
	length          func(str uintptr) int
	maxSize         func(length int, encoding uint32) int
	cString         func(str uintptr, buf unsafe.Pointer, size int, encoding uint32) bool
	fileSystemPath  func(url uintptr, resolve bool, buf unsafe.Pointer, size int) bool
	release         func(obj uintptr)
	family, url     uintptr
	traits, symbols uintptr
}

var coreTextOnce = sync.OnceValues(openCoreText)

func openCoreText() (*coreText, error) {
	ctLib, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	c := &coreText{}
	purego.RegisterLibFunc(&c.availableFonts, ctLib, "CTFontCollectionCreateFromAvailableFonts")
	purego.RegisterLibFunc(&c.descriptors, ctLib, "CTFontCollectionCreateMatchingFontDescriptors")
	purego.RegisterLibFunc(&c.attribute, ctLib, "CTFontDescriptorCopyAttribute")
	purego.RegisterLibFunc(&c.count, cfLib, "CFArrayGetCount")
	purego.RegisterLibFunc(&c.at, cfLib, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&c.lookup, cfLib, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&c.number, cfLib, "CFNumberGetValue")
	purego.RegisterLibFunc(&c.length, cfLib, "CFStringGetLength")
	purego.RegisterLibFunc(&c.maxSize, cfLib, "CFStringGetMaximumSizeForEncoding")
	purego.RegisterLibFunc(&c.cString, cfLib, "CFStringGetCString")
	purego.RegisterLibFunc(&c.fileSystemPath, cfLib, "CFURLGetFileSystemRepresentation")
	purego.RegisterLibFunc(&c.release, cfLib, "CFRelease")
	for _, g := range []struct {
		dst  *uintptr
		name string
	}{
		{&c.family, "kCTFontFamilyNameAttribute"},
		{&c.url, "kCTFontURLAttribute"},
		{&c.traits, "kCTFontTraitsAttribute"},
		{&c.symbols, "kCTFontSymbolicTrait"},
	} {
		addr, err := purego.Dlsym(ctLib, g.name)
		if err != nil {
			return nil, err
		}
		*g.dst = **(**uintptr)(unsafe.Pointer(&addr))
	}
	return c, nil
}

func (c *coreText) str(s uintptr) string {
	if s == 0 {
		return ""
	}
	buf := make([]byte, c.maxSize(c.length(s), cfStringUTF8)+1)
	if !c.cString(s, unsafe.Pointer(&buf[0]), len(buf), cfStringUTF8) {
		return ""
	}
	return cstr(buf)
}

func (c *coreText) path(url uintptr) string {
	if url == 0 {
		return ""
	}
	buf := make([]byte, 4096)
	if !c.fileSystemPath(url, true, unsafe.Pointer(&buf[0]), len(buf)) {
		return ""
	}
	return cstr(buf)
}

func cstr(buf []byte) string {
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func installedFaces() ([]installedFace, error) {
	c, err := coreTextOnce()
	if err != nil {
		return nil, err
	}
	all := c.availableFonts(0)
	if all == 0 {
		return nil, errors.New("caution: CoreText listed no fonts")
	}
	defer c.release(all)
	list := c.descriptors(all)
	if list == 0 {
		return nil, nil
	}
	defer c.release(list)
	n := c.count(list)
	out := make([]installedFace, 0, n)
	for i := range n {
		d := c.at(list, i)
		family, url, traits := c.attribute(d, c.family), c.attribute(d, c.url), c.attribute(d, c.traits)
		f := installedFace{family: c.str(family), path: c.path(url)}
		if traits != 0 {
			if num := c.lookup(traits, c.symbols); num != 0 {
				var sym uint32
				c.number(num, cfNumberSInt32, unsafe.Pointer(&sym))
				f.mono = sym&ctMonoSpaceTrait != 0
			}
		}
		for _, obj := range []uintptr{family, url, traits} {
			if obj != 0 {
				c.release(obj)
			}
		}
		if f.family != "" && f.path != "" {
			out = append(out, f)
		}
	}
	return out, nil
}
