package wire

import "testing"

func TestFontFace(t *testing.T) {
	for _, c := range []struct {
		src, file string
		face      int
	}{
		{"/fonts/abc", "/fonts/abc", 0},
		{"/fonts/abc#3", "/fonts/abc", 3},
		{"/a#b/c.ttc#12", "/a#b/c.ttc", 12},
		{"/fonts/abc#-1", "/fonts/abc#-1", 0},
		{"/fonts/abc#x", "/fonts/abc#x", 0},
	} {
		if file, face := FontFace(c.src); file != c.file || face != c.face {
			t.Errorf("FontFace(%q) = %q, %d; want %q, %d", c.src, file, face, c.file, c.face)
		}
	}
	if file, face := FontFace(FaceSrc("/fonts/abc", 5)); file != "/fonts/abc" || face != 5 {
		t.Errorf("FaceSrc round trip gave %q, %d", file, face)
	}
}
