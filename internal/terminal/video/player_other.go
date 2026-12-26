//go:build !js && !(linux && (amd64 || arm64)) && !(darwin && cgo) && !(windows && cgo)

package video

import "errors"

const sendsHeaders = false

func open(string, map[string]string, func()) (player, error) {
	return nil, errors.New("video playback is not available in this build")
}
