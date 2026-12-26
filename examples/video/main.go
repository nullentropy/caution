package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	caution "github.com/nullentropy/caution"
	"github.com/nullentropy/caution/native"
	"github.com/nullentropy/caution/video"
)

//go:embed clip.mp4
var clip []byte

func main() {
	file := flag.String("file", "", "video file to serve and play instead of the built-in clip")
	src := flag.String("src", "", "video address to play instead of the built-in clip")
	header := flag.String("header", "", `request header for the video, as "Name: value"`)
	poster := flag.String("poster", "", "image to show before playback")
	play := flag.Bool("play", false, "start playing right away")
	nativeFlag := flag.Bool("native", false, "open as a desktop window instead of serving HTTP")
	addr := flag.String("addr", ":8080", `listen address - ":8080" or "unix:/path.sock"`)
	shot := flag.String("shot", "", "with -native, save a screenshot to this path and exit")
	settle := flag.Float64("settle", 0, "with -shot, milliseconds to wait before the screenshot")
	flag.Parse()

	switch {
	case *file != "":
		path := *file
		http.HandleFunc("/clip", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, path) })
		*src = "/clip"
	case *src == "":
		http.HandleFunc("/clip", func(w http.ResponseWriter, r *http.Request) {
			http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(clip))
		})
		*src = "/clip"
	}

	mount := func(s *caution.Session) caution.Node {
		status := caution.Label("loading").FontSize(12).Color("$inkDim")
		clock := caution.Label("").FontSize(12).Mono().Color("$inkFaint")
		v := video.New(*src).Radius(10).Width(640).Height(360).
			OnReady(func(d float64, w, h int) { status.SetText(fmt.Sprintf("%dx%d, %.1f s", w, h, d)) }).
			OnTime(func(t float64) { clock.SetText(fmt.Sprintf("%.2f s", t)) }).
			OnEnded(func() { status.SetText("ended") }).
			OnError(func(msg string) { status.SetText("error: " + msg) })
		v.OnPlaying(func(on bool) { status.SetText(fmt.Sprint("playing: ", on)) })
		if name, value, ok := strings.Cut(*header, ":"); ok {
			v.Header(strings.TrimSpace(name), strings.TrimSpace(value))
		}
		if *poster != "" {
			v.Poster(*poster)
		}
		if *play {
			v.Play()
		}
		return caution.Panel().Kids(
			caution.VStack().Gap(12).
				Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)}).
				Kids(
					v,
					caution.HStack().Gap(8).Kids(
						caution.Button("Play").OnClick(func() { v.Play() }),
						caution.Button("Pause").OnClick(func() { v.Pause() }),
						caution.Button("Restart").OnClick(func() { v.Seek(0) }),
						caution.Button("Mute").OnClick(func() { v.Mute(!v.Muted()) }),
						status,
						clock,
					),
				),
		)
	}

	caution.ServeClient()
	if *nativeFlag || native.InBundle() {
		if err := native.Run(mount, native.Options{Title: "Video", W: 760, H: 520, Shot: *shot, SettleMs: *settle}); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Fatal(caution.Serve(*addr, mount))
}
