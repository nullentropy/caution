package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/ui"
	"github.com/nullentropy/caution/wire"
)

const (
	maxDepth   = 10000
	internMax  = 4096
	internLen  = 24
	boxedCount = 1024
	colorsMax  = 4096
)

var boxed = func() (t [boxedCount]any) {
	for i := range t {
		t[i] = float64(i)
	}
	return
}()

var noRare rareOp

type termLine struct {
	runs   []ui.TermRun
	tokens []termToken
}

type termToken struct {
	run   int
	field termField
	name  string
}

type termField uint8

const (
	termFg termField = iota
	termBg
	termUnder
)

type decoder struct {
	b      []byte
	i      int
	depth  int
	seen   map[string]string
	colors map[string]*gfx.Color
	nodes  []nodeJSON
	ops    []patchOp
	runs   []ui.TermRun
	text   []byte
	cuts   []int
}

func newDecoder() *decoder {
	return &decoder{seen: map[string]string{}, colors: map[string]*gfx.Color{}}
}

func (d *decoder) decode(data []byte, m *serverMsg) error {
	d.b, d.i, d.depth = data, 0, 0
	if err := d.msg(m); err != nil {
		return err
	}
	d.ws()
	if d.i != len(d.b) {
		return d.bad("data after the message")
	}
	return nil
}

func (d *decoder) bad(what string) error {
	return fmt.Errorf("%s at byte %d", what, d.i)
}

func (d *decoder) ws() {
	for d.i < len(d.b) {
		switch d.b[d.i] {
		case ' ', '\t', '\r', '\n':
			d.i++
		default:
			return
		}
	}
}

func (d *decoder) peek() byte {
	d.ws()
	if d.i < len(d.b) {
		return d.b[d.i]
	}
	return 0
}

func (d *decoder) word(s string) bool {
	d.ws()
	if len(d.b)-d.i >= len(s) && string(d.b[d.i:d.i+len(s)]) == s {
		d.i += len(s)
		return true
	}
	return false
}

func (d *decoder) null() bool { return d.word("null") }

func (d *decoder) open(c byte) error {
	if d.peek() != c {
		return d.bad("expected " + string(c))
	}
	d.i++
	if d.depth++; d.depth > maxDepth {
		return errors.New("nested too deeply")
	}
	return nil
}

func (d *decoder) more(end byte, first bool) (bool, error) {
	switch c := d.peek(); {
	case c == end:
		d.i++
		d.depth--
		return false, nil
	case first:
		return true, nil
	case c == ',':
		d.i++
		return true, nil
	}
	return false, d.bad("expected , or " + string(end))
}

func (d *decoder) colon() error {
	if d.peek() != ':' {
		return d.bad("expected :")
	}
	d.i++
	return nil
}

func (d *decoder) span() ([]byte, bool, error) {
	if d.peek() != '"' {
		return nil, false, d.bad("expected a string")
	}
	d.i++
	start, escaped, ascii := d.i, false, true
	for d.i < len(d.b) {
		switch c := d.b[d.i]; {
		case c == '"':
			d.i++
			raw := d.b[start : d.i-1]
			return raw, !escaped && (ascii || utf8.Valid(raw)), nil
		case c == '\\':
			escaped = true
			d.i += 2
		case c < 0x20:
			return nil, false, d.bad("control character in string")
		default:
			ascii = ascii && c < utf8.RuneSelf
			d.i++
		}
	}
	return nil, false, d.bad("unterminated string")
}

func (d *decoder) str() (string, error) {
	raw, plain, err := d.span()
	if err != nil {
		return "", err
	}
	if !plain {
		out, err := unquote(nil, raw)
		return string(out), err
	}
	if enumLike(raw) {
		return d.intern(raw), nil
	}
	return string(raw), nil
}

func (d *decoder) key() (string, error) {
	raw, plain, err := d.span()
	if err != nil {
		return "", err
	}
	if !plain {
		out, err := unquote(nil, raw)
		return string(out), err
	}
	return d.intern(raw), nil
}

func (d *decoder) intern(raw []byte) string {
	if s, ok := d.seen[string(raw)]; ok {
		return s
	}
	s := string(raw)
	if len(raw) <= internLen {
		if len(d.seen) >= internMax {
			clear(d.seen)
		}
		d.seen[s] = s
	}
	return s
}

