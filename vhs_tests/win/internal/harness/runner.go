package harness

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"charm.land/cvt"
)

// Options configures a runner invocation.
type Options struct {
	Binary        string
	ProjectRoot   string
	DefaultPDF    string // relative to ProjectRoot
	GoldenDir     string
	OutputDir     string
	Terminal      string
	Cols, Rows    int
	CellW, CellH  int
	Render        RenderOptions
	Update        bool
	DiffThreshold float64
	RawDir        string
	InputGrace    time.Duration // max wait for a reaction to unacknowledged input before screenshots
	Env           []string      // extra KEY=VALUE pairs for the session environment
	Verbose       bool
	Logf          func(format string, args ...any)
}

func (o *Options) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
	}
}

func (o *Options) vlogf(format string, args ...any) {
	if o.Verbose && o.Logf != nil {
		o.Logf(format, args...)
	}
}

// ShotResult is the outcome of one screenshot.
type ShotResult struct {
	Name       string
	Desc       string
	ActualPath string
	GoldenPath string
	DiffPath   string
	Status     string // pass, fail, missing, updated
	DiffNorm   float64
	PixelDiff  int
	Message    string
}

// TapeResult is the outcome of one tape run.
type TapeResult struct {
	Name     string
	About    string
	Skipped  bool
	SkipNote string
	Shots    []ShotResult
	Errors   []string
	Duration time.Duration
}

// Failed reports whether the tape result counts as a failure.
func (r *TapeResult) Failed() bool {
	if r.Skipped {
		return false
	}
	if len(r.Errors) > 0 {
		return true
	}
	for _, s := range r.Shots {
		if s.Status == "fail" || s.Status == "missing" {
			return true
		}
	}
	return false
}

