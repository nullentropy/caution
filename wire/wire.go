package wire

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type Type string

const (
	Panel     Type = "panel"
	Label     Type = "label"
	RichText  Type = "richtext"
	Button    Type = "button"
	Checkbox  Type = "checkbox"
	TextField Type = "textfield"
	TextArea  Type = "textarea"

	VStack Type = "vstack"
	HStack Type = "hstack"
	Dock   Type = "dock"
	Flow   Type = "flow"
	Scroll Type = "scroll"
	Grid   Type = "grid"
	Split  Type = "split"

	Table Type = "table"
	Tree  Type = "tree"

	Select   Type = "select"
	Progress Type = "progress"
	Slider   Type = "slider"
	Radio    Type = "radio"
	Tabs     Type = "tabs"

	Dialog Type = "dialog"
	Image  Type = "image"
	Shader Type = "shader"
	Glass  Type = "glass"
	Veil   Type = "veil"
	Video  Type = "video"

	TermGrid Type = "termgrid"
)

var Types = []Type{
	Panel, Label, RichText, Button, Checkbox, TextField, TextArea,
	VStack, HStack, Dock, Flow, Scroll, Grid, Split,
	Table, Tree,
	Select, Progress, Slider, Radio, Tabs,
	Dialog, Image, Shader, Glass, Veil, Video,
	TermGrid,
}

type Event string

const (
	EvClick        Event = "click"
	EvToggle       Event = "toggle"
	EvInput        Event = "input"
	EvCommit       Event = "commit"
	EvSubmit       Event = "submit"
	EvTab          Event = "tab"
	EvLargePaste   Event = "large-paste"
	EvNav          Event = "nav"
	EvHeight       Event = "height"
	EvSelect       Event = "select"
	EvDismiss      Event = "dismiss"
	EvSort         Event = "sort"
	EvRowSelect    Event = "row-select"
	EvRowActivate  Event = "row-activate"
	EvCellActivate Event = "cell-activate"
	EvColResize    Event = "col-resize"
	EvSplitResize  Event = "split-resize"
	EvVisibleRange Event = "visible-range"
	EvContext      Event = "context"
	EvSelContext   Event = "selection-context"
	EvPopMenu      Event = "pop-menu"
	EvSpanClick    Event = "span-click"
	EvBounds       Event = "bounds"
	EvClock        Event = "clock"

	EvPick  Event = "pick"
	EvDrag  Event = "drag"
	EvDrop  Event = "drop"
	EvWheel Event = "wheel"
	EvRPick Event = "rpick"
	EvRDrag Event = "rdrag"
	EvRDrop Event = "rdrop"

	EvReady   Event = "ready"
	EvTime    Event = "time"
	EvEnded   Event = "ended"
	EvError   Event = "error"
	EvPlaying Event = "playing"
	EvMuted   Event = "muted"

	EvTermInput Event = "term-input"
	EvTermMouse Event = "term-mouse"
	EvGridSize  Event = "grid-size"
	EvTermFocus Event = "term-focus"

	EvResize     Event = "resize"
	EvMenu       Event = "menu"
	EvShortcut   Event = "shortcut"
	EvAux        Event = "aux"
	EvFullscreen Event = "fullscreen"
	EvFocus      Event = "focus"
	EvVisible    Event = "visible"
	EvIdle       Event = "idle"
	EvFileDrag   Event = "filedrag"
	EvFileDrop   Event = "filedrop"
	EvStatus     Event = "status"
	EvClose      Event = "close"
	EvSystem     Event = "system"
	EvWarn       Event = "warn"
	EvCapture    Event = "capture"

	EvFrame        Event = "frame"
	EvWindowClosed Event = "window-closed"
)

type DropPhase string

const (
	DropStart DropPhase = "start"
	DropData  DropPhase = "data"
	DropEnd   DropPhase = "end"
)

const MaxChunk = 384 << 10

const MaxDropFiles = 1024

type Op string

