package caution

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type setOp struct {
	id     int
	k      string
	v      any
	p      map[string]any
	merged props
}

func (o *setOp) MarshalJSON() ([]byte, error) {
	var w patchWriter
	return w.set(nil, o)
}

type appendOp struct {
	ID    int     `json:"id"`
	Op    wire.Op `json:"op"`
	Spans []Span  `json:"spans,omitempty"`
	Text  string  `json:"text,omitempty"`
}

type idOp struct {
	ID int     `json:"id"`
	Op wire.Op `json:"op"`
}

type insertOp struct {
	Index  int      `json:"index"`
	Node   nodeJSON `json:"node"`
	Op     wire.Op  `json:"op"`
	Parent int      `json:"parent"`
}

type moveOp struct {
	ID     int     `json:"id"`
	Index  int     `json:"index"`
	Op     wire.Op `json:"op"`
	Parent int     `json:"parent"`
}

type cmdOp struct {
	Cmd   wire.Cmd `json:"cmd"`
	ID    int      `json:"id"`
	Op    wire.Op  `json:"op"`
	Value any      `json:"value,omitempty"`
}

type rowsOp struct {
	ID    int        `json:"id"`
	Op    wire.Op    `json:"op"`
	Reset bool       `json:"reset"`
	Rows  [][]string `json:"rows"`
	Start int        `json:"start"`
}

type treeRowsOp struct {
	ID    int              `json:"id"`
	Meta  []map[string]any `json:"meta"`
	Op    wire.Op          `json:"op"`
	Reset bool             `json:"reset"`
	Rows  [][]string       `json:"rows"`
	Start int              `json:"start"`
}

type bareOp struct {
	Op wire.Op `json:"op"`
}

type tokensOp struct {
	Op     wire.Op           `json:"op"`
	Tokens map[string]string `json:"tokens"`
}

type metricsOp struct {
	Metrics map[string]float64 `json:"metrics"`
	Op      wire.Op            `json:"op"`
}

type saveOp struct {
	Data string  `json:"data"`
	Name string  `json:"name"`
	Op   wire.Op `json:"op"`
}

type textOp struct {
	Op   wire.Op `json:"op"`
	Text string  `json:"text"`
}

type titleOp struct {
	Op    wire.Op `json:"op"`
	Title string  `json:"title"`
}

type motionOp struct {
	Motion wire.Motion `json:"motion"`
	Op     wire.Op     `json:"op"`
}

type resourceOp struct {
	Fonts  []fontFamily `json:"fonts,omitempty"`
	Images []string     `json:"images,omitempty"`
	Op     wire.Op      `json:"op"`
	Sounds []string     `json:"sounds,omitempty"`
}

type fontsOp struct {
	Fallback []string `json:"fallback"`
	Mono     string   `json:"mono"`
	Op       wire.Op  `json:"op"`
	UI       string   `json:"ui"`
}

type srcOp struct {
	Loop bool    `json:"loop,omitempty"`
	Op   wire.Op `json:"op"`
	Src  string  `json:"src"`
}

type shortcutsOp struct {
	Op        wire.Op `json:"op"`
	Shortcuts []any   `json:"shortcuts"`
}

type idleOp struct {
	After int64   `json:"after"`
	Op    wire.Op `json:"op"`
}

type cookieOp struct {
	Cookie string  `json:"cookie"`
	Op     wire.Op `json:"op"`
}

type menuOp struct {
	Menu []any   `json:"menu"`
	Op   wire.Op `json:"op"`
}

type statusOp struct {
	Op     wire.Op        `json:"op"`
	Status map[string]any `json:"status"`
}

type windowOp struct {
	Op    wire.Op     `json:"op"`
	Value wire.Window `json:"value"`
}

type zoomOp struct {
	Op   wire.Op `json:"op"`
	Zoom float64 `json:"zoom"`
}

type textScaleOp struct {
	Op    wire.Op    `json:"op"`
	Scale [2]float64 `json:"scale"`
}

type captureOp struct {
	Op wire.Op `json:"op"`
	ID int     `json:"id"`
}

type openWindowOp struct {
	Op    wire.Op `json:"op"`
	Token string  `json:"token"`
	Title string  `json:"title,omitempty"`
	Frame [4]int  `json:"frame"`
}

type frameOp struct {
	Op    wire.Op `json:"op"`
	Frame [4]int  `json:"frame"`
}

