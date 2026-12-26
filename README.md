# caution

A server-driven, GPU-rendered UI framework. You write your application as a
server in Go against a widget SDK. Your user runs a generic
client (the "terminal") that renders the widget tree and sends interaction
events back. 

There's no HTML, CSS, or JavaScript anywhere in your app.

There are two terminals, and every app works in both without changes:

- the **browser terminal**: the same Go terminal compiled to WebAssembly,
  drawing into a WebGL2 canvas. A small TypeScript page
  bundled in your app owns the DOM
- the **native terminal**: a Go program (GLFW for the window, the platform's
  own GPU API for pixels).

## Quick start

```
go run ./cmd/demo            # serve the demo app
open http://localhost:8787   # ... in a browser

go run ./cmd/demo -native    # the same app as a desktop window
```

A complete app looks like this (see examples):

```go
package main

import (
    "log"
    "strconv"

    caution "github.com/nullentropy/caution"
    "github.com/nullentropy/caution/native"
)

func mount(s *caution.Session) caution.Node {
    count := 0
    counter := caution.Label("0").FontSize(28).Weight(600)

    return caution.VStack().Pad(16).Gap(12).Kids(
        caution.Label("Counter").FontSize(15).Weight(600),
        counter,
        caution.HStack().Gap(8).Kids(
            caution.Button("−").OnClick(func() { count--; counter.SetText(strconv.Itoa(count)) }),
            caution.Button("+").Primary().OnClick(func() { count++; counter.SetText(strconv.Itoa(count)) }),
        ),
    )
}

func main() {
    caution.ServeClient()
    if native.InBundle() {
        log.Fatal(native.Run(mount, native.Options{Title: "Counter"}))
        return
    }
    log.Fatal(caution.Serve(":8787", mount))
}
```

One binary covers every deployment: serve browsers on a port, serve locally
over a unix socket (`caution.Serve("unix:/path.sock", mount)`), or open as a
desktop app with no listener (`native.Run`).

## How it works

The client owns everything that has to feel instant, such as text editing and
scrolling.

The server owns everything else: the widget tree and what happens on semantic
actions.

The wire between them is a WebSocket carrying JSON. The server sends a full
`mount`, then `patch` ops. The client sends events the server subscribed to.

`n.Add(child)` appends a child and `n.Insert(i, child)` places it at index
`i`, clamped to the child list. Adding a node that is already in the session's
tree, under the same parent or another one, sends `move`: the client keeps the
widget with its scroll, text and focus, and it slides to its new spot instead
of fading in. A node added under a parent that is not in the tree yet is
removed and rebuilt when that parent is added, so add the new parent first when
its children should survive. Adding a node under itself or its own subtree
panics.

Sessions survive reconnects: the server keeps the tree for a grace
period and a reload reattaches to the same session.

Frame render when something changes. The renderer diffs against the retained
frame and repaints only the damaged rectangles. Animated shaders repaint
continuously while on screen. When the native window is minimized, hidden, or
fully covered, nothing repaints: animation stops and patches apply to the tree
but wait to be drawn until the window shows again.

## Widgets

The vocabulary is fixed. Each widget bundles rendering, layout behavior, and
local interaction, and declares which events it can send.

