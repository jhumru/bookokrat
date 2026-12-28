//go:build !windows

package harness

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

// UsingBundledConpty reports whether the bundled conpty.dll is in use.
func UsingBundledConpty() bool {
	return false
}
