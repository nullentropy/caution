package proto

import (
	"encoding/json"
	"log"
	"net/url"

	"github.com/nullentropy/caution/wire"
)

type replyMsg struct {
	T     wire.Msg `json:"t"`
	ID    int      `json:"id"`
	Value any      `json:"value"`
	Err   string   `json:"err,omitempty"`
}

func (s *Session) applyRequest(req *wire.ClientRequest) {
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	id := req.ID
	reply := func(value any, err string) {
		if id == 0 {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		// ids restart with each server session, so a late reply could match a request it never answered
		if conn == nil || s.conn != conn {
			return
		}
		data, merr := json.Marshal(replyMsg{T: wire.MsgReply, ID: id, Value: value, Err: err})
		if merr != nil {
			log.Println("caution: reply send failed:", merr)
			return
		}
		if o := s.outboxLocked(); o != nil {
			o.put(data)
		}
	}
	if s.request == nil {
		reply(nil, wire.ReplyUnsupported)
		return
	}
	s.request(*req, reply)
}

func (s *Session) NoteSystem(sys System) {
	s.mu.Lock()
	changed := s.system != sys
	s.system = sys
	s.mu.Unlock()
	if changed {
		s.Event(0, wire.EvSystem, map[string]any{"rm": sys.ReducedMotion, "scheme": sys.ColorScheme})
	}
}

// the server picks the url, so it must not reach file: or app schemes on the client
func OpenableURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto")
}