| Widget | Client-local behavior | Events |
|---|---|---|
| `Panel` | background, border, clipping, corner radius | |
| `Label` | wrapping, ellipsis, text selection, copy | |
| `RichText` | spans with their own weight, italic, mono, colour and background; wrapping, selection, copy | `OnSpanClick` |
| `Image` | async load, aspect fit, rounded corners | |
| `Button` | hover/press/focus, keyboard activation | `OnClick` |
| `TextField` | full editing: caret, selection, IME, undo, revert | `OnInput` (debounced), `OnCommit`, `OnSubmit`, `OnTab`, `OnNav` |
| `TextArea` | multi-line editing, soft wrap | `OnInput`, `OnCommit`, `OnSubmit`, `OnTab` |
| `Checkbox`, `Radio` | toggle | `OnToggle`, `OnSelect` |
| `Slider` | drag and keyboard adjust, stepping | `OnSlide`, `OnSlideEnd` |
| `Progress` | determinate fill | |
| `Select` | popover, keyboard nav | `OnSelect` |
| `Scroll` | wheel, momentum, scrollbars | visible range (if subscribed) |
| `Table` | virtualized rows, sort, column resize, keyboard nav | `OnRowSelect`, `OnRowActivate`, `OnSort`, `OnCellActivate` |
| `Tree` | the table in tree mode, disclosure per row | table events + `OnRowToggle` |
| `TabBar`, `HSplit`/`VSplit`, `Dialog` | tab strip, draggable split panes, modal | `OnSelect`, `OnResize`, `OnDismiss` |
| `Shader` | a pane painted by an app-supplied fragment shader | |
| `Glass` | transparent pointer capture for custom interaction | `OnPick`, `OnDragTo`, `OnDrop`, `OnWheel`, right-button set |

Three props work on every widget: `Tip("...")` shows a tooltip after hover
idle, `Context(items)` attaches a right-click menu, and `PopMenu(items)` opens
a menu anchored below the widget on a left click. Menu items can be `Checked`
or `Disabled`. Escape or a click outside closes the menu.

`RichText` is one block of text whose spans carry their own style:

```go
caution.RichText(
    caution.Span{Text: "The "},
    caution.Span{Text: "quick", Bold: true},
    caution.Span{Text: " fox ", Mono: true, Bg: "$panelInset"},
    caution.Span{Text: "jumps", Italic: true, Color: "$accent", Action: "jump"},
).FontSize(14).Selectable().OnSpanClick(func(action string) {})
```

It always wraps at its laid-out width, a word may straddle two spans, and
selection and copy run across spans as one text. `FontSize` sets every span's
size and `Color` is the default for spans without one. A span with an `Action`
shows a pointer cursor, and a click on it (not a drag that selects) sends the
action to `OnSpanClick`. `SetSpans` replaces the spans live.

## Layout

- **frame**: fixed x/y/w/h in the parent.
  `n.Frame(x, y, w, h)`
- **anchors**: pin any edge or center to the parent at offsets. Pin one
  horizontal edge and the width stays fixed, pin both and the child stretches.
  A `Dialog` covers the window, and its anchors count from the window.
  `n.Anchor(caution.A{Left: caution.Px(16), Right: caution.Px(16), Top: caution.Px(12)})`
- **dock**: children consume edges in order (toolbar top, status bar
  bottom, sidebar left), and the last child fills.
  `caution.Dock()`, `n.Dock(caution.DockTop)`
- **stack**: horizontal or vertical run with gap and alignment. Children
  are `Fixed(px)`, content-sized, or `Grow(weight)`. An unsized `Scroll`,
  `Table` or `Shader` fills what the stack has left.
  `caution.VStack()`, `caution.HStack()`
- **grid**: rows and columns for forms.
  `caution.Grid(cols)`

An unsized `Panel` takes the size of its content.

## Events and state

Build the tree in `mount`, then mutate nodes from handlers. Mutations are
the patches. Everything in one handler flushes as a single patch when it returns.

Handlers and `Session.Update` closures run on one goroutine per session, so
session state is plain local variables:

```go
s.Update(func() {              // server push, no client event involved
    clock.SetText(time.Now().Format("15:04:05"))
})
```

Text fields edit locally and stream `OnInput` after 150ms without typing.
`Debounce(d)` sets that delay for one field, and `Debounce(0)` sends every edit. A
pending `OnInput` is sent before any later event, so the server never sees
a key or click ahead of the edit that preceded it. `SetValue(v)` applies to a
focused field too and leaves the caret where it was. `SetValueNow(v)` also
moves the caret to the end and clears undo. `ClearValue()` empties the field
and its undo.

