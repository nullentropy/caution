package video

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution"
)

func TestWire(t *testing.T) {
	ready := make(chan string, 1)
	mount := func(*caution.Session) caution.Node {
		return caution.Panel().Kids(
			New("https://files.example/v.mp4").Header("Authorization", "Bearer x").
				OnReady(func(d float64, w, h int) { ready <- fmt.Sprint(d, " ", w, "x", h) }),
		)
	}
	srv := httptest.NewServer(caution.Handler(mount, caution.Options{}))
	defer srv.Close()
	for _, c := range []struct {
		caps    string
		headers bool
	}{{"video", false}, {"video,videoheaders", true}} {
		url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?vw=800&vh=600&caps=" + c.caps
		conn, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var m struct {
			Root struct {
				Kids []struct {
					ID int            `json:"id"`
					P  map[string]any `json:"p"`
				} `json:"kids"`
			} `json:"root"`
		}
		if err := conn.ReadJSON(&m); err != nil || len(m.Root.Kids) != 1 {
			t.Fatalf("caps %s: no mount with one video: %v", c.caps, err)
		}
		v := m.Root.Kids[0]
		if _, ok := v.P["headers"]; ok != c.headers {
			t.Errorf("caps %s: headers sent = %v", c.caps, ok)
		}
		if p, _ := v.P["proxy"].(string); !strings.HasPrefix(p, proxyPath) {
			t.Errorf("caps %s: proxy = %q", c.caps, p)
		}
		conn.WriteJSON(map[string]any{"t": "ev", "id": v.ID, "ev": "ready", "value": map[string]any{"duration": 12.5, "width": 640, "height": 360}, "seq": 1})
		select {
		case got := <-ready:
			if got != "12.5 640x360" {
				t.Errorf("caps %s: ready got %s", c.caps, got)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("caps %s: ready never reached the handler", c.caps)
		}
		conn.Close()
	}
}

func TestProxy(t *testing.T) {
	auth := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth <- r.Header.Get("Authorization")
		http.ServeContent(w, r, "v.mp4", time.Time{}, strings.NewReader("0123456789"))
	}))
	defer upstream.Close()
	n := New(upstream.URL+"/v.mp4").Header("Authorization", "Bearer x")
	srv := httptest.NewServer(http.HandlerFunc(serveProxy))
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+proxyPath+n.pass.token, nil)
	req.Header.Set("Range", "bytes=2-4")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "234" || resp.Header.Get("Content-Range") != "bytes 2-4/10" {
		t.Errorf("got %d %q %q", resp.StatusCode, body, resp.Header.Get("Content-Range"))
	}
	if got := <-auth; got != "Bearer x" {
		t.Errorf("upstream saw Authorization %q", got)
	}

	resp, err = http.Get(srv.URL + proxyPath + "nope")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown token got %d", resp.StatusCode)
	}
}
