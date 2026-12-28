// Package harness implements the Windows VHS runner: it executes the bookokrat
// `.tape` corpus in a real pseudo console (ConPTY), feeds the output to a CVT
// terminal emulator, renders the emulated screen to PNG and compares it with
// Windows goldens.
package harness

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Command is one executable tape line.
type Command struct {
	Name string
	Arg  string
	Line int
	Raw  string
}

// Tape is a parsed .tape file.
type Tape struct {
	Name string
	Path string

	About    string
	Terminal string // optional `terminal <name>` restriction
	File     string // `file <path>` override (EPUB/HTML or any book)
	PDF      string // `pdf <path>` override
	NoFile   bool
	Window   string   // `window <percent>` (recorded; headless runner keeps its fixed geometry)
	AppEnv   []string // `appenv NAME=VALUE`

	Commands []Command
}

// ParseTape reads a tape file. Conditional lines `@<term> <command>` run only
// when the runner's terminal name matches <term> (e.g. `@win ...` for this
// runner, `@kitty`/`@wezterm` for the macOS harness), which keeps the corpus
// additive.
func ParseTape(path, terminal string) (*Tape, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	name := strings.TrimSuffix(strings.TrimSuffix(baseName(path), ".tape"), ".TAPE")
	t := &Tape{Name: name, Path: path}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "@") {
			cond := line[1:]
			if i := strings.IndexAny(cond, " \t"); i >= 0 {
				cond = cond[:i]
			}
			if cond != terminal {
				continue
			}
			rest := strings.TrimSpace(line[1+len(cond):])
			if rest == "" {
				continue
			}
			line = rest
		}

		var cmdName, arg string
		if i := strings.IndexAny(line, " \t"); i >= 0 {
			cmdName = line[:i]
			arg = strings.TrimSpace(line[i+1:])
		} else {
			cmdName = line
		}

		switch cmdName {
		case "pdf":
			t.PDF = arg
		case "file":
			t.File = arg
		case "nofile":
			t.NoFile = true
		case "window":
			t.Window = arg
		case "appenv":
			if arg != "" {
				t.AppEnv = append(t.AppEnv, arg)
			}
		case "terminal":
			t.Terminal = arg
		case "about":
			t.About = arg
		}

		t.Commands = append(t.Commands, Command{Name: cmdName, Arg: arg, Line: lineNo, Raw: line})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return t, nil
}

// AppliesTo reports whether this tape declares itself for the given terminal
// (`terminal <name>` restriction). Tapes without the directive apply to all.
func (t *Tape) AppliesTo(terminal string) bool {
	return t.Terminal == "" || t.Terminal == terminal
}

// TestFile returns the document path a tape opens, relative to the project
// root (empty when NoFile).
func (t *Tape) TestFile(defaultFile string) string {
	if t.NoFile {
		return ""
	}
	if t.File != "" {
		return t.File
	}
	if t.PDF != "" {
		return t.PDF
	}
	return defaultFile
}

// SplitN splits s into at most n whitespace-separated fields, the last one
// holding the remainder.
func SplitN(s string, n int) []string {
	return strings.Fields(s) // kept for callers that only need fields
}

func baseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// ScreenshotNames lists the screenshots a tape produces for the terminal
// (plain `screenshot X` lines plus matching `@<terminal> screenshot X` lines).
func ScreenshotNames(t *Tape, terminal string) []string {
	var out []string
	for _, c := range t.Commands {
		if c.Name == "screenshot" && c.Arg != "" {
			out = append(out, c.Arg)
		}
	}
	return out
}

var _ = fmt.Sprintf