func findBash() string {
	if runtime.GOOS == "windows" {
		candidates := []string{
			`C:\Program Files\Git\bin\bash.exe`,
			`C:\Program Files\Git\usr\bin\bash.exe`,
			`C:\Program Files (x86)\Git\bin\bash.exe`,
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
		if p, err := exec.LookPath("bash.exe"); err == nil {
			return p
		}
		return ""
	}
	if p, err := exec.LookPath("bash"); err == nil {
		return p
	}
	return ""
}

func runShell(projectRoot, command string) error {
	bash := findBash()
	var cmd *exec.Cmd
	if bash != "" {
		cmd = exec.Command(bash, "-c", command)
	} else if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/c", command)
	} else {
		cmd = exec.Command("/bin/sh", "-c", command)
	}
	cmd.Dir = projectRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RunTape executes one tape file and compares its screenshots.
func RunTape(opts Options, tapePath string) *TapeResult {
	start := time.Now()
	res := &TapeResult{Name: baseName(tapePath)}
	if strings.HasSuffix(res.Name, ".tape") {
		res.Name = strings.TrimSuffix(res.Name, ".tape")
	}
	defer func() { res.Duration = time.Since(start) }()

	tape, err := ParseTape(tapePath, opts.Terminal)
	if err != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("parse tape: %v", err))
		return res
	}
	res.Name = tape.Name
	res.About = tape.About
	if !tape.AppliesTo(opts.Terminal) {
		res.Skipped = true
		res.SkipNote = fmt.Sprintf("tape restricted to terminal %q", tape.Terminal)
		return res
	}

	outDir := filepath.Join(opts.OutputDir, tape.Name)
	_ = os.RemoveAll(outDir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("create output dir: %v", err))
		return res
	}
	goldenDir := filepath.Join(opts.GoldenDir, tape.Name)
	if opts.Update {
		_ = os.MkdirAll(goldenDir, 0o755)
	}

	renderer, err := NewRenderer(opts.CellW, opts.CellH, opts.Render)
	if err != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("renderer: %v", err))
		return res
	}

	// Build launch arguments.
	var args []string
	workDir := ""
	if tape.NoFile {
		args = []string{"--test-mode"}
		workDir = opts.ProjectRoot
	} else {
		testFile := tape.TestFile(opts.DefaultPDF)
		if !filepath.IsAbs(testFile) {
			testFile = filepath.Join(opts.ProjectRoot, filepath.FromSlash(testFile))
		}
		if _, err := os.Stat(testFile); err != nil {
			// Tapes referencing local-only fixtures (e.g. docsite demos) are
			// skipped rather than failed.
			res.Skipped = true
			res.SkipNote = fmt.Sprintf("test file not found: %s", testFile)
			return res
		}
		args = []string{testFile, "--test-mode"}
	}

	cfg := SessionConfig{
		Binary:  opts.Binary,
		Args:    args,
		Cols:    opts.Cols,
		Rows:    opts.Rows,
		CellW:   opts.CellW,
		CellH:   opts.CellH,
		WorkDir: workDir,
		Env:     append(append([]string{}, opts.Env...), tape.AppEnv...),
	}
	if opts.RawDir != "" {
		_ = os.MkdirAll(opts.RawDir, 0o755)
		cfg.RawLog = filepath.Join(opts.RawDir, tape.Name+".raw")
	}

	opts.vlogf("launching %s %v", opts.Binary, args)
	sess, err := StartSession(cfg)
	if err != nil {
		res.Errors = append(res.Errors, fmt.Sprintf("start session: %v", err))
		return res
	}
	defer sess.Close()

	pendingDesc := ""
	for _, cmd := range tape.Commands {
		if err := executeTapeCommand(opts, sess, renderer, tape, cmd, outDir, &pendingDesc, res); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("line %d (%s %s): %v", cmd.Line, cmd.Name, cmd.Arg, err))
		}
		switch cmd.Name {
		case "wait", "desc", "shell", "about", "pdf", "file", "nofile", "window", "appenv", "terminal":
			// no extra gap
		default:
			time.Sleep(100 * time.Millisecond)
		}
	}

	sess.Close()

	// Compare (or bless) the captured screenshots after the run.
	for i := range res.Shots {
		shot := &res.Shots[i]
		shot.GoldenPath = filepath.Join(goldenDir, shot.Name+".png")
		if opts.Update {
			if err := copyFile(shot.ActualPath, shot.GoldenPath); err != nil {
				shot.Status = "fail"
				shot.Message = fmt.Sprintf("update golden: %v", err)
			} else {
				shot.Status = "updated"
			}
			continue
		}
		if opts.DiffThreshold > 0 {
			diffPath := filepath.Join(outDir, shot.Name+".diff.png")
			status, diffNorm, pixelDiff, msg := ComparePNG(shot.GoldenPath, shot.ActualPath, diffPath, opts.DiffThreshold)
			shot.Status = status
			shot.DiffNorm = diffNorm
			shot.PixelDiff = pixelDiff
			shot.Message = msg
			if status == "fail" {
				shot.DiffPath = diffPath
			}
		} else {
			status, diffNorm, pixelDiff, msg := ComparePNG(shot.GoldenPath, shot.ActualPath, "", 0.02)
			shot.Status, shot.DiffNorm, shot.PixelDiff, shot.Message = status, diffNorm, pixelDiff, msg
		}
	}
	return res
}

