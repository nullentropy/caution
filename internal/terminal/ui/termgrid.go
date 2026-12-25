package ui

import (
	"math"
	"time"
	"unicode"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/rivo/uniseg"
)

type TermRun struct {
	X                                  int
	Text                               string
	Cells                              int
	Fg, Bg, UnderColor                 *gfx.Color
	Bold, Italic, Under, Strike, Faint bool
	UnderStyle                         string
}

type TermCursor struct {
	X, Y    int
	Cells   int
	Visible bool
	Blink   bool
	Shape   string
	Ch      string
	Fg, Bg  *gfx.Color
}

type TermGrid struct {
	Core
	FontSize float32
	Family   string
	Pad      float32
	Fg, Bg   gfx.Color
	Lines    map[int][]TermRun
	Caret    TermCursor

	OnInput    func(v map[string]any)
	OnMouse    func(v map[string]any)
	OnGridSize func(cols, rows int)
	OnFocus    func(focused bool)

	focused       bool
	cols, rows    int
	swallowUntil  time.Time
	swallowKey    string
	lastActivity  time.Time
	hoverX, hover float32
	hoverCell     [2]int
	wheelAcc      float32
	wheelAccX     float32
	downCell      [2]int
	held          int

	rowCache map[int]*termRow
	fonts    [4]gfx.Font
	fontsKey termFontKey
}

type termFontKey struct {
	size   float32
	family string
	ok     bool
}

type termRow struct {
	first   *TermRun
	n       int
	cells   []int
	segs    []termSeg
	paint   termPaint
	at, len int32
}

type termPaint struct {
	ox, oy, cw, ch float32
	fg             gfx.Color
	font           termFontKey
	clip           gfx.Rect
	clipR, dx, dy  float32
}

type termSeg struct {
	run, col int
	text     string
	glyph    rune
}

func NewTermGrid() *TermGrid {
	t := &TermGrid{FontSize: 14, Fg: gfx.Hex("#d0d0d0"), Bg: gfx.Hex("#1c1c1c"), Lines: map[int][]TermRun{}, hoverCell: [2]int{-1, -1}}
	t.self = t
	return t
}

func (t *TermGrid) font(bold, italic bool) gfx.Font {
	if k := (termFontKey{t.FontSize, t.Family, true}); t.fontsKey != k {
		t.fontsKey = k
		for i := range t.fonts {
			w := 400
			if i&1 != 0 {
				w = 700
			}
			t.fonts[i] = gfx.NewFont(t.FontSize, gfx.FontOpts{Mono: true, Weight: w, Italic: i&2 != 0, Family: t.Family})
		}
	}
	i := 0
	if bold {
		i |= 1
	}
	if italic {
		i |= 2
	}
	return t.fonts[i]
}

func (t *TermGrid) row(y int, runs []TermRun) *termRow {
	if len(runs) == 0 {
		return nil
	}
	if r := t.rowCache[y]; r != nil && r.first == &runs[0] && r.n == len(runs) {
		return r
	}
	if t.rowCache == nil {
		t.rowCache = map[int]*termRow{}
	}
	r := t.rowCache[y]
	if r == nil {
		r = &termRow{}
		t.rowCache[y] = r
	}
	r.first, r.n, r.cells, r.segs, r.paint = &runs[0], len(runs), r.cells[:0], r.segs[:0], termPaint{}
	for i, run := range runs {
		r.cells = append(r.cells, runCells(run))
		r.segs = appendRunSegs(r.segs, i, run.Text)
	}
	return r
}

func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

func appendRunSegs(out []termSeg, run int, s string) []termSeg {
	if printable(s) {
		if !isBlank(s) {
			out = append(out, termSeg{run: run, text: s})
		}
		return out
	}
	start, segCol, col := -1, 0, 0
	flush := func(end int) {
		if start >= 0 && !isBlank(s[start:end]) {
			out = append(out, termSeg{run: run, col: segCol, text: s[start:end]})
		}
		start = -1
	}
	rest, state := s, -1
	for rest != "" {
		at := len(s) - len(rest)
		var g string
		var w int
		g, rest, w, state = uniseg.FirstGraphemeClusterInString(rest, state)
		c, _ := firstRune(g)
		switch {
		case w == 1 && cellGlyph(c) && len(g) == len(string(c)):
			flush(at)
			out = append(out, termSeg{run: run, col: col, glyph: c})
		case w == 1:
			if start < 0 {
				start, segCol = at, col
			}
		default:
			// wide glyphs come from fallback fonts whose advance is not two cells
			flush(at)
			if !isBlank(g) {
				out = append(out, termSeg{run: run, col: col, text: g})
			}
		}
		col += w
	}
	flush(len(s))
	return out
}

