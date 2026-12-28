package harness

import (
	"fmt"
	"image/color"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
)

// SessionConfig describes one program run inside the pseudo console.
type SessionConfig struct {
	Binary  string
	Args    []string
	Cols    int
	Rows    int
	CellW   int
	CellH   int
	WorkDir string
	Env     []string // extra KEY=VALUE pairs (appenv)
	RawLog  string   // optional path to dump the raw pty stream
}

// Session is a running program attached to a pseudo console and a CVT emulator.
type Session struct {
	cfg       SessionConfig
	pty       ptyProc
	term      *cvt.SafeEmulator
	cmd       *exec.Cmd
	cols      int
	rows      int
	readDone  chan struct{}
	lastRead  atomic.Int64
	lastInput atomic.Int64
	exited    atomic.Bool
	rawMu     sync.Mutex
	rawFile   *os.File

	// bookokrat app log tailing: "render state: idle|waiting" markers tell us
	// whether a drawn frame is settled or still waiting for a PDF render.
	logPath    string
	logOffset  int64
	logPartial []byte
	logIdle    bool
}

// defaultAppLogPath returns bookokrat's log file for the current platform.
func defaultAppLogPath() string {
	if p := os.Getenv("VHS_APP_LOG"); p != "" {
		return p
	}
	switch runtime.GOOS {
	case "windows":
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "bookokrat", "bookokrat.log")
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Caches", "bookokrat", "bookokrat.log")
		}
	default:
		if base := os.Getenv("XDG_CACHE_HOME"); base != "" {
			return filepath.Join(base, "bookokrat", "bookokrat.log")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".cache", "bookokrat", "bookokrat.log")
		}
	}
	return ""
}

// refreshRenderState tails new bytes of the app log and updates logIdle from
// the latest "render state:" marker emitted by the app's draw().
func (s *Session) refreshRenderState() {
	if s.logPath == "" {
		return
	}
	fi, err := os.Stat(s.logPath)
	if err != nil {
		return
	}
	size := fi.Size()
	if size < s.logOffset {
		// Log was truncated / rotated: start over from the beginning.
		s.logOffset = 0
		s.logPartial = nil
	}
	if size == s.logOffset {
		return
	}
	f, err := os.Open(s.logPath)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(s.logOffset, io.SeekStart); err != nil {
		return
	}
	data, err := io.ReadAll(f)
	if err != nil || len(data) == 0 {
		return
	}
	s.logOffset += int64(len(data))
	buf := append(s.logPartial, data...)
	lastNL := strings.LastIndexByte(string(buf), '\n')
	if lastNL < 0 {
		s.logPartial = buf
		return
	}
	for _, line := range strings.Split(string(buf[:lastNL]), "\n") {
		switch {
		case strings.Contains(line, "render state: idle"):
			s.logIdle = true
		case strings.Contains(line, "render state: waiting"):
			s.logIdle = false
		}
	}
	s.logPartial = append(s.logPartial[:0], buf[lastNL+1:]...)
}

var inheritedEnvDrops = map[string]bool{
	"TERM": true, "COLORTERM": true,
	"TERM_PROGRAM": true, "TERM_PROGRAM_VERSION": true,
	"WT_SESSION": true, "WT_PROFILE_ID": true,
	"WEZTERM_EXECUTABLE": true, "WEZTERM_PANE": true, "WEZTERM_PROG": true,
	"KITTY_WINDOW_ID": true, "KITTY_PID": true, "KITTY_LISTEN_ON": true,
	"TMUX": true, "TMUX_PANE": true,
	"ITERM_SESSION_ID": true, "LC_TERMINAL": true, "LC_TERMINAL_VERSION": true,
	"BOOKOKRAT_PROTOCOL": true,
}

