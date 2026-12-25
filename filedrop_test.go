package caution

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func (tc *testClient) dropStart(x, y float64, files ...File) {
	tc.t.Helper()
	specs := []any{}
	for _, f := range files {
		specs = append(specs, map[string]any{"name": f.Name, "type": f.Type, "size": len(f.Data)})
	}
	tc.eventValue(0, "filedrop", map[string]any{"p": "start", "x": x, "y": y, "files": specs}, 0)
}

func (tc *testClient) dropData(i int, data []byte) {
	tc.t.Helper()
	tc.eventValue(0, "filedrop", map[string]any{"p": "data", "f": i, "b": base64.StdEncoding.EncodeToString(data)}, 0)
}

func (tc *testClient) dropEnd() {
	tc.t.Helper()
	tc.eventValue(0, "filedrop", map[string]any{"p": "end"}, 0)
}

func dropMount(fired chan string) MountFunc {
	return func(s *Session) Node {
		s.OnFileDrag(func(over bool) { fired <- fmt.Sprint("drag ", over) })
		s.OnFileDrop(func(files []File, x, y float64) {
			out := fmt.Sprintf("drop %v,%v", x, y)
			for _, f := range files {
				out += fmt.Sprintf(" %s|%s|%s", f.Name, f.Type, f.Data)
			}
			fired <- out
		})
		return Panel()
	}
}

func TestDropChunks(t *testing.T) {
	fired := make(chan string, 8)
	tc := dialSession(t, dropMount(fired))
	m := tc.read()
	if m["fileCap"] != float64(defaultMaxDropBytes) {
		t.Fatalf("mount fileCap = %v; want the default cap", m["fileCap"])
	}

	tc.eventValue(0, "filedrag", true, 0)
	expectFire(t, fired, "drag true")
	tc.eventValue(0, "filedrag", false, 0)
	expectFire(t, fired, "drag false")

	a := File{Name: "a.txt", Type: "text/plain", Data: []byte("hello world")}
	b := File{Name: "b.bin", Data: []byte{}}
	c := File{Name: "c.txt", Type: "text/plain", Data: []byte("tail")}
	tc.dropStart(12.5, 40, a, b, c)
	tc.dropData(0, a.Data[:5])
	tc.dropData(0, a.Data[5:])
	tc.dropData(2, c.Data)
	tc.dropEnd()
	expectFire(t, fired, "drop 12.5,40 a.txt|text/plain|hello world b.bin|| c.txt|text/plain|tail")
}

func TestDropRejects(t *testing.T) {
	fired := make(chan string, 8)
	tc := dialSessionOpts(t, dropMount(fired), Options{MaxDropBytes: 10})
	m := tc.read()
	sid, seq := m["sid"].(string), seqOf(t, m)

	over := File{Name: "big", Data: []byte("0123456789a")}
	tc.dropStart(1, 1, over)
	tc.dropData(0, over.Data)
	tc.dropEnd()
	expectQuiet(t, fired)

	split := []File{{Name: "x", Data: []byte("123456")}, {Name: "y", Data: []byte("123456")}}
	tc.dropStart(1, 1, split...)
	tc.dropEnd()
	expectQuiet(t, fired)

	tc.dropStart(1, 1, File{Name: "z", Data: []byte("abc")})
	tc.dropData(0, []byte("abcd"))
	tc.dropEnd()
	expectQuiet(t, fired)

	f := File{Name: "short", Data: []byte("abcdef")}
	tc.dropStart(1, 1, f)
	tc.dropData(0, f.Data[:3])
	tc.dropEnd()
	expectQuiet(t, fired)

	tc.dropStart(1, 1, f)
	tc.dropData(0, f.Data[:3])
	tc.redial(sid, seq)
	tc.read()
	tc.dropData(0, f.Data[3:])
	tc.dropEnd()
	expectQuiet(t, fired)

	ok := File{Name: "ok", Data: []byte("fits")}
	tc.dropStart(2, 3, ok)
	tc.dropData(0, ok.Data)
	tc.dropEnd()
	expectFire(t, fired, "drop 2,3 ok||fits")
}