func (t *TermGrid) cell() (w, h float32) {
	if t.UI == nil || t.UI.Measure == nil {
		return t.FontSize * 0.6, t.FontSize * 1.2
	}
	r := t.UI.Measure(t.font(false, false), "MMMMMMMMMM")
	return r.Width / 10, ceil32(r.Ascent + r.Descent)
}

func (t *TermGrid) LayoutChildren() {
	t.Core.LayoutChildren()
	cw, ch := t.cell()
	if cw <= 0 || ch <= 0 {
		return
	}
	cols := int((t.Bounds.W - 2*t.Pad) / cw)
	rows := int((t.Bounds.H - 2*t.Pad) / ch)
	if cols < 1 || rows < 1 || (cols == t.cols && rows == t.rows) {
		return
	}
	t.cols, t.rows = cols, rows
	if t.OnGridSize != nil {
		t.OnGridSize(cols, rows)
	}
}

func (t *TermGrid) PaintSelf(dl *gfx.DisplayList) {
	dl.Fill(t.Bounds, t.Bg, gfx.Corners{})
	cw, ch := t.cell()
	ox, oy := t.Bounds.X+t.Pad, t.Bounds.Y+t.Pad
	colX := func(c int) float32 { return float32(math.Round(float64(ox + float32(c)*cw))) }
	rowY := func(r int) float32 { return float32(math.Round(float64(oy + float32(r)*ch))) }
	dl.PushClip(t.Bounds)
	defer dl.PopClip()
	paint := termPaint{ox: ox, oy: oy, cw: cw, ch: ch, fg: t.Fg, font: termFontKey{t.FontSize, t.Family, true}}
	paint.clip, paint.clipR = dl.Clip(), dl.ClipRadius()
	paint.dx, paint.dy = dl.Offset()
	var last *gfx.DisplayList
	was, base := -1, len(dl.Cmds)
	if u := t.UI; u != nil {
		last, was, base = u.reuse, u.selfWas, u.selfAt
	}
	for y := 0; y < t.rows; y++ {
		runs := t.Lines[y]
		row := t.row(y, runs)
		if row == nil {
			continue
		}
		at := len(dl.Cmds)
		if from := was + int(row.at); was >= 0 && row.paint == paint && from+int(row.len) <= len(last.Cmds) {
			dl.AppendFrom(last, from, from+int(row.len))
			t.UI.reused += int(row.len)
			row.at = int32(at - base)
			continue
		}
		top, bottom := rowY(y), rowY(y+1)
		for i, r := range runs {
			if r.Bg == nil {
				continue
			}
			n := row.cells[i]
			dl.FillCrisp(gfx.R(colX(r.X), top, colX(r.X+n)-colX(r.X), bottom-top), *r.Bg)
		}
		segs := row.segs
		for i, r := range runs {
			fg := t.Fg
			if r.Fg != nil {
				fg = *r.Fg
			}
			if r.Faint {
				fg = gfx.WithAlpha(fg, fg.A*0.5)
			}
			x := colX(r.X)
			f := t.font(r.Bold, r.Italic)
			for len(segs) > 0 && segs[0].run == i {
				sg := segs[0]
				segs = segs[1:]
				if sg.glyph != 0 {
					gx := colX(r.X + sg.col)
					paintCellGlyph(dl, sg.glyph, gfx.R(gx, top, colX(r.X+sg.col+1)-gx, ch), fg)
				} else {
					dl.Text(sg.text, colX(r.X+sg.col), top, f, fg)
				}
			}
			w := colX(r.X+row.cells[i]) - x
			if r.Under || r.UnderStyle != "" {
				uc := fg
				if r.UnderColor != nil {
					uc = *r.UnderColor
				}
				paintUnderline(dl, r.UnderStyle, x, top+ch-2, w, cw, uc)
			}
			if r.Strike {
				dl.Fill(gfx.R(x, top+ch/2, w, 1), fg, gfx.Corners{})
			}
		}
		row.paint, row.at, row.len = paint, int32(at-base), int32(len(dl.Cmds)-at)
	}
	t.paintCursor(dl, colX, rowY, cw, ch)
}

