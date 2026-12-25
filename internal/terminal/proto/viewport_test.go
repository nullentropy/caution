package proto

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nullentropy/caution/internal/terminal/ui"
)

func TestViewportSize(t *testing.T) {
	c := &sentConn{}
	u := ui.New()
	s := &Session{ui: u, conn: c, ViewSize: func() (int, int) { return 800, 600 }}
	s.setMenu = func(m []MenuSpec) { u.SetMenubar(MenubarSpec(m), nil) }
	s.applyMenu([]MenuSpec{{Title: "File", Items: []MenuItem{{ID: 1, Title: "Open"}}}})
	time.Sleep(300 * time.Millisecond)
	s.Pump()
	s.applyMenu(nil)
	time.Sleep(300 * time.Millisecond)
	s.Pump()
	want := []string{
		fmt.Sprintf("0 resize map[h:%d w:800]", int(600-ui.MenubarH())),
		"0 resize map[h:600 w:800]",
	}
	if got := c.events(); !slices.Equal(got, want) {
		t.Fatalf("sent %v; want %v", got, want)
	}
}
