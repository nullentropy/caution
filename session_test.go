package caution

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution/wire"
)

type testClient struct {
	t   *testing.T
	c   *websocket.Conn
	url string
}

func dialSession(t *testing.T, mount MountFunc) *testClient {
	t.Helper()
	return dialSessionOpts(t, mount, Options{})
}

func dialSessionOpts(t *testing.T, mount MountFunc, opts Options) *testClient {
	t.Helper()
	srv := httptest.NewServer(wsHandler(mount, opts))
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?vw=800&vh=600"
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return &testClient{t: t, c: c, url: url}
}

func (tc *testClient) redial(sid string, seq int) {
	tc.t.Helper()
	_ = tc.c.Close()
	c, _, err := websocket.DefaultDialer.Dial(fmt.Sprintf("%s&resume=%s&seq=%d", tc.url, sid, seq), nil)
	if err != nil {
		tc.t.Fatalf("redial: %v", err)
	}
	tc.t.Cleanup(func() { _ = c.Close() })
	tc.c = c
}

func (tc *testClient) read() map[string]any {
	tc.t.Helper()
	_ = tc.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var m map[string]any
	if err := tc.c.ReadJSON(&m); err != nil {
		tc.t.Fatalf("read: %v", err)
	}
	return m
}

func (tc *testClient) event(id int, ev string, seq int) {
	tc.t.Helper()
	if err := tc.c.WriteJSON(map[string]any{"t": "ev", "id": id, "ev": ev, "seq": seq}); err != nil {
		tc.t.Fatalf("event write: %v", err)
	}
}

func (tc *testClient) eventValue(id int, ev string, value any, seq int) {
	tc.t.Helper()
	m := map[string]any{"t": "ev", "id": id, "ev": ev, "value": value, "seq": seq}
	if err := tc.c.WriteJSON(m); err != nil {
		tc.t.Fatalf("event write: %v", err)
	}
}

func seqOf(t *testing.T, m map[string]any) int {
	t.Helper()
	f, ok := m["seq"].(float64)
	if !ok {
		t.Fatalf("message has no seq: %v", m)
	}
	return int(f)
}

func kidIDs(t *testing.T, m map[string]any) []int {
	t.Helper()
	root, ok := m["root"].(map[string]any)
	if !ok {
		t.Fatalf("message has no root: %v", m)
	}
	kids, _ := root["kids"].([]any)
	ids := make([]int, 0, len(kids))
	for _, k := range kids {
		km, _ := k.(map[string]any)
		id, _ := km["id"].(float64)
		ids = append(ids, int(id))
	}
	return ids
}

func expectFire(t *testing.T, ch chan string, want string) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("handler %q fired; want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %q to fire", want)
	}
}

