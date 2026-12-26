package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/text"
)

type TextField struct {
	Core
	Value       string
	Placeholder string
	Radius      *float32
	FontSize    float32
	Mono        bool
	Family      string
	Secret      bool
	Focused     bool
	NavKeys     bool
	Debounce    *float32

	OnInput   func(v string)
	OnCommit  func(v string)
	OnSubmit  func(v string)
	OnTab     func(shift bool, value string, caret int)
	OnNav     func(dir int)
	OnDismiss func()

	OnLargePaste func(text string)

	selStart, selEnd int
	anchor           int
	scrollX          float32
	lastCommitted    string
	lastActivity     time.Time

	undo, redo []tfStep
	base       string
	lastTyping time.Time
}

type tfEdit struct {
	at        int
	old, next string
}

type tfStep struct {
	edits            []tfEdit
	selStart, selEnd int
}

const tfUndoCap = 200

var MaxPaste = 64 << 10

const tfBlink = 530 * time.Millisecond

const tfBlinkFor = 10 * time.Second

func tfPadX() float32 { return Metrics.SpacePad }

func NewTextField() *TextField {
	t := &TextField{FontSize: 14}
	t.self = t
	return t
}

func (t *TextField) font() gfx.Font {
	return gfx.NewFont(t.FontSize, gfx.FontOpts{Mono: t.Mono, Family: t.Family})
}

func (t *TextField) IntrinsicSize() Size {
	h := max(Metrics.ControlHeight, float32(int(t.UI.textSize(t.font())*1.7+0.5)))
	return Size{220, h}
}

func (t *TextField) Interactive() bool { return true }
func (t *TextField) Focusable() bool   { return !t.Disabled }
func (t *TextField) Cursor() string    { return "text" }

func (t *TextField) touch() { t.lastActivity = time.Now() }

func (t *TextField) fit(i int) int {
	i = clampInt(i, 0, len(t.Value))
	for i > 0 && i < len(t.Value) && !utf8.RuneStart(t.Value[i]) {
		i--
	}
	return i
}

func (t *TextField) caret() int { return t.fit(t.selEnd) }

func (t *TextField) selRange() (int, int) {
	s, e := t.fit(t.selStart), t.fit(t.selEnd)
	if s > e {
		s, e = e, s
	}
	return s, e
}

func (t *TextField) before(i int) int {
	_, size := utf8.DecodeLastRuneInString(t.Value[:i])
	return i - size
}

func (t *TextField) after(i int) int {
	_, size := utf8.DecodeRuneInString(t.Value[i:])
	return i + size
}

func (t *TextField) runeOf(offset int) int {
	return utf8.RuneCountInString(t.Value[:t.fit(offset)])
}