func buildEnv(extra []string) []string {
	var out []string
	for _, kv := range os.Environ() {
		eq := strings.IndexByte(kv, '=')
		if eq > 0 && inheritedEnvDrops[strings.ToUpper(kv[:eq])] {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "TERM=xterm-256color", "COLORTERM=truecolor")
	out = append(out, extra...)
	return out
}

// StartSession spawns the program in a pseudo console and attaches CVT.
func StartSession(cfg SessionConfig) (*Session, error) {
	if cfg.Cols == 0 {
		cfg.Cols = DefaultCols
	}
	if cfg.Rows == 0 {
		cfg.Rows = DefaultRows
	}
	if cfg.CellW == 0 {
		cfg.CellW = DefaultCellW
	}
	if cfg.CellH == 0 {
		cfg.CellH = DefaultCellH
	}

	pty, err := newPty(cfg.Cols, cfg.Rows)
	if err != nil {
		return nil, fmt.Errorf("create pseudo console: %w", err)
	}

	cmd := exec.Command(cfg.Binary, cfg.Args...)
	cmd.Dir = cfg.WorkDir
	cmd.Env = buildEnv(cfg.Env)

	// Start tailing the app log from its current end before the app runs.
	logPath := defaultAppLogPath()
	var logOffset int64
	if logPath != "" {
		if fi, err := os.Stat(logPath); err == nil {
			logOffset = fi.Size()
		}
	}

	if err := pty.Start(cmd); err != nil {
		_ = pty.Close()
		return nil, fmt.Errorf("start %s: %w", cfg.Binary, err)
	}

	s := &Session{
		cfg:      cfg,
		pty:      pty,
		cols:     cfg.Cols,
		rows:     cfg.Rows,
		cmd:      cmd,
		readDone: make(chan struct{}),
	}
	if cfg.RawLog != "" {
		f, err := os.Create(cfg.RawLog)
		if err == nil {
			s.rawFile = f
		}
	}

	s.logPath = logPath
	s.logOffset = logOffset
	s.logIdle = true

	s.term = cvt.NewSafeEmulator(cfg.Cols, cfg.Rows)
	s.term.SetCellSize(cfg.CellW, cfg.CellH)

	// Replies to terminal queries (and key/mouse input) go to the program.
	go func() {
		_, _ = io.Copy(pty, s.term)
	}()
	go s.readLoop()

	// Wait until the TUI has drawn something, then until it settles (PDF
	// pages may take several seconds to rasterise on a slow machine; the
	// reader shows a [ LOADING ] badge until the first frame is ready).
	s.waitForContent(30 * time.Second)
	s.WaitSettled(450*time.Millisecond, 25*time.Second)
	return s, nil
}

// Default geometry: 1600x900 px at 10x20 px cells (16:9).
const (
	DefaultCols  = 160
	DefaultRows  = 45
	DefaultCellW = 10
	DefaultCellH = 20
)

func (s *Session) readLoop() {
	defer close(s.readDone)
	buf := make([]byte, 64*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.lastRead.Store(time.Now().UnixNano())
			if s.rawFile != nil {
				s.rawMu.Lock()
				_, _ = s.rawFile.Write(buf[:n])
				s.rawMu.Unlock()
			}
			if _, werr := s.term.Write(buf[:n]); werr != nil {
				// The parser never fails on content; ignore.
				_ = werr
			}
		}
		if err != nil {
			s.exited.Store(true)
			return
		}
	}
}

