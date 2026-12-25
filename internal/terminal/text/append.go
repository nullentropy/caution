package text

import "unsafe"

type Appender struct{ buf []byte }

func (a *Appender) Append(old, add string) string {
	if len(old) == 0 || len(old) != len(a.buf) || unsafe.StringData(old) != unsafe.SliceData(a.buf) {
		a.buf = append(make([]byte, 0, 2*(len(old)+len(add))), old...)
	}
	a.buf = append(a.buf, add...)
	// append only writes past the end of strings already returned, so they never change
	return unsafe.String(unsafe.SliceData(a.buf), len(a.buf))
}

func samePrefix(a, b string) int {
	n := min(len(a), len(b))
	if n > 0 && unsafe.StringData(a) == unsafe.StringData(b) {
		return n
	}
	i := 0
	for i+sameBlock <= n && a[i:i+sameBlock] == b[i:i+sameBlock] {
		i += sameBlock
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

const sameBlock = 64

func sameSuffix(a, b string, limit int) int {
	q := 0
	for q+sameBlock <= limit && a[len(a)-q-sameBlock:len(a)-q] == b[len(b)-q-sameBlock:len(b)-q] {
		q += sameBlock
	}
	for q < limit && a[len(a)-1-q] == b[len(b)-1-q] {
		q++
	}
	return q
}
