package ui

import (
	"strings"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/wire"
)

type MenuSpec struct {
	Title string
	Items []MenuItemSpec
}

type MenuItemSpec struct {
	ID       int
	Title    string
	Key      string
	Sep      bool
	Items    []MenuItemSpec
	Checked  bool
	Disabled bool
}

func MenubarH() float32 { return Metrics.RowHeight }

func mbRowH() float32 { return Metrics.RowHeight }

var barFont = gfx.NewFont(13, gfx.FontOpts{})
var sectionFont = gfx.NewFont(11, gfx.FontOpts{})

const (
	titlePad = 10
	mbSepH   = 9
	mbPad    = 6
)

type MenuBar struct {
	Core
	menus    []MenuSpec
	onPick   func(id int)
	hoverIdx int
	openIdx  int
	popover  *menuPopover
	shown    bool
}

func (u *UI) SetMenubar(menus []MenuSpec, onPick func(id int)) {
	hadBar := u.bar() != nil
	withItems := menus[:0:0]
	for _, m := range menus {
		if len(m.Items) > 0 {
			withItems = append(withItems, m)
		}
	}
	if len(withItems) == 0 {
		u.Menubar = nil
	} else {
		mb := &MenuBar{menus: withItems, onPick: onPick, hoverIdx: -1, openIdx: -1, shown: u.Menubar != nil && u.Menubar.shown}
		mb.self = mb
		mb.UI = u
		u.Menubar = mb
	}
	if (u.bar() != nil) == hadBar {
		u.changed()
		return
	}
	u.InvalidateAll()
}

func (u *UI) bar() *MenuBar {
	if u.Menubar == nil || u.MenuAutoHide && !u.Menubar.shown {
		return nil
	}
	return u.Menubar
}

func (u *UI) ToggleMenubar() {
	if u.Menubar == nil || !u.MenuAutoHide {
		return
	}
	if u.Menubar.shown {
		u.HideMenubar()
		return
	}
	u.Menubar.shown = true
	u.InvalidateAll()
}

func (u *UI) HideMenubar() {
	m := u.Menubar
	if m == nil || !u.MenuAutoHide || !m.shown {
		return
	}
	m.shown = false
	if m.popover != nil && u.Overlay == Widget(m.popover) {
		u.dismissOverlay()
	}
	m.popover, m.openIdx, m.hoverIdx = nil, -1, -1
	u.InvalidateAll()
}

func (m *MenuBar) Combos() map[string]int {
	out := map[string]int{}
	var walk func(items []MenuItemSpec)
	walk = func(items []MenuItemSpec) {
		for _, it := range items {
			if len(it.Items) > 0 {
				walk(it.Items)
			} else if combo := CanonicalMenuCombo(it.Key); it.ID != 0 && !it.Disabled && combo != "" {
				out[combo] = it.ID
			}
		}
	}
	for _, menu := range m.menus {
		walk(menu.Items)
	}
	return out
}

func (m *MenuBar) Perform(id int) bool {
	found := false
	var walk func(items []MenuItemSpec)
	walk = func(items []MenuItemSpec) {
		for _, it := range items {
			if len(it.Items) > 0 {
				walk(it.Items)
			} else if it.ID == id && !it.Disabled {
				found = true
			}
		}
	}
	for _, menu := range m.menus {
		walk(menu.Items)
	}
	if found {
		m.sound("select")
		m.UI.HideMenubar()
		m.onPick(id)
	}
	return found
}

func (m *MenuBar) Interactive() bool { return true }

func (m *MenuBar) PaintSelf(dl *gfx.DisplayList) {
	if m.popover != nil && m.UI.Overlay != Widget(m.popover) {
		m.popover = nil
		m.openIdx = -1
	}
	b := m.Bounds
	dl.Fill(b, *Theme["titlebar"], gfx.Corners{})
	hair := Metrics.BorderWidth
	dl.Fill(gfx.R(b.X, b.Y+b.H-hair, b.W, hair), *Theme["edgeSoft"], gfx.Corners{})
	x := b.X + titlePad
	for i, menu := range m.menus {
		w := m.titleW(menu.Title)
		active := i == m.openIdx
		if active || i == m.hoverIdx {
			c := *Theme["control"]
			if active {
				c = gfx.WithAlpha(*Theme["accent"], 0.25)
			}
			dl.Fill(gfx.R(x, b.Y+3, w, b.H-7), c, gfx.CornerRadius(Metrics.RadiusControl))
		}
		run := m.UI.Measure(barFont, menu.Title)
		ink := Theme["inkDim"]
		if active || i == m.hoverIdx {
			ink = Theme["ink"]
		}
		dl.Text(menu.Title, x+titlePad, b.Y+(b.H-1-(run.Ascent+run.Descent))/2, barFont, *ink)
		x += w
	}
}

