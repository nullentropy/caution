//go:build !js

package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/shaderx"
)

var mslMember = regexp.MustCompile(`^\s*(\w+) (\w+)(?:\[(\d+)\])?;$`)

func mslType(name string) (size, align int, ok bool) {
	switch name {
	case "float", "int", "uint":
		return 4, 4, true
	case "float2", "int2", "uint2":
		return 8, 8, true
	case "float3", "int3", "uint3", "float4", "int4", "uint4":
		return 16, 16, true
	case "packed_float3", "packed_int3", "packed_uint3":
		return 12, 4, true
	case "char":
		return 1, 1, true
	}
	return 0, 0, false
}

func TestUniformLayout(t *testing.T) {
	for _, b := range backends {
		if b.target != shaderx.MSL {
			continue
		}
		for _, s := range sources(b) {
			m, err := shaderx.Translate(s.stage, s.body, b.target)
			if err != nil {
				t.Fatal(err)
			}
			_, body, found := strings.Cut(m.MSL, "struct caution_uniforms\n{\n")
			if !found {
				continue
			}
			body, _, _ = strings.Cut(body, "};")
			off, maxAlign := 0, 1
			for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
				p := mslMember.FindStringSubmatch(line)
				if p == nil {
					t.Fatalf("unparsed member %q", line)
				}
				size, align, ok := mslType(p[1])
				if !ok {
					t.Fatalf("unknown msl type %q", p[1])
				}
				off = (off + align - 1) &^ (align - 1)
				if f, ok := m.Fields[p[2]]; ok && f.Offset != off {
					t.Errorf("%s at %d, msl puts it at %d", p[2], f.Offset, off)
				}
				if p[3] != "" {
					n, _ := strconv.Atoi(p[3])
					size *= n
				}
				off += size
				maxAlign = max(maxAlign, align)
			}
			msl := (off + maxAlign - 1) &^ (maxAlign - 1)
			if m.UBOSize < msl || m.UBOSize%16 != 0 {
				t.Errorf("uniform block is %d bytes, msl needs %d and a multiple of 16:\n%s", m.UBOSize, msl, body)
			}
		}
	}
}
