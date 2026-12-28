//go:build windows

package harness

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

// UsingBundledConpty reports whether the bundled conpty.dll is in use.
func UsingBundledConpty() bool {
	return conpty.UsingBundledConpty()
}
