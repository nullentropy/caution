package relay

import (
	"io"
	"net/http"
)

var (
	asked    = []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"}
	answered = []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"}
)

func Relay(w http.ResponseWriter, r *http.Request, c *http.Client, target string, headers map[string]string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		http.Error(w, "bad video source", http.StatusBadGateway)
		return
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, k := range asked {
		if v := r.Header.Get(k); v != "" {
			req.Header.Set(k, v)
		}
	}
	// otherwise the transport would ask for gzip and unpack it and that breaks byte ranges
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.Do(req)
	if err != nil {
		http.Error(w, "video source unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, k := range answered {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}