func enumLike(raw []byte) bool {
	if len(raw) == 0 || len(raw) > internLen {
		return false
	}
	if raw[0] == '#' || raw[0] == '$' {
		return true
	}
	for _, c := range raw {
		if (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

func unquote(out, raw []byte) ([]byte, error) {
	out = slices.Grow(out, len(raw))
	for i := 0; i < len(raw); {
		c := raw[i]
		if c != '\\' {
			if c < utf8.RuneSelf {
				out = append(out, c)
				i++
				continue
			}
			r, n := utf8.DecodeRune(raw[i:])
			out = utf8.AppendRune(out, r)
			i += n
			continue
		}
		if i+1 >= len(raw) {
			return out, errors.New("bad escape in string")
		}
		i += 2
		switch raw[i-1] {
		case '"', '\\', '/':
			out = append(out, raw[i-1])
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			r, ok := hex4(raw[i:])
			if !ok {
				return out, errors.New("bad \\u escape in string")
			}
			i += 4
			if utf16.IsSurrogate(r) {
				lo, ok := rune(0), false
				if i+6 <= len(raw) && raw[i] == '\\' && raw[i+1] == 'u' {
					lo, ok = hex4(raw[i+2:])
				}
				if pair := utf16.DecodeRune(r, lo); ok && pair != utf8.RuneError {
					r = pair
					i += 6
				} else {
					r = utf8.RuneError
				}
			}
			out = utf8.AppendRune(out, r)
		default:
			return out, errors.New("bad escape in string")
		}
	}
	return out, nil
}

func hex4(b []byte) (rune, bool) {
	if len(b) < 4 {
		return 0, false
	}
	var r rune
	for _, c := range b[:4] {
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c -= 'a' - 10
		case c >= 'A' && c <= 'F':
			c -= 'A' - 10
		default:
			return 0, false
		}
		r = r<<4 | rune(c)
	}
	return r, true
}

func (d *decoder) numSpan() (raw []byte, whole int, isWhole bool, err error) {
	d.ws()
	start := d.i
	neg := d.i < len(d.b) && d.b[d.i] == '-'
	if neg {
		d.i++
	}
	digits := d.i
	for d.i < len(d.b) && d.b[d.i] >= '0' && d.b[d.i] <= '9' {
		whole = whole*10 + int(d.b[d.i]-'0')
		d.i++
	}
	n := d.i - digits
	if n == 0 || (n > 1 && d.b[digits] == '0') {
		return nil, 0, false, d.bad("expected a number")
	}
	isWhole = n <= 15
	if d.i < len(d.b) && d.b[d.i] == '.' {
		isWhole = false
		d.i++
		frac := d.i
		for d.i < len(d.b) && d.b[d.i] >= '0' && d.b[d.i] <= '9' {
			d.i++
		}
		if d.i == frac {
			return nil, 0, false, d.bad("expected a number")
		}
	}
	if d.i < len(d.b) && (d.b[d.i] == 'e' || d.b[d.i] == 'E') {
		isWhole = false
		d.i++
		if d.i < len(d.b) && (d.b[d.i] == '+' || d.b[d.i] == '-') {
			d.i++
		}
		exp := d.i
		for d.i < len(d.b) && d.b[d.i] >= '0' && d.b[d.i] <= '9' {
			d.i++
		}
		if d.i == exp {
			return nil, 0, false, d.bad("expected a number")
		}
	}
	if neg {
		isWhole = isWhole && whole != 0
		whole = -whole
	}
	return d.b[start:d.i], whole, isWhole, nil
}

func (d *decoder) num() (any, error) {
	raw, whole, isWhole, err := d.numSpan()
	if err != nil {
		return nil, err
	}
	if isWhole {
		if whole >= 0 && whole < boxedCount {
			return boxed[whole], nil
		}
		return float64(whole), nil
	}
	f, err := strconv.ParseFloat(string(raw), 64)
	if err != nil {
		return nil, d.bad("number out of range")
	}
	return f, nil
}

func (d *decoder) integer() (int, error) {
	if d.null() {
		return 0, nil
	}
	raw, whole, isWhole, err := d.numSpan()
	if err != nil {
		return 0, err
	}
	if isWhole {
		return whole, nil
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0, d.bad("expected a whole number")
	}
	return int(n), nil
}

func (d *decoder) boolean() (bool, error) {
	switch {
	case d.word("true"):
		return true, nil
	case d.word("false"), d.null():
		return false, nil
	}
	return false, d.bad("expected true or false")
}

func (d *decoder) strOrNull() (string, error) {
	if d.null() {
		return "", nil
	}
	return d.str()
}

func (d *decoder) value() (any, error) {
	switch c := d.peek(); {
	case c == '"':
		return d.str()
	case c == '{':
		return d.object(false)
	case c == '[':
		return d.list()
	case c == 't' || c == 'f':
		return d.boolean()
	case c == 'n':
		if d.null() {
			return nil, nil
		}
	case c == '-' || (c >= '0' && c <= '9'):
		return d.num()
	}
	return nil, d.bad("expected a value")
}

func (d *decoder) list() ([]any, error) {
	if err := d.open('['); err != nil {
		return nil, err
	}
	out := []any{}
	for first := true; ; first = false {
		if ok, err := d.more(']', first); err != nil || !ok {
			return out, err
		}
		v, err := d.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

func (d *decoder) object(node bool) (props, error) {
	if err := d.open('{'); err != nil {
		return nil, err
	}
	out := props{}
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			return out, err
		}
		k, err := d.key()
		if err != nil {
			return nil, err
		}
		if err := d.colon(); err != nil {
			return nil, err
		}
		var v any
		switch {
		case !node:
			v, err = d.value()
		case k == wire.PropUniforms && d.peek() == '{':
			v, err = d.floatSet()
		case k == wire.PropArrays && d.peek() == '{':
			v, err = d.floatArrays()
		case strings.HasPrefix(k, wire.PropLinePrefix) && d.peek() == '[':
			v, err = d.termLine()
		default:
			v, err = d.value()
		}
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
}

type floatSet struct {
	names  []string
	values []float32
}

type floatArray struct {
	name   string
	values []float32
}

func (d *decoder) float() (float32, error) {
	raw, whole, isWhole, err := d.numSpan()
	if err != nil {
		return 0, err
	}
	if isWhole {
		return float32(whole), nil
	}
	f, err := strconv.ParseFloat(string(raw), 32)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, d.bad("expected a number")
	}
	return float32(f), nil
}

func (d *decoder) floatSet() (floatSet, error) {
	var out floatSet
	if err := d.open('{'); err != nil {
		return out, err
	}
	if end := bytes.IndexByte(d.b[d.i:], '}'); end > 0 {
		n := bytes.Count(d.b[d.i:d.i+end], []byte{','}) + 1
		out.names, out.values = make([]string, 0, n), make([]float32, 0, n)
	}
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			return out, err
		}
		k, err := d.key()
		if err != nil {
			return out, err
		}
		if err := d.colon(); err != nil {
			return out, err
		}
		if c := d.peek(); c != '-' && (c < '0' || c > '9') {
			if err := d.skip(); err != nil {
				return out, err
			}
			continue
		}
		f, err := d.float()
		if err != nil {
			return out, err
		}
		out.names, out.values = append(out.names, k), append(out.values, f)
	}
}

