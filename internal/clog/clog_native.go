//go:build !js

package clog

import (
	"os"
	"strings"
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
