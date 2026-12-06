package caution

import "github.com/nullentropy/caution/wire"

type setOp struct {
	ID int            `json:"id"`
	Op wire.Op        `json:"op"`
	P  map[string]any `json:"p"`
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

type keysOp struct {
	Keys []any   `json:"keys"`
	Op   wire.Op `json:"op"`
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

type requestOp struct {
	Op  wire.Op             `json:"op"`
	Req *wire.ClientRequest `json:"req"`
}
