//go:build !js

package video

import (
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nullentropy/caution/internal/relay"
	"github.com/nullentropy/caution/internal/terminal/proto"
)

var bridges sync.Map

// native players do their own fetching and the app might be behind an in-process pipe or a unix socket
func resolve(srv *proto.Server, src string) (string, error) {
	if !strings.HasPrefix(src, "/") || strings.HasPrefix(src, "//") {
		return src, nil
	}
	if srv == nil || srv.Client == nil {
		return "", errors.New("no server to fetch " + src + " from")
	}
	start, _ := bridges.LoadOrStore(srv, sync.OnceValues(func() (string, error) { return listen(srv) }))
	base, err := start.(func() (string, error))()
	if err != nil {
		return "", err
	}
	return base + src, nil
}

func listen(srv *proto.Server) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	secret := "/" + rand.Text()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := strings.CutPrefix(r.URL.RequestURI(), secret)
		if !ok || !strings.HasPrefix(path, "/") {
			http.NotFound(w, r)
			return
		}
		relay.Relay(w, r, srv.Client, srv.Base+path, nil)
	})
	go (&http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}).Serve(l)
	return "http://" + l.Addr().String() + secret, nil
}
