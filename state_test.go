package caution

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/gfx"
	"github.com/nullentropy/caution/internal/terminal/proto"
	"github.com/nullentropy/caution/internal/terminal/text"
	"github.com/nullentropy/caution/internal/terminal/ui"
)

func TestControlState(t *testing.T) {
	opts := []string{"a", "b", "c"}
	field, area := TextField(""), TextArea("")
	box := Checkbox("agree", false)
	sel, radio, tabs := Select(opts, 0), Radio(opts, 0), TabBar(opts, 0)
	slider := Slider(0, 10, 0).Step(1)
	read := make(chan string, 1)
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		s.OnShortcut("cmd+s", func() {
			read <- fmt.Sprintf("%q %q %v %d %d %d %v", field.Value(), area.Value(), box.Checked(),
				sel.Selected(), radio.Selected(), tabs.Selected(), slider.Value())
		})
		return Panel().Kids(area, box, sel, radio, tabs, slider, field)
	}, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		return &text.Run{Glyphs: make([]text.Placed, len(s)), Width: float32(len(s)) * 7, Ascent: 10, Descent: 3}
	}
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	for deadline := time.Now().Add(5 * time.Second); u.Root == nil || u.KeyCombos == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the client never mounted")
		}
		c.Pump()
	}
	u.BuildFrame(&gfx.DisplayList{}, 800, 600)
	kids := u.Root.Base().Kids
	key := func(w ui.Widget, names ...string) {
		u.FocusWidget(w)
		for _, n := range names {
			u.KeyDown(ui.Key{Name: n})
		}
	}
	typed := func(w ui.Widget, s string) {
		u.FocusWidget(w)
		for _, r := range s {
			u.CharInput(r)
		}
	}
	typed(kids[0], "notes")
	key(kids[1], " ")
	kids[2].(*ui.Select).Pick(2)
	key(kids[3], "Down")
	key(kids[4], "Right", "Right")
	key(kids[5], "Right", "Right", "Right")
	typed(kids[6], "Ada")
	u.KeyDown(ui.Key{Name: "s", Meta: true})

	select {
	case got := <-read:
		if want := `"Ada" "notes" true 2 1 2 3`; got != want {
			t.Fatalf("the shortcut read %s; want %s", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the shortcut never reached the server")
	}
}

func TestSetValueFocused(t *testing.T) {
	field := TextField("")
	field.OnSubmit(func(string) { field.SetValue("") })
	srv := httptest.NewServer(wsHandler(func(s *Session) Node {
		s.OnShortcut("cmd+u", func() { field.SetValue(strings.ToUpper(field.Value()) + "!") })
		return Panel().Kids(field)
	}, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		return &text.Run{Glyphs: make([]text.Placed, len(s)), Width: float32(len(s)) * 7, Ascent: 10, Descent: 3}
	}
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	shows := func(what, want string, caret int) {
		t.Helper()
		var tf *ui.TextField
		for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			c.Pump()
			if u.Root != nil && u.KeyCombos != nil {
				tf = u.Root.Base().Kids[0].(*ui.TextField)
				if tf.Value == want && tf.CaretRune() == caret {
					return
				}
			}
			if time.Now().After(deadline) {
				break
			}
		}
		if tf == nil {
			t.Fatalf("%s: the client never mounted", what)
		}
		t.Fatalf("%s: the focused field shows %q with the caret at %d; want %q at %d", what, tf.Value, tf.CaretRune(), want, caret)
	}
	shows("mounted", "", 0)
	tf := u.Root.Base().Kids[0].(*ui.TextField)
	u.FocusWidget(tf)
	for _, r := range "hello" {
		u.CharInput(r)
	}
	u.KeyDown(ui.Key{Name: "Left"})
	u.KeyDown(ui.Key{Name: "Left"})
	u.KeyDown(ui.Key{Name: "u", Meta: true})
	shows("after SetValue on the focused field", "HELLO!", 3)
	u.KeyDown(ui.Key{Name: "Enter"})
	shows("after SetValue(\"\") on submit", "", 0)
	if !tf.Focused {
		t.Fatal("the field lost the focus")
	}
}