func paintUnderline(dl *gfx.DisplayList, style string, x, y, w, cw float32, c gfx.Color) {
	switch style {
	case "double":
		dl.Fill(gfx.R(x, y-1, w, 1), c, gfx.Corners{})
		dl.Fill(gfx.R(x, y+1, w, 1), c, gfx.Corners{})
	case "curly":
		step := max(cw/2, 2)
		for i, sx := 0, x; sx < x+w; i, sx = i+1, sx+step {
			dl.Fill(gfx.R(sx, y-1+float32(i%2)*2, min(step, x+w-sx), 1), c, gfx.Corners{})
		}
	case "dotted":
		for sx := x; sx < x+w; sx += 3 {
			dl.Fill(gfx.R(sx, y, min(1, x+w-sx), 1), c, gfx.Corners{})
		}
	case "dashed":
		dash := max(cw*0.6, 2)
		for sx := x; sx < x+w; sx += cw {
			dl.Fill(gfx.R(sx, y, min(dash, x+w-sx), 1), c, gfx.Corners{})
		}
	default:
		dl.Fill(gfx.R(x, y, w, 1), c, gfx.Corners{})
	}
}

func (t *TermGrid) paintCursor(dl *gfx.DisplayList, colX, rowY func(int) float32, cw, ch float32) {
	c := t.Caret
	if !c.Visible || c.Y >= t.rows || c.X >= t.cols || !t.caretOn() {
		return
	}
	n := c.Cells
	if n <= 0 {
		n = max(1, uniseg.StringWidth(c.Ch))
	}
	x, y := colX(c.X), rowY(c.Y)
	w := colX(c.X+n) - x
	ink := t.Fg
	if c.Fg != nil {
		ink = *c.Fg
	}
	paper := t.Bg
	if c.Bg != nil {
		paper = *c.Bg
	}
	box := gfx.R(x, y, w, ch)
	switch {
	case !t.focused || t.UI.windowInactive:
		dl.Rect(box, gfx.Transparent, gfx.RectOpts{BorderWidth: 1, BorderColor: &ink})
	case c.Shape == "bar":
		dl.Fill(gfx.R(x, y, 2, ch), ink, gfx.Corners{})
	case c.Shape == "underline":
		dl.Fill(gfx.R(x, y+ch-2, w, 2), ink, gfx.Corners{})
	default:
		dl.Fill(box, ink, gfx.Corners{})
		if c.Ch != "" && !isBlank(c.Ch) {
			dl.Text(c.Ch, x, y, t.font(false, false), paper)
		}
	}
}

func runCells(r TermRun) int {
	if r.Cells > 0 {
		return r.Cells
	}
	if printable(r.Text) {
		return len(r.Text)
	}
	return uniseg.StringWidth(r.Text)
}

func firstRune(s string) (rune, bool) {
	for _, c := range s {
		return c, true
	}
	return 0, false
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' {
			return false
		}
	}
	return true
}

func (t *TermGrid) cellAt(x, y float32) (int, int) {
	cw, ch := t.cell()
	c := int((x - t.Bounds.X - t.Pad) / cw)
	r := int((y - t.Bounds.Y - t.Pad) / ch)
	return clampInt(c, 0, max(0, t.cols-1)), clampInt(r, 0, max(0, t.rows-1))
}

func (t *TermGrid) Interactive() bool { return true }
func (t *TermGrid) Focusable() bool   { return true }
func (t *TermGrid) RawKeys() bool     { return true }

func (t *TermGrid) OnFocusChange(f bool) {
	changed := t.focused != f
	t.focused = f
	t.Touch()
	t.InvalidateWidget()
	if changed && t.OnFocus != nil {
		t.OnFocus(f)
	}
}

func (t *TermGrid) OnKey(k Key) bool {
	t.Touch()
	t.swallowUntil = time.Time{}
	if t.OnInput == nil {
		return false
	}
	if k.Meta {
		if k.Name == "v" && t.UI.ReadClipboard != nil {
			if s := t.UI.ReadClipboard(); s != "" {
				t.OnInput(map[string]any{"t": s, "paste": true})
			}
			return true
		}

		return false
	}

	if t.UI.HostText && k.Text != "" && !k.Ctrl && !k.Alt {
		t.OnInput(map[string]any{"t": k.Text})
		return true
	}
	if k.Name == " " && !k.Ctrl && !k.Alt {
		return false
	}
	if k.Ctrl || k.Alt {
		t.swallowUntil = time.Now().Add(60 * time.Millisecond)
		t.swallowKey = k.Name
	}
	t.OnInput(map[string]any{"k": k.Name, "ctrl": k.Ctrl, "alt": k.Alt, "shift": k.Shift})
	return true
}

