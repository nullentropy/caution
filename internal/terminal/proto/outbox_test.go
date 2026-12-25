package proto

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

type stuckConn struct{ closed chan struct{} }

func (c *stuckConn) ReadMessage() ([]byte, error) { <-c.closed; return nil, net.ErrClosed }
func (c *stuckConn) WriteMessage([]byte) error    { <-c.closed; return net.ErrClosed }
func (c *stuckConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

func TestEventsNoBlock(t *testing.T) {
	c := &stuckConn{closed: make(chan struct{})}
	defer c.Close()
	s := &Session{ui: ui.New(), conn: c}
	done := make(chan struct{})
	go func() {
		for i := range 5000 {
			s.Event(1, wire.EvClick, i)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Event blocked on a stalled connection")
	}
}

type closeConn struct {
	sentConn
	closed chan struct{}
}

func (c *closeConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

func TestDesyncResync(t *testing.T) {
	for _, op := range []patchOp{
		{Op: wire.OpSet, ID: 99, P: props{"text": "x"}},
		{Op: wire.OpInsert, Parent: 99, Node: &nodeJSON{ID: 5, Type: wire.Panel}},
		{Op: wire.OpRemove, ID: 99},
	} {
		c := &closeConn{closed: make(chan struct{})}
		u := ui.New()
		s := &Session{ui: u, conn: c, mounted: true}
		s.store = NewNodeStore(s)
		s.handle(&serverMsg{T: wire.MsgMount, Seq: 1, Root: &nodeJSON{ID: 1, Type: wire.Label, P: props{"text": "a"}}})
		s.handle(&serverMsg{T: wire.MsgPatch, Seq: 2, Ops: []patchOp{op}})
		select {
		case <-c.closed:
		default:
			t.Fatalf("op %s on an unknown id did not drop the connection", op.Op)
		}
		s.handle(&serverMsg{T: wire.MsgPatch, Seq: 3, Ops: []patchOp{{Op: wire.OpSet, ID: 1, P: props{"text": "b"}}}})
		if l := s.store.ByID[1].(*ui.Label); l.Text != "a" {
			t.Fatalf("patch after a desync applied: %q", l.Text)
		}
		if s.resumeSeq() >= 0 {
			t.Fatal("a reconnect after a desync resumes, want a remount")
		}
	}
}

func TestBadMessageResync(t *testing.T) {
	c := &scriptedConn{msgs: []string{`{"t":"patch","seq":2,"ops":[{"op":`}}
	s := &Session{ui: ui.New(), conn: c, queue: make(chan func(), 16)}
	s.mu.Lock()
	s.denied = true
	s.mu.Unlock()
	s.readLoop(c)
	if s.resumeSeq() >= 0 {
		t.Fatal("a message that failed to decode did not force a remount")
	}
}

func TestResyncLimit(t *testing.T) {
	u := ui.New()
	s := &Session{ui: u, mounted: true}
	s.store = NewNodeStore(s)
	closes := 0
	for i := range 10 {
		c := &closeConn{closed: make(chan struct{})}
		s.mu.Lock()
		s.conn = c
		s.mu.Unlock()
		s.handle(&serverMsg{T: wire.MsgMount, Seq: 1, Root: &nodeJSON{ID: 1, Type: wire.Label, P: props{"text": "a"}}})
		s.handle(&serverMsg{T: wire.MsgPatch, Seq: 2, Ops: []patchOp{{Op: wire.OpSet, ID: 99, P: props{"text": "x"}}}})
		select {
		case <-c.closed:
			closes++
		default:
		}
		s.handle(&serverMsg{T: wire.MsgPatch, Seq: 3, Ops: []patchOp{{Op: wire.OpSet, ID: 1, P: props{"text": "b"}}}})
		if i == 9 && s.store.ByID[1].(*ui.Label).Text != "b" {
			t.Fatal("patches stopped applying after the resync limit")
		}
	}
	if closes > resyncLimit {
		t.Fatalf("remounted %d times with no clean patch between", closes)
	}
}

type slowConn struct {
	closeConn
	gate chan struct{}
}

func (c *slowConn) WriteMessage(data []byte) error {
	<-c.gate
	return c.closeConn.WriteMessage(data)
}

func (c *slowConn) SetWriteDeadline(time.Time) error { return nil }

func TestLocalSlowServer(t *testing.T) {
	c := &slowConn{closeConn: closeConn{closed: make(chan struct{})}, gate: make(chan struct{})}
	s := &Session{ui: ui.New(), conn: c, local: true}
	for i := range outboxCap + 500 {
		s.Event(1, wire.EvClick, i)
	}
	close(c.gate)
	select {
	case <-c.closed:
		t.Fatal("a slow in-process server cost the connection")
	default:
	}
	n := 0
	for start := time.Now(); time.Since(start) < 2*time.Second; time.Sleep(10 * time.Millisecond) {
		c.mu.Lock()
		n = len(c.sent)
		c.mu.Unlock()
		if n == outboxCap+500 {
			break
		}
	}
	if n != outboxCap+500 {
		t.Fatalf("sent %d of %d events", n, outboxCap+500)
	}
}

func TestResyncWhy(t *testing.T) {
	var dialed []string
	s := &Session{ui: ui.New(), url: "ws://host/ws", mounted: true, queue: make(chan func(), 16)}
	s.dial = func(u string) (Conn, error) {
		dialed = append(dialed, u)
		return &sentConn{}, nil
	}
	s.store = NewNodeStore(s)
	s.conn = &closeConn{closed: make(chan struct{})}
	s.connect()
	s.handle(&serverMsg{T: wire.MsgMount, Seq: 1, SID: "tok", Root: &nodeJSON{ID: 1, Type: wire.Label}})
	s.handle(&serverMsg{T: wire.MsgPatch, Seq: 2, Ops: []patchOp{{Op: wire.OpSet, ID: 99, P: props{"text": "x"}}}})
	s.connect()
	s.handle(&serverMsg{T: wire.MsgMount, Seq: 1, SID: "tok", Root: &nodeJSON{ID: 1, Type: wire.Label}})
	s.connect()
	var got []string
	for _, d := range dialed {
		u, err := url.Parse(d)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		got = append(got, fmt.Sprintf("seq=%s why=%t", q.Get("seq"), q.Get("why") != ""))
	}
	want := []string{"seq= why=false", "seq=-1 why=true", "seq=1 why=false"}
	if !slices.Equal(got, want) {
		t.Fatalf("connects\n got %q\nwant %q", got, want)
	}
}
