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

func TestMenuRow(t *testing.T) {
	got := make(chan string, 16)
	table := Table([]Col{{Key: "name", Title: "Name", Weight: 1}}, 40).RowKey(0).Frame(0, 0, 400, 300).
		RowsFunc(func(start, end int) [][]string {
			var rows [][]string
			for i := start; i <= end; i++ {
				rows = append(rows, []string{fmt.Sprintf("item-%d", i)})
			}
			return rows
		}).
		OnRowSelectKey(func(row int, key string) { got <- "selected " + key }).
		Context(ContextItem{Title: "Open", OnPickRow: func(row int, key string) { got <- fmt.Sprintf("picked %d %q", row, key) }})
	srv := httptest.NewServer(wsHandler(func(*Session) Node { return Panel().Kids(table) }, Options{}))
	t.Cleanup(srv.Close)

	u := ui.New()
	u.Measure = func(_ gfx.Font, s string) *text.Run {
		return &text.Run{Glyphs: make([]text.Placed, len(s)), Width: float32(len(s)) * 7, Ascent: 10, Descent: 3}
	}
	c := proto.NewSession(u, proto.Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"})
	pick := func(y float32) string {
		u.ContextClick(50, y)
		if u.Overlay == nil {
			return "no menu"
		}
		b := ui.ScreenBounds(u.Overlay)
		u.PointerDown(b.X+20, b.Y+12)
		u.PointerUp(b.X+20, b.Y+12)
		select {
		case s := <-got:
			if strings.HasPrefix(s, "selected") {
				t.Fatalf("a right-click changed the selection: %s", s)
			}
			return s
		case <-time.After(time.Second):
			return "no pick"
		}
	}
	row3 := ui.Metrics.TableHeaderH + 3.5*ui.Metrics.RowHeight
	want := `picked 3 "item-3"`
	last := ""
	for deadline := time.Now().Add(5 * time.Second); last != want; {
		if time.Now().After(deadline) {
			t.Fatalf("right-click on row 3 then Open: handler got %s; want %s", last, want)
		}
		c.Pump()
		u.BuildFrame(&gfx.DisplayList{}, 800, 600)
		u.NoteTick()
		time.Sleep(5 * time.Millisecond)
		if u.Root != nil {
			last = pick(row3)
		}
	}
	if s := pick(ui.Metrics.TableHeaderH / 2); s != `picked -1 ""` {
		t.Fatalf("right-click on the header then Open: handler got %s; want picked -1 \"\"", s)
	}
}