func TestDropRoundTrip(t *testing.T) {
	fired := make(chan string, 4)
	var got []File
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		s.OnFileDrop(func(files []File, x, y float64) { got = files; fired <- fmt.Sprint("drop ", x, y) })
		return Panel()
	}, Options{MaxDropBytes: 3 << 20}))
	t.Cleanup(srv.Close)

	c := proto.NewSession(ui.New(), proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	for deadline := time.Now().Add(3 * time.Second); c.FileDropCap() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("mount never named the drop cap")
		}
		c.Pump()
		time.Sleep(5 * time.Millisecond)
	}
	if c.FileDropCap() != 3<<20 {
		t.Fatalf("cap = %d; want the server's", c.FileDropCap())
	}

	big := bytes.Repeat([]byte("0123456789abcdef"), (2*wire.MaxChunk+777)/16)
	c.NoteFileDrop([]proto.DropFile{
		{Name: "big.bin", Type: "application/octet-stream", Data: big},
		{Name: "empty"},
	}, 10, 20)
	expectFire(t, fired, "drop 10 20")
	if len(got) != 2 || got[0].Name != "big.bin" || got[0].Type != "application/octet-stream" ||
		!bytes.Equal(got[0].Data, big) || got[1].Name != "empty" || len(got[1].Data) != 0 {
		t.Fatalf("files = %d, first %q with %d bytes", len(got), got[0].Name, len(got[0].Data))
	}

	c.NoteFileDrop([]proto.DropFile{{Name: "over", Data: make([]byte, 3<<20+1)}}, 0, 0)
	expectQuiet(t, fired)
}

func TestLargePaste(t *testing.T) {
	pasteEv := func(n Node, v map[string]any) clientMsg {
		return clientMsg{T: wire.MsgEvent, Ev: wire.EvLargePaste, ID: n.Base().id, Seq: 1, Value: v}
	}
	start := func(size int) map[string]any {
		return map[string]any{"p": string(wire.DropStart), "size": float64(size)}
	}
	chunk := func(s string) map[string]any {
		return map[string]any{"p": string(wire.DropData), "b": base64.StdEncoding.EncodeToString([]byte(s))}
	}
	end := map[string]any{"p": string(wire.DropEnd)}

	var got []string
	field := TextArea("").OnLargePaste(func(text string) string {
		got = append(got, text)
		return ""
	})
	s := liveSession(Panel().Kids(field))
	s.maxDropBytes = defaultMaxDropBytes

	s.dispatch(pasteEv(field, start(defaultMaxDropBytes)))
	s.dispatch(pasteEv(field, chunk("abc")))
	s.dispatch(pasteEv(field, end))
	if len(got) != 0 {
		t.Fatalf("a paste shorter than its declared size was delivered: %q", got)
	}

	s.dispatch(pasteEv(field, start(6)))
	s.dispatch(pasteEv(field, chunk("abc")))
	s.dispatch(pasteEv(field, chunk("def")))
	s.dispatch(pasteEv(field, end))
	if len(got) != 1 || got[0] != "abcdef" {
		t.Fatalf("whole paste: got %q, want abcdef", got)
	}
}

func TestPasteAssembly(t *testing.T) {
	chunk := func(s string) map[string]any {
		return map[string]any{"p": string(wire.DropData), "b": base64.StdEncoding.EncodeToString([]byte(s))}
	}
	start := func(n int) map[string]any { return map[string]any{"p": string(wire.DropStart), "size": float64(n)} }
	end := map[string]any{"p": string(wire.DropEnd)}

	var p pasteAssembly
	p.apply(7, start(6), 10)
	p.apply(7, chunk("abc"), 10)
	p.apply(7, chunk("def"), 10)
	if text, ok := p.apply(7, end, 10); !ok || text != "abcdef" {
		t.Fatalf("whole paste: got %q, %v; want abcdef", text, ok)
	}

	p.apply(7, start(11), 10)
	p.apply(7, chunk("abcdefghijk"), 10)
	if _, ok := p.apply(7, end, 10); ok {
		t.Fatal("paste over the cap was delivered")
	}

	p.apply(7, start(3), 10)
	p.apply(7, chunk("abcd"), 10)
	if _, ok := p.apply(7, end, 10); ok {
		t.Fatal("paste longer than its declared size was delivered")
	}

	p.apply(7, start(3), 10)
	p.apply(8, chunk("abc"), 10)
	if _, ok := p.apply(7, end, 10); ok {
		t.Fatal("paste with a chunk from another field was delivered")
	}
}
