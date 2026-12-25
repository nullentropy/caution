package caution

import (
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

type pageConn struct{ *websocket.Conn }

func (c pageConn) ReadMessage() ([]byte, error) {
	_, data, err := c.Conn.ReadMessage()
	return data, err
}

func (c pageConn) WriteMessage(data []byte) error {
	return c.Conn.WriteMessage(websocket.TextMessage, data)
}

func TestReloadState(t *testing.T) {
	heard := make(chan string, 8)
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		s.OnVisible(func(v bool) { heard <- map[bool]string{true: "visible", false: "hidden"}[v] })
		s.OnFocus(func(f bool) { heard <- map[bool]string{true: "focused", false: "blurred"}[f] })
		return Panel()
	}, Options{}))
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	var mu sync.Mutex
	var gone *websocket.Conn
	sid := ""
	old := proto.NewSession(ui.New(), proto.Config{
		URL: url,
		Dial: func(u string) (proto.Conn, error) {
			mu.Lock()
			defer mu.Unlock()
			if gone != nil {
				return nil, errors.New("the page is gone")
			}
			c, _, err := websocket.DefaultDialer.Dial(u, nil)
			if err != nil {
				return nil, err
			}
			gone = c
			return pageConn{c}, nil
		},
		OnMount: func(s string) { sid = s },
	})
	mounted := func(c *proto.Session) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !c.Mounted(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the page never mounted")
			}
			c.Pump()
		}
	}
	expect := func(want ...string) {
		t.Helper()
		got := map[string]bool{}
		for range want {
			select {
			case h := <-heard:
				got[h] = true
			case <-time.After(2 * time.Second):
				t.Fatalf("the server heard %v; want %v", got, want)
			}
		}
		for _, w := range want {
			if !got[w] {
				t.Fatalf("the server heard %v; want %v", got, want)
			}
		}
	}
	mounted(old)
	old.NoteVisible(false)
	old.NoteFocus(false)
	expect("hidden", "blurred")
	mu.Lock()
	gone.Close()
	mu.Unlock()

	fresh := proto.NewSession(ui.New(), proto.Config{URL: url, SID: sid})
	mounted(fresh)
	expect("visible", "focused")
}
