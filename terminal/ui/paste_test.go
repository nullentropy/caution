package ui

import (
	"strings"
	"testing"
)

func TestAreaPaste(t *testing.T) {
	u := realUi()
	ta := NewTextArea()
	u.Root = ta
	ta.UI = u
	u.FocusWidget(ta)
	clip := "hello"
	u.ReadClipboard = func() string { return clip }
	images := 0
	u.PasteImage = func(x, y float32) bool { images++; return true }

	u.KeyDown(Key{Name: "v", Meta: true})
	if ta.Value != "hello" || images != 0 {
		t.Fatalf("with text: value %q, images %d; want the text and no image", ta.Value, images)
	}
	clip = ""
	u.KeyDown(Key{Name: "v", Meta: true})
	if ta.Value != "hello" || images != 1 {
		t.Fatalf("without text: value %q, images %d; want one image paste", ta.Value, images)
	}
}

func TestFieldPaste(t *testing.T) {
	u := realUi()
	tf := NewTextField()
	u.Root = tf
	tf.UI = u
	u.FocusWidget(tf)
	clip := "hello"
	u.ReadClipboard = func() string { return clip }
	images := 0
	u.PasteImage = func(x, y float32) bool { images++; return true }

	u.KeyDown(Key{Name: "v", Meta: true})
	if tf.Value != "hello" || images != 0 {
		t.Fatalf("with text: value %q, images %d; want the text and no image", tf.Value, images)
	}
	clip = ""
	u.KeyDown(Key{Name: "v", Meta: true})
	if tf.Value != "hello" || images != 1 {
		t.Fatalf("without text: value %q, images %d; want one image paste", tf.Value, images)
	}
}

func TestLargePaste(t *testing.T) {
	u := realUi()
	ta := NewTextArea()
	u.Root = ta
	ta.UI = u
	u.FocusWidget(ta)
	ta.Value = "ab"
	var got []string
	ta.OnLargePaste = func(s string) { got = append(got, s) }
	clip := strings.Repeat("x", MaxPaste)
	u.ReadClipboard = func() string { return clip }

	u.KeyDown(Key{Name: "v", Meta: true})
	if len(ta.Value) != MaxPaste+2 || len(got) != 0 {
		t.Fatalf("at the limit: value %d bytes, %d large pastes; want it inserted", len(ta.Value), len(got))
	}

	ta.Value = "ab"
	clip += "\ty"
	u.KeyDown(Key{Name: "v", Meta: true})
	if ta.Value != "ab" || len(got) != 1 || got[0] != clip {
		t.Fatalf("over the limit: value %d bytes, %d large pastes; want nothing inserted and the raw text reported", len(ta.Value), len(got))
	}

	u.HostText = true
	ta.SyncFromHost("a"+clip+"b", 1, 1, false)
	if ta.Value != "ab" || len(got) != 2 || got[1] != clip {
		t.Fatalf("host paste over the limit: value %d bytes, %d large pastes; want nothing inserted and the inserted text reported", len(ta.Value), len(got))
	}
}
