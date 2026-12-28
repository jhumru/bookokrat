// spike is the S0.4 proof-of-concept for the Windows VHS runner: it runs a
// program in a real pseudo console (ConPTY on Windows, PTY on Unix), feeds its
// output to a CVT terminal emulator and reports what landed on the screen
// (text, images, raw graphics sequences). It is a development tool, not part of
// the test runner.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
)

type stats struct {
	mu          sync.Mutex
	total       int64
	dcs         int
	apc         int
	altScreen   bool
	lastRawHead []byte
}

func (s *stats) add(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += int64(len(p))
	for i := 0; i+1 < len(p); i++ {
		if p[i] == 0x1b && p[i+1] == 'P' {
			s.dcs++
		}
		if p[i] == 0x1b && p[i+1] == '_' {
			s.apc++
		}
	}
}

func main() {
	cols := flag.Int("cols", 120, "columns")
	rows := flag.Int("rows", 32, "rows")
	timeout := flag.Duration("timeout", 12*time.Second, "total run time")
	keysAt := flag.Duration("keys-at", 6*time.Second, "when to send keys")
	keys := flag.String("keys", "", "key tokens separated by spaces: text, <enter>, <esc>, <up>, <down>, <left>, <right>, <tab>, <pgup>, <pgdn>, <c-x>, <space>")
	out := flag.String("out", "snapshot.txt", "snapshot path")
	rawOut := flag.String("raw", "", "optional path to dump raw pty output")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: spike [flags] -- program args...")
		os.Exit(2)
	}

	pty, err := newPty(*cols, *rows)
	if err != nil {
		fmt.Fprintln(os.Stderr, "new pty:", err)
		os.Exit(1)
	}
	defer pty.Close()

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
	)
	if err := pty.Start(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "start:", err)
		os.Exit(1)
	}

	term := cvt.NewEmulator(*cols, *rows)
	term.SetCellSize(10, 20)
	defer term.Close()

	var st stats
	var rawFile *os.File
	if *rawOut != "" {
		rawFile, err = os.Create(*rawOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, "raw file:", err)
			os.Exit(1)
		}
		defer rawFile.Close()
	}

	go io.Copy(pty, term)

	done := make(chan struct{})
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := pty.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				st.add(chunk)
				if rawFile != nil {
					_, _ = rawFile.Write(chunk)
				}
				_, _ = term.Write(chunk)
			}
			if err != nil {
				close(done)
				return
			}
		}
	}()

	start := time.Now()
	if *keys != "" {
		sleep := *keysAt - time.Since(start)
		if sleep > 0 {
			time.Sleep(sleep)
		}
		for _, tok := range strings.Fields(*keys) {
			sendKey(term, tok)
			time.Sleep(150 * time.Millisecond)
		}
	}
	if rem := *timeout - time.Since(start); rem > 0 {
		select {
		case <-done:
		case <-time.After(rem):
		}
	}

	snap := term.String()
	imgs := term.Images()
	var b strings.Builder
	fmt.Fprintf(&b, "### bytes=%d dcs=%d apc=%d images=%d altscreen=%v bundled_conpty=%v\n", st.total, st.dcs, st.apc, len(imgs), term.IsAltScreen(), usingBundledConpty())
	for i, im := range imgs {
		fmt.Fprintf(&b, "### image[%d] bounds=%v source=%v offset=%v z=%d\n", i, im.Bounds, im.Source, im.Offset, im.Z)
	}
	b.WriteString(snap)
	b.WriteString("\n### end\n")
	if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write snapshot:", err)
		os.Exit(1)
	}
	fmt.Printf("bytes=%d dcs=%d apc=%d images=%d bundled_conpty=%v\n", st.total, st.dcs, st.apc, len(imgs), usingBundledConpty())

	// Ask the program to quit: close the pty and kill if it lingers.
	if cmd.Process != nil {
		exited := make(chan struct{})
		go func() {
			_, _ = cmd.Process.Wait()
			close(exited)
		}()
		select {
		case <-exited:
		case <-time.After(1500 * time.Millisecond):
			_ = cmd.Process.Kill()
		}
	}
}

func sendKey(term *cvt.Emulator, tok string) {
	switch tok {
	case "<enter>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEnter})
	case "<esc>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEscape})
	case "<tab>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyTab})
	case "<up>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyUp})
	case "<down>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyDown})
	case "<left>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyLeft})
	case "<right>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyRight})
	case "<pgup>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyPgUp})
	case "<pgdn>":
		term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyPgDown})
	case "<space>":
		term.SendKey(cvt.KeyPressEvent{Code: ' '})
	default:
		if rest, ok := strings.CutPrefix(tok, "<c-"); ok && len(rest) == 2 && rest[1] == '>' {
			term.SendKey(cvt.KeyPressEvent{Code: rune(rest[0]), Mod: cvt.ModCtrl})
			return
		}
		term.SendText(tok)
	}
}
