# caution

A server-driven, GPU-rendered UI framework. You write your application as a
server in Go against a widget SDK. Your user runs a generic
client (the "terminal") that renders the widget tree and sends interaction
events back. 

There's no HTML, CSS, or JavaScript anywhere in your app.

There are two terminals, and every app works in both without changes:

- the **browser terminal**: the same Go terminal compiled to WebAssembly,
  drawing into a WebGL2 canvas. A small TypeScript page
  bundled in your app owns the DOM
- the **native terminal**: a Go program (GLFW for the window, the platform's
  own GPU API for pixels).

## Quick start

```
go run ./cmd/demo            # serve the demo app
open http://localhost:8787   # ... in a browser

go run ./cmd/demo -native    # the same app as a desktop window
go run ./cmd/demo -console   # a console scene drawn with shader effects
```

A complete app looks like this (see examples):

```go
package main

import (
    "log"
    "strconv"

    caution "github.com/nullentropy/caution"
    "github.com/nullentropy/caution/native"
)

func mount(s *caution.Session) caution.Node {
    count := 0
    counter := caution.Label("0").FontSize(28).Weight(600)

    return caution.VStack().Pad(16).Gap(12).Kids(
        caution.Label("Counter").FontSize(15).Weight(600),
        counter,
        caution.HStack().Gap(8).Kids(
            caution.Button("−").OnClick(func() { count--; counter.SetText(strconv.Itoa(count)) }),
            caution.Button("+").Primary().OnClick(func() { count++; counter.SetText(strconv.Itoa(count)) }),
        ),
    )
}

func main() {
    caution.ServeClient()
    if native.InBundle() {
        log.Fatal(native.Run(mount, native.Options{Title: "Counter"}))
        return
    }
    log.Fatal(caution.Serve(":8787", mount))
}
```

## Docs

- [Overview](https://caution.nullentropy.org/): how it works and its limits
- [Reference](https://caution.nullentropy.org/reference.html): every widget and session call
- [Wire protocol](https://caution.nullentropy.org/protocol.html): every message between the server and the terminal
- [Developing caution](https://caution.nullentropy.org/developing.html): how to build and test caution itself
