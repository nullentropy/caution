package caution

import (
	"math"
	"time"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type eventBucket struct {
	tokens float64
	last   time.Time
}

func (b *eventBucket) take() bool {
	now := time.Now()
	if b.last.IsZero() {
		b.tokens = 240
	} else {
		b.tokens = math.Min(240, b.tokens+now.Sub(b.last).Seconds()*120)
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

var streamEvents = map[wire.Event]bool{
	wire.EvInput: true, wire.EvHeight: true, wire.EvColResize: true, wire.EvSplitResize: true,
	wire.EvVisibleRange: true, wire.EvDrag: true, wire.EvRDrag: true, wire.EvWheel: true,
	wire.EvResize: true, wire.EvFileDrag: true, wire.EvBounds: true, wire.EvLargePaste: true,
	wire.EvFrame: true,
}

// pointer streams get their own budget so a fast sweep cannot starve keys or clicks
func (s *Session) bucket(m clientMsg) *eventBucket {
	if m.Ev == wire.EvTermMouse {
		v, _ := m.Value.(map[string]any)
		switch k, _ := v["kind"].(string); MouseKind(k) {
		case MouseMotion, MouseDrag, MouseWheel:
			return &s.pointer
		}
		return nil
	}
	if streamEvents[m.Ev] {
		return &s.events
	}
	return nil
}

func (s *Session) dispatch(m clientMsg) {
	if m.T == wire.MsgReply {
		s.reply(m)
		return
	}
	if m.T != wire.MsgEvent {
		return
	}
	if b := s.bucket(m); b != nil && !b.take() {
		clog.L.Warn().Msgf("caution: session %d event flood - dropping %s", s.sid, m.Ev)
		return
	}
	if m.ID == 0 {
		switch m.Ev {
		case wire.EvResize:
			v, _ := m.Value.(map[string]any)
			w, _ := v["w"].(float64)
			h, _ := v["h"].(float64)
			if w > 0 && h > 0 {
				s.vw, s.vh = w, h
				if d, _ := v["dpr"].(float64); d > 0 {
					s.dpr = d
				}
				if s.onResize != nil {
					s.onResize(w, h)
				}
			}
		case wire.EvMenu:
			id, _ := m.Value.(float64)
			clog.L.Trace().Msgf("caution: session %d <- menu pick %d", s.sid, int(id))
			if fn := s.menuHandlers[int(id)]; fn != nil {
				fn()
			}
		case wire.EvStatus:
			id, _ := m.Value.(float64)
			if fn := s.statusHandlers[int(id)]; fn != nil {
				fn()
			}
		case wire.EvSystem:
			v, _ := m.Value.(map[string]any)
			s.noteSystem(v)
		case wire.EvClose:
			if s.onClose == nil || s.onClose() {
				s.Quit()
			}
		case wire.EvShortcut:
			id, _ := m.Value.(float64)
			clog.L.Trace().Msgf("caution: session %d <- shortcut %d", s.sid, int(id))
			if fn := s.shortcutHandlers[int(id)]; fn != nil {
				fn()
			}
		case wire.EvCapture:
			v, _ := m.Value.(map[string]any)
			id, _ := v["id"].(float64)
			chord, _ := v["chord"].(string)
			s.noteCapture(int(id), chord)
		case wire.EvFrame:
			if s.win != nil {
				v, _ := m.Value.(map[string]any)
				s.win.noteFrame(v)
			}
		case wire.EvWindowClosed:
			token, _ := m.Value.(string)
			s.windowClosed(token)
		case wire.EvAux:
			b, _ := m.Value.(float64)
			clog.L.Trace().Msgf("caution: session %d <- mouse button %d", s.sid, int(b))
			if s.onAux != nil {
				s.onAux(int(b))
			}
		case wire.EvFullscreen:
			on, _ := m.Value.(bool)
			if on != s.fullscreen {
				s.fullscreen = on
				if s.onFullscreen != nil {
					s.onFullscreen(on)
				}
			}
		case wire.EvFocus:
			focused, _ := m.Value.(bool)
			if focused == s.unfocused {
				s.unfocused = !focused
				if s.onFocus != nil {
					s.onFocus(focused)
				}
			}
		case wire.EvVisible:
			visible, _ := m.Value.(bool)
			if visible == s.hidden {
				s.hidden = !visible
				if s.onVisible != nil {
					s.onVisible(visible)
				}
			}
		case wire.EvWarn:
			if msg, _ := m.Value.(string); msg != "" && s.clientWarns < maxClientWarns {
				s.clientWarns++
				clog.L.Warn().Msgf("caution: session %d client: %.300s", s.sid, msg)
			}
		case wire.EvIdle:
			idle, _ := m.Value.(bool)
			if s.onIdle != nil {
				s.onIdle(idle)
			}
		case wire.EvFileDrag:
			over, _ := m.Value.(bool)
			if s.onFileDrag != nil {
				s.onFileDrag(over)
			}
		case wire.EvFileDrop:
			if m.from != s.conn {
				break
			}
			v, _ := m.Value.(map[string]any)
			if files, x, y := s.drop.apply(v, s.maxDropBytes); files != nil && s.onFileDrop != nil {
				s.onFileDrop(files, x, y)
			}
		}
		return
	}
	n := s.nodes[m.ID]
	clog.L.Trace().Msgf("caution: session %d <- %s node=%d value=%v", s.sid, m.Ev, m.ID, m.Value)
	if n == nil {
		return
	}
	if m.Seq < n.born {
		clog.L.Debug().Msgf("caution: session %d dropped stale %s for node %d (event seq %d < node birth %d)",
			s.sid, m.Ev, m.ID, m.Seq, n.born)
		return
	}
	switch m.Ev {
	case wire.EvClick:
		if n.onClick != nil {
			n.onClick()
		}
	case wire.EvSpanClick:
		if n.onSpanClick != nil {
			action, _ := m.Value.(string)
			n.onSpanClick(action)
		}
	case wire.EvToggle:
		if v, ok := m.Value.(map[string]any); ok {
			if key, _ := v["key"].(string); key != "" && n.kind.typ == wire.Tree {
				n.toggleTreeRow(key)
			}
			break
		}
		checked, _ := m.Value.(bool)
		n.echo(wire.PropChecked, checked)
		if n.onToggle != nil {
			n.onToggle(checked)
		}
	case wire.EvInput, wire.EvCommit:
		if f, ok := m.Value.(float64); ok {
			n.echo(wire.PropValue, f)
			if m.Ev == wire.EvInput {
				if n.onSlide != nil {
					n.onSlide(f)
				}
			} else if n.onSlideEnd != nil {
				n.onSlideEnd(f)
			}
			break
		}
		v, _ := m.Value.(string)
		n.echo(wire.PropValue, v)
		if m.Ev == wire.EvInput {
			if n.onInput != nil {
				n.onInput(v)
			}
		} else if n.onCommit != nil {
			n.onCommit(v)
		}
	case wire.EvSubmit:
		v, _ := m.Value.(string)
		n.echo(wire.PropValue, v)
		if n.onSubmit != nil {
			n.onSubmit(v)
		}
	case wire.EvNav:
		if n.onNav != nil {
			n.onNav(toInt(m.Value))
		}
	case wire.EvHeight:
		if n.onHeight != nil {
			v, _ := m.Value.(float64)
			n.onHeight(v)
		}
	case wire.EvTab:
		v, _ := m.Value.(map[string]any)
		text, _ := v["value"].(string)
		shift, _ := v["shift"].(bool)
		n.echo(wire.PropValue, text)
		if n.onTab != nil && !n.onTab(shift, text, toInt(v["caret"])) {
			dir := "1"
			if shift {
				dir = "-1"
			}
			s.queueCmd(n.id, wire.CmdTabOut, dir)
		}
	case wire.EvLargePaste:
		v, _ := m.Value.(map[string]any)
		if n.onLargePaste == nil {
			break
		}
		if text, ok := s.paste.apply(n.id, v, s.maxDropBytes); ok {
			if ins := n.onLargePaste(text); ins != "" {
				s.queueCmd(n.id, wire.CmdInsert, ins)
			}
		}
	case wire.EvVisibleRange:
		v, _ := m.Value.(map[string]any)
		start, end := rowWindow(toInt(v["start"]), toInt(v["end"]))
		h := n.own()
		h.lastStart, h.lastEnd, h.hasRange = start, end, true
		if end >= start {
			if rows, meta := n.rowsWindow(start, end); rows != nil {
				s.queueRows(n.id, start, rows, meta, false)
			}
		}
	case wire.EvSort:
		v, _ := m.Value.(map[string]any)
		key, _ := v["key"].(string)
		asc, _ := v["asc"].(bool)
		dir := SortDesc
		if asc {
			dir = SortAsc
		}
		n.echo(wire.PropSortBy, map[string]any{"key": key, "dir": string(dir)})
		if n.onSort != nil {
			n.onSort(key, asc)
		}
	case wire.EvCellActivate:
		v, _ := m.Value.(map[string]any)
		if n.onCellActivate != nil {
			key, _ := v["key"].(string)
			col, _ := v["col"].(string)
			val, _ := v["value"].(string)
			n.onCellActivate(toInt(v["row"]), key, col, val)
		}
	case wire.EvRowSelect:
		if v, ok := m.Value.(map[string]any); ok {
			idx := toInt(v["row"])
			key, _ := v["key"].(string)
			n.echo(wire.PropSelectedKey, key)
			if n.onRowSelectKey != nil {
				n.onRowSelectKey(idx, key)
			}
			if n.onRowSelect != nil {
				n.onRowSelect(idx)
			}
			break
		}
		idx := toInt(m.Value)
		n.echo(wire.PropSelected, idx)
		if n.onRowSelect != nil {
			n.onRowSelect(idx)
		}
	case wire.EvRowActivate:
		if v, ok := m.Value.(map[string]any); ok {
			idx := toInt(v["row"])
			key, _ := v["key"].(string)
			if n.onRowActivateKey != nil {
				n.onRowActivateKey(idx, key)
			}
			if n.onRowActivate != nil {
				n.onRowActivate(idx)
			}
			break
		}
		if n.onRowActivate != nil {
			n.onRowActivate(toInt(m.Value))
		}
	case wire.EvSelect:
		idx := toInt(m.Value)
		n.echo(wire.PropSelected, idx)
		if n.onSelect != nil {
			n.onSelect(idx)
		}
	case wire.EvDismiss:
		if n.onDismiss != nil {
			n.onDismiss()
		}
	case wire.EvBounds:
		v, _ := m.Value.(map[string]any)
		f := func(k string) float64 { x, _ := v[k].(float64); return x }
		if fn := n.onBounds; fn != nil {
			n.own().onBounds = nil
			fn(f("x"), f("y"), f("w"), f("h"))
		}
	case wire.EvClock:
		if len(n.clockAsks) > 0 {
			seconds, _ := m.Value.(float64)
			n.own().answer(m.from, seconds)
		}
	case wire.EvContext:
		if fn := n.contextHandlers[toInt(m.Value)]; fn != nil {
			if m.Row == nil || *m.Row < 0 {
				fn(-1, "")
			} else {
				fn(*m.Row, m.Key)
			}
		}
	case wire.EvPopMenu:
		if fn := n.popMenuHandlers[toInt(m.Value)]; fn != nil {
			fn(-1, "")
		}
	case wire.EvSelContext:
		if v, ok := m.Value.(map[string]any); ok {
			if fn := n.selectionHandlers[toInt(v["id"])]; fn != nil {
				fn(toInt(v["start"]), toInt(v["end"]))
			}
		}
	case wire.EvColResize:
		if v, ok := m.Value.(map[string]any); ok && n.onColResize != nil {
			key, _ := v["key"].(string)
			width, _ := v["width"].(float64)
			n.onColResize(key, width)
		}
	case wire.EvSplitResize:
		pos, _ := m.Value.(float64)
		n.echo(wire.PropPos, pos)
		if n.onResize != nil {
			n.onResize(pos)
		}
	case wire.EvPick:
		if v, ok := m.Value.(map[string]any); ok && n.onPick != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			var target Node
			if t := s.nodes[toInt(v["target"])]; t != nil {
				target = t.self
			}
			n.onPick(x, y, target)
		}
	case wire.EvDrag:
		if v, ok := m.Value.(map[string]any); ok && n.onDragTo != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			n.onDragTo(x, y)
		}
	case wire.EvDrop:
		if v, ok := m.Value.(map[string]any); ok && n.onDrop != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			n.onDrop(x, y)
		}
	case wire.EvWheel:
		if v, ok := m.Value.(map[string]any); ok && n.onWheel != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			dx, _ := v["dx"].(float64)
			dy, _ := v["dy"].(float64)
			n.onWheel(x, y, dx, dy)
		}
	case wire.EvRPick:
		if v, ok := m.Value.(map[string]any); ok && n.onRPick != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			n.onRPick(x, y)
		}
	case wire.EvRDrag:
		if v, ok := m.Value.(map[string]any); ok && n.onRDrag != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			n.onRDrag(x, y)
		}
	case wire.EvRDrop:
		if v, ok := m.Value.(map[string]any); ok && n.onRDrop != nil {
			x, _ := v["x"].(float64)
			y, _ := v["y"].(float64)
			n.onRDrop(x, y)
		}
	case wire.EvTermInput, wire.EvTermMouse, wire.EvGridSize, wire.EvTermFocus:
		n.dispatchTerm(m.Ev, m.Value)
	default:
		if fn := n.custom[m.Ev]; fn != nil {
			fn(m.Value)
		}
	}
}

const maxClientWarns = 20
