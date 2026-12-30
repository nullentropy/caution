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
	colorLen   = 32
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
	clear(d.nodes)
	clear(d.ops)
	d.nodes, d.ops = d.nodes[:0], d.ops[:0]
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
			if d.i+1 >= len(d.b) {
				return nil, false, d.bad("unterminated string")
			}
			switch d.b[d.i+1] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				d.i += 2
			case 'u':
				if _, ok := hex4(d.b[d.i+2:]); !ok {
					return nil, false, d.bad("bad \\u escape in string")
				}
				d.i += 6
			default:
				return nil, false, d.bad("bad escape in string")
			}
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

func (d *decoder) name() ([]byte, error) {
	raw, plain, err := d.span()
	if err != nil || plain {
		return raw, err
	}
	return unquote(nil, raw)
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

func (d *decoder) integer(cur int) (int, error) {
	if d.null() {
		return cur, nil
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

func (d *decoder) boolean(cur bool) (bool, error) {
	switch {
	case d.word("true"):
		return true, nil
	case d.word("false"):
		return false, nil
	case d.null():
		return cur, nil
	}
	return false, d.bad("expected true or false")
}

func (d *decoder) strOr(cur string) (string, error) {
	if d.null() {
		return cur, nil
	}
	return d.str()
}

func (d *decoder) value() (any, error) {
	switch c := d.peek(); {
	case c == '"':
		return d.str()
	case c == '{':
		return d.object(nil, false)
	case c == '[':
		return d.list()
	case c == 't' || c == 'f':
		return d.boolean(false)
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

func (d *decoder) object(into props, node bool) (props, error) {
	if err := d.open('{'); err != nil {
		return nil, err
	}
	out := into
	if out == nil {
		out = props{}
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
	f, err := strconv.ParseFloat(string(raw), 64)
	if err != nil {
		return 0, d.bad("number out of range")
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
	var drop map[string]int
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			if drop != nil {
				j := 0
				for i, name := range out.names {
					if at, ok := drop[name]; !ok || i >= at {
						out.names[j], out.values[j] = name, out.values[i]
						j++
					}
				}
				out.names, out.values = out.names[:j], out.values[:j]
			}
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
			if _, err := d.value(); err != nil {
				return out, err
			}
			if drop == nil {
				drop = map[string]int{}
			}
			drop[k] = len(out.names)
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
	var drop map[string]int
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			if drop != nil {
				j := 0
				for i, a := range out {
					if at, ok := drop[a.name]; !ok || i >= at {
						out[j] = a
						j++
					}
				}
				out = out[:j]
			}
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
			if _, err := d.value(); err != nil {
				return nil, err
			}
			if drop == nil {
				drop = map[string]int{}
			}
			drop[k] = len(out)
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
			if c := d.peek(); c != '-' && (c < '0' || c > '9') {
				if _, err := d.value(); err != nil {
					return nil, err
				}
				values = append(values, 0)
				continue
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

func (d *decoder) props(into props) (props, error) {
	if d.null() {
		return nil, nil
	}
	return d.object(into, true)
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
		if d.null() {
			d.runs = append(d.runs, r)
			d.cuts = append(d.cuts, at, at)
			continue
		}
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
			raw, err := d.name()
			if err != nil {
				return line, err
			}
			if err := d.colon(); err != nil {
				return line, err
			}
			switch string(raw) {
			case "x":
				r.X, err = d.integer(r.X)
			case "w":
				r.Cells, err = d.integer(r.Cells)
			case "t":
				if !d.null() {
					d.text = d.text[:at]
					err = d.appendText()
				}
			case "f":
				r.Fg, err = d.termColor(&line, termFg)
			case "b":
				r.Bg, err = d.termColor(&line, termBg)
			case "uc":
				r.UnderColor, err = d.termColor(&line, termUnder)
			case "us":
				r.UnderStyle, err = d.strOr(r.UnderStyle)
			case "bo":
				r.Bold, err = d.boolean(r.Bold)
			case "it":
				r.Italic, err = d.boolean(r.Italic)
			case "u":
				r.Under, err = d.boolean(r.Under)
			case "s":
				r.Strike, err = d.boolean(r.Strike)
			case "fa":
				r.Faint, err = d.boolean(r.Faint)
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
	var raw []byte
	if !d.null() {
		var err error
		if raw, err = d.name(); err != nil {
			return nil, err
		}
	}
	run := len(d.runs)
	for i := len(line.tokens) - 1; i >= 0 && line.tokens[i].run == run; i-- {
		if line.tokens[i].field == field {
			line.tokens = slices.Delete(line.tokens, i, i+1)
		}
	}
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[0] == '$' {
		line.tokens = append(line.tokens, termToken{run: run, field: field, name: string(raw)})
		return nil, nil
	}
	if c, ok := d.colors[string(raw)]; ok {
		return c, nil
	}
	if len(raw) > colorLen {
		return color(string(raw)), nil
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
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		_, _, _, err := d.numSpan()
		return err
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
	k, err := json.Marshal(string(key))
	if err != nil {
		return rest, err
	}
	rest = append(rest, k...)
	rest = append(rest, ':')
	return append(rest, d.b[start:d.i]...), nil
}

func fill(rest []byte, into any) error {
	if len(rest) == 0 {
		return nil
	}
	return json.Unmarshal(append(rest, '}'), into)
}

func (d *decoder) msg(m *serverMsg) error {
	if d.null() {
		return nil
	}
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
		raw, err := d.name()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		var s string
		switch string(raw) {
		case "t":
			s, err = d.strOr(string(m.T))
			m.T = wire.Msg(s)
		case "seq":
			m.Seq, err = d.integer(m.Seq)
		case "focus":
			m.Focus, err = d.integer(m.Focus)
		case "sid":
			m.SID, err = d.strOr(m.SID)
		case "root":
			m.Root, err = d.nodePtr(m.Root)
		case "ops":
			m.Ops, err = d.opList(m.Ops)
		default:
			rest, err = d.keep(rest, raw)
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) nodePtr(n *nodeJSON) (*nodeJSON, error) {
	if d.null() {
		return nil, nil
	}
	if n == nil {
		n = &nodeJSON{}
	}
	return n, d.node(n)
}

func (d *decoder) node(n *nodeJSON) error {
	if d.null() {
		return nil
	}
	if err := d.open('{'); err != nil {
		return err
	}
	for first := true; ; first = false {
		if ok, err := d.more('}', first); err != nil || !ok {
			return err
		}
		raw, err := d.name()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		switch string(raw) {
		case "id":
			n.ID, err = d.integer(n.ID)
		case "type":
			var s string
			s, err = d.strOr(string(n.Type))
			n.Type = wire.Type(s)
		case "p":
			n.P, err = d.props(n.P)
		case "kids":
			n.Kids, err = d.kids(n.Kids)
		default:
			err = d.skip()
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) kids(cur []nodeJSON) ([]nodeJSON, error) {
	if cap(cur) > 0 {
		return list(d, cur, d.node)
	}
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
	if len(d.nodes) == mark {
		return []nodeJSON{}, nil
	}
	out := slices.Clone(d.nodes[mark:])
	clear(d.nodes[mark:])
	d.nodes = d.nodes[:mark]
	return out, nil
}

func (d *decoder) opList(cur []patchOp) ([]patchOp, error) {
	if cap(cur) > 0 {
		return list(d, cur, d.op)
	}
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
	if len(d.ops) == mark {
		return []patchOp{}, nil
	}
	out := slices.Clone(d.ops[mark:])
	clear(d.ops[mark:])
	d.ops = d.ops[:mark]
	return out, nil
}

func (d *decoder) op(op *patchOp) error {
	if op.rareOp == nil {
		op.rareOp = &noRare
	}
	if d.null() {
		return nil
	}
	if err := d.open('{'); err != nil {
		return err
	}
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
		raw, err := d.name()
		if err != nil {
			return err
		}
		if err := d.colon(); err != nil {
			return err
		}
		var s string
		switch string(raw) {
		case "op":
			s, err = d.strOr(string(op.Op))
			op.Op = wire.Op(s)
		case "id":
			op.ID, err = d.integer(op.ID)
		case "parent":
			op.Parent, err = d.integer(op.Parent)
		case "index":
			op.Index, err = d.integer(op.Index)
		case "start":
			op.Start, err = d.integer(op.Start)
		case "reset":
			op.Reset, err = d.boolean(op.Reset)
		case "p":
			op.P, err = d.props(op.P)
		case "node":
			op.Node, err = d.nodePtr(op.Node)
		case "text":
			r := rare()
			r.Text, err = d.strOr(r.Text)
		case "value":
			r := rare()
			r.Value, err = d.strOr(r.Value)
		case "data":
			r := rare()
			r.Data, err = d.strOr(r.Data)
		case "cmd":
			r := rare()
			s, err = d.strOr(string(r.Cmd))
			r.Cmd = wire.Cmd(s)
		case "rows":
			r := rare()
			r.Rows, err = d.rows(r.Rows)
		case "spans":
			r := rare()
			r.Spans, err = list(d, r.Spans, func(v *any) (err error) {
				*v, err = d.value()
				return err
			})
		default:
			rest, err = d.keep(rest, raw)
		}
		if err != nil {
			return err
		}
	}
}

func (d *decoder) rows(cur [][]string) ([][]string, error) {
	return list(d, cur, func(row *[]string) (err error) {
		*row, err = d.strList(*row)
		return err
	})
}

func (d *decoder) array(f func() error) error {
	if err := d.open('['); err != nil {
		return err
	}
	for first := true; ; first = false {
		if ok, err := d.more(']', first); err != nil || !ok {
			return err
		}
		if err := f(); err != nil {
			return err
		}
	}
}

func list[T any](d *decoder, cur []T, elem func(*T) error) ([]T, error) {
	if d.null() {
		return nil, nil
	}
	out := cur[:0]
	err := d.array(func() error {
		if len(out) < cap(out) {
			out = out[:len(out)+1]
		} else {
			var zero T
			out = append(out, zero)
		}
		return elem(&out[len(out)-1])
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return []T{}, nil
	}
	return out, nil
}

func (d *decoder) strElem(p *string) (err error) {
	*p, err = d.strOr(*p)
	return err
}

func (d *decoder) strList(cur []string) ([]string, error) { return list(d, cur, d.strElem) }
