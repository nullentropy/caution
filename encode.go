package caution

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/nullentropy/caution/wire"
)

type patchWriter struct {
	buf   []byte
	keys  []string
	names []string
}

const keptPatchBytes = 1 << 20

var (
	patchTail  = `],"seq":`
	patchEnd   = `,"t":"` + string(wire.MsgPatch) + `"}`
	setHead    = `,"op":"` + string(wire.OpSet) + `","p":{`
	appendHead = `,"op":"` + string(wire.OpAppend) + `"`
	insertTail = `,"op":"` + string(wire.OpInsert) + `","parent":`
)

func (w *patchWriter) patch(seq int, ops []any) ([]byte, error) {
	b := append(w.buf[:0], `{"ops":[`...)
	var err error
	for i, op := range ops {
		if i > 0 {
			b = append(b, ',')
		}
		if b, err = w.op(b, op); err != nil {
			return nil, err
		}
	}
	b = append(b, patchTail...)
	b = strconv.AppendInt(b, int64(seq), 10)
	b = append(b, patchEnd...)
	if cap(b) <= keptPatchBytes {
		w.buf = b[:0]
	} else {
		w.buf = nil
	}
	return b, nil
}

func (w *patchWriter) op(b []byte, op any) ([]byte, error) {
	switch op := op.(type) {
	case *setOp:
		return w.set(b, op)
	case insertOp:
		b = append(b, `{"index":`...)
		b = strconv.AppendInt(b, int64(op.Index), 10)
		b = append(b, `,"node":`...)
		b, err := op.Node.appendTo(b, w)
		if err != nil {
			return nil, err
		}
		b = append(b, insertTail...)
		b = strconv.AppendInt(b, int64(op.Parent), 10)
		return append(b, '}'), nil
	case *appendOp:
		if len(op.Spans) == 0 {
			b = append(b, `{"id":`...)
			b = strconv.AppendInt(b, int64(op.ID), 10)
			b = append(b, appendHead...)
			if op.Text != "" {
				b = append(b, `,"text":`...)
				b = appendString(b, op.Text)
			}
			return append(b, '}'), nil
		}
	}
	return appendMarshal(b, op)
}

func (w *patchWriter) set(b []byte, op *setOp) ([]byte, error) {
	b = append(b, `{"id":`...)
	b = strconv.AppendInt(b, int64(op.id), 10)
	b = append(b, setHead...)
	var err error
	if op.merged != nil {
		for i, e := range op.merged {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendString(b, e.k)
			b = append(b, ':')
			if b, err = w.value(b, e.v); err != nil {
				break
			}
		}
		return append(b, '}', '}'), err
	}
	if op.p == nil {
		b = appendString(b, op.k)
		b = append(b, ':')
		b, err = w.value(b, op.v)
		return append(b, '}', '}'), err
	}
	keys := w.keys[:0]
	for k := range op.p {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for i, k := range keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendString(b, k)
		b = append(b, ':')
		if b, err = w.value(b, op.p[k]); err != nil {
			break
		}
	}
	clear(keys)
	w.keys = keys[:0]
	return append(b, '}', '}'), err
}

func (w *patchWriter) value(b []byte, v any) ([]byte, error) {
	switch v := v.(type) {
	case nil:
		return append(b, "null"...), nil
	case string:
		return appendString(b, v), nil
	case bool:
		return strconv.AppendBool(b, v), nil
	case int:
		return strconv.AppendInt(b, int64(v), 10), nil
	case int64:
		return strconv.AppendInt(b, v, 10), nil
	case float64:
		if v-v == 0 {
			return appendFloat(b, v), nil
		}
	case []TermRun:
		return appendRuns(b, v), nil
	case TermCursor:
		return appendCursor(b, v), nil
	case map[string]float64:
		return w.floats(b, v)
	case ownUniforms:
		return w.floats(b, v)
	}
	return appendMarshal(b, v)
}

