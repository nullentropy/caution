//go:build windows && cgo

package video

/*
#cgo LDFLAGS: -lmfplat -lmfuuid -lole32 -loleaut32 -ld3d11
#include <stdlib.h>
#include "player_windows.h"
*/
import "C"

import (
	"errors"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/gpu"
)

const sendsHeaders = false

var (
	players sync.Map
	lastID  atomic.Uintptr
)

//export videoNotify
func videoNotify(id C.uintptr_t) {
	if p, ok := players.Load(uintptr(id)); ok {
		p.(*mfPlayer).notify()
	}
}

type mfPlayer struct {
	ref    *C.mf_player
	id     uintptr
	notify func()

	dev   gpu.Device
	tex   gpu.Texture
	w, h  int
	shown bool
}

func open(src string, _ map[string]string, notify func()) (player, error) {
	csrc := C.CString(src)
	defer C.free(unsafe.Pointer(csrc))
	p := &mfPlayer{id: lastID.Add(1), notify: notify}
	p.ref = C.mf_new(csrc, C.uintptr_t(p.id))
	if p.ref == nil {
		return nil, errors.New("not a playable address: " + src)
	}
	players.Store(p.id, p)
	return p, nil
}

func cbool(on bool) C.int {
	if on {
		return 1
	}
	return 0
}

func (p *mfPlayer) play()               { C.mf_play(p.ref) }
func (p *mfPlayer) pause()              { C.mf_pause(p.ref) }
func (p *mfPlayer) seek(t float64)      { C.mf_seek(p.ref, C.double(t)) }
func (p *mfPlayer) setMuted(on bool)    { C.mf_set_muted(p.ref, cbool(on)) }
func (p *mfPlayer) setVolume(v float64) { C.mf_set_volume(p.ref, C.double(v)) }
func (p *mfPlayer) setLoop(on bool)     { C.mf_set_loop(p.ref, cbool(on)) }
func (p *mfPlayer) setSize(_, _ int)    {}

func (p *mfPlayer) state() state {
	var s C.mf_status
	C.mf_state(p.ref, &s)
	return state{
		ready: s.ready != 0, duration: float64(s.duration), width: int(s.width), height: int(s.height),
		time: float64(s.time), playing: s.playing != 0, ended: s.ended != 0, fresh: s.fresh != 0,
		shown: p.shown, err: C.GoString(&s.err[0]),
	}
}

// the engine needs the renderer's device and only frame has it
func (p *mfPlayer) frame(dev gpu.Device) (gpu.Texture, int, int) {
	n, ok := dev.(gpu.Native)
	if !ok {
		return nil, 0, 0
	}
	var tex unsafe.Pointer
	var w, h C.int
	r := C.mf_frame(p.ref, n.Native(), &tex, &w, &h)
	if r&1 != 0 {
		t, err := n.WrapTexture(tex, int(w), int(h))
		if err != nil {
			n.Retire(tex)
		} else {
			if p.tex != nil {
				p.dev.DeleteTexture(p.tex)
			}
			p.dev, p.tex, p.w, p.h = dev, t, int(w), int(h)
		}
	}
	if r&4 != 0 && p.tex != nil {
		p.shown = true
	}
	if r&2 != 0 {
		p.notify()
	}
	return p.tex, p.w, p.h
}

func (p *mfPlayer) close() {
	players.Delete(p.id)
	C.mf_close(p.ref)
	if p.tex != nil {
		p.dev.DeleteTexture(p.tex)
		p.tex = nil
	}
}
