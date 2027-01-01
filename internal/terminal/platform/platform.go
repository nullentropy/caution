package platform

import (
	"errors"
	"image"
	"unsafe"
)

// Window is a top level window that caution's own gpu device draws into.
//
// main thread only, except Wake and SetShouldClose: any goroutine, any time,
// even before Init or after Terminate.
//
// every backend also has
//
//	Init(background bool) error   once, first. background: no dock, menu bar or taskbar
//	Terminate()
//	Poll()                        handle pending events, don't block
//	Wait(d time.Duration)        until an event, a Wake or d. d < 0 waits forever
//	Wake()                        ends a Wait
//	Clipboard() string
//	SetClipboard(string)
//	NewWindow(Options) (Window, error)
//	const Translucency bool       Options.Translucent works
//
// units: Size, Pos, SetShape and event X, Y are window units, Framebuffer is
// pixels, Scale is the content scale and caution's view is Framebuffer / Scale.
// macOS and wayland window units are points. win32 units are pixels and
// Options W, H get the monitor scale.
//
// the handler runs synchronously inside Poll and Wait and inside modal loops
// (live resize, menu tracking), so it may draw. a nil handler drops
// everything, EvClose included.
//
//	EvKey       Key, Name, Action, Mods. Name is what the key types on the
//	            current layout with no modifiers, "" if nothing. modifier keys
//	            press and release too. no presses while an IME composes
//	EvChar      Char. committed printable text, none while super is held
//	EvButton    Button, Action (Press, Release), Mods
//	EvMove      X, Y. a backend that drops moves while unfocused sends one after focus
//	EvScroll    X, Y. positive right/down, 12 a wheel notch
//	EvFocus EvIconify EvMaximize EvFullscreen EvVisible EvDragOver   On
//	EvDrop      Paths, X, Y
//	EvResize    size, framebuffer or scale changed
//	EvPos       window moved
//	EvRefresh   contents lost, draw now
//	EvClose     close asked for. ShouldClose is set already, the handler may clear it
//
// StartMove and StartResize only while handling a left press. the window
// system runs the drag and may swallow the release.
// SetFullscreen toggles system fullscreen, or leaves the monitor fullscreen
// the window was created with.
// SetShape: input passes through outside the rects.
// Native: macOS Window NSWindow, View NSView. wayland Display wl_display,
// View wl_surface. win32 Window HWND.
type Window interface {
	SetHandler(func(Event))
	Native() Native

	Size() (w, h int)
	Framebuffer() (w, h int)
	Scale() float32
	Pos() (x, y int)
	SetPos(x, y int)
	SetSize(w, h int)
	SetTitle(string)

	Show()
	Hide()
	Maximize()
	Restore()
	Maximized() bool
	Occluded() bool
	SetFullscreen(bool)

	SetCursor(Cursor)
	SetShape([]image.Rectangle)
	StartMove()
	StartResize(Edge)

	ShouldClose() bool
	SetShouldClose(bool)
	Destroy()
}

type Options struct {
	Title string
	W, H  int
	AppID string

	Hidden     bool
	Fullscreen bool
	// undecorated, clear, input only inside the shape
	Shaped bool
	// clear with the system shadow
	Translucent bool
	Blur        bool
	Titlebar    Titlebar
	// hidden whatever SetCursor says
	HideCursor bool
}

type Titlebar int

const (
	TitlebarSystem Titlebar = iota
	TitlebarHidden
	TitlebarCompact
	TitlebarTall
)

type Native struct {
	Display unsafe.Pointer
	Window  unsafe.Pointer
	View    unsafe.Pointer
}

type Kind int

const (
	EvKey Kind = iota
	EvChar
	EvButton
	EvMove
	EvScroll
	EvFocus
	EvIconify
	EvMaximize
	EvFullscreen
	EvVisible
	EvDragOver
	EvDrop
	EvResize
	EvPos
	EvRefresh
	EvClose
)

type Event struct {
	Kind   Kind
	Key    Key
	Name   string
	Action Action
	Mods   Mods
	Button Button
	Char   rune
	X, Y   float64
	On     bool
	Paths  []string
}

type Action int

const (
	Release Action = iota
	Press
	Repeat
)

type Mods uint8

const (
	ModShift Mods = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
)

// numbered like the sdk
type Button int

const (
	ButtonLeft Button = iota + 1
	ButtonMiddle
	ButtonRight
	Button4
	Button5
)

type Cursor int

const (
	CursorArrow Cursor = iota
	CursorPointer
	CursorText
	CursorColResize
	CursorRowResize
)

type Edge int

const (
	EdgeTop Edge = 1 << iota
	EdgeBottom
	EdgeLeft
	EdgeRight
)

// us physical positions
type Key int

const (
	KeyUnknown Key = iota
	KeyA
	KeyZ   = KeyA + 25
	Key0   = KeyZ + 1
	Key9   = Key0 + 9
	KeyF1  = Key9 + 1
	KeyF12 = KeyF1 + 11
)

const (
	KeyTab Key = KeyF12 + 1 + iota
	KeyEnter
	KeySpace
	KeyEscape
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyLeftAlt
	KeyRightAlt
)

var ErrNotYet = errors.New("platform: no window backend for this os yet")
