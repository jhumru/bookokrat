# Windows VHS runner

Headless Windows backend for the `.tape` visual regression corpus (design:
`PLAN.md` §4.3, Phase 4). It runs any `.tape` file against `bookokrat.exe` in a
real pseudo console and renders screenshots from an emulated terminal, so no
desktop session or real terminal window is needed.

```
tapes ──► ConPTY (bundled conpty.dll ≥1.22) ──► bookokrat.exe (--test-mode)
              │  VT stream
              ▼
            CVT (charm.land/cvt)  ── cells, styles, cursor, Sixel/Kitty images
              │
              ▼
            PNG screenshot ──► compare with vhs_tests/golden/win/<tape>/<shot>.png
```

* **PTY**: real pseudo console (`ConPTY` on Windows, PTY on Unix via
  `github.com/charmbracelet/x/xpty`). The program under test sees a real
  console, so bookokrat's Windows console probe (DA1/cell size), key events and
  Sixel output are exercised end to end.
* **Emulator**: [CVT](https://github.com/charmbracelet/cvt) (`charm.land/cvt`)
  tracks cells, styles, cursor and images (Kitty, iTerm2, Sixel).
* **Bundled ConPTY**: the in-box ConPTY (conhost) strips Sixel/Kitty graphics
  sequences from the PTY stream, so a headless harness never sees rendered PDF
  pages. Put WezTerm's `conpty.dll` + `OpenConsole.exe` (ConPTY ≥ 1.22, from a
  recent WezTerm Windows zip) next to `vhs-win.exe` (or point `VHS_CONPTY_DLL`
  at `conpty.dll`). `internal/conpty` loads it and falls back to the in-box
  ConPTY when absent. Observed in the S0.4 spike: in-box ConPTY delivered 0
  Sixel strips; with the bundled bundle bookokrat's probe detects Sixel
  (`?61;4;…c`), CVT decodes every strip and the page renders.
* **Geometry**: fixed `160×45` cells at `10×20` px (`1600×900`). The cell size
  is reported to the app through CVT's `CSI 16 t` reply, so PDF tiles and Sixel
  strips are cell-aligned (1:1) in the rendered PNG. `window <n>` directives
  are ignored (goldens are generated at this geometry).
* **Fonts**: Consolas (system font on Windows incl. `windows-latest` runners)
  at 18 px; box-drawing and block-element glyphs (CP437 help art, borders) are
  drawn geometrically so they stay crisp and continuous at the 10×20 cell size.
* **Rendering order**: images follow kitty z-order semantics; Sixel placements
  (z=0) are drawn above the text grid like real terminals, which matters for
  bookokrat's `[ LOADING ]` badge (its cells are covered by the page image).
* **Settling**: before a tape command runs and before each screenshot the
  runner waits until the screen has content, output has been quiet for a
  moment and no visible `[ LOADING ]` badge remains (covered cells don't
  count), bounded by a timeout. This absorbs the slower PDF rasterisation on
  Windows/CI compared to the macOS kitty setup without changing tape waits.
* **Tape DSL**: same commands as `vhs_tests/lib/tape_runner.sh` (keys, type,
  rapid, repeat_key/repeat_ctrl, ctrl/ctrl_shift, escape/return/tab/shift_tab,
  shell, click/rclick/mclick/clickpx/doubleclick/tripleclick/drag/scroll/
  mousemove + px variants, resize, wait, about/desc/screenshot, pdf/file/nofile/
  appenv/terminal/window directives). `@<term> <command>` conditional lines run
  only when `--terminal` matches; this runner's terminal name is `win`, so
  Windows-specific coordinates/commands are added as additive `@win …` lines
  next to the existing `@kitty`/`@wezterm` ones (see `pdf_links.tape`,
  `pdf_synctex.tape`). `shell` commands run through Git Bash when available
  (falling back to `cmd.exe`), so the existing `shell cp …` lines in
  `pdf_reload.tape` work. Tapes declaring `terminal kitty`/`terminal wezterm`,
  or referencing fixtures not in the repository (docsite demos), are skipped
  with a note.

## Build

```sh
cd vhs_tests/win
go build -o vhs-win.exe ./cmd/vhs-win                      # native
GOOS=windows GOARCH=amd64 go build -o vhs-win.exe ./cmd/vhs-win   # cross-compile
```

## Usage

```sh
vhs-win.exe --project-root <repo> --binary <path/to/bookokrat.exe>
vhs-win.exe --project-root <repo> --tape pdf_smoke --update   # bless/update goldens
vhs-win.exe --project-root <repo> --list
```

Defaults: binary `<repo>/target/release/bookokrat[.exe]`, tapes
`vhs_tests/tapes`, goldens `vhs_tests/golden/win`, output
`vhs_tests/output/win` (`<tape>/*.png`, `*.diff.png` for failures,
`report.html`). Exit code is non-zero when any tape fails or a golden is
missing. Comparison uses normalised RMSE over RGBA (default pass threshold
0.02, `--diff-threshold`); other flags: `--cols/--rows/--cell-w/--cell-h`,
`--font-size`, `--font*`, `--no-cursor`, `--raw <dir>` (dump raw PTY streams),
`--env KEY=VALUE` (extra environment for the app, repeatable), `--verbose`.
On non-Windows hosts the runner works for development with `--env
BOOKOKRAT_PROTOCOL=sixel` (the Unix picker path doesn't probe this way) and
`--font` if no Menlo/DejaVu is found.

## Goldens and CI

Windows goldens live in `vhs_tests/golden/win/<tape>/<shot>.png`. The Windows
workflow runs the VHS step automatically whenever goldens are present; a
`workflow_dispatch` run with `bless_vhs: true` runs the tapes with `--update`
against the CI-built package and uploads `vhs_tests/golden/win` (plus the HTML
report) as the `bookokrat-vhs-report` artifact, so goldens can be blessed on
the same runner image that later compares against them. Nothing updates
committed goldens automatically.

The CI job fetches `conpty.dll` and `OpenConsole.exe` from the WezTerm nightly
Windows zip (ConPTY 1.22+) because the in-box ConPTY strips Sixel/Kitty
sequences.

## Layout

* `cmd/vhs-win/` — CLI entry point.
* `internal/harness/` — tape parser, ConPTY session + input, CVT screen
  capture, PNG renderer (fonts, box drawing, block elements, images), image
  comparison, HTML report.
* `internal/conpty/` — adapted from `github.com/charmbracelet/x/conpty` (MIT)
  to optionally load a bundled `conpty.dll`.
* `spike/` — S0.4 proof of concept (text snapshot of a command in ConPTY+CVT).
* `synctex_forward.ps1` — helper used by `@win shell` lines in
  `pdf_synctex.tape` to send a forward-search request over the named pipe.
