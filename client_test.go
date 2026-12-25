package caution

import (
	"errors"
	"testing"
	"time"
)

func requestIDs(t *testing.T, m map[string]any) []int {
	t.Helper()
	var ids []int
	ops, _ := m["ops"].([]any)
	for _, op := range ops {
		o, _ := op.(map[string]any)
		if o["op"] != "request" {
			continue
		}
		req, _ := o["req"].(map[string]any)
		ids = append(ids, toInt(req["id"]))
	}
	return ids
}

func (tc *testClient) reply(id int, value any) {
	tc.t.Helper()
	if err := tc.c.WriteJSON(map[string]any{"t": "reply", "id": id, "value": value}); err != nil {
		tc.t.Fatalf("reply write: %v", err)
	}
}

func TestClientReply(t *testing.T) {
	got := make(chan string, 4)
	mount := func(s *Session) Node {
		return Panel().Kids(Button("paste").OnClick(func() {
			s.ReadClipboard(func(text string, _ error) { got <- "a:" + text })
			s.ReadClipboard(func(text string, _ error) { got <- "b:" + text })
		}))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	tc.event(kidIDs(t, m)[0], "click", seqOf(t, m))
	ids := requestIDs(t, tc.read())
	if len(ids) != 2 {
		t.Fatalf("request ids = %v; want 2", ids)
	}
	tc.reply(ids[1]+100, "stray")
	tc.reply(ids[1], "second")
	tc.reply(ids[0], "first")
	tc.reply(ids[0], "again")
	expectFire(t, got, "b:second")
	expectFire(t, got, "a:first")
	expectQuiet(t, got)
}

func TestClientDisconnect(t *testing.T) {
	got := make(chan error, 4)
	open := func(s *Session) {
		s.OpenDialog(FileDialog{}, func(paths []string, err error) { got <- err })
	}
	sessions := make(chan *Session, 1)
	tc := dialSessionOpts(t, func(s *Session) Node {
		sessions <- s
		return Panel().Kids(Button("open").OnClick(func() { open(s) }))
	}, Options{ResumeGrace: time.Second})
	sess := <-sessions
	expectErr := func(why string) {
		t.Helper()
		select {
		case err := <-got:
			if !errors.Is(err, ErrDisconnected) {
				t.Fatalf("%s: err = %v; want ErrDisconnected", why, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: pending callback never ran", why)
		}
	}
	m := tc.read()
	sid, _ := m["sid"].(string)
	tc.event(kidIDs(t, m)[0], "click", seqOf(t, m))
	patch := tc.read()
	ids := requestIDs(t, patch)
	tc.redial(sid, seqOf(t, patch))
	expectErr("after the client went away")
	tc.read()
	tc.reply(ids[0], []string{"/late"})
	select {
	case err := <-got:
		t.Fatalf("callback ran twice, second err = %v", err)
	case <-time.After(150 * time.Millisecond):
	}

	var retry func()
	retry = func() {
		sess.OpenDialog(FileDialog{}, func(paths []string, err error) {
			got <- err
			retry()
		})
	}
	_ = tc.c.Close()
	// a request sent before the server sees the disconnect fails there, not at the session end
	deadline := time.After(2 * time.Second)
	for asked := false; !asked; {
		seen := make(chan bool, 1)
		sess.Update(func() {
			if sess.conn == nil {
				retry()
			}
			seen <- sess.conn == nil
		})
		select {
		case asked = <-seen:
		case <-deadline:
			t.Fatal("the server never saw the disconnect")
		}
		if !asked {
			time.Sleep(5 * time.Millisecond)
		}
	}
	select {
	case <-sess.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the session outlived its grace")
	}
	expectErr("after the session ended")
	expectErr("retry after the session ended")
	select {
	case err := <-got:
		t.Fatalf("callback ran twice after the session ended, err = %v", err)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestClientMount(t *testing.T) {
	got := make(chan string, 1)
	tc := dialSession(t, func(s *Session) Node {
		s.ReadClipboard(func(text string, _ error) { got <- text })
		return Panel()
	})
	tc.read()
	ids := requestIDs(t, tc.read())
	if len(ids) != 1 {
		t.Fatalf("request ids = %v; want 1", ids)
	}
	tc.reply(ids[0], "x")
	expectFire(t, got, "x")
}
