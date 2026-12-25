package render

import (
	"bytes"
	"image"
	"image/png"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestImageEviction(t *testing.T) {
	encode := func(side int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, side, side))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	// 4 MB and 16 MB textures, the cap is 64 MB
	small, big := encode(1024), encode(2048)
	files := map[string][]byte{
		"small": small, "c": big, "a": big, "e": big, "b": big, "d": big,
		"onscreen": big, "shownpreload": big, "preload": big,
	}
	dev := newFakeDev()
	s := newImageStore(dev)
	s.Fetch = func(src string) ([]byte, error) { return files[src], nil }
	var loads sync.WaitGroup
	loads.Add(len(files))
	s.OnLoad = loads.Done
	for src := range files {
		if strings.HasSuffix(src, "preload") {
			s.Preload(src)
		} else {
			s.Ready(src)
		}
	}
	loads.Wait()
	s.drainUploads()

	live := map[string]bool{"onscreen": true, "shownpreload": true, "small": true, "c": true, "a": true, "e": true, "b": true, "d": true}
	for _, src := range []string{"shownpreload", "small", "c", "a", "e"} {
		s.Sweep(live)
		delete(live, src)
	}
	s.Sweep(live)
	if len(s.entries) != len(files) || dev.Textures() != len(files) {
		t.Fatalf("52 MB off screen: kept %v with %d textures, want all %d", slices.Sorted(maps.Keys(s.entries)), dev.Textures(), len(files))
	}

	delete(live, "b")
	delete(live, "d")
	s.Sweep(live)
	want := []string{"a", "b", "d", "e", "onscreen", "preload", "shownpreload"}
	if got := slices.Sorted(maps.Keys(s.entries)); !slices.Equal(got, want) || dev.Textures() != len(want) {
		t.Fatalf("84 MB off screen: kept %v with %d textures, want %v with %d", got, dev.Textures(), want, len(want))
	}
}
