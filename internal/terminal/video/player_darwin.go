//go:build darwin && cgo

package video

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fmodules
#cgo LDFLAGS: -framework AVFoundation -framework CoreMedia -framework CoreVideo -framework Metal -framework QuartzCore
#include <stdlib.h>
#include "player_darwin.h"
*/
import "C"

import (
	"errors"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/gpu"
)

const sendsHeaders = true

var (
	players sync.Map
	lastID  atomic.Uintptr
)

//export videoNotify
func videoNotify(id C.uintptr_t) {
	if p, ok := players.Load(uintptr(id)); ok {
		p.(*avPlayer).notify()
	}
}

type avPlayer struct {
	ref    unsafe.Pointer
	id     uintptr
	notify func()

	dev    gpu.Device
	tex    gpu.Texture
	ct, pb unsafe.Pointer
	w, h   int
	shown  bool
}

func open(src string, headers map[string]string, notify func()) (player, error) {
	csrc := C.CString(src)
	defer C.free(unsafe.Pointer(csrc))
	n := len(headers)
	var keys, vals **C.char
	if n > 0 {
		size := C.size_t(n) * C.size_t(unsafe.Sizeof(uintptr(0)))
		keys, vals = (**C.char)(C.malloc(size)), (**C.char)(C.malloc(size))
		ks, vs := unsafe.Slice(keys, n), unsafe.Slice(vals, n)
		i := 0
		for k, v := range headers {
			ks[i], vs[i] = C.CString(k), C.CString(v)
			i++
		}
		defer func() {
			for i := range n {
				C.free(unsafe.Pointer(ks[i]))
				C.free(unsafe.Pointer(vs[i]))
			}
			C.free(unsafe.Pointer(keys))
			C.free(unsafe.Pointer(vals))
		}()
	}
	p := &avPlayer{id: lastID.Add(1), notify: notify}
	players.Store(p.id, p)
	p.ref = C.vp_open(csrc, keys, vals, C.int(n), C.uintptr_t(p.id))
	if p.ref == nil {
		players.Delete(p.id)
		return nil, errors.New("not a playable address: " + src)
	}
	return p, nil
}

func (p *avPlayer) play()               { C.vp_play(p.ref) }
func (p *avPlayer) pause()              { C.vp_pause(p.ref) }
func (p *avPlayer) seek(t float64)      { C.vp_seek(p.ref, C.double(t)) }
func (p *avPlayer) setMuted(on bool)    { C.vp_set_muted(p.ref, cbool(on)) }
func (p *avPlayer) setVolume(v float64) { C.vp_set_volume(p.ref, C.double(v)) }
func (p *avPlayer) setLoop(on bool)     { C.vp_set_loop(p.ref, cbool(on)) }
func (p *avPlayer) setSize(_, _ int)    {}

func cbool(on bool) C.int {
	if on {
		return 1
	}
	return 0
}

func (p *avPlayer) state() state {
	var s C.vp_status
	C.vp_state(p.ref, &s)
	return state{
		ready: s.ready != 0, duration: float64(s.duration), width: int(s.width), height: int(s.height),
		time: float64(s.time), playing: s.playing != 0, ended: s.ended != 0, fresh: s.fresh != 0,
		shown: p.shown, err: C.GoString(&s.err[0]),
	}
}

func (p *avPlayer) frame(dev gpu.Device) (gpu.Texture, int, int) {
	n, ok := dev.(gpu.Native)
	if !ok {
		return nil, 0, 0
	}
	var tex, ct, pb unsafe.Pointer
	var w, h C.int
	r := C.vp_frame(p.ref, n.Native(), &tex, &ct, &pb, &w, &h)
	if r&1 != 0 {
		t, err := n.WrapTexture(tex, int(w), int(h))
		if err != nil {
			n.Retire(tex)
			n.Retire(ct)
			n.Retire(pb)
		} else {
			p.drop()
			p.dev, p.tex, p.ct, p.pb, p.w, p.h, p.shown = dev, t, ct, pb, int(w), int(h), true
		}
	}
	if r&2 != 0 {
		p.notify()
	}
	return p.tex, p.w, p.h
}

func (p *avPlayer) drop() {
	if p.tex == nil {
		return
	}
	p.dev.DeleteTexture(p.tex)
	n := p.dev.(gpu.Native)
	n.Retire(p.ct)
	n.Retire(p.pb)
	p.tex = nil
}

func (p *avPlayer) close() {
	players.Delete(p.id)
	C.vp_close(p.ref)
	p.drop()
}
