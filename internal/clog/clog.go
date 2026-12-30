package clog

import (
	"fmt"
	"sync"
	"sync/atomic"
)

const warnedMax = 4096

var (
	warned  sync.Map
	nWarned atomic.Int64
)

func First(key any) bool {
	if _, seen := warned.Load(key); seen || nWarned.Load() >= warnedMax {
		return false
	}
	if _, seen := warned.LoadOrStore(key, struct{}{}); seen {
		return false
	}
	nWarned.Add(1)
	return true
}

func WarnOnce(key any, format string, a ...any) {
	if First(key) {
		L.Warn().Msg(fmt.Sprintf(format, a...))
	}
}
