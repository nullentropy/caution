package caution

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"sync"
)

//go:embed embedded/app.js
var embeddedClient []byte

//go:embed embedded/term.wasm.gz
var embeddedWasmGz []byte

//go:embed embedded/bundle.hash
var embeddedHash string

var bundleHash = func() string {
	f := strings.Fields(embeddedHash)
	if len(f) != 2 || len(f[1]) < 16 {
		return ""
	}
	return f[1][:16]
}()

var wasmRaw struct {
	once  sync.Once
	bytes []byte
}

var hostPage = `<!doctype html>
<html>
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>caution</title>
    <style>
      html, body { margin: 0; height: 100%; overflow: hidden; background: #16181d; }
      canvas { display: block; width: 100vw; height: 100vh; }
    </style>
  </head>
  <body>
    <canvas id="root"></canvas>
    <script type="module" src="/app.js?v=` + bundleHash + `"></script>
  </body>
</html>
`

func Handler(mount MountFunc, opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", HostPage)
	mux.HandleFunc("/app.js", appHandler)
	mux.HandleFunc("/term.wasm", wasmHandler)
	mux.HandleFunc("/fonts/{hash}", fontHandler)
	mux.Handle("/ws", wsHandler(mount, opts))
	return mux
}

// routes on the default mux would collide with app routes like /fonts/
func defaultHandler(mount MountFunc, opts Options) http.Handler {
	ws := wsHandler(mount, opts)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ws":
			ws(w, r)
		case fontServed(r.URL.Path):
			fontHandler(w, r)
		default:
			http.DefaultServeMux.ServeHTTP(w, r)
		}
	})
}

func cached(w http.ResponseWriter, r *http.Request) bool {
	if bundleHash != "" && r.URL.Query().Get("v") == bundleHash {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return false
	}
	etag := `W/"` + bundleHash + `"`
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	if bundleHash != "" && strings.Contains(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	return false
}

func appHandler(w http.ResponseWriter, r *http.Request) {
	if cached(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(embeddedClient)
}

var fontStore sync.Map

func fontKey(data []byte) string {
	sum := sha256.Sum256(data)
	key := hex.EncodeToString(sum[:])
	fontStore.LoadOrStore(key, data)
	return key
}

func fontServed(path string) bool {
	key, ok := strings.CutPrefix(path, "/fonts/")
	if !ok {
		return false
	}
	_, ok = fontStore.Load(key)
	return ok
}

func fontHandler(w http.ResponseWriter, r *http.Request) {
	v, ok := fontStore.Load(strings.TrimPrefix(r.URL.Path, "/fonts/"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := v.([]byte)
	w.Header().Set("Content-Type", fontType(data))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(data)
}

func fontType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("wOF2")):
		return "font/woff2"
	case bytes.HasPrefix(data, []byte("wOFF")):
		return "font/woff"
	case bytes.HasPrefix(data, []byte("OTTO")):
		return "font/otf"
	case bytes.HasPrefix(data, []byte("ttcf")):
		return "font/collection"
	}
	return "font/ttf"
}

func ServeAssets(prefix, dir string) {
	http.Handle(prefix, http.StripPrefix(prefix, http.FileServer(http.Dir(dir))))
}

func ServeClient() {
	ServeHostPage()
	ServeTerminal()
}

func ServeTerminal() {
	http.HandleFunc("/app.js", appHandler)
	ServeWasm()
}

func ServeWasm() {
	http.HandleFunc("/term.wasm", wasmHandler)
}

func wasmHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "Accept-Encoding")
	if cached(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/wasm")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(embeddedWasmGz)
		return
	}
	wasmRaw.once.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(embeddedWasmGz))
		if err != nil {
			return
		}
		if raw, err := io.ReadAll(zr); err == nil {
			wasmRaw.bytes = raw
		}
	})
	if wasmRaw.bytes == nil {
		http.Error(w, "caution: embedded term.wasm.gz is corrupt", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(wasmRaw.bytes)
}

func ServeHostPage() { http.HandleFunc("/", HostPage) }

func HostPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(hostPage))
}
