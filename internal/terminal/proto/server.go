//go:build !js

package proto

import "net/http"

type Server struct {
	Base   string
	Client *http.Client
}
