package ui

import (
	"testing"

	"github.com/nullentropy/caution/internal/terminal/gfx"
)

func demoMenus(picked *[]int) ([]MenuSpec, func(id int)) {
	menus := []MenuSpec{
		{Title: "Rows", Items: []MenuItemSpec{
			{ID: 1, Title: "Add Row", Key: "n"},
			{Sep: true},
			{ID: 2, Title: "Clear Rows…", Key: "shift+cmd+k"},
			{Title: "Presets", Items: []MenuItemSpec{
				{ID: 3, Title: "Ten"},
				{ID: 4, Title: "Hundred", Key: "ctrl+opt+h"},
			}},
		}},
		{Title: "Theme", Items: []MenuItemSpec{
			{ID: 5, Title: "Midnight"},
		}},
	}
	return menus, func(id int) { *picked = append(*picked, id) }
}

func TestMenubarHeight(t *testing.T) {
	u := fakeUi()
	root := NewPanel()
	u.Root = root

	var picked []int
	menus, pick := demoMenus(&picked)
	u.SetMenubar(menus, pick)
	dl := &gfx.DisplayList{}
	u.BuildFrame(dl, 800, 600)
	wantBounds(t, root, 0, MenubarH(), 800, 600-MenubarH())
	wantBounds(t, u.Menubar, 0, 0, 800, MenubarH())

	u.SetMenubar(nil, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	if u.Menubar != nil {
		t.Fatal("empty spec must clear the bar")
	}
	wantBounds(t, root, 0, 0, 800, 600)
}

func TestMenubarClick(t *testing.T) {
	u := fakeUi()
	u.Root = NewPanel()
	var picked []int
	menus, pick := demoMenus(&picked)
	u.SetMenubar(menus, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)

	u.PointerDown(20, 13)
	u.PointerUp(20, 13)
	if u.Overlay == nil {
		t.Fatal("clicking a title must open its dropdown")
	}
	pop, ok := u.Overlay.(*menuPopover)
	if !ok {
		t.Fatalf("overlay is %T, want *menuPopover", u.Overlay)
	}
	y := pop.Bounds.Y + mbPad + 13
	u.PointerDown(pop.Bounds.X+20, y)
	u.PointerUp(pop.Bounds.X+20, y)
	if len(picked) != 1 || picked[0] != 1 {
		t.Fatalf("picked = %v, want [1]", picked)
	}
	if u.Overlay != nil {
		t.Fatal("a pick must close the dropdown")
	}
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	if u.Menubar.openIdx != -1 {
		t.Fatalf("openIdx = %d after pick, want -1", u.Menubar.openIdx)
	}
}

func TestMenubarSections(t *testing.T) {
	u := fakeUi()
	u.Root = NewPanel()
	var picked []int
	menus, pick := demoMenus(&picked)
	u.SetMenubar(menus, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	u.PointerDown(20, 13)
	pop := u.Overlay.(*menuPopover)
	y := pop.Bounds.Y + mbPad + 26 + 9 + 26 + 13
	u.PointerDown(pop.Bounds.X+20, y)
	if len(picked) != 0 {
		t.Fatalf("section header picked %v; must be inert", picked)
	}
	if u.Overlay == nil {
		t.Fatal("clicking a section header must not close the menu")
	}
	y += 26
	u.PointerDown(pop.Bounds.X+30, y)
	if len(picked) != 1 || picked[0] != 3 {
		t.Fatalf("picked = %v, want [3]", picked)
	}
}

func TestMenubarKeys(t *testing.T) {
	u := fakeUi()
	u.Root = NewPanel()
	var picked []int
	menus, pick := demoMenus(&picked)
	u.SetMenubar(menus, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)

	if !u.KeyDown(Key{Name: "n", Meta: true}) {
		t.Fatal("Cmd+N must be consumed by the menu")
	}
	if !u.KeyDown(Key{Name: "k", Meta: true, Shift: true}) {
		t.Fatal("Shift+Cmd+K must be consumed by the menu")
	}
	if !u.KeyDown(Key{Name: "h", Ctrl: true, Alt: true}) {
		t.Fatal("Ctrl+Alt+H must be consumed by the menu")
	}
	if u.KeyDown(Key{Name: "z", Meta: true}) {
		t.Fatal("an unbound chord must not be consumed")
	}
	want := []int{1, 2, 4}
	if len(picked) != 3 || picked[0] != want[0] || picked[1] != want[1] || picked[2] != want[2] {
		t.Fatalf("picked = %v, want %v", picked, want)
	}
}

func TestMenuCombo(t *testing.T) {
	cases := []struct{ spec, canonical, label string }{
		{"n", "cmd+n", "Cmd+N"},
		{"shift+cmd+k", "cmd+shift+k", "Shift+Cmd+K"},
		{"cmd+shift+k", "cmd+shift+k", "Shift+Cmd+K"},
		{"ctrl+opt+t", "ctrl+alt+t", "Ctrl+Alt+T"},
		{"alt+enter", "alt+enter", "Alt+Enter"},
	}
	for _, c := range cases {
		if got := CanonicalMenuCombo(c.spec); got != c.canonical {
			t.Fatalf("CanonicalMenuCombo(%q) = %q, want %q", c.spec, got, c.canonical)
		}
		if got := ComboLabel(c.spec); got != c.label {
			t.Fatalf("ComboLabel(%q) = %q, want %q", c.spec, got, c.label)
		}
	}
}

func TestMenubarPerform(t *testing.T) {
	u := fakeUi()
	u.Root = NewPanel()
	var picked []int
	menus, pick := demoMenus(&picked)
	u.SetMenubar(menus, pick)
	if !u.Menubar.Perform(3) {
		t.Fatal("Perform(3) must find the nested item")
	}
	if u.Menubar.Perform(99) {
		t.Fatal("Perform(99) must report unknown ids")
	}
	if len(picked) != 1 || picked[0] != 3 {
		t.Fatalf("picked = %v, want [3]", picked)
	}
}

func TestMenubarDisabled(t *testing.T) {
	u := fakeUi()
	u.Root = NewPanel()
	var picked []int
	menus, pick := demoMenus(&picked)
	menus[0].Items[0].Disabled = true
	u.SetMenubar(menus, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	u.PointerDown(20, 13)
	pop := u.Overlay.(*menuPopover)
	y := pop.Bounds.Y + mbPad + 13
	u.PointerDown(pop.Bounds.X+20, y)
	u.CloseOverlay()
	u.KeyDown(Key{Name: "n", Meta: true})
	if len(picked) != 0 || u.Menubar.Perform(1) {
		t.Fatalf("disabled item picked %v", picked)
	}
}

func hiddenBar(t *testing.T) (*UI, *Panel, *[]int) {
	u := fakeUi()
	root := NewPanel()
	u.Root = root
	u.MenuAutoHide = true
	picked := &[]int{}
	menus, pick := demoMenus(picked)
	u.SetMenubar(menus, pick)
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	wantBounds(t, root, 0, 0, 800, 600)
	return u, root, picked
}

func TestAutoHide(t *testing.T) {
	u, root, picked := hiddenBar(t)
	u.ToggleMenubar()
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	wantBounds(t, root, 0, MenubarH(), 800, 600-MenubarH())
	u.PointerDown(20, 13)
	u.PointerUp(20, 13)
	pop := u.Overlay.(*menuPopover)
	y := pop.Bounds.Y + mbPad + 13
	u.PointerDown(pop.Bounds.X+20, y)
	u.PointerUp(pop.Bounds.X+20, y)
	if len(*picked) != 1 || u.bar() != nil {
		t.Fatalf("picked = %v, bar shown = %v; a pick must hide the bar", *picked, u.bar() != nil)
	}
	u.ToggleMenubar()
	u.ToggleMenubar()
	if u.bar() != nil {
		t.Fatal("a second alt must hide the bar")
	}
}

func TestAutoHideEsc(t *testing.T) {
	u, _, _ := hiddenBar(t)
	u.ToggleMenubar()
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	u.PointerDown(20, 13)
	u.PointerUp(20, 13)
	u.KeyDown(Key{Name: "Escape"})
	if u.bar() != nil || u.Overlay != nil {
		t.Fatal("escape must close the menu and hide the bar")
	}
}

func TestAutoHideClick(t *testing.T) {
	u, _, picked := hiddenBar(t)
	u.ToggleMenubar()
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	u.PointerDown(400, 300)
	u.PointerUp(400, 300)
	if u.bar() != nil {
		t.Fatal("a click elsewhere must hide the bar")
	}
	u.ToggleMenubar()
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	u.PointerDown(20, 13)
	u.PointerUp(20, 13)
	u.PointerDown(700, 500)
	u.PointerUp(700, 500)
	if u.bar() != nil || u.Overlay != nil || len(*picked) != 0 {
		t.Fatal("a click outside an open menu must close it and hide the bar")
	}
}

func TestAutoHideKeys(t *testing.T) {
	u, _, picked := hiddenBar(t)
	if u.KeyDown(Key{Name: "h", Ctrl: true, Alt: true}); len(*picked) != 1 || (*picked)[0] != 4 {
		t.Fatalf("picked = %v, want [4]; shortcuts must work while hidden", *picked)
	}
}