func (d *decoder) floatArrays() ([]floatArray, error) {
	var out []floatArray
	if err := d.open('{'); err != nil {
		return nil, err
	}
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			return out, err
		}
		k, err := d.key()
		if err != nil {
			return nil, err
		}
		if err := d.colon(); err != nil {
			return nil, err
		}
		if d.peek() != '[' {
			if err := d.skip(); err != nil {
				return nil, err
			}
			continue
		}
		if err := d.open('['); err != nil {
			return nil, err
		}
		end := bytes.IndexByte(d.b[d.i:], ']')
		values := make([]float32, 0, bytes.Count(d.b[d.i:d.i+max(end, 0)], []byte{','})+1)
		for first := true; ; first = false {
			ok, err := d.more(']', first)
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			f, err := d.float()
			if err != nil {
				return nil, err
			}
			values = append(values, f)
		}
		out = append(out, floatArray{name: k, values: values})
	}
}

func (d *decoder) props() (props, error) {
	if d.null() {
		return nil, nil
	}
	return d.object(true)
}

func (d *decoder) termLine() (termLine, error) {
	var line termLine
	if err := d.open('['); err != nil {
		return line, err
	}
	d.runs, d.text, d.cuts = d.runs[:0], d.text[:0], d.cuts[:0]
	for first := true; ; first = false {
		ok, err := d.more(']', first)
		if err != nil {
			return line, err
		}
		if !ok {
			break
		}
		var r ui.TermRun
		at := len(d.text)
		if err := d.open('{'); err != nil {
			return line, err
		}
		for first := true; ; first = false {
			ok, err := d.more('}', first)
			if err != nil {
				return line, err
			}
			if !ok {
				break
			}
			raw, _, err := d.span()
			if err != nil {
				return line, err
			}
			if err := d.colon(); err != nil {
				return line, err
			}
			switch string(raw) {
			case "x":
				r.X, err = d.integer()
			case "w":
				r.Cells, err = d.integer()
			case "t":
				d.text = d.text[:at]
				err = d.appendText()
			case "f":
				r.Fg, err = d.termColor(&line, termFg)
			case "b":
				r.Bg, err = d.termColor(&line, termBg)
			case "uc":
				r.UnderColor, err = d.termColor(&line, termUnder)
			case "us":
				r.UnderStyle, err = d.strOrNull()
			case "bo":
				r.Bold, err = d.boolean()
			case "it":
				r.Italic, err = d.boolean()
			case "u":
				r.Under, err = d.boolean()
			case "s":
				r.Strike, err = d.boolean()
			case "fa":
				r.Faint, err = d.boolean()
			default:
				err = d.skip()
			}
			if err != nil {
				return line, err
			}
		}
		d.runs = append(d.runs, r)
		d.cuts = append(d.cuts, at, len(d.text))
	}
	all := string(d.text)
	line.runs = make([]ui.TermRun, len(d.runs))
	copy(line.runs, d.runs)
	for i := range line.runs {
		line.runs[i].Text = all[d.cuts[2*i]:d.cuts[2*i+1]]
	}
	return line, nil
}

