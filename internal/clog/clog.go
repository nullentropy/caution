package clog

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

var L = zerolog.New(os.Stderr).Level(level()).Hook(unixTime{})

func level() zerolog.Level {
	switch strings.ToLower(os.Getenv("CLOG_VERBOSE")) {
	case "v":
		return zerolog.DebugLevel
	case "vv":
		return zerolog.TraceLevel
	}
	return zerolog.InfoLevel
}

type unixTime struct{}

func (unixTime) Run(e *zerolog.Event, _ zerolog.Level, _ string) {
	e.Int64(zerolog.TimestampFieldName, time.Now().Unix())
}

var warned sync.Map

func First(key any) bool {
	_, seen := warned.LoadOrStore(key, struct{}{})
	return !seen
}

func WarnOnce(key any, format string, a ...any) {
	if First(key) {
		L.Warn().Msg(fmt.Sprintf(format, a...))
	}
}