func byteOf(s string, runes int) int {
	i := 0
	for ; runes > 0 && i < len(s); runes-- {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return i
}

func (t *TextField) CaretRune() int { return t.runeOf(t.selEnd) }

func (t *TextField) Commit() {
	if t.Value == t.lastCommitted {
		return
	}
	t.lastCommitted = t.Value
	if t.OnCommit != nil {
		t.OnCommit(t.Value)
	}
}

func (t *TextField) Submit() {
	t.Commit()
	if t.OnSubmit != nil {
		t.OnSubmit(t.Value)
	}
}

func (t *TextField) ForceClear() {
	t.Value = ""
	t.lastCommitted = ""
	t.selStart, t.selEnd, t.anchor = 0, 0, 0
	t.scrollX = 0
	t.undo, t.redo, t.base = nil, nil, ""
	t.lastTyping = time.Time{}
	t.touch()
	t.InvalidateWidget()
}

func (t *TextField) ForceValue(v string) {
	t.Value = v
	t.lastCommitted = v
	n := len(v)
	t.selStart, t.selEnd, t.anchor = n, n, n
	t.undo, t.redo, t.base = nil, nil, v
	t.lastTyping = time.Time{}
	t.touch()
	t.InvalidateWidget()
}

func (t *TextField) ValueSet() {
	t.lastCommitted = t.Value
	t.lastTyping = time.Time{}
	t.touch()
	t.InvalidateWidget()
}

func (t *TextField) SelectAll() {
	t.selStart, t.anchor = 0, 0
	t.selEnd = len(t.Value)
	t.touch()
	t.InvalidateWidget()
}

func (t *TextField) OnFocusChange(focused bool) {
	t.Focused = focused
	if focused {
		t.lastCommitted = t.Value
		t.touch()
	} else {
		t.Commit()
	}
	t.InvalidateWidget()
}

func (t *TextField) edit(s, e int, insert string) {
	t.editKind(s, e, insert, false)
}

func (t *TextField) editKind(s, e int, insert string, typing bool) {
	s = t.fit(s)
	e = max(t.fit(e), s)
	changed := t.Value[s:e] != insert
	if changed {
		t.record(tfEdit{s, strings.Clone(t.Value[s:e]), strings.Clone(insert)}, typing)
		t.Value = t.Value[:s] + insert + t.Value[e:]
		t.base = t.Value
	}
	caret := s + len(insert)
	t.selStart, t.selEnd, t.anchor = caret, caret, caret
	t.touch()
	if changed && t.OnInput != nil {
		t.OnInput(t.Value)
	}
	t.InvalidateWidget()
}

func (t *TextField) rebase() {
	if t.Value == t.base {
		return
	}
	if len(t.undo) > 0 {
		t.undo = append(t.undo, tfStep{[]tfEdit{changeBetween(t.base, t.Value)}, t.selStart, t.selEnd})
	}
	t.redo = nil
	t.base = t.Value
	t.lastTyping = time.Time{}
}

func changeBetween(old, next string) tfEdit {
	p := 0
	for n := min(len(old), len(next)); p < n && old[p] == next[p]; {
		p++
	}
	q := 0
	for n := min(len(old), len(next)) - p; q < n && old[len(old)-1-q] == next[len(next)-1-q]; {
		q++
	}
	return tfEdit{p, strings.Clone(old[p : len(old)-q]), strings.Clone(next[p : len(next)-q])}
}

func (t *TextField) record(edit tfEdit, typing bool) {
	t.rebase()
	now := time.Now()
	coalesce := typing && !t.lastTyping.IsZero() && now.Sub(t.lastTyping) < time.Second && len(t.undo) > 0
	if typing {
		t.lastTyping = now
	} else {
		t.lastTyping = time.Time{}
	}
	t.redo = nil
	if !coalesce {
		if len(t.undo) == tfUndoCap {
			copy(t.undo, t.undo[1:])
			t.undo[len(t.undo)-1] = tfStep{}
			t.undo = t.undo[:len(t.undo)-1]
		}
		t.undo = append(t.undo, tfStep{selStart: t.selStart, selEnd: t.selEnd})
	}
	step := &t.undo[len(t.undo)-1]
	if n := len(step.edits); n > 0 && edit.old == "" {
		if last := &step.edits[n-1]; last.at+len(last.next) == edit.at {
			last.next += edit.next
			return
		}
	}
	step.edits = append(step.edits, edit)
}

func (t *TextField) show(value string, selStart, selEnd int) {
	changed := value != t.Value
	t.Value, t.base = value, value
	t.selStart, t.selEnd, t.anchor = selStart, selEnd, selEnd
	t.lastTyping = time.Time{}
	t.touch()
	if changed && t.OnInput != nil {
		t.OnInput(t.Value)
	}
	t.InvalidateWidget()
}

func (t *TextField) undoEdit() {
	t.rebase()
	if len(t.undo) == 0 {
		return
	}
	step := t.undo[len(t.undo)-1]
	t.undo[len(t.undo)-1] = tfStep{}
	t.undo = t.undo[:len(t.undo)-1]
	v := t.Value
	for i := len(step.edits) - 1; i >= 0; i-- {
		e := step.edits[i]
		v = v[:e.at] + e.old + v[e.at+len(e.next):]
	}
	t.redo = append(t.redo, tfStep{step.edits, t.selStart, t.selEnd})
	t.show(v, step.selStart, step.selEnd)
}

func (t *TextField) redoEdit() {
	t.rebase()
	if len(t.redo) == 0 {
		return
	}
	step := t.redo[len(t.redo)-1]
	t.redo[len(t.redo)-1] = tfStep{}
	t.redo = t.redo[:len(t.redo)-1]
	v := t.Value
	for _, e := range step.edits {
		v = v[:e.at] + e.next + v[e.at+len(e.old):]
	}
	t.undo = append(t.undo, tfStep{step.edits, t.selStart, t.selEnd})
	t.show(v, step.selStart, step.selEnd)
}

func (t *TextField) revert() bool {
	if t.Value == t.lastCommitted {
		return false
	}
	t.record(changeBetween(t.Value, t.lastCommitted), false)
	t.Value, t.base = t.lastCommitted, t.lastCommitted
	n := len(t.Value)
	t.selStart, t.selEnd, t.anchor = n, n, n
	t.touch()
	if t.OnInput != nil {
		t.OnInput(t.Value)
	}
	t.InvalidateWidget()
	return true
}

func (t *TextField) moveCaret(to int, extend bool) {
	to = t.fit(to)
	if extend {
		t.selEnd = to
	} else {
		t.selStart, t.selEnd, t.anchor = to, to, to
	}
	t.touch()
	t.InvalidateWidget()
}

func (t *TextField) wordLeft(from int) int {
	i := t.fit(from)
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(t.Value[:i])
		if isWordRune(r) {
			break
		}
		i -= size
	}
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(t.Value[:i])
		if !isWordRune(r) {
			break
		}
		i -= size
	}
	return i
}