func (d *decoder) appendText() error {
	if d.null() {
		return nil
	}
	raw, plain, err := d.span()
	if err != nil {
		return err
	}
	if plain {
		d.text = append(d.text, raw...)
		return nil
	}
	d.text, err = unquote(d.text, raw)
	return err
}

func (d *decoder) termColor(line *termLine, field termField) (*gfx.Color, error) {
	if d.null() {
		return nil, nil
	}
	raw, plain, err := d.span()
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	if !plain || raw[0] == '$' {
		name, err := unquote(nil, raw)
		line.tokens = append(line.tokens, termToken{run: len(d.runs), field: field, name: string(name)})
		return nil, err
	}
	if c, ok := d.colors[string(raw)]; ok {
		return c, nil
	}
	if len(d.colors) >= colorsMax {
		clear(d.colors)
	}
	c := color(string(raw))
	d.colors[string(raw)] = c
	return c, nil
}

func (d *decoder) skip() error {
	switch c := d.peek(); c {
	case '"':
		_, _, err := d.span()
		return err
	case '{', '[':
		end := c + 2
		if err := d.open(c); err != nil {
			return err
		}
		for first := true; ; first = false {
			if ok, err := d.more(end, first); err != nil || !ok {
				return err
			}
			if c == '{' {
				if _, _, err := d.span(); err != nil {
					return err
				}
				if err := d.colon(); err != nil {
					return err
				}
			}
			if err := d.skip(); err != nil {
				return err
			}
		}
	}
	_, err := d.value()
	return err
}

func (d *decoder) keep(rest []byte, key []byte) ([]byte, error) {
	d.ws()
	start := d.i
	if err := d.skip(); err != nil {
		return rest, err
	}
	if len(rest) == 0 {
		rest = append(rest, '{')
	} else {
		rest = append(rest, ',')
	}
	rest = append(rest, '"')
	rest = append(rest, key...)
	rest = append(rest, '"', ':')
	return append(rest, d.b[start:d.i]...), nil
}

func fill(rest []byte, into any) error {
	if len(rest) == 0 {
		return nil
	}
	return json.Unmarshal(append(rest, '}'), into)
}

