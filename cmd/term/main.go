package main

import (
	"flag"
	"log"
	"os"
	"runtime/pprof"

	"github.com/nullentropy/caution/internal/terminal"
	_ "github.com/nullentropy/caution/internal/terminal/video"
)

func main() {
	url := flag.String("url", "ws://localhost:8787/ws", "caution server: ws://, wss://, or unix:/path/to.sock")
	sceneFlag := flag.Bool("scene", false, "render the built-in renderer scene instead of connecting")
	shot := flag.String("shot", "", "render offscreen to this PNG and exit (headless)")
	settle := flag.Float64("settle", 1500, "shot mode: ms to run the session before capturing")
	clicks := flag.String("clicks", "", `shot mode: synthetic clicks, "x,y@ms;x,y@ms"`)
	frames := flag.Int("frames", 1, "shot mode: capture this many frames from one session, written as NAME-00.png, NAME-01.png and so on")
	every := flag.Float64("every", 100, "shot mode with -frames: ms between captured frames")
	width := flag.Int("w", 1180, "window width, logical px")
	height := flag.Int("h", 780, "window height, logical px")
	fps := flag.Int("fps", 0, "cap animation repaints (0 = vsync rate; input always paints immediately)")
	fullscreen := flag.Bool("fullscreen", false, "own the primary display at its current mode instead of opening a window")
	title := flag.String("title", "", "window title (default \"caution\")")
	appID := flag.String("appid", "", "app id advertised as WM_CLASS, matching an installed .desktop entry's StartupWMClass (default: slug of the title)")
	customTitlebar := flag.Bool("customtitlebar", false, "hide the system window chrome; the app draws its own titlebar (mark it with WindowDrag)")
	shaped := flag.Bool("shaped", false, "borderless window with a transparent background; only what the app paints shows and takes the pointer")
	titlebarStyle := flag.String("titlebarstyle", "", `traffic-light placement with -customtitlebar: "" (top-left inset), "compact" (centered, ~40pt strip), "tall" (centered, ~66pt strip)`)
	menubar := flag.Bool("menubar", false, "realize menus as the in-window bar widget (the default off macOS)")
	menuAutoHide := flag.Bool("menuautohide", false, "hide the in-window menu bar until Alt is pressed and released alone (the default on Linux)")
	cpuprofile := flag.String("cpuprofile", "", "write a pprof CPU profile here (profiles the whole run; pair with -shot -settle N)")
	flag.Parse()

	stopProfile := func() {}
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			log.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		stopProfile = func() {
			pprof.StopCPUProfile()
			if err := f.Close(); err != nil {
				log.Println("cpuprofile:", err)
			}
		}
	}

	o := terminal.Options{
		Title: *title,
		URL:   *url, W: *width, H: *height, MaxFPS: *fps,
		Shot: *shot, SettleMs: *settle, Clicks: *clicks, Frames: *frames, FrameMs: *every,
		InWindowMenu: *menubar, MenuAutoHide: *menuAutoHide, Fullscreen: *fullscreen,
		AppID: *appID, CustomTitlebar: *customTitlebar, TitlebarStyle: *titlebarStyle,
		Shaped: *shaped,
	}
	if *sceneFlag {
		o.Scene = scene
	}
	err := terminal.Run(o)
	stopProfile()
	if err != nil {
		log.Fatal(err)
	}
}