func (t *TextField) wordRight(from int) int {
	i := t.fit(from)
	for i < len(t.Value) {
		r, size := utf8.DecodeRuneInString(t.Value[i:])
		if isWordRune(r) {
			break
		}
		i += size
	}
	for i < len(t.Value) {
		r, size := utf8.DecodeRuneInString(t.Value[i:])
		if !isWordRune(r) {
			break
		}
		i += size
	}
	return i
}

func (t *TextField) wordRangeAt(i int) (int, int) {
	if t.Value == "" {
		return 0, 0
	}
	i = t.fit(i)
	if i == len(t.Value) {
		i = t.before(i)
	}
	r, size := utf8.DecodeRuneInString(t.Value[i:])
	target := isWordRune(r)
	s, e := i, i+size
	for s > 0 {
		r, size := utf8.DecodeLastRuneInString(t.Value[:s])
		if isWordRune(r) != target {
			break
		}
		s -= size
	}
	for e < len(t.Value) {
		r, size := utf8.DecodeRuneInString(t.Value[e:])
		if isWordRune(r) != target {
			break
		}
		e += size
	}
	return s, e
}

func (t *TextField) OnChar(r rune) bool {
	if r < 0x20 || r == 0x7f || t.hostEdited() {
		return false
	}
	t.sound("type")
	s, e := t.selRange()
	t.editKind(s, e, string(r), true)
	return true
}

func (t *TextField) hostEdited() bool { return t.UI != nil && t.UI.HostText }

func (t *TextField) SyncFromHost(value string, selStart, selEnd int, typed bool) {
	if len(value)-len(t.Value) > MaxPaste && t.refusePaste(inserted(t.Value, value)) {
		t.InvalidateWidget()
		return
	}
	selStart, selEnd = byteOf(value, selStart), byteOf(value, selEnd)
	changed := value != t.Value
	t.Value = value
	if changed || selStart != t.selStart || selEnd != t.selEnd {
		t.selStart, t.selEnd, t.anchor = selStart, selEnd, selStart
		t.touch()
	}
	if typed {
		t.sound("type")
	}
	if changed && t.OnInput != nil {
		t.OnInput(value)
	}
	t.InvalidateWidget()
}

func (t *TextField) hostKey(k Key) bool {
	switch k.Name {
	case "Enter":
		t.Submit()
		return true
	case "Escape":
		return t.revert()
	}
	return false
}