func (d *decoder) msg(m *serverMsg) error {
	if err := d.open('{'); err != nil {
		return err
	}
	var rest []byte
	for first := true; ; first = false {
		ok, err := d.more('}', first)
		if err != nil {
			return err
		}
		if !ok {
			return fill(rest, m)
		}
		raw, _, err := d.span()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		switch string(raw) {
		case "t":
			var s string
			s, err = d.strOrNull()
			m.T = wire.Msg(s)
		case "seq":
			m.Seq, err = d.integer()
		case "focus":
			m.Focus, err = d.integer()
		case "sid":
			m.SID, err = d.strOrNull()
		case "root":
			if !d.null() {
				m.Root = &nodeJSON{}
				err = d.node(m.Root)
			}
		case "ops":
			m.Ops, err = d.opList()
		default:
			rest, err = d.keep(rest, raw)
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) node(n *nodeJSON) error {
	if err := d.open('{'); err != nil {
		return err
	}
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			return err
		}
		raw, _, err := d.span()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		switch string(raw) {
		case "id":
			n.ID, err = d.integer()
		case "type":
			var s string
			s, err = d.strOrNull()
			n.Type = wire.Type(s)
		case "p":
			n.P, err = d.props()
		case "kids":
			n.Kids, err = d.kids()
		default:
			err = d.skip()
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) kids() ([]nodeJSON, error) {
	if d.null() {
		return nil, nil
	}
	if err := d.open('['); err != nil {
		return nil, err
	}
	mark := len(d.nodes)
	for first := true; ; first = false {
		ok, err := d.more(']', first)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		var n nodeJSON
		if err := d.node(&n); err != nil {
			return nil, err
		}
		d.nodes = append(d.nodes, n)
	}
	out := slices.Clone(d.nodes[mark:])
	clear(d.nodes[mark:])
	d.nodes = d.nodes[:mark]
	return out, nil
}

func (d *decoder) opList() ([]patchOp, error) {
	if d.null() {
		return nil, nil
	}
	if err := d.open('['); err != nil {
		return nil, err
	}
	mark := len(d.ops)
	for first := true; ; first = false {
		ok, err := d.more(']', first)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		var op patchOp
		if err := d.op(&op); err != nil {
			return nil, err
		}
		d.ops = append(d.ops, op)
	}
	out := slices.Clone(d.ops[mark:])
	clear(d.ops[mark:])
	d.ops = d.ops[:mark]
	return out, nil
}

func (d *decoder) op(op *patchOp) error {
	if err := d.open('{'); err != nil {
		return err
	}
	op.rareOp = &noRare
	rare := func() *rareOp {
		if op.rareOp == &noRare {
			op.rareOp = &rareOp{}
		}
		return op.rareOp
	}
	var rest []byte
	for first := true; ; first = false {
		ok, err := d.more('}', first)
		if err != nil {
			return err
		}
		if !ok {
			if len(rest) == 0 {
				return nil
			}
			return fill(rest, rare())
		}
		raw, _, err := d.span()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		var s string
		switch string(raw) {
		case "op":
			s, err = d.strOrNull()
			op.Op = wire.Op(s)
		case "id":
			op.ID, err = d.integer()
		case "parent":
			op.Parent, err = d.integer()
		case "index":
			op.Index, err = d.integer()
		case "start":
			op.Start, err = d.integer()
		case "reset":
			op.Reset, err = d.boolean()
		case "p":
			op.P, err = d.props()
		case "node":
			if !d.null() {
				op.Node = &nodeJSON{}
				err = d.node(op.Node)
			}
		case "text":
			rare().Text, err = d.strOrNull()
		case "value":
			rare().Value, err = d.strOrNull()
		case "data":
			rare().Data, err = d.strOrNull()
		case "cmd":
			s, err = d.strOrNull()
			rare().Cmd = wire.Cmd(s)
		case "rows":
			rare().Rows, err = d.rows()
		case "spans":
			if !d.null() {
				rare().Spans, err = d.list()
			}
		default:
			rest, err = d.keep(rest, raw)
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) rows() ([][]string, error) {
	if d.null() {
		return nil, nil
	}
	if err := d.open('['); err != nil {
		return nil, err
	}
	out := [][]string{}
	for first := true; ; first = false {
		if ok, err := d.more(']', first); err != nil || !ok {
			return out, err
		}
		if d.null() {
			out = append(out, nil)
			continue
		}
		if err := d.open('['); err != nil {
			return nil, err
		}
		row := []string{}
		for first := true; ; first = false {
			ok, err := d.more(']', first)
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			cell, err := d.strOrNull()
			if err != nil {
				return nil, err
			}
			row = append(row, cell)
		}
		out = append(out, row)
	}
}