func (w *patchWriter) floats(b []byte, m map[string]float64) ([]byte, error) {
	if m == nil {
		return append(b, "null"...), nil
	}
	names := w.names[:0]
	for k, v := range m {
		if v-v != 0 {
			return appendMarshal(b, m)
		}
		names = append(names, k)
	}
	slices.Sort(names)
	b = append(b, '{')
	for i, k := range names {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendString(b, k)
		b = append(b, ':')
		b = appendFloat(b, m[k])
	}
	clear(names)
	w.names = names[:0]
	return append(b, '}'), nil
}

func appendMarshal(b []byte, v any) ([]byte, error) {
	enc, err := json.Marshal(v)
	return append(b, enc...), err
}

func appendFloat(b []byte, f float64) []byte {
	abs := math.Abs(f)
	format := byte('f')
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	b = strconv.AppendFloat(b, f, format, -1, 64)
	if format == 'e' {
		if n := len(b); n >= 4 && b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	return b
}

const hexDigits = "0123456789abcdef"

func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	start := 0
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c >= ' ' && c != '"' && c != '\\' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			b = append(b, s[start:i]...)
			switch c {
			case '\\', '"':
				b = append(b, '\\', c)
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			default:
				b = append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF])
			}
			i++
			start = i
			continue
		}
		c, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case c == utf8.RuneError && size == 1:
			b = append(b, s[start:i]...)
			b = append(b, "\ufffd"...)
			start = i + size
		case c == '\u2028' || c == '\u2029':
			b = append(b, s[start:i]...)
			b = append(b, '\\', 'u', '2', '0', '2', hexDigits[c&0xF])
			start = i + size
		}
		i += size
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}

func appendRuns(b []byte, runs []TermRun) []byte {
	if runs == nil {
		return append(b, "null"...)
	}
	b = append(b, '[')
	for i := range runs {
		r := &runs[i]
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"x":`...)
		b = strconv.AppendInt(b, int64(r.X), 10)
		b = append(b, `,"t":`...)
		b = appendString(b, r.Text)
		if r.Cells != 0 {
			b = append(b, `,"w":`...)
			b = strconv.AppendInt(b, int64(r.Cells), 10)
		}
		b = appendField(b, `,"f":`, r.Fg)
		b = appendField(b, `,"b":`, r.Bg)
		b = appendFlag(b, `,"bo":true`, r.Bold)
		b = appendFlag(b, `,"it":true`, r.Italic)
		b = appendFlag(b, `,"fa":true`, r.Faint)
		b = appendFlag(b, `,"u":true`, r.Under)
		b = appendField(b, `,"us":`, string(r.UnderStyle))
		b = appendField(b, `,"uc":`, r.UnderColor)
		b = appendFlag(b, `,"s":true`, r.Strike)
		b = append(b, '}')
	}
	return append(b, ']')
}

func appendCursor(b []byte, c TermCursor) []byte {
	b = append(b, `{"x":`...)
	b = strconv.AppendInt(b, int64(c.X), 10)
	b = append(b, `,"y":`...)
	b = strconv.AppendInt(b, int64(c.Y), 10)
	if c.Cells != 0 {
		b = append(b, `,"w":`...)
		b = strconv.AppendInt(b, int64(c.Cells), 10)
	}
	b = append(b, `,"v":`...)
	b = strconv.AppendBool(b, c.Visible)
	b = appendFlag(b, `,"blink":true`, c.Blink)
	b = appendField(b, `,"shape":`, string(c.Shape))
	b = appendField(b, `,"ch":`, c.Ch)
	b = appendField(b, `,"f":`, c.Fg)
	b = appendField(b, `,"b":`, c.Bg)
	return append(b, '}')
}

func appendField(b []byte, head, s string) []byte {
	if s == "" {
		return b
	}
	return appendString(append(b, head...), s)
}

func appendFlag(b []byte, field string, on bool) []byte {
	if on {
		b = append(b, field...)
	}
	return b
}
