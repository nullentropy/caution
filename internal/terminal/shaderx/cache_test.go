//go:build !js

package shaderx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "shaderx")
	if err != nil {
		panic(err)
	}
	cacheDir = func() string { return dir }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var fake = &Module{SPIRV: []uint32{1}, MSL: "fake", MSLEntry: "main0", Fields: map[string]Field{}}

func TestCacheHit(t *testing.T) {
	body := "out vec4 o_color;\nvoid main() { o_color = vec4(0.25); }"
	k := Key(Fragment, body, MSL)
	if _, err := Compile(Fragment, body, MSL); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir(), k)); err != nil {
		t.Fatal(err)
	}
	plant(t, k, encode(k, MSL, fake))
	if m, _ := Compile(Fragment, body, MSL); m.MSL != "fake" {
		t.Fatalf("not served from cache:\n%s", m.MSL)
	}
}

func TestCacheMismatch(t *testing.T) {
	body := "out vec4 o_color;\nvoid main() { o_color = vec4(0.5); }"
	k := Key(Fragment, body, MSL)
	for _, b := range [][]byte{
		encode(Key(Vertex, body, MSL), MSL, fake),
		encode(k, HLSL, fake),
		encode(k, MSL, &Module{SPIRV: []uint32{1}}),
	} {
		plant(t, k, b)
		check(t, body, k)
	}
}

func TestCacheCorrupt(t *testing.T) {
	body := "out vec4 o_color;\nvoid main() { o_color = vec4(0.75); }"
	k := Key(Fragment, body, MSL)
	good := encode(k, MSL, fake)
	flipped := append([]byte(nil), good...)
	flipped[len(flipped)-3] ^= 1
	for _, b := range [][]byte{nil, good[:len(good)/2], flipped, []byte("junk")} {
		plant(t, k, b)
		check(t, body, k)
	}
}

func plant(t *testing.T, k string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cacheDir(), k), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, body, k string) {
	t.Helper()
	m, err := Compile(Fragment, body, MSL)
	if err != nil {
		t.Fatal(err)
	}
	if m.MSL == "fake" || m.MSL == "" {
		t.Fatalf("bad entry used: %q", m.MSL)
	}
	b, err := os.ReadFile(filepath.Join(cacheDir(), k))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decode(b, k, MSL); err != nil {
		t.Fatalf("entry not rewritten: %v", err)
	}
}
