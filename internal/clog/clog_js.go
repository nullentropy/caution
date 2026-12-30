//go:build js

package clog

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Level int8

const (
	TraceLevel Level = iota - 1
	DebugLevel
	InfoLevel
	WarnLevel
	ErrorLevel
)

var levelNames = map[Level]string{
	TraceLevel: "trace",
	DebugLevel: "debug",
	InfoLevel:  "info",
	WarnLevel:  "warn",
	ErrorLevel: "error",
}

type Logger struct {
	level Level
}

type Event struct {
	buf []byte
}

var L = Logger{level: level()}

func level() Level {
	switch strings.ToLower(os.Getenv("CLOG_VERBOSE")) {
	case "v":
		return DebugLevel
	case "vv":
		return TraceLevel
	}
	return InfoLevel
}

func (l Logger) Trace() *Event { return l.event(TraceLevel) }
func (l Logger) Debug() *Event { return l.event(DebugLevel) }
func (l Logger) Info() *Event  { return l.event(InfoLevel) }
func (l Logger) Warn() *Event  { return l.event(WarnLevel) }
func (l Logger) Error() *Event { return l.event(ErrorLevel) }

func (l Logger) event(lv Level) *Event {
	if lv < l.level {
		return nil
	}
	e := &Event{buf: make([]byte, 0, 256)}
	e.buf = append(e.buf, '{')
	return e.Str("level", levelNames[lv])
}

func (e *Event) key(k string) {
	if len(e.buf) > 1 {
		e.buf = append(e.buf, ',')
	}
	e.buf = appendString(e.buf, k)
	e.buf = append(e.buf, ':')
}

func (e *Event) Str(k, v string) *Event {
	if e == nil {
		return e
	}
	e.key(k)
	e.buf = appendString(e.buf, v)
	return e
}

func (e *Event) Err(err error) *Event {
	if e == nil || err == nil {
		return e
	}
	return e.Str("error", err.Error())
}

func (e *Event) Msgf(format string, a ...any) {
	if e == nil {
		return
	}
	e.Msg(fmt.Sprintf(format, a...))
}

func (e *Event) Msg(msg string) {
	if e == nil {
		return
	}
	e.key("time")
	e.buf = strconv.AppendInt(e.buf, time.Now().Unix(), 10)
	if msg != "" {
		e.Str("message", msg)
	}
	e.buf = append(e.buf, '}', '\n')
	if _, err := os.Stderr.Write(e.buf); err != nil {
		fmt.Fprintf(os.Stderr, "zerolog: could not write event: %v\n", err)
	}
}

func appendString(dst []byte, s string) []byte {
	const hex = "0123456789abcdef"
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); {
		b := s[i]
		if b >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size == 1 {
				dst = append(dst, s[start:i]...)
				dst = append(dst, `\ufffd`...)
				i++
				start = i
				continue
			}
			i += size
			continue
		}
		if b >= 0x20 && b != '\\' && b != '"' && b != 0x7f {
			i++
			continue
		}
		dst = append(dst, s[start:i]...)
		switch b {
		case '"', '\\':
			dst = append(dst, '\\', b)
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		default:
			dst = append(dst, '\\', 'u', '0', '0', hex[b>>4], hex[b&0xF])
		}
		i++
		start = i
	}
	dst = append(dst, s[start:]...)
	return append(dst, '"')
}
