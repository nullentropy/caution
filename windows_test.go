package caution

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func windowServer(t *testing.T, mount MountFunc) string {
	t.Helper()
	opts := Options{Authorize: func(r *http.Request) (any, error) { return r.URL.Query().Get("user"), nil }}
	srv := httptest.NewServer(wsHandler(mount, opts))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?vw=800&vh=600&caps=windows"
}

func dialURL(t *testing.T, url string) *testClient {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return &testClient{t: t, c: c, url: url}
}

func (tc *testClient) ops(name string) []map[string]any {
	tc.t.Helper()
	for {
		var found []map[string]any
		ops, _ := tc.read()["ops"].([]any)
		for _, o := range ops {
			if op, _ := o.(map[string]any); op["op"] == name {
				found = append(found, op)
			}
		}
		if found != nil {
			return found
		}
	}
}

func TestWindowCap(t *testing.T) {
	errs := make(chan error, 1)
	tc := dialSession(t, func(s *Session) Node {
		_, err := s.OpenWindow(WindowOptions{}, func(*Session) Node { return Panel() })
		errs <- err
		return Panel()
	})
	tc.read()
	if err := <-errs; !errors.Is(err, ErrNoWindows) {
		t.Fatalf("OpenWindow without the windows cap = %v; want ErrNoWindows", err)
	}
}

func TestWindowToken(t *testing.T) {
	closed := make(chan string, 4)
	url := windowServer(t, func(s *Session) Node {
		for _, title := range []string{"a", "b"} {
			w, err := s.OpenWindow(WindowOptions{Title: title}, func(*Session) Node { return Panel() })
			if err != nil {
				t.Error(err)
				break
			}
			w.OnClose(func() { closed <- title })
		}
		return Panel()
	})
	opener := dialURL(t, url+"&user=ann")
	m := opener.read()
	opens := opener.ops("open-window")
	if len(opens) != 2 {
		t.Fatalf("opener got %d open-window ops; want 2", len(opens))
	}
	a, _ := opens[0]["token"].(string)
	b, _ := opens[1]["token"].(string)

	child := dialURL(t, url+"&user=ann&window="+a)
	if m := child.read(); m["t"] != "mount" || m["title"] != "a" {
		t.Fatalf("window a's first message = %v; want its mount", m)
	}
	if m := dialURL(t, url+"&user=ann&window="+a).read(); m["t"] != "denied" {
		t.Fatalf("a reused window token got %v; want denied", m)
	}
	if m := dialURL(t, url+"&user=bob&window="+b).read(); m["t"] != "denied" {
		t.Fatalf("another identity got %v; want denied", m)
	}
	expectFire(t, closed, "b")

	opener.eventValue(0, "window-closed", a, seqOf(t, m))
	if op := child.ops("window")[0]; op["value"] != "quit" {
		t.Fatalf("closed window got %v; want quit", op)
	}
	expectFire(t, closed, "a")
}

func TestWindowCloses(t *testing.T) {
	closed := make(chan string, 1)
	openers := make(chan *Session, 1)
	url := windowServer(t, func(s *Session) Node {
		openers <- s
		w, err := s.OpenWindow(WindowOptions{}, func(*Session) Node { return Panel() })
		if err != nil {
			t.Error(err)
			return Panel()
		}
		w.OnClose(func() { closed <- "closed" })
		return Panel()
	})
	opener := dialURL(t, url)
	opener.read()
	token, _ := opener.ops("open-window")[0]["token"].(string)
	child := dialURL(t, url+"&window="+token)
	child.read()

	(<-openers).Close()
	if op := child.ops("window")[0]; op["value"] != "quit" {
		t.Fatalf("window got %v when its opener closed; want quit", op)
	}
	expectFire(t, closed, "closed")
}
