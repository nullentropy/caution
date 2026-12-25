//go:build !js

package proto

import (
	"github.com/gorilla/websocket"

	"github.com/nullentropy/caution/wire"
)

type Dialer = websocket.Dialer

type gorillaConn struct{ *websocket.Conn }

func (c gorillaConn) ReadMessage() ([]byte, error) {
	_, data, err := c.Conn.ReadMessage()
	return data, err
}

func (c gorillaConn) WriteMessage(data []byte) error {
	c.Conn.EnableWriteCompression(len(data) >= wire.DeflateFrom)
	return c.Conn.WriteMessage(websocket.TextMessage, data)
}

func defaultDial(dialer *Dialer) func(url string) (Conn, error) {
	if dialer == nil {
		dialer = websocket.DefaultDialer
	}
	return func(url string) (Conn, error) {
		c, _, err := dialer.Dial(url, nil)
		if err != nil {
			return nil, err
		}
		return gorillaConn{c}, nil
	}
}