func (t *TermGrid) OnChar(r rune) bool {
	t.Touch()
	if time.Now().Before(t.swallowUntil) {
		t.swallowUntil = time.Time{}
		if chordChar(r, t.swallowKey) {
			return true
		}
	}
	if t.OnInput != nil {
		t.OnInput(map[string]any{"t": string(r)})
	}
	return true
}

// a letter, digit or space from a different key is the next keystroke, not the chord's output
func chordChar(r rune, key string) bool {
	if k, ok := firstRune(key); ok && len(key) == len(string(k)) && unicode.ToLower(r) == unicode.ToLower(k) {
		return true
	}
	ascii := r < 0x80 && (r == ' ' || unicode.IsLetter(r) || unicode.IsDigit(r))
	return !ascii
}

func (t *TermGrid) mouse(kind string, x, y float32, extra map[string]any) {
	if t.OnMouse == nil {
		return
	}
	c, r := t.cellAt(x, y)
	v := map[string]any{"kind": kind, "x": c, "y": r, "button": 1}
	for k, val := range extra {
		v[k] = val
	}
	t.OnMouse(v)
}

func (t *TermGrid) OnPointerDown(x, y float32, count int) {
	c, r := t.cellAt(x, y)
	t.downCell = [2]int{c, r}
	t.held = 1
	t.mouse("press", x, y, map[string]any{"count": count})
}

func (t *TermGrid) OnButton(button int, down bool, x, y float32, k Key) bool {
	if t.OnMouse == nil {
		return false
	}
	// alt-click reports shift too so apps keep their local selection bypass
	extra := map[string]any{"button": button, "ctrl": k.Ctrl, "shift": k.Shift || k.Alt, "alt": k.Alt}
	if !down {
		t.held = 0
		t.mouse("release", x, y, extra)
		return true
	}
	c, r := t.cellAt(x, y)
	t.downCell = [2]int{c, r}
	t.held = button
	t.mouse("press", x, y, extra)
	return true
}

func (t *TermGrid) OnPointerDrag(x, y float32) {
	c, r := t.cellAt(x, y)
	if [2]int{c, r} == t.downCell {
		return
	}
	t.downCell = [2]int{c, r}
	t.mouse("drag", x, y, map[string]any{"button": max(t.held, 1)})
}

func (t *TermGrid) OnPointerUp(x, y float32) {
	t.held = 0
	t.mouse("release", x, y, nil)
}

func (t *TermGrid) OnPointerHover(x, y float32) {
	t.hoverX, t.hover = x, y
	c, r := t.cellAt(x, y)
	if [2]int{c, r} == t.hoverCell {
		return
	}
	t.hoverCell = [2]int{c, r}
	t.mouse("motion", x, y, map[string]any{"button": 0})
}

func (t *TermGrid) Scrollable() bool  { return t.OnMouse != nil }
func (t *TermGrid) ScrollableX() bool { return t.OnMouse != nil }

func (t *TermGrid) ScrollByX(dx float32) {
	cw, _ := t.cell()
	t.wheelAccX += dx
	notches := int(t.wheelAccX / cw)
	if notches == 0 {
		return
	}
	t.wheelAccX -= float32(notches) * cw
	t.mouse("wheel", t.hoverX, t.hover, map[string]any{"dx": notches})
}

func (t *TermGrid) ScrollBy(dy float32) {
	_, ch := t.cell()
	t.wheelAcc += dy
	notches := int(t.wheelAcc / ch)
	if notches == 0 {
		return
	}
	t.wheelAcc -= float32(notches) * ch
	t.mouse("wheel", t.hoverX, t.hover, map[string]any{"dy": notches})
}

func (t *TermGrid) Touch() { t.lastActivity = time.Now() }

func (t *TermGrid) blinks() bool {
	return t.Caret.Blink && t.Caret.Visible && t.focused && t.UI != nil && !t.UI.windowInactive
}

func (t *TermGrid) caretOn() bool {
	if !t.blinks() {
		return true
	}
	since := time.Since(t.lastActivity)
	return since >= tfBlinkFor || (since/tfBlink)%2 == 0
}

func (t *TermGrid) blinkTick() time.Duration {
	if !t.blinks() {
		return 0
	}
	since := time.Since(t.lastActivity)
	if since >= tfBlinkFor {
		return 0
	}
	return min(tfBlink-since%tfBlink, tfBlinkFor-since)
}
