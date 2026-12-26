package caution

import (
	"encoding/base64"
	"errors"
	"maps"
	"slices"

	"github.com/nullentropy/caution/wire"

	"github.com/gorilla/websocket"
)

type ColorScheme = wire.ColorScheme

const (
	SchemeLight = wire.SchemeLight
	SchemeDark  = wire.SchemeDark
)

var (
	ErrUnsupported  = errors.New("caution: the client does not support this")
	ErrDisconnected = errors.New("caution: the client disconnected")
)

type FileDialog struct {
	Title    string
	Name     string
	Types    []string
	Folders  bool
	Multiple bool
}

type clientReply struct {
	value any
	err   error
}

type pendingRequest struct {
	conn *websocket.Conn
	done func(clientReply)
}

func (s *Session) ReadClipboard(fn func(text string, err error)) {
	s.request(wire.ClientRequest{Kind: wire.ReqClipboard}, func(r clientReply) {
		text, _ := r.value.(string)
		fn(text, r.err)
	})
}

func (s *Session) OpenURL(url string) {
	s.request(wire.ClientRequest{Kind: wire.ReqOpenURL, Text: url}, nil)
}

func (s *Session) Notify(title, body string) {
	s.request(wire.ClientRequest{Kind: wire.ReqNotify, Title: title, Text: body}, nil)
}

func (s *Session) OpenDialog(d FileDialog, fn func(paths []string, err error)) {
	s.request(d.request(wire.ReqOpenDialog), func(r clientReply) {
		var paths []string
		list, _ := r.value.([]any)
		for _, p := range list {
			if p, ok := p.(string); ok && p != "" {
				paths = append(paths, p)
			}
		}
		fn(paths, r.err)
	})
}

func (s *Session) SaveDialog(d FileDialog, fn func(path string, err error)) {
	s.request(d.request(wire.ReqSaveDialog), func(r clientReply) {
		path, _ := r.value.(string)
		fn(path, r.err)
	})
}

func (d FileDialog) request(kind wire.Request) wire.ClientRequest {
	return wire.ClientRequest{Kind: kind, Title: d.Title, Name: d.Name, Types: d.Types, Folders: d.Folders, Multiple: d.Multiple}
}

func (s *Session) SetBadge(text string) {
	s.badge = text
	// queued while disconnected too, so the seq moves and a resume remounts with the badge
	if s.mounted {
		s.ops = append(s.ops, requestOp{Op: wire.OpRequest, Req: &wire.ClientRequest{Kind: wire.ReqBadge, Text: text}})
	}
}

func (s *Session) ReducedMotion() bool { return s.reducedMotion }

func (s *Session) ColorScheme() ColorScheme {
	if s.scheme == "" {
		return SchemeLight
	}
	return s.scheme
}

func (s *Session) OnColorScheme(fn func(scheme ColorScheme)) { s.onScheme = fn }

func (s *Session) request(req wire.ClientRequest, done func(clientReply)) {
	if s.ended {
		// a retry from inside this callback is dropped so it cannot recurse
		if done != nil && !s.failingLate {
			s.failingLate = true
			s.safely("client reply", func() { done(clientReply{err: ErrDisconnected}) })
			s.failingLate = false
		}
		return
	}
	if done == nil {
		if s.conn != nil {
			s.ops = append(s.ops, requestOp{Op: wire.OpRequest, Req: &req})
		}
		return
	}
	s.reqID++
	req.ID = s.reqID
	if s.pending == nil {
		s.pending = map[int]pendingRequest{}
	}
	s.pending[req.ID] = pendingRequest{conn: s.conn, done: done}
	// while disconnected it waits for the next adopt to fail it, so a retry from the callback cannot spin
	if s.conn != nil {
		s.ops = append(s.ops, requestOp{Op: wire.OpRequest, Req: &req})
	}
}

func (s *Session) reply(m clientMsg) {
	p, ok := s.pending[m.ID]
	if !ok || p.conn != m.from {
		return
	}
	delete(s.pending, m.ID)
	r := clientReply{value: m.Value}
	switch m.Err {
	case "":
	case wire.ReplyUnsupported:
		r.err = ErrUnsupported
	default:
		r.err = errors.New("caution: client: " + m.Err)
	}
	p.done(r)
}

func (s *Session) dropPending() {
	pending := s.pending
	s.pending = nil
	for _, id := range slices.Sorted(maps.Keys(pending)) {
		s.safely("client reply", func() { pending[id].done(clientReply{err: ErrDisconnected}) })
	}
}

// a remount clears queued ops, but a request already has a callback waiting on it
func oneShots(ops []any) []any {
	var keep []any
	for _, op := range ops {
		switch o := op.(type) {
		case requestOp, saveOp, openWindowOp:
			keep = append(keep, op)
		case cmdOp:
			if o.Cmd == wire.CmdBounds {
				keep = append(keep, op)
			}
		case textOp:
			if o.Op == wire.OpClip {
				keep = append(keep, op)
			}
		}
	}
	return keep
}

func (s *Session) noteSystem(v map[string]any) {
	rm, _ := v["rm"].(bool)
	scheme, _ := v["scheme"].(string)
	s.reducedMotion = rm
	if scheme == "" || ColorScheme(scheme) == s.scheme {
		return
	}
	s.scheme = ColorScheme(scheme)
	if s.onScheme != nil {
		s.onScheme(s.scheme)
	}
}

func (s *Session) WriteClipboard(text string) {
	s.ops = append(s.ops, textOp{Op: wire.OpClip, Text: text})
}

func (s *Session) SaveFile(name string, data []byte) {
	s.ops = append(s.ops, saveOp{Op: wire.OpSave, Name: name, Data: base64.StdEncoding.EncodeToString(data)})
}
