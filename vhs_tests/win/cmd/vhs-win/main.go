// Command vhs-win runs the bookokrat .tape visual regression corpus on Windows
// (and anywhere else with a pseudo terminal) using a headless ConPTY/PTY plus
// the CVT terminal emulator, renders screenshots to PNG and compares them with
// Windows goldens.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"bookokrat/vhs-win/internal/harness"
)

func main() {
	var (
		binary      = flag.String("binary", "", "path to bookokrat executable (default: <root>/target/release/bookokrat[.exe])")
		projectRoot = flag.String("project-root", "", "project root (default: auto-detected)")
		tapesDir    = flag.String("tapes", "", "tapes directory (default: <root>/vhs_tests/tapes)")
		goldenDir   = flag.String("golden", "", "golden directory (default: <root>/vhs_tests/golden/win)")
		outputDir   = flag.String("out", "", "output directory (default: <root>/vhs_tests/output/win)")
		tapeFlag    = flag.String("tape", "", "tape name (e.g. pdf_smoke) or path; default: all tapes")
		terminal    = flag.String("terminal", "win", "terminal name used for @<term> conditional lines and `terminal` directives")
		cols        = flag.Int("cols", harness.DefaultCols, "terminal columns")
		rows        = flag.Int("rows", harness.DefaultRows, "terminal rows")
		cellW       = flag.Int("cell-w", harness.DefaultCellW, "cell width in px")
		cellH       = flag.Int("cell-h", harness.DefaultCellH, "cell height in px")
		fontSize    = flag.Float64("font-size", 18, "font size in px")
		fontRegular = flag.String("font", "", "regular font file (default: platform monospace; Consolas on Windows)")
		fontBold    = flag.String("font-bold", "", "bold font file (default: Consolas bold on Windows)")
		fontItalic  = flag.String("font-italic", "", "italic font file")
		fontBI      = flag.String("font-bold-italic", "", "bold-italic font file")
		update      = flag.Bool("update", false, "write actual screenshots into the golden directory instead of comparing")
		threshold   = flag.Float64("diff-threshold", 0.02, "maximum normalised RMSE to pass (default 0.02 = 2%)")
		rawDir      = flag.String("raw", "", "optional directory to dump raw pty streams")
		verbose     = flag.Bool("verbose", false, "verbose logging")
		list        = flag.Bool("list", false, "list tapes and exit")
		noCursor    = flag.Bool("no-cursor", false, "do not draw the terminal cursor into screenshots")
		inputGrace  = flag.Duration("input-grace", 8*time.Second, "max time to wait for a reaction to unacknowledged input before a screenshot")
		envFlag     stringSliceFlag
	)
	flag.Var(&envFlag, "env", "extra KEY=VALUE environment for the program under test (repeatable; runs after tape appenv)")
	flag.Parse()

	root := *projectRoot
	if root == "" {
		root = findProjectRoot()
	}
	if root == "" {
		fmt.Fprintln(os.Stderr, "vhs-win: could not find project root (use --project-root)")
		os.Exit(2)
	}
	rootAbs, _ := filepath.Abs(root)
	root = rootAbs

	if *tapesDir == "" {
		*tapesDir = filepath.Join(root, "vhs_tests", "tapes")
	}
	if *goldenDir == "" {
		*goldenDir = filepath.Join(root, "vhs_tests", "golden", "win")
	}
	if *outputDir == "" {
		*outputDir = filepath.Join(root, "vhs_tests", "output", "win")
	}
	if *binary == "" {
		exe := "bookokrat"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		*binary = filepath.Join(root, "target", "release", exe)
	}

	fonts := harness.FontPaths{}
	if *fontRegular != "" || *fontBold != "" || *fontItalic != "" || *fontBI != "" {
		fonts = harness.FontPaths{
			Regular:    *fontRegular,
			Bold:       *fontBold,
			Italic:     *fontItalic,
			BoldItalic: *fontBI,
		}
	} else {
		fonts = harness.DefaultFontPaths()
	}

	opts := harness.Options{
		Binary:      *binary,
		ProjectRoot: root,
		DefaultPDF:  "tests/testdata/vhs_test.pdf",
		GoldenDir:   *goldenDir,
		OutputDir:   *outputDir,
		Terminal:    *terminal,
		Cols:        *cols,
		Rows:        *rows,
		CellW:       *cellW,
		CellH:       *cellH,
		Render: harness.RenderOptions{
			FontSize:   *fontSize,
			Fonts:      fonts,
			HideCursor: *noCursor,
		},
		Update:        *update,
		DiffThreshold: *threshold,
		RawDir:        *rawDir,
		InputGrace:    *inputGrace,
		Env:           envFlag,
		Verbose:       *verbose,
		Logf: func(format string, args ...any) {
			fmt.Printf(format+"\n", args...)
		},
	}

	tapePaths, err := selectTapes(*tapesDir, *tapeFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vhs-win: %v\n", err)
		os.Exit(2)
	}

	if *list {
		for _, p := range tapePaths {
			t, err := harness.ParseTape(p, *terminal)
			if err != nil {
				fmt.Printf("%-32s parse error: %v\n", filepath.Base(p), err)
				continue
			}
			status := "ok"
			if !t.AppliesTo(*terminal) {
				status = "skip (terminal " + t.Terminal + ")"
			}
			fmt.Printf("%-32s %-24s %2d shots  %s\n", t.Name, status, len(harness.ScreenshotNames(t, *terminal)), t.About)
		}
		return
	}

	if _, err := os.Stat(opts.Binary); err != nil {
		fmt.Fprintf(os.Stderr, "vhs-win: binary not found: %s\n", opts.Binary)
		os.Exit(2)
	}
	if harness.UsingBundledConpty() {
		fmt.Println("vhs-win: using bundled conpty.dll")
	} else if runtime.GOOS == "windows" {
		fmt.Println("vhs-win: bundled conpty.dll not found next to the runner; using in-box ConPTY (Sixel/Kitty output is stripped by conhost)")
	}
	fmt.Printf("vhs-win: binary=%s terminal=%s geometry=%dx%d (%dx%d px) goroutine=%s\n", opts.Binary, opts.Terminal, opts.Cols, opts.Rows, opts.CellW, opts.CellH, runtime.GOOS)

	results := make([]*harness.TapeResult, 0, len(tapePaths))
	failures := 0
	for _, tp := range tapePaths {
		res := harness.RunTape(opts, tp)
		results = append(results, res)
		switch {
		case res.Skipped:
			fmt.Printf("SKIP %-28s %s\n", res.Name, res.SkipNote)
		case res.Failed():
			failures++
			bad := 0
			for _, s := range res.Shots {
				if s.Status == "fail" || s.Status == "missing" {
					bad++
				}
			}
			fmt.Printf("FAIL %-28s %d/%d shots failed, %d errors (%.1fs)\n", res.Name, bad, len(res.Shots), len(res.Errors), res.Duration.Seconds())
			for _, e := range res.Errors {
				fmt.Printf("     error: %s\n", e)
			}
			for _, s := range res.Shots {
				if s.Status == "fail" || s.Status == "missing" {
					fmt.Printf("     %-28s %-7s %s\n", s.Name, s.Status, s.Message)
				}
			}
		default:
			fmt.Printf("PASS %-28s %d shots (%.1fs)\n", res.Name, len(res.Shots), res.Duration.Seconds())
		}
	}

	reportPath, err := harness.WriteReport(opts, results)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vhs-win: write report: %v\n", err)
	}
	if reportPath != "" {
		fmt.Printf("report: %s\n", reportPath)
	}
	if failures > 0 {
		os.Exit(1)
	}
}

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }

func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func selectTapes(tapesDir, selection string) ([]string, error) {
	if selection != "" {
		name := selection
		if !strings.HasSuffix(strings.ToLower(name), ".tape") {
			if strings.ContainsAny(name, `/\`) {
				// treat as path
			} else {
				name = filepath.Join(tapesDir, name+".tape")
			}
		}
		if _, err := os.Stat(name); err != nil {
			// try relative to tapes dir
			alt := filepath.Join(tapesDir, selection)
			if _, err2 := os.Stat(alt); err2 == nil {
				name = alt
			} else {
				return nil, fmt.Errorf("tape not found: %s", selection)
			}
		}
		return []string{name}, nil
	}
	entries, err := os.ReadDir(tapesDir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(e.Name()), ".tape") {
			out = append(out, filepath.Join(tapesDir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func findProjectRoot() string {
	candidates := []string{}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	for _, start := range candidates {
		dir := start
		for {
			if st, err := os.Stat(filepath.Join(dir, "vhs_tests", "tapes")); err == nil && st.IsDir() {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}
