package caution

import (
	"strings"
	"testing"
	"time"
)

func TestStalledClient(t *testing.T) {
	old := writeTimeout
	writeTimeout = 300 * time.Millisecond
	t.Cleanup(func() { writeTimeout = old })
	mounts := make(chan *Session, 1)
	label := Label("x")
	tc := dialSessionOpts(t, func(s *Session) Node {
		mounts <- s
		return Panel().Kids(label)
	}, Options{ResumeGrace: 50 * time.Millisecond})
	tc.read()
	sess := <-mounts
	big := strings.Repeat("a", 1<<20)
	go func() {
		for i := 0; ; i++ {
			select {
			case <-sess.Done():
				return
			default:
			}
			sess.Update(func() { label.SetText(big[:len(big)-i%2]) })
			time.Sleep(time.Millisecond)
		}
	}()
	select {
	case <-sess.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("a client that stopped reading held the session open")
	}
}

func TestUpdateNoBlock(t *testing.T) {
	mounts := make(chan *Session, 1)
	tc := dialSession(t, func(s *Session) Node {
		mounts <- s
		return Panel()
	})
	tc.read()
	sess := <-mounts
	done := make(chan struct{})
	sess.Update(func() {
		go func() {
			for i := 0; i < 10000; i++ {
				sess.Update(func() {})
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("Update blocked while the loop was busy")
		}
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Update never returned")
	}
}
