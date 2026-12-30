package render

import (
	"cmp"
	"fmt"
	"slices"
	"sync"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/gpu"
)

const maxImagePixels = 64 << 20

func checkImageSize(w, h int) error {
	if int64(w)*int64(h) > maxImagePixels {
		return fmt.Errorf("%dx%d is over the %d megapixel limit", w, h, maxImagePixels>>20)
	}
	return nil
}

type imgState int

const (
	imgLoading imgState = iota
	imgReady
	imgError
)

type imageEntry struct {
	state   imgState
	tex     gpu.Texture
	w, h    int
	used    uint64
	preload bool
}

const idleImageBytes = 64 << 20

type decodedImage struct {
	src   string
	pix   []byte
	frame any
	w, h  int
	err   bool
}

type frameWriter interface {
	WriteFrame(t gpu.Texture, frame any) error
}

type ImageStore struct {
	Fetch  func(src string) ([]byte, error)
	OnLoad func()

	mu      sync.Mutex
	entries map[string]*imageEntry
	done    []decodedImage
	dev     gpu.Device
	frame   uint64

	uploaded bool
}

func newImageStore(dev gpu.Device) *ImageStore {
	return &ImageStore{entries: map[string]*imageEntry{}, dev: dev}
}

// preloaded images stay until the app quits
func (s *ImageStore) Preload(src string) { s.get(src, true) }

func (s *ImageStore) Ready(src string) bool {
	e := s.get(src, false)
	s.mu.Lock()
	defer s.mu.Unlock()
	e.used = max(s.frame, 1)
	return e.state == imgReady
}

func (s *ImageStore) Sweep(live map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frame++
	type idle struct {
		src  string
		e    *imageEntry
		size int
	}
	var spare []idle
	total := 0
	for src, e := range s.entries {
		if live[src] {
			e.used = s.frame
			continue
		}
		if e.state != imgReady || e.preload {
			continue
		}
		spare = append(spare, idle{src, e, e.w * e.h * 4})
		total += e.w * e.h * 4
	}
	if total <= idleImageBytes {
		return
	}
	slices.SortFunc(spare, func(a, b idle) int { return cmp.Compare(a.e.used, b.e.used) })
	for _, x := range spare {
		if total <= idleImageBytes {
			break
		}
		s.dev.DeleteTexture(x.e.tex)
		delete(s.entries, x.src)
		total -= x.size
	}
}

func (s *ImageStore) get(src string, preload bool) *imageEntry {
	s.mu.Lock()
	if e, ok := s.entries[src]; ok {
		e.preload = e.preload || preload
		s.mu.Unlock()
		return e
	}
	e := &imageEntry{state: imgLoading, preload: preload}
	s.entries[src] = e
	s.mu.Unlock()
	go s.load(src)
	return e
}

func (s *ImageStore) load(src string) {
	d, err := s.fetchAndDecode(src)
	d.src, d.err = src, err != nil
	if err != nil {
		clog.L.Warn().Msgf("caution: image %q failed: %v", src, err)
	}
	s.mu.Lock()
	s.done = append(s.done, d)
	s.mu.Unlock()
	if s.OnLoad != nil {
		s.OnLoad()
	}
}

func (s *ImageStore) evict() {
	s.mu.Lock()
	var reload []string
	for src, e := range s.entries {
		switch {
		case e.state == imgLoading:
		case e.preload:
			e.state, e.tex = imgLoading, nil
			reload = append(reload, src)
		default:
			delete(s.entries, src)
		}
	}
	s.mu.Unlock()
	for _, src := range reload {
		go s.load(src)
	}
}

func (s *ImageStore) discardUploads() {
	s.mu.Lock()
	s.done = nil
	s.mu.Unlock()
}

// only the render thread may call this, since it creates gpu textures and sets uploaded without the lock
func (s *ImageStore) Upload() bool {
	if s.upload() {
		s.uploaded = true
		return true
	}
	return false
}

func (s *ImageStore) drainUploads() bool {
	changed := s.upload() || s.uploaded
	s.uploaded = false
	return changed
}

func (s *ImageStore) upload() bool {
	s.mu.Lock()
	done := s.done
	s.done = nil
	entries := make([]*imageEntry, len(done))
	for i, d := range done {
		entries[i] = s.entries[d.src]
	}
	s.mu.Unlock()
	for i, d := range done {
		e := entries[i]
		if e == nil {
			continue
		}
		if max := s.dev.MaxTextureSize(); d.err || d.w <= 0 || d.h <= 0 || d.w > max || d.h > max {
			e.state = imgError
			continue
		}
		tex, err := s.dev.NewTexture(d.w, d.h, gpu.Linear, gpu.RGBA8)
		if err == nil {
			if d.frame != nil {
				err = s.dev.(frameWriter).WriteFrame(tex, d.frame)
			} else {
				err = s.dev.WriteTexture(tex, 0, d.pix)
			}
			if err != nil {
				s.dev.DeleteTexture(tex)
			}
		}
		if err != nil {
			clog.L.Warn().Err(err).Str("src", d.src).Msg("caution: image upload failed")
			e.state = imgError
			continue
		}
		e.tex = tex
		e.w, e.h = d.w, d.h
		e.state = imgReady
	}
	return len(done) > 0
}

func fitImage(b gfx.Rect, iw, ih int, fit gfx.Fit) (quad gfx.Rect, u0, v0, u1, v1 float32) {
	fw, fh := float32(iw), float32(ih)
	if fit == gfx.FitContain && iw > 0 && ih > 0 {
		s := min(b.W/fw, b.H/fh)
		w, h := fw*s, fh*s
		return gfx.R(b.X+(b.W-w)/2, b.Y+(b.H-h)/2, w, h), 0, 0, 1, 1
	}
	if fit == gfx.FitCover && iw > 0 && ih > 0 {
		s := max(b.W/fw, b.H/fh)
		uw := b.W / (fw * s)
		vh := b.H / (fh * s)
		u0 = (1 - uw) / 2
		v0 = (1 - vh) / 2
		return b, u0, v0, u0 + uw, v0 + vh
	}
	return b, 0, 0, 1, 1
}
