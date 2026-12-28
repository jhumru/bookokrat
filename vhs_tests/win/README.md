# Windows VHS runner (work in progress)

Cross-platform Go harness for the `.tape` corpus on Windows, replacing the macOS-only
bash/AppleScript capture stack. Design: `PLAN.md` §4.3, Phase 4.

* **PTY**: real pseudo console (`ConPTY` on Windows, PTY on Unix) — the program under test sees a real
  console, so bookokrat's Windows console probe, key events and Sixel output are exercised end to end.
* **Emulator**: [CVT](https://github.com/charmbracelet/cvt) (`charm.land/cvt`) tracks cells, styles,
  cursor and images (Kitty, iTerm2, Sixel) and exposes them for rendering to PNG.
* **Bundled ConPTY**: the in-box ConPTY (conhost) strips Sixel/Kitty graphics sequences from the
  output stream, so a headless harness would never see rendered PDF pages. Put WezTerm's
  `conpty.dll` + `OpenConsole.exe` (ConPTY ≥ 1.22, e.g. from a recent WezTerm Windows zip) next to
  the compiled runner (or point `VHS_CONPTY_DLL` at `conpty.dll`); `internal/conpty` loads it and
  falls back to the in-box ConPTY when absent. The spike showed bookokrat's probe detecting Sixel
  through the bundled ConPTY and CVT decoding 54 Sixel strips into 54 image placements.

## Layout

* `spike/` — S0.4 proof of concept: runs a command in the pseudo console, feeds CVT and writes a
  text snapshot (screen text, image placements, DCS/APC counts). Development tool only.
* `internal/conpty/` — convience wrapper around `CreatePseudoConsole` that prefers a bundled
  `conpty.dll`; based on `github.com/charmbracelet/x/conpty` (MIT).
* (next) `cmd/vhs-win/` — tape parser/executor, CVT → PNG renderer, image diff, reports.

## Build

```sh
cd vhs_tests/win
go build -o vhs_spike.exe ./spike
GOOS=windows GOARCH=amd64 go build -o vhs_spike.exe ./spike   # cross-compile from macOS/Linux
```