func (m *MenuBar) OnPointerDown(x, _ float32, _ int) {
	i := m.titleAt(x)
	if i < 0 {
		return
	}
	if i == m.openIdx {
		m.UI.CloseOverlay()
		return
	}
	m.open(i)
}

func (m *MenuBar) OnPointerHover(x, _ float32) {
	i := m.titleAt(x)
	if i != m.hoverIdx {
		m.hoverIdx = i
		m.InvalidateWidget()
	}
	if m.openIdx >= 0 && i >= 0 && i != m.openIdx {
		m.open(i)
	}
}

func (m *MenuBar) OnHoverChange(hovered bool) {
	if !hovered && m.hoverIdx != -1 {
		m.hoverIdx = -1
		m.Repaint()
	}
}

func (m *MenuBar) open(i int) {
	m.openIdx = i
	m.popover = openMenuPopover(m.UI, m.menus[i].Items, m.onPick, m.titleX(i), m.Bounds.Y+m.Bounds.H)
	m.sound("open")
	m.InvalidateWidget()
}

func (m *MenuBar) titleW(title string) float32 {
	return ceil32(m.UI.Measure(barFont, title).Width) + titlePad*2
}

func (m *MenuBar) titleX(idx int) float32 {
	x := m.Bounds.X + titlePad
	for i := 0; i < idx; i++ {
		x += m.titleW(m.menus[i].Title)
	}
	return x
}

func (m *MenuBar) titleAt(absX float32) int {
	x := m.Bounds.X + titlePad
	for i := range m.menus {
		w := m.titleW(m.menus[i].Title)
		if absX >= x && absX < x+w {
			return i
		}
		x += w
	}
	return -1
}

type menuRow struct {
	item    MenuItemSpec
	indent  int
	section bool
}

type menuPopover struct {
	Core
	rows     []menuRow
	onPick   func(id int)
	hoverRow int
	gutter   float32
}

func openMenuPopover(u *UI, items []MenuItemSpec, onPick func(id int), x, y float32) *menuPopover {
	var rows []menuRow
	var flatten func(list []MenuItemSpec, indent int)
	flatten = func(list []MenuItemSpec, indent int) {
		for _, it := range list {
			if len(it.Items) > 0 {
				rows = append(rows, menuRow{item: it, indent: indent, section: true})
				flatten(it.Items, indent+1)
			} else {
				rows = append(rows, menuRow{item: it, indent: indent})
			}
		}
	}
	flatten(items, 0)
	p := &menuPopover{rows: rows, onPick: onPick, hoverRow: -1}
	p.self = p
	p.UI = u
	for _, r := range rows {
		if r.item.Checked {
			p.gutter = 14
		}
	}
	w := float32(160)
	h := float32(mbPad * 2)
	for _, r := range rows {
		if r.item.Sep {
			h += mbSepH
			continue
		}
		h += mbRowH()
		label := ceil32(u.Measure(barFont, r.item.Title).Width) + float32(r.indent*12) + p.gutter
		key := float32(0)
		if r.item.Key != "" {
			key = ceil32(u.Measure(barFont, ComboLabel(r.item.Key)).Width) + 24
		}
		w = max(w, label+key+44)
	}
	w = min(w, 360)
	px := max(8, min(x, u.lastW-w-8))
	py := max(8, min(y, u.lastH-h-8))
	p.Bounds = gfx.R(px, py, w, h)
	u.OpenOverlay(p)
	return p
}

func (p *menuPopover) Interactive() bool { return true }

func (p *menuPopover) visualBounds() gfx.Rect { return shadowBounds(p.Bounds, 24, 0, 10) }

