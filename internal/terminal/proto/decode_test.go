package proto

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

func nodeTree(n nodeJSON) map[string]any {
	kids := []any{}
	for _, k := range n.Kids {
		kids = append(kids, nodeTree(k))
	}
	return map[string]any{"id": float64(n.ID), "type": string(n.Type), "p": n.P, "kids": kids}
}

func TestDecode(t *testing.T) {
	nodes := []string{
		`{"id":1,"type":"label","p":{"text":"plain","size":13,"wrap":true,"gap":null},"kids":[]}`,
		`{"id":2,"type":"panel","p":{},"kids":[{"id":3,"type":"label","p":{"text":"a"},"kids":[]},{"id":4,"type":"stack","p":{"axis":"h"},"kids":[{"id":5,"type":"button","p":{"text":"Go"},"kids":[]}]}]}`,
		`{"id":6,"type":"label","p":{"text":"quote \" slash \\ solidus \/ nl \n tab \t cr \r bs \b ff \f"},"kids":[]}`,
		`{"id":7,"type":"label","p":{"text":"\u003cb\u003e é \u00e9 😀 \ud83d\ude00 \ud800 \udc00 \ud800A ┌─┐"},"kids":[]}`,
		"{\"id\":8,\"type\":\"label\",\"p\":{\"text\":\"bad \xff utf8 \xe2\x82 end\"},\"kids\":[]}",
		`{"id":9,"type":"slider","p":{"a":0,"b":-0,"c":-7,"d":1023,"e":1024,"f":0.5,"g":-12.25,"h":1e3,"i":2E-2,"j":1.5e+2,"k":123456789012345678,"l":1.7976931348623157e308},"kids":[]}`,
		`{"id":10,"type":"table","p":{"on":["click","change"],"cols":[{"title":"A","width":120},{"title":"B"}],"nested":{"line:1":[1,2],"deep":[[],{},[[1]]]},"empty":"","t":true,"f":false},"kids":[]}`,
		" {\n\t\"id\" : 11 , \"type\" : \"label\" ,\r\n \"p\" : { \"text\" : \"spaced\" } , \"kids\" : [ ] } ",
		`{"id":12,"type":"label","p":{"text":"a","text":"last wins","#fff":"#fff","$tok":"$tok","fixed":"fixed"},"kids":[]}`,
	}
	for _, raw := range nodes {
		var want map[string]any
		if err := json.Unmarshal([]byte(raw), &want); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		var m serverMsg
		if err := newDecoder().decode([]byte(`{"t":"mount","seq":4,"root":`+raw+`}`), &m); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got := nodeTree(*m.Root); !reflect.DeepEqual(got, want) || m.T != wire.MsgMount || m.Seq != 4 {
			t.Errorf("%s\n got %#v\nwant %#v", raw, got, want)
		}
	}

	var m serverMsg
	patch := `{"t":"patch","seq":9,"focus":3,"sid":"abc","title":"Win","theme":{"accent":"#ff0000"},"menu":[{"title":"File","items":[{"title":"Open","id":2}]}],"ops":[
		{"op":"set","id":5,"p":{"text":"x"}},
		{"op":"insert","parent":2,"index":1,"node":{"id":8,"type":"label","p":{"text":"new"},"kids":[]}},
		{"op":"rows","id":6,"start":10,"reset":true,"rows":[["a","b\n"],[],["c"]]},
		{"op":"append","id":7,"text":"more \u00e9","spans":[{"text":"s","bold":true}]},
		{"op":"cmd","id":7,"cmd":"value","value":"v"},
		{"op":"theme","tokens":{"bg":"#000000"}},
		{"op":"title","title":"T"},
		{"op":"remove","id":8}]}`
	if err := newDecoder().decode([]byte(patch), &m); err != nil {
		t.Fatal(err)
	}
	if m.T != wire.MsgPatch || m.Seq != 9 || m.Focus != 3 || m.SID != "abc" || m.Title != "Win" || m.Theme["accent"] != "#ff0000" ||
		len(m.Menu) != 1 || m.Menu[0].Title != "File" || len(m.Menu[0].Items) != 1 || len(m.Ops) != 8 {
		t.Fatalf("message fields: %+v", m)
	}
	o := m.Ops
	checks := []bool{
		o[0].Op == wire.OpSet && o[0].ID == 5 && reflect.DeepEqual(o[0].P, props{"text": "x"}),
		o[1].Op == wire.OpInsert && o[1].Parent == 2 && o[1].Index == 1 && o[1].Node.ID == 8 && o[1].Node.Type == wire.Label && o[1].Node.P["text"] == "new",
		o[2].Op == wire.OpRows && o[2].ID == 6 && o[2].Start == 10 && o[2].Reset && reflect.DeepEqual(o[2].Rows, [][]string{{"a", "b\n"}, {}, {"c"}}),
		o[3].Op == wire.OpAppend && o[3].Text == "more é" && reflect.DeepEqual(o[3].Spans, []any{props{"text": "s", "bold": true}}),
		o[4].Cmd == wire.CmdValue && o[4].Value == "v",
		o[5].Tokens["bg"] == "#000000",
		o[6].Title == "T",
		o[7].Op == wire.OpRemove && o[7].ID == 8 && o[7].Title == "",
	}
	for i, ok := range checks {
		if !ok {
			t.Errorf("op %d decoded wrong: %+v %+v", i, o[i], o[i].rareOp)
		}
	}

	for _, bad := range []string{
		``, `{`, `{"t":"patch"`, `{"t":"patch"} x`, `{"t":"patch",}`, `{"t" "patch"}`, `{"t":patch}`,
		`{"t":"patch","seq":1.5}`, `{"t":"patch","seq":"1"}`, `{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":01}}]}`,
		`{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":1.}}]}`, `{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":"\x"}}]}`,
		`{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":"\u12"}}]}`, `{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":[1,]}}]}`,
		`{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":tru}}]}`, `{"t":"patch","ops":[{"op":"set","id":1,"p":{"a":1e999}}]}`,
		"{\"t\":\"patch\",\"ops\":[{\"op\":\"set\",\"id\":1,\"p\":{\"a\":\"line\nbreak\"}}]}", `{"t":"patch","title":{}}`,
	} {
		var m serverMsg
		if err := newDecoder().decode([]byte(bad), &m); err == nil {
			t.Errorf("%q decoded without an error", bad)
		}
	}
}