// ScreenText returns the plain text of the emulated screen.
func (s *Session) ScreenText() string {
	cols, rows := s.cols, s.rows
	var b strings.Builder
	b.Grow(cols * rows)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			c := s.term.CellAt(x, y)
			if c == nil || c.Content == "" {
				b.WriteByte(' ')
				continue
			}
			if c.Width == 0 {
				continue // continuation of a wide glyph
			}
			b.WriteString(c.Content)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (s *Session) waitForContent(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.exited.Load() {
			return
		}
		if strings.TrimSpace(s.ScreenText()) != "" {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// imageCovered returns a cols*rows mask of cells covered by on-screen images.
func (s *Session) imageCovered() []bool {
	imgs := s.term.Images()
	if len(imgs) == 0 {
		return nil
	}
	mask := make([]bool, s.cols*s.rows)
	for _, im := range imgs {
		x0, y0 := im.Bounds.Min.X, im.Bounds.Min.Y
		x1, y1 := im.Bounds.Max.X, im.Bounds.Max.Y
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if x1 > s.cols {
			x1 = s.cols
		}
		if y1 > s.rows {
			y1 = s.rows
		}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				mask[y*s.cols+x] = true
			}
		}
	}
	return mask
}

// VisibleText returns the screen text excluding cells covered by images
// (images are drawn above the text, so covered text is not visible).
func (s *Session) VisibleText() string {
	cols, rows := s.cols, s.rows
	mask := s.imageCovered()
	var b strings.Builder
	b.Grow(cols * rows)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if mask != nil && mask[y*cols+x] {
				b.WriteByte(' ')
				continue
			}
			c := s.term.CellAt(x, y)
			if c == nil || c.Content == "" {
				b.WriteByte(' ')
				continue
			}
			if c.Width == 0 {
				continue // continuation of a wide glyph
			}
			b.WriteString(c.Content)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// WaitSettled waits until the screen has content, no "[ LOADING ]" badge
// (PDF pages still rasterising) is visible, the app's latest drawn frame is
// settled ("render state: idle" in its log - i.e. no PDF page/viewport render
// pending), and no output has arrived for quiet. It gives up after max.
func (s *Session) WaitSettled(quiet, max time.Duration) {
	start := time.Now()
	for {
		if s.exited.Load() {
			return
		}
		s.refreshRenderState()
		last := s.lastRead.Load()
		quietFor := time.Duration(0)
		if last != 0 {
			quietFor = time.Since(time.Unix(0, last))
		}
		if quietFor >= quiet {
			txt := s.VisibleText()
			ne := strings.TrimSpace(txt) != ""
			loading := strings.Contains(txt, "[ LOADING")
			if ne && !loading && s.logIdle {
				return
			}
		}
		if time.Since(start) >= max {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// WaitQuiet blocks until the program has produced no output for quiet, or
// until max has elapsed since the call started (or the program exited).
func (s *Session) WaitQuiet(quiet, max time.Duration) {
	start := time.Now()
	for {
		if s.exited.Load() {
			return
		}
		last := s.lastRead.Load()
		if last != 0 && time.Since(time.Unix(0, last)) >= quiet {
			return
		}
		if time.Since(start) >= max {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// Exited reports whether the program closed its output.
func (s *Session) Exited() bool { return s.exited.Load() }

// Cols returns the current column count.
func (s *Session) Cols() int { return s.cols }

// Rows returns the current row count.
func (s *Session) Rows() int { return s.rows }

// Resize changes the pseudo console size and the emulator grid.
func (s *Session) Resize(cols, rows int) error {
	if cols < 10 {
		cols = 10
	}
	if rows < 3 {
		rows = 3
	}
	if err := s.pty.Resize(cols, rows); err != nil {
		return err
	}
	s.term.Resize(cols, rows)
	s.cols, s.rows = cols, rows
	return nil
}

// Close terminates the program and releases the pty.
func (s *Session) Close() {
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	_ = s.pty.Close()
	select {
	case <-s.readDone:
	case <-time.After(1500 * time.Millisecond):
	}
	if s.rawFile != nil {
		s.rawMu.Lock()
		_ = s.rawFile.Close()
		s.rawMu.Unlock()
	}
	_ = s.term.Close()
}

// --- input -----------------------------------------------------------------

func (s *Session) markInput() { s.lastInput.Store(time.Now().UnixNano()) }

// MarkExternalInput records activity that was injected outside the terminal
// input stream (e.g. a `shell` command poking the app's IPC endpoint) so the
// next screenshot waits for the app to react to it.
func (s *Session) MarkExternalInput() { s.markInput() }

// WaitForReaction waits until the program produces output in response to
// input that has not been acknowledged by any output yet (bounded by max).
// This covers operations that block the app silently for a while, e.g.
// decrypting a password-protected PDF before the first frame.
func (s *Session) WaitForReaction(max time.Duration) {
	start := time.Now()
	for {
		in := s.lastInput.Load()
		if in == 0 || s.lastRead.Load() >= in || s.exited.Load() {
			return
		}
		if time.Since(start) >= max {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// SendText writes literal text (UTF-8) into the terminal input.
func (s *Session) SendText(text string) {
	s.markInput()
	s.term.SendText(text)
}

// SendKeyToken sends a key token from the tape DSL.
func (s *Session) SendKeyToken(tok string) {
	s.markInput()
	switch tok {
	case "space":
		s.SendText(" ")
	case "return", "enter":
		s.SendReturn()
	case "escape", "esc":
		s.SendEscape()
	case "tab":
		s.SendTab()
	case "shift_tab":
		s.SendShiftTab()
	case "up":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyUp})
	case "down":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyDown})
	case "left":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyLeft})
	case "right":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyRight})
	case "pgup":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyPgUp})
	case "pgdown", "pgdn":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyPgDown})
	case "home":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyHome})
	case "end":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEnd})
	case "backspace":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyBackspace})
	case "delete":
		s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyDelete})
	default:
		s.SendText(tok)
	}
}