func executeTapeCommand(opts Options, sess *Session, renderer *Renderer, tape *Tape, cmd Command, outDir string, pendingDesc *string, res *TapeResult) error {
	arg := cmd.Arg
	switch cmd.Name {
	case "pdf", "file", "nofile", "window", "appenv", "terminal", "about":
		return nil

	case "desc":
		*pendingDesc = arg
		return nil

	case "wait":
		ms := 500
		if arg != "" {
			if v, err := strconv.Atoi(strings.Fields(arg)[0]); err == nil {
				ms = v
			}
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return nil

	case "screenshot":
		name := strings.TrimSpace(arg)
		if name == "" {
			return fmt.Errorf("screenshot requires a name")
		}
		// If input was sent and nothing has come back yet, give the program a
		// chance to react first (e.g. decrypting a PDF blocks silently for a
		// while), then let in-flight output settle; a visible "[ LOADING ]"
		// badge keeps us waiting until the first frame lands.
		grace := opts.InputGrace
		if grace <= 0 {
			grace = 8 * time.Second
		}
		sess.WaitForReaction(grace)
		sess.WaitSettled(400*time.Millisecond, 15*time.Second)
		frame := sess.Capture()
		img := renderer.Render(frame)
		actualPath := filepath.Join(outDir, name+".png")
		f, err := os.Create(actualPath)
		if err != nil {
			return err
		}
		encErr := png.Encode(f, img)
		closeErr := f.Close()
		if encErr != nil {
			return encErr
		}
		if closeErr != nil {
			return closeErr
		}
		if *pendingDesc != "" {
			_ = os.WriteFile(filepath.Join(outDir, name+".desc.txt"), []byte(*pendingDesc+"\n"), 0o644)
		}
		res.Shots = append(res.Shots, ShotResult{
			Name:       name,
			Desc:       *pendingDesc,
			ActualPath: actualPath,
		})
		*pendingDesc = ""
		opts.vlogf("screenshot %s", name)
		return nil

	case "key":
		tok := strings.TrimSpace(arg)
		if tok == "" {
			return fmt.Errorf("key requires a token")
		}
		sess.SendKeyToken(tok)
		return nil

	case "type":
		for _, r := range arg {
			sess.SendText(string(r))
			time.Sleep(30 * time.Millisecond)
		}
		return nil

	case "rapid":
		sess.SendText(arg)
		return nil

	case "repeat_key":
		fields := strings.Fields(arg)
		if len(fields) < 2 {
			return fmt.Errorf("repeat_key requires: key count [delay]")
		}
		n, _ := strconv.Atoi(fields[1])
		delay := 0.05
		if len(fields) >= 3 {
			if d, err := strconv.ParseFloat(fields[2], 64); err == nil && d > 0 {
				delay = d
			}
		}
		for i := 0; i < n; i++ {
			sess.SendKeyToken(fields[0])
			time.Sleep(time.Duration(delay * float64(time.Second)))
		}
		return nil

	case "repeat_ctrl":
		fields := strings.Fields(arg)
		if len(fields) < 2 {
			return fmt.Errorf("repeat_ctrl requires: key count [delay]")
		}
		n, _ := strconv.Atoi(fields[1])
		delay := 0.1
		if len(fields) >= 3 {
			if d, err := strconv.ParseFloat(fields[2], 64); err == nil && d > 0 {
				delay = d
			}
		}
		for i := 0; i < n; i++ {
			sess.SendCtrl(fields[0])
			time.Sleep(time.Duration(delay * float64(time.Second)))
		}
		return nil

	case "ctrl":
		sess.SendCtrl(strings.TrimSpace(arg))
		return nil

	case "ctrl_shift":
		sess.SendCtrlShift(strings.TrimSpace(arg))
		return nil

	case "escape":
		sess.SendEscape()
		return nil

	case "return":
		sess.SendReturn()
		return nil

	case "tab":
		sess.SendTab()
		return nil

	case "shift_tab":
		sess.SendShiftTab()
		return nil

	case "shell":
		if arg == "" {
			return fmt.Errorf("shell requires a command")
		}
		opts.vlogf("shell: %s", arg)
		if err := runShell(opts.ProjectRoot, arg); err != nil {
			opts.logf("  shell command failed (continuing): %v", err)
		} else {
			// A successful shell command may have poked the app (SyncTeX IPC,
			// file reload, ...): let the next screenshot wait for a reaction.
			sess.MarkExternalInput()
		}
		return nil

	case "click", "rclick", "mclick", "clickpx", "rclickpx", "mclickpx":
		fields := strings.Fields(arg)
		if len(fields) < 2 {
			return fmt.Errorf("%s requires: X Y [button]", cmd.Name)
		}
		x, _ := strconv.Atoi(fields[0])
		y, _ := strconv.Atoi(fields[1])
		btn := mouseButtonFor(cmd.Name, fields)
		if strings.HasSuffix(cmd.Name, "px") {
			sess.SendMouseClickPx(x, y, btn, 1)
		} else {
			sess.SendMouseClickCells(x, y, btn, 1)
		}
		return nil

	case "doubleclick", "tripleclick", "doubleclickpx", "tripleclickpx":
		fields := strings.Fields(arg)
		if len(fields) < 2 {
			return fmt.Errorf("%s requires: X Y [button]", cmd.Name)
		}
		x, _ := strconv.Atoi(fields[0])
		y, _ := strconv.Atoi(fields[1])
		btn := mouseButtonFor(cmd.Name, fields)
		count := 2
		if strings.HasPrefix(cmd.Name, "triple") {
			count = 3
		}
		if strings.HasSuffix(cmd.Name, "px") {
			sess.SendMouseClickPx(x, y, btn, count)
		} else {
			sess.SendMouseClickCells(x, y, btn, count)
		}
		return nil

	case "drag", "dragpx":
		fields := strings.Fields(arg)
		if len(fields) < 4 {
			return fmt.Errorf("%s requires: X1 Y1 X2 Y2 [button]", cmd.Name)
		}
		x1, _ := strconv.Atoi(fields[0])
		y1, _ := strconv.Atoi(fields[1])
		x2, _ := strconv.Atoi(fields[2])
		y2, _ := strconv.Atoi(fields[3])
		btn := cvt.MouseLeft
		if len(fields) >= 5 {
			btn = parseButton(fields[4])
		}
		if cmd.Name == "dragpx" {
			sess.SendMouseDragPx(x1, y1, x2, y2, btn)
		} else {
			sess.SendMouseDragCells(x1, y1, x2, y2, btn)
		}
		return nil

	case "scroll", "scrollpx":
		fields := strings.Fields(arg)
		if len(fields) < 3 {
			return fmt.Errorf("%s requires: up|down X Y [count]", cmd.Name)
		}
		dir := fields[0]
		x, _ := strconv.Atoi(fields[1])
		y, _ := strconv.Atoi(fields[2])
		count := 1
		if len(fields) >= 4 {
			if n, err := strconv.Atoi(fields[3]); err == nil && n > 0 {
				count = n
			}
		}
		if cmd.Name == "scrollpx" {
			sess.SendMouseScrollPx(dir, x, y, count)
		} else {
			sess.SendMouseScrollCells(dir, x, y, count)
		}
		return nil

	case "mousemove", "mousemovepx":
		fields := strings.Fields(arg)
		if len(fields) < 2 {
			return fmt.Errorf("%s requires: X Y", cmd.Name)
		}
		x, _ := strconv.Atoi(fields[0])
		y, _ := strconv.Atoi(fields[1])
		if cmd.Name == "mousemovepx" {
			sess.SendMouseMovePx(x, y)
		} else {
			sess.SendMouseMoveCells(x, y)
		}
		return nil

	case "resize":
		fields := strings.Fields(arg)
		if len(fields) < 1 {
			return fmt.Errorf("resize requires: dcols [drows]")
		}
		dc, _ := strconv.Atoi(fields[0])
		dr := 0
		if len(fields) >= 2 {
			dr, _ = strconv.Atoi(fields[1])
		}
		return sess.Resize(sess.Cols()+dc, sess.Rows()+dr)

	default:
		return fmt.Errorf("unknown command: %s", cmd.Name)
	}
}

func parseButton(s string) cvt.MouseButton {
	switch strings.ToLower(s) {
	case "right", "r":
		return cvt.MouseRight
	case "middle", "m", "middleclick":
		return cvt.MouseMiddle
	default:
		return cvt.MouseLeft
	}
}

func mouseButtonFor(cmd string, fields []string) cvt.MouseButton {
	if len(fields) >= 3 {
		return parseButton(fields[2])
	}
	switch {
	case strings.HasPrefix(cmd, "rclick"):
		return cvt.MouseRight
	case strings.HasPrefix(cmd, "mclick"):
		return cvt.MouseMiddle
	default:
		return cvt.MouseLeft
	}
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
