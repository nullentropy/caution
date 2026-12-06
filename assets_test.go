package caution

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/nullentropy/caution/cmd/bundle/srchash"
)

func TestWasmEncoding(t *testing.T) {
	r := httptest.NewRequest("GET", "/term.wasm", nil)
	r.Header.Set("Accept-Encoding", "gzip, deflate, br")
	w := httptest.NewRecorder()
	wasmHandler(w, r)
	if ce := w.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", ce)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/wasm" {
		t.Fatalf("Content-Type = %q, want application/wasm", ct)
	}
	if !bytes.Equal(w.Body.Bytes(), embeddedWasmGz) {
		t.Fatal("gzip response is not the embedded artifact verbatim")
	}

	r = httptest.NewRequest("GET", "/term.wasm", nil)
	w = httptest.NewRecorder()
	wasmHandler(w, r)
	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("identity Content-Encoding = %q, want none", ce)
	}
	raw := w.Body.Bytes()
	if len(raw) < 4 || string(raw[:4]) != "\x00asm" {
		t.Fatalf("identity body lacks the wasm magic (got % x)", raw[:min(4, len(raw))])
	}
	zr, err := gzip.NewReader(bytes.NewReader(embeddedWasmGz))
	if err != nil {
		t.Fatal(err)
	}
	want, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, want) {
		t.Fatal("identity body is not the inflation of the embedded artifact")
	}
}

func TestBundleFresh(t *testing.T) {
	b, err := os.ReadFile(srchash.File)
	if err != nil {
		t.Fatalf("%v: run go run ./cmd/bundle", err)
	}
	goVersion, sum, err := srchash.Compute(".")
	if err != nil {
		t.Fatal(err)
	}
	if want := srchash.Format(goVersion, sum); string(b) != want {
		t.Fatalf("embedded bundle is stale: %s has %q, sources hash to %q: run go run ./cmd/bundle",
			srchash.File, strings.TrimSpace(string(b)), strings.TrimSpace(want))
	}
}
