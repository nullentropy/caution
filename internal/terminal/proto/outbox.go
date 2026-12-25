package proto

import (
	"sync"
	"time"

	"github.com/nullentropy/caution/internal/clog"
)

const (
	outboxCap    = 4096
	writeTimeout = 10 * time.Second
)

type writeDeadliner interface{ SetWriteDeadline(t time.Time) error }

type outbox struct {
	conn   Conn
	remote bool
	wake   chan struct{}
	done   chan struct{}
	once   sync.Once

	mu    sync.Mutex
	q     [][]byte
	space chan struct{}
}

func newOutbox(conn Conn, remote bool) *outbox {
	o := &outbox{conn: conn, remote: remote, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go o.run()
	return o
}

func (o *outbox) run() {
	for {
		select {
		case <-o.done:
			return
		case <-o.wake:
		}
		o.mu.Lock()
		batch := o.q
		o.q = nil
		if o.space != nil {
			close(o.space)
			o.space = nil
		}
		o.mu.Unlock()
		for _, data := range batch {
			if d, ok := o.conn.(writeDeadliner); ok && o.remote {
				d.SetWriteDeadline(time.Now().Add(writeTimeout))
			}
			if err := o.conn.WriteMessage(data); err != nil {
				clog.L.Warn().Err(err).Msg("caution: write to server failed, reconnecting")
				o.fail()
				return
			}
		}
	}
}

func (o *outbox) fail() {
	o.stop()
	o.conn.Close()
}

func (o *outbox) stop() { o.once.Do(func() { close(o.done) }) }

func (o *outbox) stopped() bool {
	select {
	case <-o.done:
		return true
	default:
		return false
	}
}

func (o *outbox) push(data []byte) {
	o.q = append(o.q, data)
	o.mu.Unlock()
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

func (o *outbox) put(data []byte) bool {
	if o.stopped() {
		return false
	}
	o.mu.Lock()
	if o.remote && len(o.q) >= outboxCap {
		o.mu.Unlock()
		clog.L.Warn().Msg("caution: server is not reading events, reconnecting")
		o.fail()
		return false
	}
	o.push(data)
	return true
}

func (o *outbox) putWait(data []byte) bool {
	if !o.remote {
		return o.put(data)
	}
	timeout := time.NewTimer(writeTimeout)
	defer timeout.Stop()
	for {
		if o.stopped() {
			return false
		}
		o.mu.Lock()
		if len(o.q) < outboxCap {
			o.push(data)
			return true
		}
		if o.space == nil {
			o.space = make(chan struct{})
		}
		space := o.space
		o.mu.Unlock()
		select {
		case <-space:
		case <-o.done:
			return false
		case <-timeout.C:
			clog.L.Warn().Msg("caution: server is not reading events, reconnecting")
			o.fail()
			return false
		}
	}
}
