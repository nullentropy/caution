package caution

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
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

func get(t *testing.T, h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHandlerFonts(t *testing.T) {
	data := []byte("wOF2 font bytes for TestHandlerFonts")
	srv := httptest.NewServer(Handler(func(s *Session) *Node {
		s.AddFontData("Body", data)
		return Panel()
	}, Options{}))
	t.Cleanup(srv.Close)
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	tc := &testClient{t: t, c: c}
	m := tc.read()
	src := m["resources"].(map[string]any)["fonts"].([]any)[0].(map[string]any)["srcs"].([]any)[0].(string)
	resp, err := http.Get(srv.URL + src)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != string(data) || resp.Header.Get("Content-Type") != "font/woff2" {
		t.Fatalf("GET %s = %q %q", src, resp.Header.Get("Content-Type"), body)
	}

	http.HandleFunc("/fonts/TestHandlerFonts.ttf", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "app") })
	d := defaultHandler(func(*Session) *Node { return nil }, Options{})
	if w := get(t, d, "/fonts/TestHandlerFonts.ttf"); w.Body.String() != "app" {
		t.Fatalf("app font route = %d %q", w.Code, w.Body.String())
	}
	if w := get(t, d, src); w.Body.String() != string(data) {
		t.Fatalf("stored font on default mux = %d", w.Code)
	}
}

func TestAssetCache(t *testing.T) {
	if bundleHash == "" {
		t.Skip("no bundle hash")
	}
	h := Handler(func(*Session) *Node { return nil }, Options{})
	for _, p := range []string{"/app.js", "/term.wasm"} {
		w := get(t, h, p+"?v="+bundleHash)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("%s versioned = %d %q", p, w.Code, w.Header().Get("Cache-Control"))
		}
		w = get(t, h, p+"?v=stale")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s stale = %d %q", p, w.Code, w.Header().Get("Cache-Control"))
		}
		w = get(t, h, p, "If-None-Match", w.Header().Get("ETag"))
		if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Fatalf("%s revalidate = %d", p, w.Code)
		}
	}
}