`OnCommit` fires on Enter and on blur, only when the text changed.
`OnSubmit` fires on every Enter (Cmd+Enter in a text area) and never on blur.

`OnTab(func(shift bool, value string, caret int) bool)` fires on Tab and
Shift+Tab in a focused field or text area, with the text and the caret as a
rune index. Return true to keep the key. Return false and focus moves as it
would have. `SetValueNow(v)` replaces the text from the handler and leaves the
caret at the end.

`OnNav(func(dir int))` takes plain Up and Down from a single-line field, -1
and +1, instead of moving the caret. 

## Styling: two token tables

Widgets read named tokens from two tables the server can set at mount or patch live:

```go
s.SetTheme(map[string]string{     // colors
    "bg": "#16181d",
    "accent": "#4f8cff",
    "ink": "#e8eaf0",
})
s.SetMetrics(caution.MetricsCompact)  // geometry: radii, heights, padding
```

Theme tokens are colors ("bg", "accent", ...). Live theme updates
patch with a cross-fade. Metrics tokens are about sixteen numbers
("radius.control", "row.height", ...) that reshape the whole
widget vocabulary: square vs rounded, compact vs comfortable. `MetricsCompact`
and `MetricsComfortable` ship as plain maps to copy or tweak. Per-node props
(an explicit `Radius`, a table's `RowHeight`) override tokens. Colors accept
`#rrggbb[aa]` or token references (`"$accent"`).

## Motion

Server patches animate. A newly inserted widget fades in over 200ms, widgets
the reflow moved slide to their new spot, and a theme patch crossfades. By
default this follows the OS reduce-motion preference, and
`prefers-reduced-motion` in the browser. Under reduced motion inserts appear,
reflows snap and themes switch at once. Shaders and effects are app animation
and always run.

```go
s.SetMotion(caution.MotionReduced) // or MotionFull, or MotionSystem (default)
list := caution.Scroll().NoFade() // inserts here appear at once
```

`NoFade` covers inserts anywhere in the node's subtree and leaves the reflow
slide alone.

## Tables and trees

The client keeps a sparse cache and asks for windows as the user scrolls.

```go
t := caution.Table([]caution.Col{
    {Key: "id", Title: "ID", Width: 80},
    {Key: "name", Title: "Name", Weight: 1},
    {Key: "ok", Title: "OK", Width: 60, Kind: "checkbox"},
}, rowCount).RowKey(0)

t.RowsFunc(func(start, end int) [][]string { ... })
t.OnRowSelectKey(func(row int, key string) { ... })
t.OnRowActivateKey(func(row int, key string) { ... }) // double-click or Enter
t.OnSort(func(key string, asc bool) { ... })
```

`RowKey(col)` makes selection identity the key so it survives sort and data 
changes.  `Col.Kind` renders a cell as a button, checkbox, or progress bar while
cells stay strings.

Activations arrive as `OnCellActivate(row, key, col, value)`. 

## Menus and shortcuts

```go
s.SetMenu(caution.Menu{Title: "Rows", Items: []caution.MenuItem{
    {Title: "Add Row", Shortcut: "n", OnPick: addRow}, // bare key = Cmd+N
    {Sep: true},
    {Title: "Clear Rows…", Shortcut: "shift+cmd+k", OnPick: clearRows},
}})
```

On macOS the native terminal uses NSMenus. The browser and linux render it within
the app. Picks come back as session events. A shortcut outside the menus
registers with `s.OnShortcut("cmd+k", fn)` and fires after the focused widget
declines the chord.

`s.CaptureShortcut` waits for the user to press a shortcut and passes it to
your callback, in the form `OnShortcut` takes:

```go
s.CaptureShortcut(func(chord string) {
    if chord != "" {
        s.OnShortcut(chord, openPalette)
    }
})
```

A shortcut needs Cmd, Ctrl or Option, unless it's a function key. Esc, a
click or the window losing focus cancels the capture, and the callback
gets `""`. Call the returned function to cancel without a callback.
Shortcuts the system or the browser keep, such as Cmd+Tab, or Cmd+W in a
browser, can't be captured.

Use `App: true` for the a menu under the app's name.

```go
s.SetMenu(
    caution.Menu{Title: "Rowboat", App: true, Items: []caution.MenuItem{
        {Title: "Settings…", Shortcut: ",", OnPick: openSettings},
    }},
    caution.Menu{Title: "Edit", Items: editItems},
)
```

The mouse's extra buttons are session-wide too. Button 4 is back and 5 is
forward on every mouse that has them:

```go
s.OnAux(func(button int) {
    switch button {
    case 4:
        goBack()
    case 5:
        goForward()
    }
})
```

caution swallows the press whether or not the app handles it, so the
browser won't go back a page.

Entering and leaving the system's own fullscreen is reported the same way. On
macOS that is the green button and Cmd+Ctrl+F, in the browser it is the
fullscreen API. It is worth handling under `CustomTitlebar`, because fullscreen
has no traffic lights and the gutter the app leaves for them is dead space:

```go
s.OnFullscreen(func(on bool) {
    bar.Height(map[bool]float64{false: 38, true: 28}[on])
})
```

`s.SetFullscreen(true)` makes the window fullscreen. `OnFullscreen` reports
changes and `s.Fullscreen()` returns the current state. Browsers only allow
it right after a click or key press.

`s.OnFocus(func(focused bool))` reports the window gaining and losing focus.
A hidden browser tab counts as unfocused. `s.Focused()` holds the last known
state.

`s.OnVisible(func(visible bool))` reports the native window being visible 
or hidden (different space, under other windows, minimized, etc).

## File drops

Files dragged from the OS onto the window reach the server with their
contents, since the server may run on another machine than the window:

```go
s.OnFileDrop(func(files []caution.File, x, y float64) {
    for _, f := range files {
        log.Println(f.Name, f.Type, len(f.Data))
    }
})
s.OnFileDrag(func(over bool) {
    hint := ""
    if over {
        hint = "release to drop"
    }
    status.SetText(hint)
})
```

`x` and `y` are the drop point in logical px. `File.Type` is the media type the
client reports, empty if it could not tell. A handler runs once per drop, after
every byte has arrived. A drop whose total size is over `Options.MaxDropBytes`
(default 32MB) is skipped by the client and logged, and a drop cut off by a
disconnect delivers nothing. Directories are skipped.

`OnFileDrag` reports a file drag entering and leaving the window, and `false`
when the drop lands. Natively it fires on macOS only, since GLFW has no drag
enter or leave callback elsewhere.

Files travel as `filedrop` events on node id 0: a `start` with the drop point
and each file's name, type and size, then base64 `data` chunks of at most 384KB
raw, then `end`.

## Custom shaders

Apps can ship GLSL over the wire. Two forms:

- `n.Effect(caution.FX{Frag: src})`
  The widget's subtree renders offscreen and composites back through your shader.
  A caveat is that hit-testing still sees the undistorted widgets, which
  manifests as the cursor not being in quite the expected place so keep that
  in mind for heavy distortions.
- `caution.Shader(caution.FX{Frag: src, Animate: true})`
  A pane painted entirely by the shader.

Define `vec4 effect(vec2 uv)` (uv origin top-left). It can read:

- `u_time`, in seconds
- `u_res`, in logical px
- your float uniforms
- for effects, `src(uv)`, the subtree texture

`SetUniform(k, v)` ships one key
and merges, so tweening a uniform is cheap. A static shader costs nothing
after first paint; `Animate: true` repaints while visible, confined to its
own damage. Compile errors log and fall back to passthrough.

Shader source is compiled as given, on the thread that draws. Pass only
source your app wrote or checked: a preprocessor macro that expands without
bound stalls the compiler and the window with it.

For sprite animation, `Preload` image frames once and patch a single `src`
prop per tick (`examples/nyan` runs 12fps this way on ~40 bytes per frame).

## Sound

Sounds are WAV files served the way images are, by URL or `data:` URI:

```go
s.PreloadSounds("/assets/ding.wav") // decode ahead of time
s.Play("/assets/ding.wav")          // from any handler or Update
```

`Play` is fire and forget. WAV only (8/16/24/32-bit PCM and float, any
channel count).

You can have a sound keep going by looping it, and you can stop a or any sounds:

```go
s.Loop("/assets/alarm.wav") // repeats until Stop
s.Stop("/assets/alarm.wav") // every playing instance
s.StopAll()
```

A stop fades out over 10ms.

Interaction feedback is declared ahead of time and fires from the client.

```go
s.SetSounds(map[string]string{
    "press":  "/assets/click.wav",  // buttons, row activation
    "toggle": "/assets/tick.wav",   // checkboxes, radios, tree disclosure
    "select": "/assets/pick.wav",   // tabs, dropdown options, rows, menu items
    "open":   "/assets/open.wav",   // popovers
    "close":  "/assets/close.wav",  // popovers closing without a pick, dialog dismiss
    "type":   "/assets/key.wav",    // each character typed
})
```

Tokens left out are silent. A widget can fire a different token than it normally would (or nothing):

```go
caution.Button("Send").Sound("whoosh") // a token you added to the table
caution.Button("Cancel").Sound("none")
```

## Video

Import `github.com/nullentropy/caution/video` to add video to your app.

```go
clip := video.New("https://example.com/clip.mp4").
    Poster("/thumbs/clip.jpg").
    Width(480).Height(270)
```

`Poster` sets an image to show before the video starts. The video has its
own playback controls. To use your own, turn them off with
`Controls(false)` and call `Play`, `Pause`, `Seek` and `Volume`.

The events are `OnReady`, `OnTime`, `OnPlaying`, `OnEnded` and `OnError`.

Use `Header` to send a header with the video request, such as an auth token.

On Linux, desktop apps need libmpv installed.

If your app uses its own `ServeMux`, send `/caution/video/` to caution:

```go
mux.Handle("/caution/video/", http.DefaultServeMux)
```

## Fonts

Text draws with the embedded Go faces unless the app registers its own.
Font files are TTF or OTF, served the way images are, by URL or `data:` URI:

```go
s.AddFont("Body", "/assets/Body-Regular.ttf", "/assets/Body-Italic.ttf")
s.AddFont("Code", "/assets/Code.ttf")
s.SetFonts("Body", "Code") // default for normal text, default for Mono text
```

Weight, italic and any variable weight range are read from each file, so a
family is one static file per style or one variable file covering a range.
`Weight(650)` on a variable font draws at exactly 650. A weight no file
covers takes the nearest one. A rune the family lacks falls back to the Go
face, then to the emoji face.

Any text node names a family with `Font`, and a span with `Font`:

```go
caution.Label("Title").Font("Display").Weight(800)
caution.RichText(
    caution.Span{Text: "plain, then "},
    caution.Span{Text: "code", Font: "Code"},
)
```

`""` means the session default. Fonts registered before the mount load
before the first frame, with a three second limit after which the frame
draws with fallbacks and swaps when they arrive. A font registered later
swaps in when it arrives. A file that fails to fetch or parse is logged and
skipped. A custom font looks the same in the desktop app and in the
browser.

Collections (`.ttc`, `.otc`) work too, and most macOS system fonts ship as
one. `AddFontFile` reads files off the server's disk. From a collection it
takes the faces whose family matches the name given, or every face when
none does. `AddInstalledFont` finds an installed family by name:

```go
s.AddInstalledFont("Helvetica")
s.AddFontFile("Code", "/System/Library/Fonts/Menlo.ttc")
s.SetFonts("Helvetica", "Code", "Inter") // families after the first two are fallbacks
```

`SetFonts` can switch families at any time, and text already on screen lays
out again. `caution.InstalledFonts()` lists the installed families, each
marked monospace or not, for a settings picker. It reads CoreText on macOS.
The list is read once and kept. A family missing from it makes
`AddInstalledFont` read it again, so a font installed while the app runs is
still found. On Linux and Windows it returns nothing and `AddInstalledFont`
returns an error, so ship the files there or name them with `AddFontFile`.

## Zoom and text size

`s.SetZoom(1.25)` scales the whole window, from 0.25 to 4. Pointer
positions and `OnResize` use zoomed units: a 1200 point wide window at
zoom 1.5 reports 800. `native.Options.OnWindow` still reports window
points.

`s.SetTextScale(ui, mono)` scales only text. `ui` applies to all text and
`mono` to monospace text on top of it, so `SetTextScale(1.1, 1.2)` draws
code at 1.32 times its size. Text scale multiplies with zoom, and
`s.MeasureText` uses it. Both settings survive a reconnect.

## Windows

`s.OpenWindow` opens another window with its own session:

```go
w, err := s.OpenWindow(caution.WindowOptions{Title: "Review", W: 720, H: 480},
    func(ws *caution.Session) caution.Node { return reviewView(ws) })
if err != nil {
    return // caution.ErrNoWindows: this client can't open windows
}
w.OnClose(dockReview)
```

The new session runs on the same goroutine as the opener, so handlers can
change nodes in both. It starts with the opener's theme, fonts, zoom and
text scale. Leave `X`, `Y`, `W` or `H` at 0 for a default. `w.SetFrame`
moves and resizes the window, and `w.OnFrame` reports when the user does.
`w.Close()` closes it, and `OnClose` fires however it closes. Closing the
opener closes its windows.

In the browser the window opens as a popup. If the browser blocks it, the
page shows a link to open it.

## Glass

`caution.Glass()` is a transparent pointer-capture surface for custom
interaction (canvases, editors, cameras). While subscribed it reports
`OnPick(x, y, target)` with the deepest server node under the point,
coalesced `OnDragTo`, and `OnDrop` as the authoritative endpoint. `OnWheel`
claims scrolling over the glass.
`OnRightPick`/`OnRightDragTo`/`OnRightDrop` claim the right button for
orbit/measure gestures, otherwise right-click keeps its context-menu
meaning. 

## Native apps

`native.Run(mount, native.Options{...})` runs the server and the native
terminal in one process over an in-memory pipe; `go build` is the bundler.

Packaging:

- macOS: `go run ./cmd/appbundle -pkg ./cmd/demo -name "My App"`
- Windows: `go run ./cmd/winapp -pkg ./cmd/demo -name "My App"`
- Linux: `go run ./cmd/linuxapp -pkg ./cmd/demo -name "My App" -install`

The packagers put the app's third-party licenses in
`THIRD_PARTY_NOTICES.txt`: in `Contents/Resources` on macOS, in
`share/doc/<slug>` on Linux, and as `<name>-THIRD_PARTY_NOTICES.txt` next
to the `.exe` on Windows.
`go run ./cmd/notices` regenerates the one at the repository root, and
`go run ./cmd/notices -wasm -o <file>` writes one for the browser terminal
alone, for a server that ships `embedded/term.wasm.gz`.

Window options (`native.Options` / `cmd/term` flags):

- `Fullscreen`, `HideCursor`, `ExitOnInput`
- `MaxFPS`: cap animation repaints.
- `CustomTitlebar`: hide the macOS system title bar and draw your own.

```go
bar := caution.Panel().Bg("$titlebar").WindowDrag().Height(40).Kids(
    caution.Label("my app"),
    caution.Button("settings").Height(26).Anchor(caution.A{Right: caution.Px(8), Top: caution.Px(7)}),
)
```

## Accessibility

The browser terminal mirrors the widget tree into a hidden DOM layer for 
screen readers.

## Deployment

`caution.ServeOpts(addr, mount, caution.Options{...})`:

- `Authorize(r) (identity, error)` runs on every connection, including
  resumes. A resumed session must present the same identity, so a leaked
  resume token cannot adopt another user's session. A refused client shows
  "access denied" and stops reconnecting. It guards the WebSocket only:
  handlers you register yourself, `ServeAssets` included, are plain HTTP
  handlers and need their own check
- `ResumeGrace`, how long a disconnected session waits for its client
  (60s by default)
- `AllowedOrigins` (same-origin by default), `TLSCert`/`TLSKey`
- mount, handlers, and `Update` closures run behind a recover barrier: a
  panicking handler logs a stack trace and shows an in-app crash dialog

Sessions live in one process's memory, so several instances behind a load
balancer need sticky routing. A client that reconnects to an instance that
doesn't know its session gets a fresh mount.

### Signing in

Auth is app state. Mount a login tree, check credentials in its handler, then
`SetRoot` to the real app. To stay signed in across reloads, issue your own
token and store it on the client:

```go
s.SetCookie(&http.Cookie{Name: "login", Value: token, MaxAge: 30 * 86400})
```

The browser keeps it in its cookie jar and the native terminal in a file per
app, and both send it on every later connection, so the next mount can read
`s.Request().Cookie("login")` and skip the login tree. `Authorize` sees it too.
A cookie set while the client is disconnected is delivered when it comes back.
`MaxAge: -1` deletes it, and `s.Close()` ends the session so the client
reconnects into a fresh mount, which together make sign-out.

To gate the page load itself, for example to redirect to an SSO login, register
the terminal's files with `ServeTerminal()` and own `/`:

```go
caution.ServeTerminal() // /app.js and /term.wasm
http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
    if _, err := r.Cookie("login"); err != nil {
        http.Redirect(w, r, "/login", http.StatusFound)
        return
    }
    caution.HostPage(w, r)
})
```

`ServeAssets(prefix, dir)` serves static files. `Image()`, `Play()` and
`AddFont()` also accept `data:` URIs. An image over 64 megapixels is refused
and logged. `s.Preload(srcs...)` and
`s.PreloadSounds(srcs...)` warm the client's caches for screens not yet
mounted.

## Clojure SDK

The Clojure SDK lives in its own repo, cljaution.

## The wire protocol

### Server to client

A full tree on mount, then patches.

```jsonc
{"t": "mount", "seq": 1, "root": {"id": 1, "type": "vstack", "p": {...}, "kids": [...]}}

{"t": "patch", "seq": 2, "ops": [
  {"op": "insert", "parent": 12, "index": 0,
   "node": {"id": 47, "type": "button", "p": {"label": "Save", "on": ["click"]}}},
  {"op": "set",    "id": 31, "p": {"text": "3 items"}},
  {"op": "move",   "id": 44, "parent": 12, "index": 2},
  {"op": "remove", "id": 19}
]}
```

Table rows travel as an op too:

```jsonc
{"op": "rows", "id": 60, "start": 180, "reset": false,
 "rows": [["E00181", "Ada Lovelace", "ada@example.com", "Engineer"]]}
```

Session-wide state such as the theme and the menu follows the same pattern
and also rides the mount. Preloads name images, sounds and font
families separately, and a sound plays through its own op:

```jsonc
{"op": "resource", "images": ["/assets/next.png"], "sounds": ["/assets/ding.wav"],
 "fonts": [{"family": "Body", "srcs": ["/assets/Body.ttf"]}]}
{"op": "fonts", "ui": "Body", "mono": ""}
{"op": "play", "src": "/assets/ding.wav"}
{"op": "play", "src": "/assets/alarm.wav", "loop": true}
{"op": "stop", "src": "/assets/alarm.wav"}
{"op": "sounds", "tokens": {"press": "/assets/click.wav"}}
```

Zoom, text scale, key capture and fullscreen are session ops as well, and a
font src ending in `#n` names face n of a collection:

```jsonc
{"op": "zoom", "zoom": 1.25}
{"op": "text-scale", "scale": [1.1, 1.2]}
{"op": "capture", "id": 3}
{"op": "window", "value": "fullscreen"}
```

Opening a window sends the opener a one-time token. The new window connects
with `window=<token>` in its query, and the server takes it only from the
opener's identity. A `frame` op moves and resizes the window:

```jsonc
{"op": "open-window", "token": "c0ffee…", "title": "Review", "frame": [0, 0, 720, 480]}
{"op": "frame", "frame": [200, 160, 720, 480]}
```

A client lists the features it supports in the `caps` query parameter of
its connection, and the server sends these ops only to clients that list
them.

A text node's `font` prop and a span's `font` field name a family. The
first mount that names fonts is applied once they load or three seconds
pass, whichever comes first.

The mount carries `loops` alongside `sounds`, and a client stops everything it
was playing before starting them.

Cookies travel as Set-Cookie strings, in a mount's `cookies` list or one per
op:

```jsonc
{"op": "cookie", "cookie": "login=abc; Path=/; Max-Age=2592000"}
```

A connection `Authorize` refuses gets `{"t": "denied"}` and is closed.

### Client to server

Each event carries the last patch seq the client applied.

```jsonc
{"t": "ev", "id": 47, "ev": "click", "seq": 2}
{"t": "ev", "id": 19, "ev": "commit", "value": "hello", "seq": 2}
{"t": "ev", "id": 60, "ev": "visible-range", "value": {"start": 180, "end": 260}, "seq": 2}
{"t": "ev", "id": 60, "ev": "row-select", "value": {"row": 14, "key": "E00015"}, "seq": 2}
{"t": "ev", "id": 0, "ev": "aux", "value": 4, "seq": 2}
{"t": "ev", "id": 0, "ev": "fullscreen", "value": true, "seq": 2}
{"t": "ev", "id": 0, "ev": "capture", "value": {"id": 3, "chord": "cmd+k"}, "seq": 2}
{"t": "ev", "id": 0, "ev": "frame", "value": {"x": 200, "y": 160, "w": 720, "h": 480}, "seq": 2}
{"t": "ev", "id": 0, "ev": "window-closed", "value": "c0ffee…", "seq": 2}
```

Node id 0 means the session owns the event, not a widget, as with a menu pick
or a viewport resize. An opener sends `window-closed` with the token of a
window that closed or never opened.

### Rules

- Events are subscription-based: the client only emits what the server
  declared its interest in, with the session-level ones (resize, aux,
  fullscreen) as the exception, since no node exists to carry the subscription
- Node ids are server-owned
- An event is delivered only if its target id is known and its seq is at least
  the id's birth seq (the mount or patch that introduced it), so an event fired
  against a replaced tree doesn't apply to an unrelated widget

## Developing in this repo

```
go run ./cmd/demo              # demo, serving the page script live from web/
go run ./cmd/bundle            # rebuild term.wasm, app.js and bundle.hash; run before every tag
go tool tsgo --noEmit -p .     # typecheck the TypeScript
GOOS=js GOARCH=wasm go vet ./cmd/termwasm/...   # vet the wasm client
go test ./...                  # Go suites, TestBundleFresh fails if embedded/ is stale
go run ./cmd/goldens           # browser vs native pixel parity (needs Chrome)
go run ./cmd/damageprobe       # partial-invalidation pixel identity
go run ./cmd/loopprobe         # presentation-loop behavior (also -browser, -leaks, -menu)
```

The headless verification mode used throughout:

```
go run ./cmd/term -shot out.png -settle 2000 -clicks "120,424@700;key:enter@900"
```

renders a live session offscreen to PNG with scripted input such as clicks
and key chords.

## Trade-offs

- Browser conveniences that don't apply inside the canvas, such as find and
  spellcheck
- Password managers partially work through the hidden input funnel
- Server-driven UI degrades with the connection
- Complex-script coverage: text shapes and reorders correctly (bidi,
  ligatures, marks), but RTL scripts render placeholder boxes
- Emoji render monochrome
- IME composition works in the browser terminal only