func (t *TextField) OnKey(k Key) bool {
	if t.hostEdited() {
		return t.hostKey(k)
	}
	n := len(t.Value)
	s, e := t.selRange()
	caret := t.caret()
	cmdish := k.Meta || k.Ctrl
	switch k.Name {
	case "Enter":
		t.Submit()
		return true
	case "Backspace":
		switch {
		case s != e:
			t.edit(s, e, "")
		case k.Meta:
			t.edit(0, caret, "")
		case k.Alt:
			t.edit(t.wordLeft(caret), caret, "")
		case caret > 0:
			t.edit(t.before(caret), caret, "")
		}
		return true
	case "Delete":
		if s != e {
			t.edit(s, e, "")
		} else if caret < n {
			t.edit(caret, t.after(caret), "")
		}
		return true
	case "Left":
		to := t.before(caret)
		switch {
		case k.Meta:
			to = 0
		case k.Alt:
			to = t.wordLeft(caret)
		case s != e && !k.Shift:
			to = s
		}
		t.moveCaret(to, k.Shift)
		return true
	case "Right":
		to := t.after(caret)
		switch {
		case k.Meta:
			to = n
		case k.Alt:
			to = t.wordRight(caret)
		case s != e && !k.Shift:
			to = e
		}
		t.moveCaret(to, k.Shift)
		return true
	case "Up", "Home":
		t.moveCaret(0, k.Shift)
		return true
	case "Down", "End":
		t.moveCaret(n, k.Shift)
		return true
	case "a":
		if cmdish {
			t.SelectAll()
			return true
		}
	case "c":
		if cmdish && s != e {
			t.writeClipboard(s, e)
			return true
		}
	case "x":
		if cmdish {
			if s != e {
				t.writeClipboard(s, e)
				t.edit(s, e, "")
			}
			return true
		}
	case "v":
		if cmdish {
			t.paste()
			return true
		}
	case "z":
		if cmdish {
			if k.Shift {
				t.redoEdit()
			} else {
				t.undoEdit()
			}
			return true
		}
	case "Escape":
		return t.revert()
	}
	return false
}

func (t *TextField) writeClipboard(s, e int) {
	if t.UI.WriteClipboard == nil {
		return
	}
	t.UI.WriteClipboard(t.Value[s:e])
}

func (t *TextField) Insert(s string) {
	a, b := t.selRange()
	t.edit(a, b, s)
}

func (t *TextField) refusePaste(text string) bool {
	if len(text) <= MaxPaste {
		return false
	}
	if t.OnLargePaste != nil {
		t.OnLargePaste(text)
	}
	return true
}

func (t *TextField) paste() {
	if t.UI.ReadClipboard == nil {
		return
	}
	raw := t.UI.ReadClipboard()
	if t.refusePaste(raw) {
		return
	}
	if raw == "" {
		if t.UI.PasteImage != nil {
			b := t.Bounds
			t.UI.PasteImage(b.X+b.W/2, b.Y+b.H/2)
		}
		return
	}
	clip := strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, raw)
	if clip == "" {
		return
	}
	s, e := t.selRange()
	t.edit(s, e, clip)
}

func runeBoundaryXs(run *text.Run, runeCount int) []float32 {
	xs := make([]float32, runeCount+1)
	seen := make([]bool, runeCount+1)
	for _, g := range run.Glyphs {
		if g.Cluster >= 0 && g.Cluster <= runeCount && !seen[g.Cluster] {
			xs[g.Cluster] = g.X
			seen[g.Cluster] = true
		}
	}
	xs[runeCount] = run.Width
	for i := 1; i < runeCount; i++ {
		if !seen[i] {
			xs[i] = xs[i-1]
		}
	}
	return xs
}

func (t *TextField) boundaryXs() []float32 {
	run := t.UI.Measure(t.font(), t.displayValue())
	return runeBoundaryXs(run, utf8.RuneCountInString(t.Value))
}

func (t *TextField) xAt(xs []float32, i int) float32 {
	return xs[clampInt(i, 0, len(xs)-1)]
}

func (t *TextField) runeAtX(xs []float32, x float32) int {
	best, bestD := 0, float32(1e30)
	for i, bx := range xs {
		if d := abs32(x - bx); d < bestD {
			bestD, best = d, i
		}
	}
	return best
}

func (t *TextField) displayValue() string {
	if t.Secret {
		return strings.Repeat("*", utf8.RuneCountInString(t.Value))
	}
	return t.Value
}