func TestTermLines(t *testing.T) {
	ui.ApplyTheme(map[string]string{"accent": "#112233"})
	u := ui.New()
	s := &Session{ui: u, mounted: true}
	s.store = NewNodeStore(s)
	dec := newDecoder()
	feed := func(raw string) {
		t.Helper()
		var m serverMsg
		if err := dec.decode([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		s.handle(&m)
	}
	feed(`{"t":"mount","seq":1,"root":{"id":1,"type":"termgrid","p":{
		"line:0":[{"x":0,"t":"ab","f":"#ff0000","bo":true},{"x":2,"t":"é\"┌","w":3,"b":"#00ff00","f":"$accent","u":true,"us":"curly","uc":"#0000ff"}],
		"line:2":[{"x":4,"t":"zz","it":true,"s":true,"fa":true,"f":"#ff0000"}]},"kids":[]}}`)
	g := s.store.ByID[1].(*ui.TermGrid)
	red, green, blue, accent := gfx.Hex("#ff0000"), gfx.Hex("#00ff00"), gfx.Hex("#0000ff"), gfx.Hex("#112233")
	want := map[int][]ui.TermRun{
		0: {
			{X: 0, Text: "ab", Fg: &red, Bold: true},
			{X: 2, Text: "é\"┌", Cells: 3, Fg: &accent, Bg: &green, Under: true, UnderStyle: "curly", UnderColor: &blue},
		},
		2: {{X: 4, Text: "zz", Fg: &red, Italic: true, Strike: true, Faint: true}},
	}
	if !reflect.DeepEqual(g.Lines, want) {
		t.Fatalf("mounted lines\n got %+v\nwant %+v", g.Lines, want)
	}
	feed(`{"t":"patch","seq":2,"ops":[{"op":"set","id":1,"p":{"line:0":[],"line:1":[{"x":1,"t":"new"}]}}]}`)
	want[0], want[1] = []ui.TermRun{}, []ui.TermRun{{X: 1, Text: "new"}}
	if !reflect.DeepEqual(g.Lines, want) {
		t.Fatalf("patched lines\n got %+v\nwant %+v", g.Lines, want)
	}
}