type requestOp struct {
	Op  wire.Op             `json:"op"`
	Req *wire.ClientRequest `json:"req"`
}

type floatArrays map[string][]float32

func (a floatArrays) MarshalJSON() ([]byte, error) {
	names := make([]string, 0, len(a))
	for name := range a {
		names = append(names, name)
	}
	slices.Sort(names)
	return a.appendJSON(nil, names), nil
}

func (a floatArrays) appendJSON(buf []byte, names []string) []byte {
	buf = append(buf, '{')
	for i, name := range names {
		if i > 0 {
			buf = append(buf, ',')
		}
		quoted, _ := json.Marshal(name)
		buf = append(buf, quoted...)
		buf = append(buf, ':', '[')
		for j, v := range a[name] {
			if j > 0 {
				buf = append(buf, ',')
			}
			buf = appendFloat32(buf, v)
		}
		buf = append(buf, ']')
	}
	return append(buf, '}')
}

func appendFloat32(buf []byte, v float32) []byte {
	if n := int32(v); float32(n) == v && n > -1<<24 && n < 1<<24 && (n != 0 || !math.Signbit(float64(v))) {
		return strconv.AppendInt(buf, int64(n), 10)
	}
	abs := float32(math.Abs(float64(v)))
	if abs == 0 || abs >= 1e-6 && abs < 1e21 {
		return strconv.AppendFloat(buf, float64(v), 'f', -1, 32)
	}
	buf = strconv.AppendFloat(buf, float64(v), 'e', -1, 32)
	if n := len(buf); n >= 4 && buf[n-4] == 'e' && buf[n-3] == '-' && buf[n-2] == '0' {
		buf[n-2] = buf[n-1]
		buf = buf[:n-1]
	}
	return buf
}

type arraysOp struct {
	node  *Base
	names []string
}

func (o *arraysOp) MarshalJSON() ([]byte, error) {
	buf := append(make([]byte, 0, 64), `{"id":`...)
	buf = strconv.AppendInt(buf, int64(o.node.id), 10)
	buf = append(buf, `,"op":"set","p":{"arrays":`...)
	have, _ := o.node.props.get(wire.PropArrays).(floatArrays)
	slices.Sort(o.names)
	buf = have.appendJSON(buf, o.names)
	return append(buf, '}', '}'), nil
}

func (s *Session) offLoop() {
	if s.loop().waiting.Load() {
		clog.WarnOnce([2]any{"off loop", s.sid}, "caution: session %d: a node changed outside the session's loop; "+
			"make the change inside s.Update(func() { ... }) or the client may never see it", s.sid)
	}
}

func (s *Session) queueSet(id int, k string, v any) {
	s.offLoop()
	if n := s.nodes[id]; n != nil && (n.born > s.seq || n.kind.gated[k] != "" && !s.caps.has(n.kind.gated[k])) {
		return
	}
	if op := s.lastSet(id); op != nil {
		switch {
		case op.p != nil:
			op.p[k] = v
		case op.merged != nil:
			op.merged.put(k, v)
		case op.k == k:
			op.v = v
		default:
			op.merged = append(s.newMerged(), prop{op.k, op.v})
			op.merged.put(k, v)
			op.k, op.v = "", nil
		}
		return
	}
	s.ops = append(s.ops, s.newSet(setOp{id: id, k: k, v: v}))
}

const (
	setMergeSpan = 64
	keptOps      = 4096
)

func (s *Session) newSet(op setOp) *setOp {
	if len(s.sets) == cap(s.sets) {
		s.sets = make([]setOp, 0, min(max(2*cap(s.sets), 16), keptOps))
	}
	s.sets = append(s.sets, op)
	return &s.sets[len(s.sets)-1]
}

func (s *Session) newMerged() props {
	n := len(s.mergedSlab)
	if n+4 > cap(s.mergedSlab) {
		s.mergedSlab, n = make(props, 0, min(max(2*cap(s.mergedSlab), 64), keptOps)), 0
	}
	s.mergedSlab = s.mergedSlab[:n+4]
	return s.mergedSlab[n : n : n+4]
}

func (s *Session) dropOps() {
	clear(s.sets)
	s.sets = s.sets[:0]
	clear(s.mergedSlab)
	s.mergedSlab = s.mergedSlab[:0]
	clear(s.ops)
	s.ops = s.ops[:0]
	if cap(s.ops) > keptOps {
		s.ops = nil
	}
}

