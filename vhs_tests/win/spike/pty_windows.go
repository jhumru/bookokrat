//go:build windows

package main

import (
	"io"
	"os/exec"

	"bookokrat/vhs-win/internal/conpty"
)

type ptyProc interface {
	io.ReadWriteCloser
	Start(*exec.Cmd) error
	Resize(w, h int) error
}

func newPty(cols, rows int) (ptyProc, error) {
	return conpty.New(cols, rows, 0)
}

func usingBundledConpty() bool {
	return conpty.UsingBundledConpty()
}
