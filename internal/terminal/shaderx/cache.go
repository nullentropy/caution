//go:build !js

package shaderx

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var cacheDir = sync.OnceValue(func() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "caution", "shaders", translator[:16])
})

const magic = "caution shaderx\n"

type entry struct {
	Key     string
	Targets Target
	Module  *Module
}

func encode(key string, targets Target, m *Module) []byte {
	body, _ := json.Marshal(entry{key, targets, m})
	sum := sha256.Sum256(body)
	return append([]byte(magic+hex.EncodeToString(sum[:])+"\n"), body...)
}

func decode(b []byte, key string, targets Target) (*Module, error) {
	rest, ok := bytes.CutPrefix(b, []byte(magic))
	if !ok || len(rest) < 65 || rest[64] != '\n' {
		return nil, errors.New("bad header")
	}
	sum := sha256.Sum256(rest[65:])
	if hex.EncodeToString(sum[:]) != string(rest[:64]) {
		return nil, errors.New("bad checksum")
	}
	var e entry
	if err := json.Unmarshal(rest[65:], &e); err != nil {
		return nil, err
	}
	m := e.Module
	switch {
	case e.Key != key || e.Targets != targets || m == nil:
		return nil, errors.New("key mismatch")
	case len(m.SPIRV) == 0,
		targets&MSL != 0 && (m.MSL == "" || m.MSLEntry == ""),
		targets&HLSL != 0 && m.HLSL == "":
		return nil, errors.New("incomplete")
	}
	if m.Fields == nil {
		m.Fields = map[string]Field{}
	}
	return m, nil
}

func load(key string, targets Target) *Module {
	dir := cacheDir()
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, key))
	if err != nil {
		return nil
	}
	m, err := decode(b, key, targets)
	if err != nil {
		return nil
	}
	return m
}

func store(key string, targets Target, m *Module) {
	dir := cacheDir()
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(dir, key+".*.tmp")
	if err != nil {
		return
	}
	_, werr := f.Write(encode(key, targets, m))
	if cerr := f.Close(); werr != nil || cerr != nil || os.Rename(f.Name(), filepath.Join(dir, key)) != nil {
		os.Remove(f.Name())
	}
}
