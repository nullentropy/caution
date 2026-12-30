package caution

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/nullentropy/caution/cmd/bundle/srchash"
	"github.com/nullentropy/caution/internal/terminal/text"
)

func TestWasmEncoding(t *testing.T) {
	fetch := func(accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/term.wasm", nil)
		if accept != "" {
			r.Header.Set("Accept-Encoding", accept)
		}
		w := httptest.NewRecorder()
		wasmHandler(w, r)
		if ct := w.Header().Get("Content-Type"); ct != "application/wasm" {
			t.Fatalf("Content-Type = %q, want application/wasm", ct)
		}
		return w
	}
	if len(embeddedWasmBr) > 0 {
		w := fetch("gzip, deflate, br")
		if ce := w.Header().Get("Content-Encoding"); ce != "br" || !bytes.Equal(w.Body.Bytes(), embeddedWasmBr) {
			t.Fatalf("a browser that takes br got %q and %d bytes, want the embedded brotli copy", ce, w.Body.Len())
		}
	}
	for _, accept := range []string{"gzip, deflate", "br;q=0, gzip;q=0.5"} {
		w := fetch(accept)
		if ce := w.Header().Get("Content-Encoding"); ce != "gzip" || !bytes.Equal(w.Body.Bytes(), embeddedWasmGz) {
			t.Fatalf("Accept-Encoding %q got %q and %d bytes, want the embedded gzip copy", accept, ce, w.Body.Len())
		}
	}

	w := fetch("gzip;q=0")
	if ce := w.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("identity Content-Encoding = %q, want none", ce)
	}
	raw := w.Body.Bytes()
	if len(raw) < 4 || string(raw[:4]) != "\x00asm" {
		t.Fatalf("identity body lacks the wasm magic (got % x)", raw[:min(4, len(raw))])
	}
	if !bytes.Equal(raw, gunzip(t, embeddedWasmGz)) {
		t.Fatal("identity body is not the inflation of the embedded artifact")
	}
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestClientEncoding(t *testing.T) {
	r := httptest.NewRequest("GET", "/app.js", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	appHandler(w, r)
	if ce := w.Header().Get("Content-Encoding"); ce != "gzip" || !bytes.Equal(gunzip(t, w.Body.Bytes()), embeddedClient) {
		t.Fatalf("app.js for a browser that takes gzip came as %q and does not inflate to the client", ce)
	}
	w = httptest.NewRecorder()
	appHandler(w, httptest.NewRequest("GET", "/app.js", nil))
	if ce := w.Header().Get("Content-Encoding"); ce != "" || !bytes.Equal(w.Body.Bytes(), embeddedClient) {
		t.Fatalf("app.js with no Accept-Encoding came as %q", ce)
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
	srv := httptest.NewServer(Handler(func(s *Session) Node {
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
	d := defaultHandler(func(*Session) Node { return nil }, Options{})
	if w := get(t, d, "/fonts/TestHandlerFonts.ttf"); w.Body.String() != "app" {
		t.Fatalf("app font route = %d %q", w.Code, w.Body.String())
	}
	if w := get(t, d, src); w.Body.String() != string(data) {
		t.Fatalf("stored font on default mux = %d", w.Code)
	}
}

func TestEmojiFont(t *testing.T) {
	srv := httptest.NewServer(Handler(func(*Session) Node { return Panel() }, Options{}))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + text.EmojiSrc)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != text.EmojiSum || !resp.Uncompressed {
		t.Fatalf("GET %s = %d, %d bytes, gzip %v", text.EmojiSrc, resp.StatusCode, len(body), resp.Uncompressed)
	}
}

func TestAssetCache(t *testing.T) {
	if bundleHash == "" {
		t.Skip("no bundle hash")
	}
	h := Handler(func(*Session) Node { return nil }, Options{})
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

func TestServePage(t *testing.T) {
	http.HandleFunc("/TestServePage", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "app") })
	d := defaultHandler(func(*Session) Node { return nil }, Options{})
	for path, want := range map[string]string{
		"/":              "text/html; charset=utf-8",
		"/app.js":        "text/javascript; charset=utf-8",
		"/term.wasm":     "application/wasm",
		"/TestServePage": "text/plain; charset=utf-8",
	} {
		if w := get(t, d, path); w.Code != 200 || w.Header().Get("Content-Type") != want {
			t.Errorf("GET %s = %d %q; want 200 %q", path, w.Code, w.Header().Get("Content-Type"), want)
		}
	}
	if w := get(t, d, "/TestServePage"); w.Body.String() != "app" {
		t.Errorf("the app's own route answered %q", w.Body.String())
	}
	if w := get(t, d, "/missing"); w.Code != http.StatusNotFound {
		t.Errorf("GET /missing = %d; want 404", w.Code)
	}
}
