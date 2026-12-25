package caution

import (
	"encoding/base64"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type pasteAssembly struct {
	id   int
	size int
	open bool
	buf  []byte
}

func (p *pasteAssembly) apply(id int, v map[string]any, maxBytes int64) (string, bool) {
	phase, _ := v["p"].(string)
	switch wire.DropPhase(phase) {
	case wire.DropStart:
		size, _ := v["size"].(float64)
		*p = pasteAssembly{}
		if size <= 0 || size > float64(maxBytes) {
			clog.L.Debug().Msgf("caution: paste of %v bytes refused", size)
			return "", false
		}
		*p = pasteAssembly{id: id, size: int(size), open: true}
	case wire.DropData:
		b, _ := v["b"].(string)
		if p.id != id || !p.open || len(p.buf)+base64.StdEncoding.DecodedLen(len(b)) > p.size+2 {
			*p = pasteAssembly{}
			return "", false
		}
		buf, err := base64.StdEncoding.AppendDecode(p.buf, []byte(b))
		if err != nil || len(buf) > p.size {
			*p = pasteAssembly{}
			return "", false
		}
		p.buf = buf
	case wire.DropEnd:
		done := p.id == id && p.open && len(p.buf) == p.size
		text := string(p.buf)
		*p = pasteAssembly{}
		return text, done
	}
	return "", false
}