// SendEscape sends ESC.
func (s *Session) SendEscape() {
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEscape})
}

// SendReturn sends Enter.
func (s *Session) SendReturn() {
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEnter})
}

// SendTab sends Tab.
func (s *Session) SendTab() {
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyTab})
}

// SendShiftTab sends Shift+Tab (BackTab).
func (s *Session) SendShiftTab() {
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: cvt.KeyTab, Mod: cvt.ModShift})
}

// SendCtrl sends Ctrl+<key>.
func (s *Session) SendCtrl(key string) {
	rs := []rune(key)
	if len(rs) == 0 {
		return
	}
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: rs[0], Mod: cvt.ModCtrl})
}

// SendCtrlShift sends Ctrl+Shift+<key>.
func (s *Session) SendCtrlShift(key string) {
	rs := []rune(key)
	if len(rs) == 0 {
		return
	}
	s.markInput()
	s.term.SendKey(cvt.KeyPressEvent{Code: rs[0], Mod: cvt.ModCtrl | cvt.ModShift})
}

// SendMouseClick sends a press (and optional releases) at zero-based cells.
func (s *Session) sendMouseButton(x, y int, btn cvt.MouseButton, count int) {
	s.markInput()
	ev := cvt.MouseClick{X: x, Y: y, Button: btn}
	for i := 0; i < count; i++ {
		s.term.SendMouse(ev)
		time.Sleep(15 * time.Millisecond)
		s.term.SendMouse(cvt.MouseRelease{X: x, Y: y, Button: btn})
		time.Sleep(25 * time.Millisecond)
	}
}

// SendMouseClickCells sends a click at 1-based cell coordinates.
func (s *Session) SendMouseClickCells(col, row int, btn cvt.MouseButton, count int) {
	s.sendMouseButton(col-1, row-1, btn, count)
}

// SendMouseClickPx sends a click at pixel coordinates (quantised to cells;
// CVT reports SGR-pixel coordinates as cell*pixel-size).
func (s *Session) SendMouseClickPx(px, py int, btn cvt.MouseButton, count int) {
	s.sendMouseButton(px/s.cfg.CellW, py/s.cfg.CellH, btn, count)
}

// SendMouseMove sends a motion event at zero-based cells.
func (s *Session) SendMouseMoveCells(col, row int) {
	s.term.SendMouse(cvt.MouseMotion{X: col - 1, Y: row - 1})
}

// SendMouseMovePx sends a motion event at pixel coordinates.
func (s *Session) SendMouseMovePx(px, py int) {
	s.term.SendMouse(cvt.MouseMotion{X: px / s.cfg.CellW, Y: py / s.cfg.CellH})
}

