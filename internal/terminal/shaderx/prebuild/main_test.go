//go:build !js

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFresh(t *testing.T) {
	for _, b := range backends {
		want, err := generate(b)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join("..", fileName(b)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale, run go generate ./internal/terminal/shaderx", fileName(b))
		}
	}
	want, err := translatorFile("..")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join("..", "translator.go")); !bytes.Equal(got, want) {
		t.Error("translator.go is stale, run go generate ./internal/terminal/shaderx")
	}
}
