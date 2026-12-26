package caution

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type countedConn struct {
	net.Conn
	read *atomic.Int64
}

func (c countedConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.read.Add(int64(n))
	return n, err
}

func TestDeflate(t *testing.T) {
	long := strings.Repeat("the same words again ", 200)
	type mounted struct {
		s     *Session
		label *LabelNode
	}
	live := make(chan mounted, 1)
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		label := Label(long)
		live <- mounted{s, label}
		return Panel().Kids(label)
	}, Options{}))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?vw=800&vh=600"

	for _, far := range []bool{false, true} {
		var read atomic.Int64
		d := websocket.Dialer{EnableCompression: true, NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			return countedConn{c, &read}, err
		}}
		header := http.Header{}
		if far {
			header.Set("X-Forwarded-For", "203.0.113.7")
		}
		c, _, err := d.Dial(url, header)
		if err != nil {
			t.Fatal(err)
		}
		tc := &testClient{t: t, c: c, url: url}
		m := <-live

		root, _ := tc.read()["root"].(map[string]any)
		kids, _ := root["kids"].([]any)
		kid, _ := kids[0].(map[string]any)
		if p, _ := kid["p"].(map[string]any); p["text"] != long {
			t.Fatalf("far=%v: mounted text arrived as %.60q", far, p["text"])
		}

		edited := strings.ToUpper(long)
		m.s.Update(func() { m.label.SetText(edited) })
		ops, _ := tc.read()["ops"].([]any)
		op, _ := ops[0].(map[string]any)
		if p, _ := op["p"].(map[string]any); p["text"] != edited {
			t.Fatalf("far=%v: patched text arrived as %.60q", far, p["text"])
		}

		if got := read.Load(); far != (got < int64(len(long))) {
			t.Fatalf("far=%v: two messages of %d bytes each took %d bytes on the wire", far, len(long), got)
		}
		_ = c.Close()
	}
}

func TestInflateLimit(t *testing.T) {
	got := make(chan int, 1)
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		return Panel().Kids(TextField("").OnInput(func(v string) { got <- len(v) }))
	}, Options{}))
	defer srv.Close()
	d := websocket.Dialer{EnableCompression: true}
	c, _, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?vw=800&vh=600", http.Header{"X-Forwarded-For": {"203.0.113.7"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tc := &testClient{t: t, c: c}
	seq := seqOf(t, tc.read())
	_ = c.WriteJSON(map[string]any{"t": "ev", "id": 2, "ev": "input", "value": strings.Repeat("a", 4<<20), "seq": seq})
	select {
	case n := <-got:
		t.Fatalf("a message that inflates to %d bytes was taken, the limit is %d", n, maxClientMsg)
	case <-time.After(300 * time.Millisecond):
	}
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("the connection stayed open")
	}
}