func (p *menuPopover) PaintSelf(dl *gfx.DisplayList) {
	b := p.Bounds
	dl.Shadow(b, gfx.WithAlpha(gfx.Black, 0.45), 24, gfx.CornerRadius(Metrics.RadiusPopover), 0, 10)
	dl.Rect(b, *Theme["panel"], gfx.RectOpts{Radius: gfx.CornerRadius(Metrics.RadiusPopover), BorderWidth: Metrics.BorderWidth, BorderColor: Theme["edge"]})
	y := b.Y + mbPad
	for i, r := range p.rows {
		it := r.item
		if it.Sep {
			dl.Fill(gfx.R(b.X+8, y+mbSepH/2, b.W-16, Metrics.BorderWidth), *Theme["edgeSoft"], gfx.Corners{})
			y += mbSepH
			continue
		}
		x := b.X + 14 + p.gutter + float32(r.indent*12)
		if r.section {
			mm := p.UI.Measure(sectionFont, it.Title)
			dl.Text(it.Title, x, y+(mbRowH()-(mm.Ascent+mm.Descent))/2, sectionFont, *Theme["inkFaint"])
			y += mbRowH()
			continue
		}
		if i == p.hoverRow {
			dl.Fill(gfx.R(b.X+4, y, b.W-8, mbRowH()), gfx.WithAlpha(*Theme["accent"], 0.25), gfx.CornerRadius(Metrics.RadiusControl))
		}
		ink, keyInk := *Theme["ink"], *Theme["inkFaint"]
		if it.Disabled {
			ink, keyInk = *Theme["inkFaint"], gfx.WithAlpha(keyInk, 0.5)
		}
		if it.Checked {
			PaintCheck(dl, b.X+14+4, y+mbRowH()/2, ink)
		}
		mm := p.UI.Measure(barFont, it.Title)
		dl.Text(it.Title, x, y+(mbRowH()-(mm.Ascent+mm.Descent))/2, barFont, ink)
		if it.Key != "" {
			label := ComboLabel(it.Key)
			km := p.UI.Measure(barFont, label)
			dl.Text(label, b.X+b.W-14-km.Width, y+(mbRowH()-(km.Ascent+km.Descent))/2, barFont, keyInk)
		}
		y += mbRowH()
	}
}

func (p *menuPopover) OnPointerDown(_, y float32, _ int) {
	i := p.rowAt(y)
	if i < 0 || p.rows[i].section || p.rows[i].item.ID == 0 || p.rows[i].item.Disabled {
		return
	}
	id := p.rows[i].item.ID
	p.UI.dismissOverlay()
	p.sound("select")
	p.UI.HideMenubar()
	p.onPick(id)
}

func (p *menuPopover) OnPointerHover(_, y float32) {
	i := p.rowAt(y)
	if i >= 0 && (p.rows[i].section || p.rows[i].item.Disabled) {
		i = -1
	}
	if i != p.hoverRow {
		p.hoverRow = i
		p.InvalidateWidget()
	}
}

func (p *menuPopover) rowAt(absY float32) int {
	y := p.Bounds.Y + mbPad
	for i, r := range p.rows {
		h := float32(mbRowH())
		if r.item.Sep {
			h = mbSepH
		}
		if absY >= y && absY < y+h {
			if r.item.Sep {
				return -1
			}
			return i
		}
		y += h
	}
	return -1
}

func CanonicalMenuCombo(spec string) string {
	out, _ := wire.MenuCombo(spec)
	return out
}

func ComboLabel(spec string) string {
	canonical := CanonicalMenuCombo(spec)
	if canonical == "" {
		return spec
	}
	key := canonical
	set := map[string]bool{}
	for _, m := range [...]string{"cmd", "ctrl", "alt", "shift"} {
		if rest, ok := strings.CutPrefix(key, m+"+"); ok {
			key, set[m] = rest, true
		}
	}
	out := ""
	for _, m := range [...][2]string{{"ctrl", "Ctrl"}, {"alt", "Alt"}, {"shift", "Shift"}, {"cmd", "Cmd"}} {
		if set[m[0]] {
			out += m[1] + "+"
		}
	}
	return out + strings.ToUpper(key[:1]) + key[1:]
}
