package harness

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
)

func relURL(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return filepath.ToSlash(target)
	}
	return filepath.ToSlash(rel)
}

func esc(s string) string { return html.EscapeString(s) }

// WriteReport writes a self-contained HTML report (linking the PNG files in
// place) and returns its path.
func WriteReport(opts Options, results []*TapeResult) (string, error) {
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return "", err
	}
	reportPath := filepath.Join(opts.OutputDir, "report.html")
	baseDir := opts.OutputDir

	passed, failed, skipped, totalShots := 0, 0, 0, 0
	for _, r := range results {
		if r.Skipped {
			skipped++
			continue
		}
		if r.Failed() {
			failed++
		} else {
			passed++
		}
		totalShots += len(r.Shots)
	}

	var b strings.Builder
	b.WriteString(`<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<title>bookokrat Windows VHS report</title>
<style>
body{font-family:system-ui,Segoe UI,sans-serif;background:#14181d;color:#d7dde5;margin:24px}
h1{font-size:20px} h2{font-size:16px;margin-top:28px;border-bottom:1px solid #39424e;padding-bottom:4px}
.meta{color:#93a1b1;font-size:13px;margin:4px 0 10px}
.pass{color:#7ee787}.fail{color:#ff7b72}.missing{color:#d29922}.updated{color:#79c0ff}.skip{color:#93a1b1}
table{border-collapse:collapse;width:100%;table-layout:fixed}
td,th{vertical-align:top;padding:6px;border:1px solid #2a323c}
img{max-width:100%;height:auto;image-rendering:pixelated;display:block}
.shotname{font-family:ui-monospace,Consolas,monospace;font-size:13px;font-weight:600}
.caption{font-size:12px;color:#b0bcc9;margin-top:4px}
.status{font-size:12px;margin-top:4px}
</style></head><body>
`)
	fmt.Fprintf(&b, "<h1>bookokrat Windows VHS report</h1>\n")
	fmt.Fprintf(&b, `<div class="meta">binary: <code>%s</code> · terminal: %s · geometry: %dx%d cells (%dx%d px) · %d tapes: %d passed, %d failed, %d skipped · %d screenshots · %s</div>`+"\n",
		esc(opts.Binary), esc(opts.Terminal), opts.Cols, opts.Rows, opts.CellW, opts.CellH, len(results), passed, failed, skipped, totalShots, esc(DefaultGeometryNote))

	for _, r := range results {
		cls := "pass"
		label := "PASS"
		if r.Skipped {
			cls, label = "skip", "SKIP"
		} else if r.Failed() {
			cls, label = "fail", "FAIL"
		}
		fmt.Fprintf(&b, `<h2>%s <span class="%s">[%s]</span> <span class="meta">%.1fs · %d shots</span></h2>`+"\n", esc(r.Name), cls, label, r.Duration.Seconds(), len(r.Shots))
		if r.About != "" {
			fmt.Fprintf(&b, `<div class="meta">%s</div>`+"\n", esc(r.About))
		}
		if r.SkipNote != "" {
			fmt.Fprintf(&b, `<div class="meta">%s</div>`+"\n", esc(r.SkipNote))
		}
		for _, e := range r.Errors {
			fmt.Fprintf(&b, `<div class="fail">error: %s</div>`+"\n", esc(e))
		}
		if len(r.Shots) == 0 {
			continue
		}
		b.WriteString(`<table><tr><th style="width:33%">actual</th><th style="width:33%">golden</th><th style="width:34%">diff / info</th></tr>` + "\n")
		for _, s := range r.Shots {
			actual := relURL(baseDir, s.ActualPath)
			golden := ""
			if s.GoldenPath != "" {
				golden = relURL(baseDir, s.GoldenPath)
			}
			diff := ""
			if s.DiffPath != "" {
				diff = relURL(baseDir, s.DiffPath)
			}
			statusCls := s.Status
			if statusCls == "" {
				statusCls = "pass"
			}
			b.WriteString("<tr><td>")
			fmt.Fprintf(&b, `<img src="%s" alt="%s">`+"\n", esc(actual), esc(s.Name))
			b.WriteString(`</td><td>`)
			if golden != "" && s.Status != "missing" {
				fmt.Fprintf(&b, `<img src="%s" alt="%s golden">`, esc(golden), esc(s.Name))
			} else {
				b.WriteString(`<span class="missing">no golden</span>`)
			}
			b.WriteString(`</td><td>`)
			if diff != "" {
				fmt.Fprintf(&b, `<img src="%s" alt="diff">`+"\n", esc(diff))
			}
			fmt.Fprintf(&b, `<div class="shotname">%s</div>`, esc(s.Name))
			if s.Desc != "" {
				fmt.Fprintf(&b, `<div class="caption">%s</div>`, esc(s.Desc))
			}
			fmt.Fprintf(&b, `<div class="status %s">%s: %s</div>`, statusCls, esc(s.Status), esc(s.Message))
			b.WriteString("</td></tr>\n")
		}
		b.WriteString("</table>\n")
	}
	b.WriteString("</body></html>\n")
	if err := os.WriteFile(reportPath, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	return reportPath, nil
}

// DefaultGeometryNote documents the fixed headless geometry.
const DefaultGeometryNote = "headless ConPTY + CVT; fixed cell 10x20; windows are not OS-resizable"