func (s *Session) lastSet(id int) *setOp {
	for i := len(s.ops) - 1; i >= 0 && i >= len(s.ops)-setMergeSpan; i-- {
		op, ok := s.ops[i].(*setOp)
		if !ok {
			break
		}
		if op.id == id {
			return op
		}
	}
	return nil
}

type ownUniforms map[string]float64

func (s *Session) queueUniforms(id int, k string, u map[string]float64, owned bool) {
	s.offLoop()
	if n := s.nodes[id]; n != nil && n.born > s.seq {
		return
	}
	if op := s.lastSet(id); op != nil && op.p == nil && op.merged == nil && op.k == k {
		switch have := op.v.(type) {
		case ownUniforms:
			maps.Copy(have, u)
			return
		case map[string]float64:
			merged := make(ownUniforms, len(have)+len(u))
			maps.Copy(merged, have)
			maps.Copy(merged, u)
			op.v = merged
			return
		}
	}
	var v any = u
	if owned {
		v = ownUniforms(u)
	}
	s.ops = append(s.ops, s.newSet(setOp{id: id, k: k, v: v}))
}

func (s *Session) warnNoArrays() {
	if !s.warnedArrays {
		s.warnedArrays = true
		clog.L.Warn().Msgf("caution: session %d: this client is older than shader arrays, so a shader that reads them will not draw", s.sid)
	}
}

func (s *Session) warnNoCap(k *nodeKind) {
	if s.warnedCaps[k.typ] {
		return
	}
	if s.warnedCaps == nil {
		s.warnedCaps = map[wire.Type]bool{}
	}
	s.warnedCaps[k.typ] = true
	clog.L.Warn().Msgf("caution: session %d: this client lacks the %s capability, so a %s node will not show", s.sid, k.cap, k.typ)
}

func (s *Session) queueArray(n *Base, name string) {
	if !s.caps.arrays {
		s.warnNoArrays()
	}
	if n.born > s.seq {
		return
	}
	for i := len(s.ops) - 1; i >= 0 && i >= len(s.ops)-setMergeSpan; i-- {
		if op, ok := s.ops[i].(*arraysOp); ok && op.node == n {
			if !slices.Contains(op.names, name) {
				op.names = append(op.names, name)
			}
			return
		}
	}
	s.ops = append(s.ops, &arraysOp{node: n, names: []string{name}})
}

func (s *Session) queueAppend(nd *Base, text string, spans []Span) {
	s.offLoop()
	if nd.born > s.seq {
		return
	}
	id := nd.id
	if n := len(s.ops); n > 0 {
		if last, ok := s.ops[n-1].(*appendOp); ok && last.ID == id && (text == "") == (last.Text == "") {
			last.Text += text
			last.Spans = append(last.Spans, spans...)
			return
		}
	}
	s.ops = append(s.ops, &appendOp{Op: wire.OpAppend, ID: id, Text: text, Spans: slices.Clone(spans)})
}

func (s *Session) queuePendingFocus() {
	if !s.focusPending {
		return
	}
	s.focusPending = false
	if s.focus != nil && s.focus.sess == s {
		s.queueCmd(s.focus.id, wire.CmdFocus, nil)
	}
}

func (s *Session) queueCmd(id int, cmd wire.Cmd, value any) {
	s.offLoop()
	s.ops = append(s.ops, cmdOp{Op: wire.OpCmd, ID: id, Cmd: cmd, Value: value})
}

func (s *Session) queueInsert(parent, index int, n *Base) {
	s.offLoop()
	s.ops = append(s.ops, insertOp{Op: wire.OpInsert, Parent: parent, Index: index, Node: n.toJSON()})
}

func (s *Session) queueMove(id, parent, index int) {
	s.offLoop()
	s.ops = append(s.ops, moveOp{Op: wire.OpMove, ID: id, Parent: parent, Index: index})
}

func (s *Session) queueRemove(id int) {
	s.offLoop()
	s.ops = append(s.ops, idOp{Op: wire.OpRemove, ID: id})
}

func (s *Session) queueRows(id, start int, rows [][]string, meta []map[string]any, reset bool) {
	if meta != nil {
		s.ops = append(s.ops, treeRowsOp{Op: wire.OpRows, ID: id, Start: start, Reset: reset, Rows: rows, Meta: meta})
		return
	}
	s.ops = append(s.ops, rowsOp{Op: wire.OpRows, ID: id, Start: start, Reset: reset, Rows: rows})
}
