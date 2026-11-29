package caution

import (
	"encoding/base64"
	"sync/atomic"
	"testing"
)

func TestStatusItemMountsAndPicks(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(s *Session) *Node {
		s.SetStatusItem(&StatusItem{Title: "CPU 12%", Items: []MenuItem{
			{Title: "load 1.00"},
			{Sep: true},
			{Title: "Open", OnPick: func() { fired <- "open" }},
		}})
		return Panel()
	}
	tc := dialSession(t, mount)
	m := tc.read()
	st, ok := m["status"].(map[string]any)
	if !ok || st["title"] != "CPU 12%" {
		t.Fatalf("mount status = %v", m["status"])
	}
	items := st["items"].([]any)
	if _, has := items[0].(map[string]any)["id"]; has {
		t.Errorf("a line with no handler should carry no id, got %v", items[0])
	}
	id := items[2].(map[string]any)["id"]
	tc.eventValue(0, "status", id, seqOf(t, m))
	expectFire(t, fired, "open")
}

func TestCloseRequestCanKeepTheAppRunning(t *testing.T) {
	var calls atomic.Int32
	mount := func(s *Session) *Node {
		s.OnCloseRequest(func() bool {
			if calls.Add(1) < 2 {
				return false
			}
			s.SetTitle("second close")
			return true
		})
		return Panel()
	}
	tc := dialSession(t, mount)
	m := tc.read()
	if m["closeIntercept"] != true {
		t.Fatalf("mount closeIntercept = %v", m["closeIntercept"])
	}
	seq := seqOf(t, m)
	tc.event(0, "close", seq)
	tc.event(0, "close", seq)
	sawSecond := false
	for {
		ops, _ := tc.read()["ops"].([]any)
		for _, o := range ops {
			op, _ := o.(map[string]any)
			if op["op"] == "title" && op["title"] == "second close" {
				sawSecond = true
			}
			if op["op"] == "window" && op["value"] == "quit" {
				if !sawSecond {
					t.Fatal("the refused close sent quit")
				}
				return
			}
		}
	}
}

func TestStatusItemCarriesSpansAndSize(t *testing.T) {
	mount := func(s *Session) *Node {
		s.SetStatusItem(&StatusItem{Size: 11, Spans: []StatusSpan{
			{Text: "cpu ", Tone: "dim"},
			{Text: "91", Tone: "crit"},
		}})
		return Panel()
	}
	tc := dialSession(t, mount)
	st, _ := tc.read()["status"].(map[string]any)
	if st["size"] != 11.0 {
		t.Errorf("size = %v, want 11", st["size"])
	}
	spans, _ := st["spans"].([]any)
	if len(spans) != 2 {
		t.Fatalf("spans = %v", st["spans"])
	}
	if sp := spans[1].(map[string]any); sp["text"] != "91" || sp["tone"] != "crit" {
		t.Errorf("second span = %v", sp)
	}
}

func TestStatusItemCarriesImageOnlyWhenSet(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G'}
	mount := func(s *Session) *Node {
		s.SetStatusItem(&StatusItem{Title: "3", Image: png, Template: true})
		return Panel()
	}
	st, _ := dialSession(t, mount).read()["status"].(map[string]any)
	if st["image"] != base64.StdEncoding.EncodeToString(png) || st["template"] != true {
		t.Errorf("image = %v, template = %v", st["image"], st["template"])
	}

	plain := func(s *Session) *Node {
		s.SetStatusItem(&StatusItem{Title: "3"})
		return Panel()
	}
	st, _ = dialSession(t, plain).read()["status"].(map[string]any)
	if _, has := st["image"]; has {
		t.Errorf("a status item with no image sent %v", st)
	}
	if _, has := st["template"]; has {
		t.Errorf("a status item with no image sent %v", st)
	}
}
