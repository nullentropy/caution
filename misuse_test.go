package caution

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

func TestClientWarnings(t *testing.T) {
	var buf syncBuffer
	old := clog.L
	clog.L = zerolog.New(&buf)
	t.Cleanup(func() { clog.L = old })

	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		return Panel().Bg("$TestClientWarnings")
	}, Options{}))
	t.Cleanup(srv.Close)
	u := ui.New()
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	want := `client: caution: unknown theme token \"$TestClientWarnings\"`
	for deadline := time.Now().Add(3 * time.Second); !strings.Contains(buf.String(), want); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the server log has no %s:\n%s", want, buf.String())
		}
		c.Pump()
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
