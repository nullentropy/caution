//go:build !js

package shaderx

/*
#cgo CXXFLAGS: -std=c++17 -O2 -w -DENABLE_SPIRV -I${SRCDIR}/third_party/glslang -I${SRCDIR}/third_party/spirv-cross
#cgo windows CXXFLAGS: -DGLSLANG_OSINCLUDE_WIN32
// mingw links the C++ runtime as DLLs a stock Windows install lacks
#cgo windows LDFLAGS: -static
#cgo unix CXXFLAGS: -DGLSLANG_OSINCLUDE_UNIX
#include <stdlib.h>
#include "sx.h"
*/
import "C"

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/nullentropy/caution/internal/terminal/gpu"
)

type Stage int

const (
	Vertex Stage = iota
	Fragment
)

type Target int

const (
	MSL  Target = C.SX_MSL
	HLSL Target = C.SX_HLSL
)

const (
	VertexUBO   = 0
	FragmentUBO = 1
	TexBinding  = 2
)

type Field struct{ Offset, Size, Stride int }

type Module struct {
	SPIRV    []uint32
	MSL      string
	MSLEntry string
	HLSL     string
	UBOSize  int
	Fields   map[string]Field
	Textures uint32
}

// glslang keeps process-global state
var mu sync.Mutex

//go:generate go run ./prebuild

func Compile(stage Stage, body string, targets Target) (*Module, error) {
	k := Key(stage, body, targets)
	if m := prebuilt[k]; m != nil {
		return m, nil
	}
	if m := load(k, targets); m != nil {
		return m, nil
	}
	m, err := Translate(stage, body, targets)
	if err == nil {
		store(k, targets, m)
	}
	return m, err
}

func Key(stage Stage, body string, targets Target) string {
	h := sha256.New()
	h.Write([]byte{byte(stage), byte(targets)})
	io.WriteString(h, body)
	return hex.EncodeToString(h.Sum(nil))
}

// the source is compiled as GLSL 4.50, which requires an explicit binding on each texture
func Translate(stage Stage, body string, targets Target) (*Module, error) {
	for slot := range gpu.MaxTextures {
		decl := "uniform sampler2D " + gpu.SamplerName(slot) + ";"
		body = strings.Replace(body, decl, "layout(binding="+strconv.Itoa(TexBinding+slot)+") "+decl, 1)
	}
	src := "#version 450\n" + body
	ubo := VertexUBO
	if stage == Fragment {
		ubo = FragmentUBO
	}
	cs := C.CString(src)
	defer C.free(unsafe.Pointer(cs))
	var o C.sx_out
	mu.Lock()
	rc := C.sx_compile(C.int(stage), cs, C.uint(ubo), C.int(targets), C.int(gpu.MaxTextures), &o)
	mu.Unlock()
	defer C.sx_free(&o)
	if rc != 0 {
		return nil, errors.New(strings.TrimSpace(C.GoString(o.err)))
	}
	m := &Module{
		SPIRV:    append([]uint32(nil), unsafe.Slice((*uint32)(unsafe.Pointer(o.spirv)), int(o.spirv_words))...),
		UBOSize:  int(o.ubo_size),
		Fields:   make(map[string]Field, int(o.n_members)),
		Textures: uint32(o.tex_mask),
	}
	if o.msl != nil {
		m.MSL = C.GoString(o.msl)
		m.MSLEntry = C.GoString(o.msl_entry)
	}
	if o.hlsl != nil {
		m.HLSL = C.GoString(o.hlsl)
	}
	n := int(o.n_members)
	names := unsafe.Slice(o.names, n)
	offs := unsafe.Slice(o.offsets, n)
	sizes := unsafe.Slice(o.sizes, n)
	strides := unsafe.Slice(o.strides, n)
	for i := range n {
		m.Fields[C.GoString(names[i])] = Field{Offset: int(offs[i]), Size: int(sizes[i]), Stride: int(strides[i])}
	}
	return m, nil
}