func (t *TextField) PaintSelf(dl *gfx.DisplayList) {
	b := t.Bounds
	if t.UI.ShowFocusRing(t) {
		PaintFocusRing(dl, b, radiusOr(t.Radius, Metrics.RadiusControl))
	}
	border := Theme["controlEdge"]
	bw := Metrics.BorderWidth
	if t.Focused {
		border = Theme["accent"]
		bw = Metrics.BorderWidth * 1.5
	}
	dl.Rect(b, *Theme["panelInset"], gfx.RectOpts{
		Radius: gfx.CornerRadius(radiusOr(t.Radius, Metrics.RadiusControl)), BorderWidth: bw, BorderColor: border,
	})

	val := t.displayValue()
	run := t.UI.Measure(t.font(), val)
	xs := t.boundaryXs()
	innerW := b.W - tfPadX()*2
	textH := run.Ascent + run.Descent
	textY := b.Y + (b.H-textH)/2

	if t.Focused {
		caretX := t.xAt(xs, t.runeOf(t.selEnd))
		if caretX-t.scrollX > innerW {
			t.scrollX = caretX - innerW
		}
		if caretX-t.scrollX < 0 {
			t.scrollX = caretX
		}
	}
	textX := b.X + tfPadX() - t.scrollX

	dl.PushClip(gfx.Inset(b, 1.5))
	if t.Value == "" && t.Placeholder != "" {
		dl.Text(t.Placeholder, b.X+tfPadX(), textY, t.font(), *Theme["inkFaint"])
	}
	s, e := t.selRange()
	if t.Focused && s != e {
		x0 := t.xAt(xs, t.runeOf(s))
		x1 := t.xAt(xs, t.runeOf(e))
		dl.Fill(gfx.R(textX+x0-1, textY-1, x1-x0+2, textH+2),
			gfx.WithAlpha(*Theme["accent"], 0.35), gfx.CornerRadius(2))
	}

	dl.Text(val, textX, textY, t.font(), *Theme["ink"])
	if t.Focused && s == e && t.blinkOn() {
		dl.Fill(gfx.R(textX+t.xAt(xs, t.runeOf(t.selEnd)), textY-1, 1.5, textH+2),
			*Theme["accent"], gfx.Corners{})
	}
	dl.PopClip()
}

func (t *TextField) blinkOn() bool {
	if t.UI.windowInactive {
		return false
	}
	since := time.Since(t.lastActivity)
	return since >= tfBlinkFor || (since/tfBlink)%2 == 0
}

func (t *TextField) blinkTick() time.Duration {
	if t.UI.windowInactive {
		return 0
	}
	since := time.Since(t.lastActivity)
	if since >= tfBlinkFor {
		return 0
	}
	return min(tfBlink-since%tfBlink, tfBlinkFor-since)
}

func (t *TextField) OnPointerDown(x, _ float32, detail int) {
	xs := t.boundaryXs()
	i := byteOf(t.Value, t.runeAtX(xs, x-(t.Bounds.X+tfPadX())+t.scrollX))
	switch {
	case detail >= 3:
		t.SelectAll()
	case detail == 2:
		s, e := t.wordRangeAt(i)
		t.selStart, t.selEnd, t.anchor = s, e, s
		t.touch()
		t.InvalidateWidget()
	default:
		t.selStart, t.selEnd, t.anchor = i, i, i
		t.touch()
		t.InvalidateWidget()
	}
}

func (t *TextField) OnPointerDrag(x, _ float32) {
	xs := t.boundaryXs()
	i := byteOf(t.Value, t.runeAtX(xs, x-(t.Bounds.X+tfPadX())+t.scrollX))
	if t.selStart != t.anchor || t.selEnd != i {
		t.selStart, t.selEnd = t.anchor, i
		t.touch()
		t.InvalidateWidget()
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func inserted(old, next string) string {
	p := 0
	for p < len(old) && old[p] == next[p] {
		p++
	}
	q := 0
	for q < len(old)-p && old[len(old)-1-q] == next[len(next)-1-q] {
		q++
	}
	return strings.ToValidUTF8(next[p:len(next)-q], "")
}
