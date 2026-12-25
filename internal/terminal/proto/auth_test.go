package proto

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/ui"
)

type scriptedConn struct {
	mu   sync.Mutex
	msgs []string
}

func (c *scriptedConn) ReadMessage() ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.msgs) == 0 {
		return nil, errors.New("closed")
	}
	m := c.msgs[0]
	c.msgs = c.msgs[1:]
	return []byte(m), nil
}
func (c *scriptedConn) WriteMessage([]byte) error { return nil }
func (c *scriptedConn) Close() error              { return nil }

func TestDeniedNoRetry(t *testing.T) {
	var dials atomic.Int32
	dial := func(string) (Conn, error) {
		dials.Add(1)
		return &scriptedConn{msgs: []string{`{"t":"denied"}`}}, nil
	}
	NewSession(ui.New(), Config{URL: "ws://caution/ws", Dial: dial})
	time.Sleep(900 * time.Millisecond)
	if n := dials.Load(); n != 1 {
		t.Fatalf("dialed %d times after a denial; want 1", n)
	}
}