const (
	OpSet       Op = "set"
	OpInsert    Op = "insert"
	OpRemove    Op = "remove"
	OpMove      Op = "move"
	OpRows      Op = "rows"
	OpTheme     Op = "theme"
	OpMetrics   Op = "metrics"
	OpMenu      Op = "menu"
	OpTitle     Op = "title"
	OpShortcuts Op = "shortcuts"
	OpResource  Op = "resource"
	OpPlay      Op = "play"
	OpStop      Op = "stop"
	OpSounds    Op = "sounds"
	OpFonts     Op = "fonts"
	OpCmd       Op = "cmd"
	OpMotion    Op = "motion"
	OpCookie    Op = "cookie"
	OpClip      Op = "clipboard"
	OpSave      Op = "save"
	OpStatus    Op = "status"
	OpWindow    Op = "window"
	OpIdle      Op = "idle"
	OpRequest   Op = "request"
	OpAppend    Op = "append"
	OpClear     Op = "clear"
	OpZoom      Op = "zoom"
	OpTextScale Op = "text-scale"
	OpCapture   Op = "capture"

	OpOpenWindow     Op = "open-window"
	OpFrame          Op = "frame"
	OpEffect         Op = "effect"
	OpEffectUniforms Op = "effectUniforms"
)

const (
	CapClear    = "clear"
	CapArrays   = "arrays"
	CapMenuRow  = "menurow"
	CapAppend   = "append"
	CapHidden   = "hidden"
	CapClock    = "clock"
	CapEffect   = "effect"
	CapBackdrop = "backdrop"

	CapVideo        = "video"
	CapVideoHeaders = "videoheaders"

	CapZoom       = "zoom"
	CapTextScale  = "textscale"
	CapFontFaces  = "fontfaces"
	CapCapture    = "capture"
	CapFullscreen = "fullscreen"
	CapWindows    = "windows"
	CapRowDelta   = "rowdelta"
)

var Caps = []string{
	CapClear, CapArrays, CapMenuRow, CapAppend, CapHidden, CapClock, CapEffect, CapBackdrop,
	CapZoom, CapTextScale, CapFontFaces, CapCapture, CapFullscreen, CapWindows,
	CapRowDelta,
}

const DeflateFrom = 1024

type Request string

const (
	ReqClipboard  Request = "clipboard"
	ReqOpenURL    Request = "open-url"
	ReqNotify     Request = "notify"
	ReqOpenDialog Request = "open-dialog"
	ReqSaveDialog Request = "save-dialog"
	ReqBadge      Request = "badge"
)

const ReplyUnsupported = "unsupported"

type ClientRequest struct {
	ID       int      `json:"id,omitempty"`
	Kind     Request  `json:"kind"`
	Title    string   `json:"title,omitempty"`
	Text     string   `json:"text,omitempty"`
	Name     string   `json:"name,omitempty"`
	Types    []string `json:"types,omitempty"`
	Folders  bool     `json:"folders,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
}

type ColorScheme string

const (
	SchemeLight ColorScheme = "light"
	SchemeDark  ColorScheme = "dark"
)

type Motion string

const (
	MotionSystem  Motion = "system"
	MotionFull    Motion = "full"
	MotionReduced Motion = "reduced"
)

type Cmd string

const (
	CmdFocus  Cmd = "focus"
	CmdReveal Cmd = "reveal"
	CmdClear  Cmd = "clear"
	CmdValue  Cmd = "value"
	CmdInsert Cmd = "insert"
	CmdTabOut Cmd = "tabout"
	CmdBounds Cmd = "bounds"
	CmdClock  Cmd = "clock"
	CmdSeek   Cmd = "seek"
)

type Window string

const (
	WindowHide           Window = "hide"
	WindowShow           Window = "show"
	WindowQuit           Window = "quit"
	WindowInterceptClose Window = "intercept-close"
	WindowFullscreen     Window = "fullscreen"
	WindowWindowed       Window = "windowed"
)

const (
	URate     = "u_rate"
	URateEase = "u_rateEase"
	UFPS      = "u_fps"
)

type Msg string

const (
	MsgMount  Msg = "mount"
	MsgPatch  Msg = "patch"
	MsgResume Msg = "resume"
	MsgEvent  Msg = "ev"
	MsgDenied Msg = "denied"
	MsgReply  Msg = "reply"
)

func DataURI(src string) ([]byte, error) {
	comma := strings.IndexByte(src, ',')
	if comma < 0 {
		return nil, errors.New("malformed data URI")
	}
	meta, payload := src[5:comma], src[comma+1:]
	if strings.HasSuffix(meta, ";base64") {
		return base64.StdEncoding.DecodeString(payload)
	}
	unescaped, err := url.PathUnescape(payload)
	if err != nil {
		return nil, err
	}
	return []byte(unescaped), nil
}

func FontFace(src string) (file string, face int) {
	if i := strings.LastIndexByte(src, '#'); i >= 0 {
		if n, err := strconv.Atoi(src[i+1:]); err == nil && n >= 0 {
			return src[:i], n
		}
	}
	return src, 0
}

func FaceSrc(file string, face int) string { return file + "#" + strconv.Itoa(face) }
