//go:build !windows

package main

import (
	"io"
	"os/exec"

	"github.com/charmbracelet/x/xpty"
)

type ptyProc interface {
	io.ReadWriteCloser
	Start(*exec.Cmd) error
	Resize(w, h int) error
}

func newPty(cols, rows int) (ptyProc, error) {
	return xpty.NewPty(cols, rows)
}

func usingBundledConpty() bool {
	return false
}
