//go:build js

package proto

import "errors"

type Dialer struct{}

func defaultDial(*Dialer) func(url string) (Conn, error) {
	return func(string) (Conn, error) {
		return nil, errors.New("caution: no default dialer in the browser, set Config.Dial")
	}
}