func expectQuiet(t *testing.T, ch chan string) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("unexpected handler fire %q", got)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestClick(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(s *Session) Node {
		return Panel().Kids(Button("go").OnClick(func() { fired <- "go" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	tc.event(kidIDs(t, m)[0], "click", seqOf(t, m))
	expectFire(t, fired, "go")
}

func TestClickRemoved(t *testing.T) {
	fired := make(chan string, 8)
	sessCh := make(chan *Session, 1)
	var doomed *ButtonNode
	mount := func(s *Session) Node {
		sessCh <- s
		doomed = Button("doomed").OnClick(func() { fired <- "doomed" })
		return Panel().Kids(doomed, Button("safe").OnClick(func() { fired <- "safe" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	ids := kidIDs(t, m)
	mountSeq := seqOf(t, m)
	sess := <-sessCh

	done := make(chan struct{})
	sess.Update(func() { doomed.Remove(); close(done) })
	<-done

	tc.event(ids[0], "click", mountSeq)
	patch := tc.read()
	tc.event(ids[1], "click", seqOf(t, patch))
	expectFire(t, fired, "safe")
	expectQuiet(t, fired)
}

func TestResumeAck(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(s *Session) Node {
		return Panel().Kids(Button("go").OnClick(func() { fired <- "go" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	sid, _ := m["sid"].(string)
	seq := seqOf(t, m)
	id := kidIDs(t, m)[0]

	tc.redial(sid, seq)
	ack := tc.read()
	if ack["t"] != "resume" {
		t.Fatalf("first message after unchanged resume = %v; want a resume ack", ack["t"])
	}
	if seqOf(t, ack) != seq {
		t.Fatalf("ack seq = %d; want %d", seqOf(t, ack), seq)
	}
	tc.event(id, "click", seq)
	expectFire(t, fired, "go")
}

func TestResumeRemount(t *testing.T) {
	sessCh := make(chan *Session, 1)
	var lbl *LabelNode
	mount := func(s *Session) Node {
		sessCh <- s
		lbl = Label("a")
		return Panel().Kids(lbl)
	}
	tc := dialSession(t, mount)
	m := tc.read()
	sid, _ := m["sid"].(string)
	seq := seqOf(t, m)
	sess := <-sessCh

	_ = tc.c.Close()
	done := make(chan struct{})
	sess.Update(func() { lbl.SetText("b"); close(done) })
	<-done

	tc.redial(sid, seq)
	m2 := tc.read()
	if m2["t"] != "mount" {
		t.Fatalf("first message after changed resume = %v; want a full mount", m2["t"])
	}
	if seqOf(t, m2) <= seq {
		t.Fatalf("remount seq = %d; want > %d", seqOf(t, m2), seq)
	}
}

func TestKeyedRowSelect(t *testing.T) {
	got := make(chan string, 8)
	var table *TableNode
	mount := func(s *Session) Node {
		table = Table([]Col{{Key: "id", Title: "ID"}}, 100).
			RowKey(0).
			OnRowSelectKey(func(row int, key string) { got <- fmt.Sprintf("%s@%d", key, row) })
		return Panel().Kids(table)
	}
	tc := dialSession(t, mount)
	m := tc.read()
	id := kidIDs(t, m)[0]
	if err := tc.c.WriteJSON(map[string]any{
		"t": "ev", "id": id, "ev": "row-select",
		"value": map[string]any{"row": 14, "key": "E00015"}, "seq": seqOf(t, m),
	}); err != nil {
		t.Fatal(err)
	}
	expectFire(t, got, "E00015@14")
	done := make(chan string, 1)
	table.sess.Update(func() {
		k, _ := table.Prop("selectedKey").(string)
		done <- k
	})
	if k := <-done; k != "E00015" {
		t.Fatalf("selectedKey echo = %q; want E00015", k)
	}
}

func TestClickRemount(t *testing.T) {
	fired := make(chan string, 8)
	sessCh := make(chan *Session, 1)
	mount := func(s *Session) Node {
		sessCh <- s
		return Panel().Kids(Button("refresh").OnClick(func() { fired <- "refresh" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	oldID := kidIDs(t, m)[0]
	oldSeq := seqOf(t, m)
	sess := <-sessCh

	done := make(chan struct{})
	sess.Update(func() {
		sess.SetRoot(Panel().Kids(Button("delete everything").OnClick(func() { fired <- "delete" })))
		close(done)
	})
	<-done

	m2 := tc.read()
	newID := kidIDs(t, m2)[0]
	newSeq := seqOf(t, m2)
	if newID != oldID {
		t.Fatalf("test premise broken: expected the remount to recycle id %d, got %d", oldID, newID)
	}

	tc.event(newID, "click", oldSeq)
	tc.event(newID, "click", newSeq)
	expectFire(t, fired, "delete")
	expectQuiet(t, fired)
}

func TestRootRemount(t *testing.T) {
	fired := make(chan string, 8)
	sessCh := make(chan *Session, 1)
	towel := Panel().Kids(Button("towel").OnClick(func() { fired <- "towel" }))
	mount := func(s *Session) Node {
		sessCh <- s
		return towel
	}
	tc := dialSession(t, mount)
	tc.read()
	sess := <-sessCh

	done := make(chan struct{})
	sess.Update(func() {
		sess.SetRoot(Panel().Kids(Label("Don't panic")))
		sess.SetRoot(towel)
		for range 4 {
			towel.Add(Label("Mostly harmless")).Remove()
		}
		close(done)
	})
	<-done

	tc.read()
	buttonID := kidIDs(t, tc.read())[0]
	seq := seqOf(t, tc.read())
	tc.event(buttonID, "click", seq)
	expectFire(t, fired, "towel")
}

func TestTreeToggle(t *testing.T) {
	items := []TreeItem{
		{Key: "a", Cells: []string{"a"}, Kids: []TreeItem{{Key: "a1", Cells: []string{"a1"}}}},
		{Key: "b", Cells: []string{"b"}},
	}
	tc := dialSession(t, func(s *Session) Node {
		return Panel().Kids(Tree([]Col{{Key: "n", Title: "N"}}, items))
	})
	m := tc.read()
	treeID := kidIDs(t, m)[0]
	seq := seqOf(t, m)

	if err := tc.c.WriteJSON(map[string]any{
		"t": "ev", "id": treeID, "ev": "visible-range",
		"value": map[string]any{"start": 0, "end": 9}, "seq": seq,
	}); err != nil {
		t.Fatal(err)
	}
	rowsMsg := tc.read()
	if err := tc.c.WriteJSON(map[string]any{
		"t": "ev", "id": treeID, "ev": "toggle",
		"value": map[string]any{"row": 0, "key": "a"}, "seq": seqOf(t, rowsMsg),
	}); err != nil {
		t.Fatal(err)
	}

	patch := tc.read()
	ops, _ := patch["ops"].([]any)
	var sawCount, sawRows bool
	for _, ov := range ops {
		op, _ := ov.(map[string]any)
		switch op["op"] {
		case "set":
			p, _ := op["p"].(map[string]any)
			if rc, ok := p["rowCount"].(float64); ok && int(rc) == 3 {
				sawCount = true
			}
		case "rows":
			meta, _ := op["meta"].([]any)
			if len(meta) != 3 {
				t.Fatalf("rows meta = %v; want 3 entries", op["meta"])
			}
			m0, _ := meta[0].(map[string]any)
			m1, _ := meta[1].(map[string]any)
			if m0["key"] != "a" || m0["x"] != true || m1["key"] != "a1" || m1["d"] != float64(1) {
				t.Fatalf("meta wrong: %v", meta)
			}
			sawRows = true
		}
	}
	if !sawCount || !sawRows {
		t.Fatalf("toggle patch missing rowCount/rows: %v", patch)
	}
}

func TestCellActivate(t *testing.T) {
	got := make(chan string, 1)
	tc := dialSession(t, func(s *Session) Node {
		table := Table([]Col{
			{Key: "name", Weight: 1},
			{Key: "ok", Kind: ColCheckbox, Width: 60},
		}, 3).OnCellActivate(func(row int, _, col, value string) {
			got <- fmt.Sprintf("%d/%s/%s", row, col, value)
		})
		return Panel().Kids(table)
	})
	m := tc.read()
	id := kidIDs(t, m)[0]
	if err := tc.c.WriteJSON(map[string]any{"t": "ev", "id": id, "ev": "cell-activate",
		"value": map[string]any{"row": 2, "key": "", "col": "ok", "value": "true"},
		"seq":   seqOf(t, m)}); err != nil {
		t.Fatal(err)
	}
	expectFire(t, got, "2/ok/true")
}

func TestPreloadMount(t *testing.T) {
	tc := dialSession(t, func(s *Session) Node {
		s.Preload("/warm.png", "/hot.png")
		return Panel()
	})
	m := tc.read()
	if m["t"] != "mount" {
		t.Fatalf("first message = %v; want mount", m["t"])
	}
	res, ok := m["resources"].(map[string]any)
	if !ok {
		t.Fatalf("mount carries no resources block: %v", m)
	}
	imgs, _ := res["images"].([]any)
	if len(imgs) != 2 || imgs[0] != "/warm.png" || imgs[1] != "/hot.png" {
		t.Fatalf("mount resources.images = %v; want [/warm.png /hot.png]", imgs)
	}
}

func TestMetricsMount(t *testing.T) {
	tc := dialSession(t, func(s *Session) Node {
		s.SetMetrics(map[string]float64{"radius.control": 0, "row.height": 24})
		return Panel()
	})
	m := tc.read()
	if m["t"] != "mount" {
		t.Fatalf("first message = %v; want mount", m["t"])
	}
	mets, ok := m["metrics"].(map[string]any)
	if !ok {
		t.Fatalf("mount carries no metrics block: %v", m)
	}
	if mets["radius.control"] != 0.0 || mets["row.height"] != 24.0 {
		t.Fatalf("mount metrics = %v; want radius.control 0, row.height 24", mets)
	}
}

func TestGlassPick(t *testing.T) {
	got := make(chan string, 2)
	var inner *LabelNode
	tc := dialSession(t, func(s *Session) Node {
		inner = Label("hit me")
		glass := Glass().
			OnPick(func(x, y float64, target Node) {
				name := "nil"
				if target == inner {
					name = "inner"
				} else if target != nil {
					name = string(target.Type())
				}
				got <- fmt.Sprintf("pick %g,%g %s", x, y, name)
			}).
			OnDrop(func(x, y float64) { got <- fmt.Sprintf("drop %g,%g", x, y) })
		return Panel().Kids(inner, glass)
	})
	m := tc.read()
	glassID := kidIDs(t, m)[1]
	innerID := kidIDs(t, m)[0]
	if err := tc.c.WriteJSON(map[string]any{"t": "ev", "id": glassID, "ev": "pick",
		"value": map[string]any{"x": 42.0, "y": 17.0, "target": innerID},
		"seq":   seqOf(t, m)}); err != nil {
		t.Fatal(err)
	}
	expectFire(t, got, "pick 42,17 inner")
	if err := tc.c.WriteJSON(map[string]any{"t": "ev", "id": glassID, "ev": "drop",
		"value": map[string]any{"x": 60.0, "y": 20.0},
		"seq":   seqOf(t, m)}); err != nil {
		t.Fatal(err)
	}
	expectFire(t, got, "drop 60,20")
}

func TestGlassUnknown(t *testing.T) {
	got := make(chan string, 1)
	tc := dialSession(t, func(s *Session) Node {
		return Panel().Kids(Glass().OnPick(func(_, _ float64, target Node) {
			if target == nil {
				got <- "nil"
			} else {
				got <- string(target.Type())
			}
		}))
	})
	m := tc.read()
	glassID := kidIDs(t, m)[0]
	if err := tc.c.WriteJSON(map[string]any{"t": "ev", "id": glassID, "ev": "pick",
		"value": map[string]any{"x": 1.0, "y": 2.0, "target": 9999},
		"seq":   seqOf(t, m)}); err != nil {
		t.Fatal(err)
	}
	expectFire(t, got, "nil")
}

func TestAux(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(s *Session) Node {
		s.OnAux(func(b int) { fired <- fmt.Sprintf("aux%d", b) })
		return Panel().Kids(Button("go").OnClick(func() { fired <- "go" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	seq := seqOf(t, m)
	tc.eventValue(0, "aux", 4, seq)
	expectFire(t, fired, "aux4")
	tc.eventValue(0, "aux", 5, seq)
	expectFire(t, fired, "aux5")
}

func TestAuxUnhandled(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(_ *Session) Node {
		return Panel().Kids(Button("go").OnClick(func() { fired <- "go" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	seq := seqOf(t, m)
	tc.eventValue(0, "aux", 4, seq)
	expectQuiet(t, fired)
	tc.event(kidIDs(t, m)[0], "click", seq)
	expectFire(t, fired, "go")
}

func TestFullscreen(t *testing.T) {
	fired := make(chan string, 8)
	var sess *Session
	mount := func(s *Session) Node {
		sess = s
		s.OnFullscreen(func(on bool) { fired <- fmt.Sprintf("fullscreen=%v", on) })
		return Panel().Kids(Button("go").OnClick(func() { fired <- "go" }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	seq := seqOf(t, m)
	tc.eventValue(0, "fullscreen", true, seq)
	expectFire(t, fired, "fullscreen=true")
	tc.eventValue(0, "fullscreen", false, seq)
	expectFire(t, fired, "fullscreen=false")

	done := make(chan bool, 1)
	sess.Update(func() { done <- sess.Fullscreen() })
	if <-done {
		t.Fatal("Fullscreen() still true after the client left fullscreen")
	}
}

func TestSoundPreload(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.PreloadSounds("/ding.wav")
		return Panel()
	})
	m := tc.read()
	res, _ := m["resources"].(map[string]any)
	sounds, _ := res["sounds"].([]any)
	if len(sounds) != 1 || sounds[0] != "/ding.wav" {
		t.Fatalf("mount resources.sounds = %v; want [/ding.wav]", sounds)
	}
	if _, hasImages := res["images"]; hasImages {
		t.Fatalf("mount resources grew an images key with nothing preloaded: %v", res)
	}

	sess.Update(func() { sess.PreloadSounds("/ding.wav", "/pop.wav") })
	p := tc.read()
	ops, _ := p["ops"].([]any)
	if len(ops) != 1 {
		t.Fatalf("patch ops = %v; want one resource op", ops)
	}
	op, _ := ops[0].(map[string]any)
	got, _ := op["sounds"].([]any)
	if op["op"] != "resource" || len(got) != 1 || got[0] != "/pop.wav" {
		t.Fatalf("live preload op = %v; want resource with only the new src", op)
	}
}

func TestPlay(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.Play("/too-early.wav")
		return Panel().Kids(Label("x"))
	})
	m := tc.read()
	if _, has := m["play"]; has {
		t.Fatalf("a pre-mount Play leaked into the mount message: %v", m)
	}
	sess.Update(func() { sess.Play("/ding.wav") })
	p := tc.read()
	ops, _ := p["ops"].([]any)
	if len(ops) != 1 {
		t.Fatalf("patch ops = %v; want exactly the play op, nothing from before the mount", ops)
	}
	op, _ := ops[0].(map[string]any)
	if op["op"] != "play" || op["src"] != "/ding.wav" {
		t.Fatalf("op = %v; want play /ding.wav", op)
	}
}

func TestSoundTable(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.SetSounds(map[string]string{"press": "/click.wav"})
		return Panel().Kids(Button("go").Sound("none"))
	})
	m := tc.read()
	sounds, _ := m["sounds"].(map[string]any)
	if sounds["press"] != "/click.wav" {
		t.Fatalf("mount sounds = %v; want press -> /click.wav", m["sounds"])
	}
	root, _ := m["root"].(map[string]any)
	kids, _ := root["kids"].([]any)
	k0, _ := kids[0].(map[string]any)
	p, _ := k0["p"].(map[string]any)
	if p["sound"] != "none" {
		t.Fatalf("button props = %v; want sound none", p)
	}

	sess.Update(func() { sess.SetSounds(map[string]string{"press": "/other.wav", "toggle": "/t.wav"}) })
	patch := tc.read()
	ops, _ := patch["ops"].([]any)
	op, _ := ops[0].(map[string]any)
	tokens, _ := op["tokens"].(map[string]any)
	if len(ops) != 1 || op["op"] != "sounds" || tokens["press"] != "/other.wav" || tokens["toggle"] != "/t.wav" {
		t.Fatalf("live table op = %v", ops)
	}
}

func TestLoops(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.Loop("/alarm.wav")
		s.Loop("/alarm.wav")
		return Panel()
	})
	m := tc.read()
	loops, _ := m["loops"].([]any)
	if len(loops) != 1 || loops[0] != "/alarm.wav" {
		t.Fatalf("mount loops = %v; want [/alarm.wav]", m["loops"])
	}

	sess.Update(func() {
		sess.Loop("/alarm.wav")
		sess.Loop("/hum.wav")
	})
	p := tc.read()
	ops, _ := p["ops"].([]any)
	op, _ := ops[0].(map[string]any)
	if len(ops) != 1 || op["op"] != "play" || op["src"] != "/hum.wav" || op["loop"] != true {
		t.Fatalf("ops = %v; want one looping play of /hum.wav", ops)
	}

	sess.Update(func() { sess.Stop("/alarm.wav") })
	p = tc.read()
	ops, _ = p["ops"].([]any)
	op, _ = ops[0].(map[string]any)
	if op["op"] != "stop" || op["src"] != "/alarm.wav" {
		t.Fatalf("op = %v; want stop /alarm.wav", op)
	}

	sess.Update(func() { sess.StopAll() })
	p = tc.read()
	ops, _ = p["ops"].([]any)
	op, _ = ops[0].(map[string]any)
	if _, hasSrc := op["src"]; op["op"] != "stop" || hasSrc {
		t.Fatalf("op = %v; want a stop with no src", op)
	}
}

func TestMotion(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.SetMotion(MotionReduced)
		return Panel()
	})
	m := tc.read()
	if m["motion"] != "reduced" {
		t.Fatalf("mount motion = %v; want reduced", m["motion"])
	}

	sess.Update(func() { sess.SetMotion(MotionFull) })
	ops, _ := tc.read()["ops"].([]any)
	op, _ := ops[0].(map[string]any)
	if len(ops) != 1 || op["op"] != "motion" || op["motion"] != "full" {
		t.Fatalf("live motion op = %v", ops)
	}
}

func TestSubmitFocus(t *testing.T) {
	fired := make(chan string, 8)
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.OnFocus(func(focused bool) { fired <- fmt.Sprint("focus ", focused) })
		return Panel().Kids(TextField("").OnSubmit(func(v string) { fired <- "submit " + v }))
	})
	m := tc.read()
	id, seq := kidIDs(t, m)[0], seqOf(t, m)

	tc.eventValue(id, "submit", "hi", seq)
	expectFire(t, fired, "submit hi")
	tc.eventValue(id, "submit", "hi", seq)
	expectFire(t, fired, "submit hi")

	tc.eventValue(0, "focus", false, seq)
	expectFire(t, fired, "focus false")
	done := make(chan bool)
	sess.Update(func() { done <- sess.Focused() })
	if <-done {
		t.Fatal("Focused() still true after the client reported a blur")
	}
}

func TestTabKeep(t *testing.T) {
	type call struct {
		shift bool
		value string
		caret int
	}
	calls := make(chan call, 4)
	keep := true
	var sess *Session
	var field *TextFieldNode
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		field = TextField("").OnTab(func(shift bool, v string, caret int) bool {
			calls <- call{shift, v, caret}
			return keep
		})
		return Panel().Kids(field)
	})
	m := tc.read()
	id, seq := kidIDs(t, m)[0], seqOf(t, m)
	ev := map[string]any{"shift": false, "value": "ab", "caret": 1}

	tc.eventValue(id, "tab", ev, seq)
	if got := <-calls; got != (call{false, "ab", 1}) {
		t.Fatalf("handler got %+v", got)
	}
	keep = false
	ev["shift"] = true
	tc.eventValue(id, "tab", ev, seq)
	<-calls
	var op map[string]any
	for op == nil {
		ops, _ := tc.read()["ops"].([]any)
		for _, o := range ops {
			if om, _ := o.(map[string]any); om["cmd"] == "tabout" {
				op = om
			}
		}
	}
	if op["value"] != "-1" || int(op["id"].(float64)) != id {
		t.Fatalf("tabout op = %v; want value -1 for node %d", op, id)
	}

	done := make(chan any)
	sess.Update(func() { done <- field.props.get("value") })
	if v := <-done; v != "ab" {
		t.Fatalf("server value = %v; want the echoed text", v)
	}
}

func TestSpanClick(t *testing.T) {
	fired := make(chan string, 8)
	mount := func(s *Session) Node {
		return Panel().Kids(RichText(Span{Text: "see "}, Span{Text: "here", Action: "open"}).
			OnSpanClick(func(a string) { fired <- a }))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	tc.eventValue(kidIDs(t, m)[0], "span-click", "open", seqOf(t, m))
	expectFire(t, fired, "open")
}

func TestFonts(t *testing.T) {
	var sess *Session
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		s.AddFont("Body", "/fonts/body.ttf")
		s.AddFont("Body", "/fonts/body.ttf", "/fonts/body-italic.ttf")
		s.SetFonts("Body", "")
		return Panel()
	})
	m := tc.read()
	res, _ := m["resources"].(map[string]any)
	fonts, _ := res["fonts"].([]any)
	if len(fonts) != 1 {
		t.Fatalf("mount resources.fonts = %v; want one family", fonts)
	}
	fam, _ := fonts[0].(map[string]any)
	srcs, _ := fam["srcs"].([]any)
	if fam["family"] != "Body" || len(srcs) != 2 || srcs[0] != "/fonts/body.ttf" || srcs[1] != "/fonts/body-italic.ttf" {
		t.Fatalf("mount family = %v; want Body with both files once", fam)
	}
	defaults, _ := m["fonts"].(map[string]any)
	if defaults["ui"] != "Body" || defaults["mono"] != "" {
		t.Fatalf("mount fonts = %v; want ui Body, mono empty", defaults)
	}

	sess.Update(func() {
		sess.AddFont("Body", "/fonts/body.ttf", "/fonts/body-bold.ttf")
		sess.SetFonts("Body", "Code", "CJK")
	})
	p := tc.read()
	ops, _ := p["ops"].([]any)
	if len(ops) != 2 {
		t.Fatalf("patch ops = %v; want a resource op and a fonts op", ops)
	}
	op, _ := ops[0].(map[string]any)
	added, _ := op["fonts"].([]any)
	first, _ := added[0].(map[string]any)
	got, _ := first["srcs"].([]any)
	if op["op"] != "resource" || len(added) != 1 || first["family"] != "Body" || len(got) != 1 || got[0] != "/fonts/body-bold.ttf" {
		t.Fatalf("live font op = %v; want resource with only the new src", op)
	}
	op, _ = ops[1].(map[string]any)
	fallback, _ := op["fallback"].([]any)
	if op["op"] != "fonts" || op["ui"] != "Body" || op["mono"] != "Code" || len(fallback) != 1 || fallback[0] != "CJK" {
		t.Fatalf("live defaults op = %v; want fonts with ui Body, mono Code, fallback CJK", op)
	}
}

func TestRangeClamp(t *testing.T) {
	got := make(chan string, 8)
	rowsFn := func(start, end int) [][]string {
		got <- fmt.Sprintf("%d-%d", start, end)
		return [][]string{}
	}
	tc := dialSession(t, func(s *Session) Node {
		return Panel().Kids(
			Table([]Col{{Key: "id", Title: "ID"}}, 10).RowsFunc(rowsFn),
			Table([]Col{{Key: "id", Title: "ID"}}, 1_000_000_000).RowsFunc(rowsFn),
		)
	})
	m := tc.read()
	ids, seq := kidIDs(t, m), seqOf(t, m)

	tc.eventValue(ids[0], "visible-range", map[string]any{"start": -5, "end": 1e12}, seq)
	expectFire(t, got, "0-9")

	tc.eventValue(ids[1], "visible-range", map[string]any{"start": 0, "end": 1e12}, seq)
	expectFire(t, got, fmt.Sprintf("0-%d", maxRowWindow-1))
}

func TestToggleUnknown(t *testing.T) {
	fired := make(chan string, 8)
	items := []TreeItem{
		{Key: "a", Cells: []string{"a"}, Kids: []TreeItem{{Key: "a1", Cells: []string{"a1"}}}},
		{Key: "b", Cells: []string{"b"}},
	}
	tc := dialSession(t, func(s *Session) Node {
		return Panel().Kids(Tree([]Col{{Key: "n", Title: "N"}}, items).
			OnRowToggle(func(key string, expanded bool) { fired <- fmt.Sprint(key, " ", expanded) }))
	})
	m := tc.read()
	id, seq := kidIDs(t, m)[0], seqOf(t, m)

	for _, key := range []string{"zaphod", "b", "a1"} {
		tc.eventValue(id, "toggle", map[string]any{"key": key}, seq)
	}
	expectQuiet(t, fired)

	tc.eventValue(id, "toggle", map[string]any{"key": "a"}, seq)
	expectFire(t, fired, "a true")
}

func TestUpdateFull(t *testing.T) {
	done := make(chan string, 1)
	mount := func(s *Session) Node {
		return Panel().Kids(Button("go").OnClick(func() {
			for i := range 200 {
				s.Update(func() {
					if i == 199 {
						done <- "done"
					}
				})
			}
		}))
	}
	tc := dialSession(t, mount)
	m := tc.read()
	tc.event(kidIDs(t, m)[0], "click", seqOf(t, m))
	expectFire(t, done, "done")
}

func setKeys(t *testing.T, p map[string]any) []string {
	t.Helper()
	var keys []string
	ops, _ := p["ops"].([]any)
	for _, o := range ops {
		op, _ := o.(map[string]any)
		props, _ := op["p"].(map[string]any)
		for k := range props {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func TestSetSame(t *testing.T) {
	var sess *Session
	var box *CheckboxNode
	var label *LabelNode
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		label = Label("a")
		box = Checkbox("x", false).OnToggle(func(on bool) {
			box.SetChecked(on)
			label.SetText("a")
		})
		return Panel().Kids(box, label)
	})
	tc.read()

	sess.Update(func() {
		label.SetText("a")
		box.SetChecked(false)
	})
	p := tc.read()
	if got := setKeys(t, p); !slices.Equal(got, []string{wire.PropChecked}) {
		t.Fatalf("set %v; want only checked", got)
	}

	tc.eventValue(box.id, "toggle", true, seqOf(t, p))
	if got := setKeys(t, tc.read()); !slices.Equal(got, []string{wire.PropChecked}) {
		t.Fatalf("set %v; want only checked", got)
	}
}

func TestSetSlice(t *testing.T) {
	var sess *Session
	var text *RichTextNode
	spans := []Span{{Text: "a"}}
	tc := dialSession(t, func(s *Session) Node {
		sess = s
		text = RichText(spans...)
		return Panel().Kids(text)
	})
	tc.read()

	sess.Update(func() {
		spans[0].Text = "b"
		text.SetSpans(spans...)
	})
	if got := setKeys(t, tc.read()); !slices.Equal(got, []string{wire.PropSpans}) {
		t.Fatalf("set %v; want spans", got)
	}
}

func TestSetAny(t *testing.T) {
	type s struct{ X any }
	n := Label("a")
	n.SetProp("k", s{[]int{1}})
	n.SetProp("k", s{[]int{1}})
}

func TestThemeMerge(t *testing.T) {
	var ses *Session
	tc := dialSession(t, func(s *Session) Node {
		ses = s
		s.SetTheme(map[string]string{"accent": "#ff0000", "panel": "#101010"})
		s.SetMetrics(map[string]float64{"radius.control": 4, "row.height": 24})
		return Panel()
	})
	m := tc.read()
	sid, _ := m["sid"].(string)
	done := make(chan struct{})
	ses.Update(func() {
		ses.SetTheme(map[string]string{"accent": "#00ff00"})
		ses.SetMetrics(map[string]float64{"row.height": 30})
		close(done)
	})
	<-done
	tc.read()

	tc.redial(sid, -1)
	m = tc.read()
	if got := fmt.Sprint(m["theme"], m["metrics"]); got != "map[accent:#00ff00 panel:#101010] map[radius.control:4 row.height:30]" {
		t.Fatalf("a reload gets theme and metrics %s", got)
	}
}

func TestMountOneShots(t *testing.T) {
	tc := dialSession(t, func(s *Session) Node {
		s.SaveFile("a.txt", []byte("x"))
		s.WriteClipboard("hi")
		return Panel()
	})
	if m := tc.read(); m["t"] != "mount" {
		t.Fatalf("first message = %v; want mount", m["t"])
	}
	_ = tc.c.SetReadDeadline(time.Now().Add(time.Second))
	var m map[string]any
	if err := tc.c.ReadJSON(&m); err != nil {
		t.Fatalf("nothing after the mount: %v", err)
	}
	var got []string
	for _, op := range m["ops"].([]any) {
		got = append(got, fmt.Sprint(op.(map[string]any)["op"]))
	}
	if strings.Join(got, " ") != "save clipboard" {
		t.Fatalf("ops after the mount = %v; want save clipboard", got)
	}
}

func TestBoundsBeforeMount(t *testing.T) {
	got := make(chan string, 2)
	tc := dialSession(t, func(s *Session) Node {
		lbl := Label("x")
		lbl.Bounds(func(x, y, w, h float64) { got <- fmt.Sprint(x, y, w, h) })
		return Panel().Kids(lbl)
	})
	m := tc.read()
	id := kidIDs(t, m)[0]
	_ = tc.c.SetReadDeadline(time.Now().Add(time.Second))
	var p map[string]any
	if err := tc.c.ReadJSON(&p); err != nil {
		t.Fatalf("no bounds request after the mount: %v", err)
	}
	op, _ := p["ops"].([]any)[0].(map[string]any)
	if op["cmd"] != "bounds" || op["id"] != float64(id) {
		t.Fatalf("first op after the mount = %v; want a bounds request for node %d", op, id)
	}
	tc.eventValue(id, "bounds", map[string]any{"x": 1, "y": 2, "w": 3, "h": 4}, seqOf(t, p))
	expectFire(t, got, "1 2 3 4")
}
