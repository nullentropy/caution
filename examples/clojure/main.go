package main

import (
	_ "embed"
	"flag"
	"log"
	"time"

	"github.com/glojurelang/glojure/pkg/glj"
	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/runtime"
	_ "github.com/glojurelang/glojure/pkg/stdlib/clojure/string"
	caution "github.com/nullentropy/caution"
	"github.com/nullentropy/caution/native"
)

//go:embed app.clj
var source string

func main() {
	web := flag.Bool("web", false, "serve over HTTP instead of opening a window")
	addr := flag.String("addr", ":8080", "listen address for -web")
	timing := flag.Bool("timing", false, "log render times")
	shot := flag.String("shot", "", "render the native window offscreen to this PNG and exit")
	clicks := flag.String("clicks", "", "with -shot: synthetic input, as in cmd/term")
	flag.Parse()

	t0 := time.Now()
	runtime.ReadEval(source)
	initFn, view := glj.Var("app", "init"), glj.Var("app", "view")
	log.Printf("clojure: app.clj evaluated in %v", time.Since(t0))

	mount := func(*caution.Session) caution.Node {
		a := &app{view: view, state: lang.NewAtom(initFn.Invoke()), root: caution.Panel(), timing: *timing}
		a.render()
		return a.root
	}

	if *web {
		log.Fatal(caution.Serve(*addr, mount))
	}
	if err := native.Run(mount, native.Options{Title: "Clojure on caution", W: 560, H: 520, Shot: *shot, Clicks: *clicks, SettleMs: 2000}); err != nil {
		log.Fatal(err)
	}
}
