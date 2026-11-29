package proto

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nullentropy/caution/terminal/ui"
)

func TestStatusOpDecodesImageAndTemplate(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G'}
	raw, _ := json.Marshal(map[string]any{"op": "status", "status": map[string]any{"title": "3", "image": png, "template": true}})
	var op patchOp
	if err := json.Unmarshal(raw, &op); err != nil {
		t.Fatal(err)
	}
	var got *StatusSpec
	s := &Session{ui: ui.New(), setStatus: func(st *StatusSpec) { got = st }}
	s.applyOp(&op)
	if got == nil || !bytes.Equal(got.Image, png) || !got.Template {
		t.Fatalf("status = %+v", got)
	}
}