// SendMouseDrag drags from (c1,r1) to (c2,r2) in 1-based cells.
func (s *Session) SendMouseDragCells(c1, r1, c2, r2 int, btn cvt.MouseButton) {
	s.drag(c1-1, r1-1, c2-1, r2-1, btn)
}

// SendMouseDragPx drags between pixel positions.
func (s *Session) SendMouseDragPx(x1, y1, x2, y2 int, btn cvt.MouseButton) {
	s.drag(x1/s.cfg.CellW, y1/s.cfg.CellH, x2/s.cfg.CellW, y2/s.cfg.CellH, btn)
}

func (s *Session) drag(x1, y1, x2, y2 int, btn cvt.MouseButton) {
	s.markInput()
	s.term.SendMouse(cvt.MouseClick{X: x1, Y: y1, Button: btn})
	time.Sleep(20 * time.Millisecond)
	const steps = 8
	for i := 1; i <= steps; i++ {
		x := x1 + (x2-x1)*i/steps
		y := y1 + (y2-y1)*i/steps
		s.term.SendMouse(cvt.MouseMotion{X: x, Y: y, Button: btn})
		time.Sleep(12 * time.Millisecond)
	}
	s.term.SendMouse(cvt.MouseRelease{X: x2, Y: y2, Button: btn})
}

// SendMouseScroll sends wheel events at 1-based cells.
func (s *Session) SendMouseScrollCells(dir string, col, row, count int) {
	s.markInput()
	btn := cvt.MouseWheelDown
	if dir == "up" {
		btn = cvt.MouseWheelUp
	}
	for i := 0; i < count; i++ {
		s.term.SendMouse(cvt.MouseWheel{X: col - 1, Y: row - 1, Button: btn})
		time.Sleep(20 * time.Millisecond)
	}
}

// SendMouseScrollPx sends wheel events at pixel coordinates.
func (s *Session) SendMouseScrollPx(dir string, px, py, count int) {
	s.markInput()
	btn := cvt.MouseWheelDown
	if dir == "up" {
		btn = cvt.MouseWheelUp
	}
	for i := 0; i < count; i++ {
		s.term.SendMouse(cvt.MouseWheel{X: px / s.cfg.CellW, Y: py / s.cfg.CellH, Button: btn})
		time.Sleep(20 * time.Millisecond)
	}
}

// --- screen capture --------------------------------------------------------

// Frame is an immutable copy of the emulated screen for rendering.
type Frame struct {
	Cols, Rows int
	CellW      int
	CellH      int
	Cells      []uv.Cell

	CursorX, CursorY int
	CursorVisible    bool
	CursorHidden     bool
	CursorStyle      cvt.CursorStyle
	IsAltScreen      bool

	DefaultFg   color.Color
	DefaultBg   color.Color
	CursorColor color.Color

	Images []cvt.ImagePlacement
}

// Capture returns a copy of the current screen.
func (s *Session) Capture() *Frame {
	cols, rows := s.cols, s.rows
	f := &Frame{
		Cols:         cols,
		Rows:         rows,
		CellW:        s.cfg.CellW,
		CellH:        s.cfg.CellH,
		Cells:        make([]uv.Cell, cols*rows),
		DefaultFg:    s.term.ForegroundColor(),
		DefaultBg:    s.term.BackgroundColor(),
		CursorColor:  s.term.CursorColor(),
		Images:       s.term.Images(),
		CursorHidden: s.term.CursorHidden(),
		IsAltScreen:  s.term.IsAltScreen(),
	}
	pos := s.term.CursorPosition()
	f.CursorX, f.CursorY = pos.X, pos.Y
	f.CursorVisible = !f.CursorHidden
	f.CursorStyle, _ = s.term.CursorStyle()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if c := s.term.CellAt(x, y); c != nil {
				f.Cells[y*cols+x] = *c
			}
		}
	}
	return f
}

// Text returns the plain text of the screen (debugging aid).
func (s *Session) Text() string { return s.term.Emulator.String() }
