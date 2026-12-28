# Bookokrat on Windows — Port & Verification Plan

**Status:** draft for review. No code written yet.
**Goal:** native Windows (x86_64, Windows 10 1809+ / Windows 11) build of Bookokrat with complete feature parity, verified by the `tests/`, `tools/` and `vhs_tests/` assets.
**Reference source:** `/Users/amank/general/projects/bookokrat` (fork `jhumru/bookokrat`, `main` @ `8a9923f`, v0.3.14).
**Parity inventory:** [`FEATURE_PARITY.md`](./FEATURE_PARITY.md) — the functional + non-functional checklist that defines "done".
**Verification tracks (fixed):** CI (`windows-latest`) is the source of truth for **building, tests and packaging**; the local Windows machine `MUNSHIJI` (`aman@192.168.1.5`, found via the earlier OpenCode session + probed live) is used for **real-world terminal testing** (§4.4).

---

## 1. What exists today

### 1.1 Codebase in one paragraph

Rust 2024, ~106k LoC. TUI = `ratatui` + `crossterm` (already cross-platform). Graphics = vendored
`ratatui_image` (Kitty, iTerm2, Sixel, halfblocks) for EPUB, plus a custom `pdf/kittyv2` pipeline
(POSIX SHM upload, chunked fallback) for PDF. PDF = `mupdf` (C, via `mupdf-sys`), DJVU = `djvu`
(pure Rust), PDF watch = `notify`, clipboard = `arboard`, SVG = `resvg`, EPUB = `epub` +
`html5ever`. ~1,300 tests (unit + `tests/svg_snapshots.rs` visual snapshots + a few integration
tests), 27 `.tape` files in `vhs_tests/`, 5 Python tools in `tools/`.

### 1.2 Windows-readiness audit (current `main`)

| Area | Where | State today | Needed for Windows |
|---|---|---|---|
| Build, EPUB only (`--no-default-features`) | `Cargo.toml` | `windows` crate already present; `rustix` is `cfg(not(windows))` | Verify in CI; was buildable via fork branch workflow |
| Build, PDF/DJVU | `mupdf-sys` 0.6 (C), `djvu` (pure Rust) | **Does not compile** on Windows: `libc::shm_*`, `mmap`, `poll`, `std::os::unix::io::AsRawFd`, `S_IRUSR`… uncompiled on Windows (upstream issue #187) | Gate POSIX code; build MuPDF via MSYS2/MinGW `make` (MSVC `msbuild.exe` path is broken per upstream PR #178) |
| Input event source | `src/inputs/terminal_input.rs` | Unix: raw `libc::poll/read` + kitty-response demux. `cfg(not(unix))` fallback calls `crossterm::event::poll` **and** blocking `stdin().read()` in parallel — broken | On Windows delegate to crossterm events (PR #210 approach); no kitty response demux (see §3.3) |
| Kitty SHM / probes | `src/pdf/kittyv2/{mod.rs, kgfx/*, terminal_canvas/probe.rs}` | Unconditional Unix APIs | Gate to Unix; Windows = chunked transfer, probes return false; optional Windows named SHM later |
| Terminal detection | `src/terminal.rs`, `vendored/ratatui_image/picker.rs` | Knows `WT_SESSION` only for `sixel_margin_scroll`. No `WindowsTerminal` kind, no protocol guess, no Windows cell-pixel size (`font_size_fallback()` → `None`, defaults 10×20). `Picker::from_query_stdio()` reads stdin directly — hangs/races with crossterm on Windows | Windows terminal kinds + probe strategy + cell metrics (§3.4) |
| Piped input (`-`, pipes) | `src/piped_input.rs`, `src/main.rs` | Entirely `cfg(unix)`; `materialize` bails; `reattach_stdin_to_tty` uses `rustix::dup2_stdin` + `ttyname_r` | Enable on Windows; reopen `CONIN$`/`CONOUT$`; timestamp caveat (§3.5) |
| SyncTeX | `src/pdf/synctex.rs`, `src/main_app.rs`, `src/main.rs` | `UnixListener`/`UnixStream`; socket existence check via `Path::exists()`; editor launched via `sh -c` | Named pipe transport; `cmd /C` shell; Windows editor examples (§3.6) |
| Shell commands | `main_app.rs` ×4 (`lookup_command` ×2, synctex inverse, synctex test), `clipboard.rs`, `system_command.rs` | `sh -c`, `/tmp/synctex_test.txt`, `cmd /C start ""` | `cmd /C`, `temp_dir()`, use `open` crate (`ShellExecuteW`) instead of `start` for `&`/quoting safety |
| Job control | `main_app.rs` `Action::Suspend` | `SIGTSTP` `cfg(unix)`; silently no-op elsewhere | Show info message on Windows (not available) |
| Clipboard | `src/clipboard.rs` | `arboard` path works on Windows; `setsid` is Unix-gated; tests spawn `sh` | Gate tests; verify on Windows |
| Paths / persistence | `src/library.rs`, `src/settings.rs`, `src/config_migration/` | `dirs` crate is cross-platform; `plain_spelling()` already strips `\\?\`; `state_dir` is `None` on Windows → falls back to cache dir; migrations `create_dir_private` perms gated | Verify `%APPDATA%` / `%LOCALAPPDATA%` layout, add Windows path unit tests |
| Tests | `tests/*.rs`, `src/**` | `Some("/dev/null")` bookmark paths, `sh` calls in tests, unix symlink tests (already `cfg(unix)`), `open`/`xdg-open` report opener, no `.gitattributes` | Cross-platform helpers, `.gitattributes` (LF), fix Windows failures |
| Release | `.github/workflows/release.yml` | macOS + Linux targets only | Add Windows zip + DLL bundling job |
| VHS harness | `vhs_tests/*.sh` | **macOS-only**: `screencapture`, `osascript`, `swift`, `sips`, `pgrep`, `open -a`, kitty/wezterm/ghostty app bundles | New Windows backend (§4.3); `.tape` files themselves are portable text |

### 1.3 Prior art (reuse, do not blindly merge)

* **Fork branches** `feat/add-windows-build` and `feat/add-windows-build-with-pdf` (June 2026):
  GitHub Actions workflows building EPUB-only (MSVC) and PDF (MSYS2/MinGW) plus cfg-stubs for
  SHM/poll/SyncTeX. Based on an old `main`; too stale to merge but the workflows are useful templates.
* **Upstream PR #210** (open, Oct 2026, `khorser/windows-support`): ~500 line Windows patch —
  MinGW/UCRT64 build (MuPDF via `make`), crossterm input on Windows, SHM gated + `sys` shim,
  SyncTeX disabled on Windows, feature split `pdf` / `djvu`, `tools/package_windows.sh`,
  `windows-mingw.yml` CI workflow. Closest thing to a working Windows build; **explicitly not full
  parity** (no SyncTeX, no SHM, no Windows Terminal detection, no piped input, no shell/lookup/cmd
  handling, no harness).
* **Upstream PR #178** (closed): same idea; reports MSVC MuPDF build failing inside `mupdf-sys`
  (`MSBuild cannot find Microsoft.Cpp.Default.props`). Confirms choosing the GNU/MinGW toolchain.

### 1.4 Are `vhs_tests/`, `tools/`, `tests/` OS-agnostic? — honest answer

| Asset | Verdict | Detail |
|---|---|---|
| `tests/` (Rust) | **Mostly.** Portable in intent; runs natively on Windows via `cargo test` | Blockers: `"/dev/null"` used as dummy bookmark path (Windows: creates `C:\dev\null` or fails), `sh -c` in clipboard unit tests, `/tmp/...` in a settings test, CRLF risk on snapshot files (needs `.gitattributes`), path-separator assumptions in some assertions, `canonicalize()` `\\?\` prefixes |
| `tools/` (Python) | **Yes** | Pure Python + `reportlab` (pip). No POSIX-only calls found. `create_*_pdf.py`, `extract_toc_raw.py`, `mathml_to_ascii.py`, `demo_mathml.py` all generate/parse files |
| `vhs_tests/` (bash tapes + harness) | **Tapes yes, harness no** | `.tape` files are just text (portable corpus). The 3.7k-line harness is macOS-only: `screencapture`, `osascript`, `swift` window enumeration, `sips`/`stat -f`, kitty/WezTerm/Ghostty app bundles, `vm_stat`. Image diff itself already prefers ImageMagick `compare`. Only key/mouse/screenshot commands per terminal; `@kitty`/`@wezterm` pixel coordinates are geometry-specific |

So: to use the VHS assets on Windows we don't just "run them" — we need a Windows backend for the
harness that consumes the same `.tape` files and produces comparable screenshots and HTML reports.

---

## 2. Target: what "Windows port with feature parity" means

### 2.1 Supported environment & terminal matrix

Native x86_64 Windows 10 1809+ / Windows 11. No WSL/Cygwin/MSYS runtime dependency for the app.
WSL remains a separate (Linux) way to run bookokrat; it is not the port.

| Terminal | Detection marker | EPUB text | EPUB images | PDF / DJVU | Notes |
|---|---|---|---|---|---|
| **Windows Terminal ≥ 1.22** (stable 1.24 current, May 2026) | `WT_SESSION` | ✅ | Sixel | Sixel (incl. `sixel_margin_scroll`) | DA1 (`CSI c`) probe for sixel attribute `4`; ≥1.23 has synchronized output. No kitty/iTerm2 |
| **WezTerm** stable (`20240203`) | `TERM_PROGRAM=WezTerm`, `WEZTERM_*` | ✅ | iTerm2 | iTerm2 tiled (existing non-kitty path) | Bundled old ConPTY strips kitty APC → must stay on iTerm2 |
| **WezTerm nightly** (≥ 2026-10, ConPTY ≥ 1.22) | same + version | ✅ | iTerm2 (default) / Kitty opt-in | iTerm2, optionally Kitty chunked / Windows SHM (stretch) | Gate by `TERM_PROGRAM_VERSION` |
| **VS Code terminal** | `TERM_PROGRAM=vscode` | ✅ | halfblocks / sixel if verified | only if verified | Investigate in spike |
| **Legacy conhost / cmd / PowerShell** | none | ✅ | none (like `--no-images`) | blocked with message | Same behaviour as non-graphics Linux terminals |
| **mintty / Git Bash** | `TERM_PROGRAM=mintty` | ✅ | investigate (mintty sixel) | investigate | Optional |

`BOOKOKRAT_PROTOCOL=kitty|iterm2|sixel|halfblocks` override keeps working. WSL, tmux passthrough,
kitty-remote-control and other Unix-only integrations are out of scope on native Windows.

### 2.2 Feature parity checklist (each item gets a test)

| # | Feature | Windows mechanism | Verify with |
|---|---|---|---|
| 1 | Library / folder navigation / Calibre mode / book list | `walkdir`, paths with `\`, drive roots, UNC, long paths | unit tests + tape `nofile` |
| 2 | EPUB reader, normal mode, search, TOC, comments/highlights, marks, jump list, reading history, stats, help, themes, settings popup, keybindings.toml | pure Rust / crossterm | `svg_snapshots`, `keybinding_actions` |
| 3 | EPUB images (Kitty/iTerm2/Sixel/halfblocks), image popup, SVG | vendored `ratatui_image` + picker | tapes + manual |
| 4 | PDF rendering: scroll / page modes, zoom, pan, enhance invert/themed, dual page, selection, links, comments, password prompt, `--watch` reload, search, TOC, SyncTeX sidecar | mupdf + existing iTerm2/sixel converters + kitty chunked | tapes + manual |
| 5 | DJVU rendering, outline, selection | pure-Rust `djvu` | unit tests + tape |
| 6 | Clipboard copy/paste | `arboard` | manual + unit |
| 7 | Comments storage, Markdown export | same files, `%APPDATA%` | unit tests |
| 8 | Bookmarks, settings, keybindings, config migration | `%APPDATA%\bookokrat\`, `%LOCALAPPDATA%\bookokrat` | unit tests |
| 9 | Piped input: `bookokrat -`, `type book.pdf \| bookokrat -` | `materialize` + `CONIN$`/`CONOUT$` reattach | CLI test + manual |
| 10 | SyncTeX: inverse (`Ctrl+click`, `gd` → editor), forward (`--synctex-forward @line:@col:@file @pdf`) | named pipe + `cmd /C`; VimTeX/Neovim named-pipe editor example | unit tests + integration (pipe round-trip) |
| 11 | `lookup_command` (fire-and-forget + popup) | `cmd /C` + Windows-safe quoting | unit tests + manual |
| 12 | Open external reader (`Space+o`), open URL (`o`) | `open` crate (`ShellExecuteW`), Calibre viewer fallback | unit tests (mock) + manual |
| 13 | `print`, `extract`, `--print-default-keybindings*` subcommands | pure Rust | CI smoke + tests |
| 14 | PDF reload watch | `notify` (ReadDirectoryChangesW) | spike + tape |
| 15 | Ctrl+Z suspend | Not available on Windows → info notification | manual |
| 16 | tmux / kitty remote control / tmux anchors | N/A on native Windows (Unix code untouched) | n/a |
| 17 | `profile` feature (pprof) | optional, check compile or disable on Windows | compile check |
| 18 | Terminal visuals: resize, mouse (SGR + SGR-pixels where supported), focus, alt-screen, sync output | crossterm + Windows console | tapes |

---

## 3. Technical design

### 3.1 Build & packaging

* **Toolchain (recommended):** `x86_64-pc-windows-gnu` via **MSYS2 UCRT64** (`base-devel`,
  `mingw-w64-ucrt-x86_64-toolchain`, `clang`), `AR`/`RANLIB`/`LIBCLANG_PATH` as in PR #210.
  MuPDF builds with its GNU Make path; `djvu`/other crates are pure Rust or already support Windows.
* **MSVC** (`x86_64-pc-windows-msvc`): best-effort/document only. `mupdf-sys` calls `msbuild.exe`
  on the vendored `mupdf.sln` and currently fails even on a native Windows box (PR #178); not worth
  blocking on. Could be revisited later or fixed upstream.
* **Cross-compile from macOS** (dev convenience): `brew install mingw-w64`, cargo target/CC/CXX/AR
  env, `LIBCLANG_PATH` from Xcode CLT → build `.exe`, run non-TUI commands under `wine64`
  (`--help`, `--version`, `print`, `extract`, unit-test binary where feasible). TUI/console
  verification stays on real Windows / CI.
* **Packaging:** `tools/package_windows.sh` (from PR #210) — copy `bookokrat.exe`, walk
  `objdump -p` imports, bundle non-system DLLs (`libgcc_s_seh-1.dll`, `libstdc++-6.dll`,
  `libwinpthread-1.dll`…), zip + sha256. Ship `readme.txt`/`README.md` excerpt maybe.
* **Feature flags:** keep `pdf` / `svg` defaults; PR #210's split `pdf` vs `djvu` is optional —
  only take it if it simplifies CI matrix; don't break `--features pdf` semantics.
* **CI:** new `.github/workflows/windows.yml` (PR + main) on `windows-latest`:
  `cargo check --locked --tests` for feature combos → `cargo test --locked` → `cargo clippy` →
  `cargo build --release --locked` → package → PowerShell smoke (`--help`, `--version`,
  `print`, `extract`) → upload artifact. Add Windows to `release.yml` for tags.

### 3.2 Platform abstraction (new small module, e.g. `src/platform/`)

| Concern | Unix (unchanged) | Windows |
|---|---|---|
| Shell exec | `sh -c "<cmd>"` | `cmd /C "<cmd>"` |
| Shell quoting a value | `'x'` with `'\''` | `"x"` with caret/quote handling; templates using `{}` are substituted by the user's template (no extra quoting, as today) |
| Temp dir | `/tmp` via `env::temp_dir()` | `env::temp_dir()` everywhere (fix hardcoded `/tmp/synctex_test.txt`) |
| Local IPC endpoint | temp-dir socket path | `\\.\pipe\bookokrat-synctex-<hash>` |
| Open file / URL | `open` / `xdg-open` | `open` crate → `ShellExecuteW` (drops `cmd /C start` pitfalls) |
| Reattach stdio | `rustix::stdio::dup2_stdin(/dev/tty or tty device)` | `CreateFileW("CONIN$")` / `CreateFileW("CONOUT$")` + `SetStdHandle` early (pre-`stdin()` use) |
| Suspend | `SIGTSTP` | notification "Suspend is not supported on Windows" |

Everything is plain functions (unit-testable on any host, including command-string assembly).

### 3.3 Terminal input/output layer on Windows

* **Input:** on `cfg(windows)` `UnifiedEventSource` wraps `crossterm::event::poll/read`
  (PR #210) and keeps the same `EventSource` trait. `KeyEventKind::Press` filter already exists
  in `main_app.rs` for Windows press+release events.
* **Consequence:** terminal replies (kitty `\x1b_Gi=…` APC responses, DA1/sixel probe replies)
  arrive in the Windows console input queue as key events; crossterm parses them as keys and there
  is no raw-byte demux. Therefore on Windows:
  * kitty upload-response waiting, delete-range probe, relative-placement probe, SHM probe are
    disabled (probes return `false`/`None`, exactly PR #210) → kitty chunked transfer is
    fire-and-forget; per-image delete instead of range delete; no tmux anchors.
  * All non-kitty paths (iTerm2, sixel, halfblocks, text) never needed those responses.
  * **Optional enhancement (phase 3+):** Windows console input demux using
    `ReadConsoleInputW` with `ENABLE_VIRTUAL_TERMINAL_INPUT`, or an env-gated "trusted terminal"
    mode for WezTerm nightly (skip response checks, allow SHM) — only after the baseline works.
* **Output:** all graphics/output writes stay direct escape sequences to stdout, as today.
  crossterm enables `ENABLE_VIRTUAL_TERMINAL_PROCESSING` for the console; verify VT mode is on
  before the first raw write (it is part of terminal init path). `panic_handler`/`restore_terminal`
  already use crossterm commands.
* **Reattach** (§3.5) must happen before crossterm/`io::stdin()` binds handles if stdin/stdout were
  redirected. Spike item: confirm crossterm reads `CONIN$` vs `STD_INPUT_HANDLE` and where
  `SetStdHandle` / CRT `_fileno` re-pointing is needed.

### 3.4 Terminal detection, picker & cell metrics (Windows)

Centralize picker creation behind a `terminal::create_picker()`-style entry point instead of the
three direct `Picker::from_query_stdio()` call sites (`text_reader/mod.rs`, `terminal.rs`,
`main_app.rs` PDF open). On Windows:

1. **Classify terminal** from env: `WT_SESSION` → `WindowsTerminal`; `WEZTERM_EXECUTABLE` /
   `TERM_PROGRAM=WezTerm` → `WezTerm` (read `TERM_PROGRAM_VERSION`); `TERM_PROGRAM=vscode` →
   `VsCode`; `ConEmuPID` → `ConEmu`; else `Unknown`/console.
2. **Protocol policy:** Windows Terminal → Sixel **iff** DA1 probe reports attribute `4` (and not
   `--no-images`); WezTerm → Iterm2 (existing policy; optional Kitty for nightly ≥ ConPTY 1.22);
   others → none/halfblocks for EPUB, none for PDF. `BOOKOKRAT_PROTOCOL` override first.
3. **One probe, not many:** do a single capability probe before raw mode / event loop starts
   (DA1 `CSI c`, optionally `CSI 16 t` for cell size, then DSR `CSI 5n` as sentinel), consuming
   replies through the console input path with timeout, **buffering any non-reply input events**
   so they are not lost. No background threads left blocked on stdin.
4. **Cell pixel size:** `CSI 16 t` answer if the terminal gives one; otherwise
   `GetCurrentConsoleFontEx` (Win32) if meaningful under ConPTY; else default 10×20. PDF
   iTerm2/sixel tiling, text selection and comment overlays all derive from `picker.font_size()`,
   so this must be validated visually (spike S0.3). If ConPTY reports no real cell size, document
   the limitation and consider an optional config override.

### 3.5 Piped input & console reattach

* Enable `piped_input::materialize` on Windows (stdin `-`, and `type x.pdf | bookokrat -`).
  Format sniffing, md5 copy naming, reuse and eviction logic are portable.
* Windows LRU caveat: last-access time updates are disabled by default on NTFS. Use the same
  `set_times(accessed = now)` trick (it works on Windows via `SetFileTime` regardless of the
  "disable last access" policy) before reading `accessed()` — verify in spike; fallback to a small
  sidecar timestamp file in the cache dir.
* `reattach_stdin_to_tty` Windows version: if `stdin` is not a console, open `CONIN$` (and
  `CONOUT$` when stdout is redirected), `SetStdHandle`, re-point std handles before TUI starts.
  Guard: no console available (e.g. run from a service / redirected in CI) → clear error.
* CLI validation messages (`bookokrat -` with empty stdin, unknown format) already shared.

### 3.6 SyncTeX on Windows

* **Transport:** replace direct `UnixListener`/`UnixStream` usage with a tiny `LocalEndpoint`
  abstraction in `pdf/synctex.rs`:
  * Unix: current socket path (unchanged).
  * Windows: named pipe `\\.\pipe\bookokrat-synctex-<hash>` (`CreateNamedPipeW` with
    `PIPE_TYPE_BYTE | PIPE_READMODE_BYTE`, loop `ConnectNamedPipe` → read line → emit command;
    client `CreateFileW` + `WriteFile`). Listener drop wakes with a client connect.
  * `main.rs::handle_synctex_forward`: no `Path::exists()` for pipes — attempt connect and report
    "no running Bookokrat instance" on failure.
* **Inverse search:** editor template launched through `cmd /C` (§3.2). Docs/settings popup add
  Windows example (Neovim named pipe: `nvim --server \\.\pipe\nvim.pipe --remote-send ...`,
  or `nvim +{line} {file}`), plus VimTeX note:
  `let g:vimtex_view_general_cmd = 'bookokrat --synctex-forward @line:@col:@tex @pdf'`.
* Source-path resolution in synctex (`Input:` entries with `C:/…` or `\` separators) needs a
  Windows test case; normal `PathBuf` handling mostly covers it.
* Integration test: start listener on Windows, connect client, assert round-trip (replaces
  `test_socket_listener_roundtrip` under `cfg(windows)`).

### 3.7 Filesystem & persistence notes (Windows)

* Data paths: config `%APPDATA%\bookokrat\{config.yaml,keybindings.toml}`; library data
  `dirs::data_dir()\bookokrat\libraries\<slug>` (`%APPDATA%`); cache `%LOCALAPPDATA%\bookokrat\...`;
  logs under state-or-cache (`%LOCALAPPDATA%\bookokrat\bookokrat.log`). README/data-storage table
  gets Windows rows.
* `plain_spelling()` already strips `\\?\` for library slugs; audit remaining string-path code
  (`BookManager`, `listed_path`, folder trail) for `/`-joins and case-insensitivity.
* Windows can't delete/replace files that another handle keeps open without `FILE_SHARE_DELETE`:
  MuPDF workers holding the PDF open during `--watch` reload, temp images, config migration
  renames, `TempDir` cleanup in tests. Expect fixes here (close handles before replace; retries).
* Migration tests: Unix permission bits already `cfg(unix)`; add Windows FS behaviour tests where
  needed.

---

## 4. Verification strategy

### 4.1 `cargo test` on Windows (authoritative gate)

* Runs on `windows-latest` for: default features (`pdf,svg`), and `--no-default-features`; plus
  clippy `-D warnings` for both (mirrors Makefile `lint`).
* Portability prep before enabling the gate:
  * add `.gitattributes` (`* text=auto eol=lf`, `*.ans -text`, `*.png binary`) so snapshots stay LF;
  * replace `/dev/null` dummy bookmark paths with a cross-platform helper (temp-dir path);
  * gate/abstract `sh -c` unit tests (clipboard test runs `sh -c "cat > /dev/null; ..."`);
  * fix path-separator assertions (`Path::join`, canonical compare via helper that strips `\\?\`);
  * any test-only changes are platform-neutral refactors only; snapshot goldens untouched.
* Exit criterion: same test count passes on Windows as on macOS/Linux, zero ignored tests beyond
  existing `cfg(unix)`-only ones (each `cfg(unix)`-only test gets a Windows counterpart where the
  behaviour exists: synctex pipe round-trip, SHM tests remain unix-only by nature).

### 4.2 `tools/`

Python scripts are OS-agnostic. Add a CI job (or step) installing `reportlab` on Windows and
running a regeneration smoke/compare (`create_mouse_test_pdfs.py` etc. into a temp dir, compare
bytes or at least exit code) so fixture generation works on Windows.

### 4.3 VHS visual harness on Windows (the hard part)

What the macOS harness is: bash + terminal-specific modules; launches a real terminal window
(Kitty/WezTerm, or Ghostty/AppleScript), injects keys/mouse via terminal remote control or
AppleScript, captures pixels via macOS `screencapture`, compares with ImageMagick RMSE, writes
an HTML report; goldens live in a separate repo keyed by terminal name.

**Constraint check:** on Windows none of `screencapture` / `osascript` / `swift` / `sips` exist;
Windows Terminal has no remote-control/input injection API; WezTerm's official `wezterm cli`
has `spawn`, `send-text`, `list`, `get-text` but **no send-key or mouse injection**. So a
"real terminal app + pixels" harness on Windows is not buildable reliably (and not CI-friendly).

**Recommended: protocol-level, headless ConPTY + terminal-emulator runner** (cross-platform, runs
under `windows-latest`):
* VHS 2.0 (Dec 2026) no longer uses ttyd + Chrome; it drives the program through a real Pseudo
  Console and renders every frame itself using **CVT** (Go VT emulator with **kitty graphics and
  sixel** support) and `xpty`/ConPTY on Windows. That proves the approach is viable and gives us
  most building blocks.
* Build a small Go runner in `vhs_tests/` (source + prebuilt fallback) that:
  1. parses the **existing** `.tape` format and command set (`key`, `ctrl`, `ctrl_shift`, `type`,
     `rapid`, `repeat_key`, `repeat_ctrl`, `escape`, `return`, `tab`, `shift_tab`, mouse commands
     incl. `*px`, `resize`, `wait`, `screenshot`, `shell` via `cmd /C` on Windows, `desc/about`,
     `@<terminal>` conditionals, `pdf/file/nofile/appenv`);
  2. spawns `bookokrat.exe --test-mode …` in ConPTY at a deterministic geometry (e.g. equivalent
     of 3024×1722 → chosen cols×rows×cell px), waits per tape;
  3. encodes keys/mouse using CVT (`SendKey`/`SendMouse`, with SGR-pixels where the app enabled
     `?1016`) and resizes the console via ConPTY `ResizePseudoConsole`;
  4. renders the CVT screen (cells + images) to PNG with a bundled font (reuse/adapt VHS v2
     renderer code, MIT); writes `output/screenshots/<terminal>/<tape>/<name>.png`;
  5. compares against goldens and produces the same HTML report (port `image_compare` /
     `report_generator` logic to the Go runner using pure-Go PNG diff or call ImageMagick).
* **Open spike:** does the system ConPTY pass kitty APC and sixel bytes to the harness side?
  Windows conhost only got sixel recenly / Windows Terminal ships its own OpenConsole ≥1.22;
  WezTerm bundles a newer `conpty.dll` + `OpenConsole.exe`. Mitigation: bundle a 1.22+ (1.24)
  `conpty.dll`/`OpenConsole.exe` pair next to the harness (like WezTerm does) or test first on a
  runner where it already passes. If passthrough cannot be achieved, fallback: (a) VHS text/EPUB
  tapes run in CI, (b) graphics verification via a real WezTerm/Windows Terminal session on a
  Windows VM using scripted WezTerm CLI text sends + manual/PowerShell window capture, or
  (c) WezTerm-on-Windows-driven `wezterm` mux scripting.
* **New terminal target name(s):** e.g. `windows-vhs` (WinTerm-sixel geometry) or `win-wezterm`;
  its own goldens under `golden/<name>/`. Tapes needing pixel coordinates get extra
  `@win-…` lines (same approach as `@kitty`/`@wezterm` today, only for coordinate lines).
  Coordinate values are derived from the runner's fixed cell pixel size (a `clickcell`-style
  alias or computed static numbers both work). **Tape edits are additive and need your OK**;
  goldens are captured and blessed by you.
* **Kept unchanged:** existing macOS `vhs_tests/run.sh` flow for kitty/wezterm/ghostty.

### 4.4 Two-track verification: CI builds, local Windows box does real-world testing

**Track 1 — CI (GitHub Actions, `windows-latest`) = build/test/package source of truth**
* Push branch to `jhumru/bookokrat` (needs `gh auth login` or user-side push); every push runs the
  Windows workflow: `cargo check --locked --tests` (feature combos) → `cargo test --locked` →
  `cargo clippy -D warnings` → `cargo build --release --locked` → package ZIP+DLLs → PowerShell
  smoke (`--version`, `--help`, `print`, `extract`) → upload artifact.
* Phase 4 adds the headless VHS runner job.
* Windows runner image (Server 2025) supplies MSYS2 (UCRT64) + Rust stable; build recipe per §3.1.

**Track 2 — Local Windows machine = real-world terminal validation + local builds**
Found via the OpenCode session *“WD Passport external drive not showing up”* (`ses_d9322d133ffesGamkCMkM6cEyp`,
Dec 2026) and verified live on 2026-12-28:

| | |
|---|---|
| Host | `MUNSHIJI` (WORKGROUP), Wi-Fi `192.168.1.5` (DHCP — re-check with `hostname`/`ipconfig` if unreachable) |
| Access | `ssh -o BatchMode=yes -i ~/.ssh/id_ed25519 aman@192.168.1.5` (key auth already installed; user `munshiji\aman`, local **Administrator**; host key in `known_hosts`) |
| OS | Windows 11 Home Single Language 25H2, build **26200.9457**, x64; interactive desktop session 1 running (`explorer.exe`, **Windows Terminal** open) |
| Hardware | AMD Ryzen 3 3250U (2C/4T), 21.9 GB RAM, C: 94 GB free, D: 119 GB free |
| Terminals | **Windows Terminal 1.25.3131.0** (Store/MSIX), **WezTerm 20240203-110809-5046fc22** (`C:\Program Files\WezTerm`, old stable → iTerm2 path, kitty APC blocked by its bundled ConPTY); VS Code, Neovim, Git 2.46 |
| Build tools | Rust **1.96.0**, default toolchain **`stable-x86_64-pc-windows-gnu`** (+ msvc toolchain installed); **WinLibs UCRT POSIX MinGW-w64 GCC 15.2.0** on PATH (`gcc`, `make`, `cmake`, `x86_64-w64-mingw32-gcc`); MSYS2 at `C:\msys64` with `mingw64\bin\clang.exe` + `libclang.dll` (`ucrt64\bin` present but empty of compilers); VS 2022 BuildTools installed **without** VC++ tools (`vswhere -requires VC.Tools` empty) → GNU toolchain is the practical native build path here too; Node, bun; **no Go, no 7z, no usable Python** (WindowsApps stubs) |
| Network | GitHub reachable; SSH from this Mac works |

**Verified real-world loop (already tested today):**
1. `scp` helper scripts to `C:\Users\Aman\Temp\` and run PowerShell over SSH
   (`powershell -NoProfile -EncodedCommand <base64 UTF-16LE>` avoids cmd quoting issues; a local helper
   `winps.sh` does the encoding).
2. To act on the **interactive desktop** (where Windows Terminal / WezTerm live), register a
   Scheduled Task with `New-ScheduledTaskPrincipal -UserId aman -LogonType Interactive -RunLevel Highest`
   and `Start-ScheduledTask` — verified: the task runs in session 1.
3. Capture pixels in that task with `System.Drawing` `CopyFromScreen` (verified: got a 1536×864 PNG of
   the desktop showing Windows Terminal + PowerShell) or per-window `PrintWindow`; `scp` the PNG back
   to this Mac and inspect it directly. Input can be injected in the same session (SendInput/SendKeys,
   or `wezterm.exe cli send-text --no-paste` for raw bytes/sequences to a spawned WezTerm pane).
4. For builds on the box: copy/clone the repo, `cargo build` with the existing GNU toolchain
   (`LIBCLANG_PATH` → `C:\msys64\mingw64\bin`); CI remains authoritative for clean builds.

**Real-world test protocol per phase:** scripted steps run in session 1 → launch `bookokrat.exe` in
Windows Terminal 1.25 (expect Sixel for PDF/EPUB images) and in WezTerm (expect iTerm2 path), drive
keys/mouse/resize, capture screenshots after each scenario, pull them to the Mac, review visually, and
archive under `evidence/phaseN/` in this repo. Each `R`-marked item in `FEATURE_PARITY.md` must have a
screenshot artifact.

**This macOS machine (dev host):** currently **no Rust toolchain, no Go**; `wine64` 7.7 exists (old, CLI
smoke only). Plan: install `rustup` + stable (host tests on macOS before pushing), optionally
`brew install mingw-w64` for quick cross-compile checks; Go needed only for the Phase 4 VHS runner
(CI can build it; local install for iteration). No local Windows VM needed anymore.

### 4.5 Test/golden discipline

Unchanged from CLAUDE.md: never update existing goldens without explicit approval; Windows
goldens are new files in a new terminal namespace and are reviewed/blessed by you.

---

## 5. Phased roadmap

Estimates assume one focused developer; CI round-trips included.

### Phase 0 — Spikes & environment (≈2–3 days)
* S0.1 Local macOS Rust toolchain; GitHub Actions workflow on `jhumru/bookokrat` fork (Windows job
  skeleton) so every push gets a `windows-latest` build.
* S0.2 Windows build spike using PR #210 recipe (EPUB-only, then PDF/DJVU) **on CI** and on
  `MUNSHIJI` (existing `stable-x86_64-pc-windows-gnu` + WinLibs GCC + MSYS2 `mingw64` libclang);
  confirm `cargo test` runs at all on windows-latest; record failures.
* S0.3 Real-world runtime spike on `MUNSHIJI`: build a first `bookokrat.exe`, drive it in Windows
  Terminal 1.25 and WezTerm via the desktop-task + screenshot loop (§4.4); verify TUI, keys, resize,
  mouse, clipboard, log picker/probe behaviour (`bookokrat.log`), and see sixel vs iTerm2 PDF
  rendering with our own eyes; determine cell-pixel-size behaviour.
* S0.4 VHS runner spike: ConPTY + CVT demo rendering sixel/kitty + text to PNG on Windows CI.
* **Deliverable:** go/no-go notes, evidence screenshots/logs from `MUNSHIJI`, final effort estimate.

### Phase 1 — Build + core TUI + EPUB parity (≈4–6 days)
* Windows build integrated (Cargo/cfg gates for Unix-only code, MSYS2 GNU recipe, package script).
* Input on Windows via crossterm; piped input & `CONIN$` reattach; shell abstraction
  (`lookup_command`); external open via `open` crate; suspend message; temp paths.
* `.gitattributes`, `tests/` portability fixes, unit test helper cleanups; green `cargo test`
  on windows-latest (default features + `--no-default-features`); clippy clean.
* Windows CI workflow + Windows in `release.yml`; README Windows build section.
* **Exit:** `cargo test` green on Windows; `bookokrat.exe` opens EPUBs (text) in Windows Terminal
  and WezTerm; basic navigation works; release artifact builds.

### Phase 2 — Terminal detection, images, PDF/DJVU parity (≈6–10 days)
* Centralized picker/capability probe for Windows; `TerminalKind::WindowsTerminal` etc.; sixel
  detection via DA1; WezTerm iTerm2 path validated; cell-pixel-size solution.
* PDF/DJVU on Windows end-to-end: render, zoom, pan, normal mode, selection, links, comments,
  passwords, TOC, search, `--watch`; epub images (sixel / iTerm2); kitty chunked path for WezTerm
  nightly (gated); optional Windows SHM stretch.
* Fix Windows FS/handle issues (reload/watch/temp files), font metrics alignment.
* **Exit:** PDF & DJVU books usable in Windows Terminal (sixel) and WezTerm (iTerm2); EPUB images
  render; all SVG tests still pass; manual checklist signed on real Windows.

### Phase 3 — Integrations & edge parity (≈4–6 days)
* SyncTeX: named-pipe transport + forward CLI + inverse via `cmd /C` + Windows docs/examples +
  round-trip tests; piped-doc eviction check; config migration tests; Calibre/drive-root/UNC
  path tests; long-path handling; `print`/`extract` checks; feature matrix clippy/tests green.
* (Optional) Windows console input demux / trusted-terminal gating / Windows SHM if the payoff
  is validated in Phase 2.
* **Exit:** every P0 item in `FEATURE_PARITY.md` ticked with evidence (or documented exception); full
  `cargo test` on Windows.

### Phase 4 — Windows VHS harness + goldens (≈4–6 days)
* Go runner (`vhs_tests/`), tape command coverage, ConPTY graphics strategy validated, HTML
  report + image diff, new terminal namespace in tapes, CI job, initial Windows goldens captured
  for blessing into the golden repo; run a representative + then all tapes.
* **Exit:** `vhs_tests` tapes pass on Windows against blessed Windows goldens in CI (or documented
  subset if ConPTY graphics limit is hit, with manual real-terminal verification compensating).

### Phase 5 — Docs, polish, release (≈2–3 days)
* `README.md`, `readme.txt`, in-app help/settings text (terminal recommendations, SyncTeX example,
  data storage table, known limitations), changelog; `make` equivalents; final pre-release pass.

**Total:** ≈22–34 working days. Phases 1–3 are sequential; Phase 4 can start in parallel once S0.4
passes.

---

## 6. Risks & mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| MuPDF build on Windows (GNU make + clang/bindgen) fragile in CI | High | Reuse PR #210 recipe & workflow; pin MSYS2 packages; cache; keep MSVC out of the critical path |
| System ConPTY strips sixel/kitty in headless harness | Medium | Spike first (S0.4); bundle conpty.dll/OpenConsole.exe 1.22+/1.24 like WezTerm; fallback to text VHS in CI + real-terminal manual checks |
| Windows Terminal sixel feature disabled/old version; WezTerm stable strips kitty APC | Medium | DA1 probe decides; WezTerm → iTerm2 path (`WEZTERM_EXECUTABLE`); docs tell users to update |
| Cell pixel size unknown under ConPTY → misaligned selection/comments/PDF tiles | Medium | `CSI 16 t` / `GetCurrentConsoleFontEx` probe + visual spike; optional manual override setting if terminal exposes nothing |
| No raw input demux → no kitty SHM/probes on Windows; PDF kitty uploads fire-and-forget | Medium | Chunked fallback path exists (PR #210); WezTerm nightly gated; optional phase-3 console input reader |
| `crossterm` / `CONIN$` interactions when stdin/stdout redirected (pipes, piped docs) | Medium | Early `SetStdHandle` reattach; spike with `bookokrat - < file` and `bookokrat file > log` |
| Windows file locking breaks reload/rename/temp cleanup | Medium | Avoid holding handles; close before replace; retry/rename-on-close; test on real Windows |
| Huge test suite has hidden Unix assumptions | Medium | Follow CI failures; platform-neutral helpers; additive Windows-specific tests only |
| `MUNSHIJI` is a single consumer laptop (2C/4T, Wi-Fi DHCP) | Low–Medium | CI builds; incremental local builds; desktop tasks give real screenshots; IP can be re-discovered (`hostname`, router) |
| VHS tape edits (per-terminal coordinates) seen as changing tests | Low | Additive only, review in PR, goldens blessed by you |
| Scope creep (upstream PR #210 diverges; upstream adds features) | Low | Port onto fork `main`; rebase; keep platform layer isolated |

---

## 7. Decisions I need from you

1. **Parity scope.** Is the checklist in [`FEATURE_PARITY.md`](./FEATURE_PARITY.md) the right bar? Anything
   P0 you want dropped to P1/P2, or anything missing you want added before I start?
2. **Where to implement.** Recommended: turn this empty `bookokrat-windows-port/` directory into a
   git clone/worktree of `jhumru/bookokrat` and work on a fresh branch `feat/windows-port` from
   current `main` (old `feat/add-windows-build*` branches and upstream PR #210 used as references
   only). OK?
3. **Toolchain.** Recommended: `x86_64-pc-windows-gnu` (GNU) everywhere — CI uses MSYS2 UCRT64 per
   PR #210; `MUNSHIJI` already defaults to `stable-x86_64-pc-windows-gnu` with WinLibs UCRT GCC +
   MSYS2 `mingw64` clang/libclang. MSVC is not viable today (no VC++ tools on the box, MuPDF's
   msbuild path broken). Acceptable?
4. **Windows VHS harness.** Recommended: headless ConPTY+CVT Go runner reusing the `.tape` corpus +
   separate Windows goldens, run in CI; real-terminal checks on `MUNSHIJI` cover the actual
   Windows Terminal/WezTerm rendering. Acceptable? Any constraint on adding Go as a contributor
   tool for `vhs_tests` (the app stays pure Rust)?
5. **Push / CI access.** I'll need the branch pushed to `jhumru/bookokrat` to trigger GitHub Actions.
   Run `gh auth login` on this Mac (or tell me how you'd like pushes handled) so I can push and read
   CI logs. Is it OK for me to SSH to `MUNSHIJI` (`aman@192.168.1.5`) and run builds / desktop
   test tasks there as described in §4.4?
6. **Accepted OS exceptions for "parity":** Ctrl+Z suspend unavailable on Windows (shows a
   message); tmux/kitty-remote-control features N/A natively; Kitty SHM/probes best-effort
   (chunked fallback on Windows; Windows Terminal uses Sixel; WezTerm stable uses iTerm2).
   Any of these not acceptable?
7. **Tapes & goldens:** OK to add additive `@win…` coordinate lines to some tapes and create
   Windows-only golden screenshots (blessed by you, in the separate goldens location)? Existing
   macOS/Linux goldens and tests stay untouched.

*(If you answer "go with your recommendations", defaults are: FEATURE_PARITY.md as written, fresh
branch in this directory, GNU toolchain, headless Go VHS runner + Windows goldens, CI builds +
`MUNSHIJI` real-world tests, OS exceptions accepted, additive tape/golden changes allowed.)*

---

## Appendix A — File-by-file change inventory (expected)

**Build/config:** `Cargo.toml` (windows crate features, optional feature split, pprof check),
`.github/workflows/windows.yml` (new), `.github/workflows/release.yml` (Windows job),
`.gitattributes` (new), `Makefile` (Windows-friendly targets/help), `tools/package_windows.sh`
(new, from PR #210), `README.md`, `readme.txt`.

**Platform layer (new):** `src/platform/{mod.rs, shell.rs, paths.rs, ipc.rs}` (names TBD) with
pure, unit-tested helpers.

**Unix-only code gating / Windows impl:**
`src/pdf/kittyv2/mod.rs`, `pdf/kittyv2/image.rs`, `pdf/kittyv2/kgfx/{region,pool,lease,tracker}.rs`,
`pdf/kittyv2/terminal_canvas/probe.rs`, `inputs/terminal_input.rs`, `pdf/synctex.rs`,
`piped_input.rs`, `main.rs` (synctex-forward handle, reattach, terminal init), `main_app.rs`
(shell sites, suspend, temp test file, picker call), `clipboard.rs` (test gating),
`system_command.rs` (open URL/file), `terminal.rs` (Windows kinds/protocol policy), picker usage
in `widget/text_reader/mod.rs`, `vendored/ratatui_image/picker.rs` (Windows-safe probe/cell size
if needed), `src/library.rs`/`book_manager.rs`/`config_migration/mod.rs` (path tests/fixes).

**Tests:** `tests/svg_snapshots.rs`, `tests/keybinding_actions*.rs`, `tests/test_ctrl_o.rs`,
`src/test_utils/mod.rs`, `src/settings.rs`, `src/book_manager.rs`, `src/config_migration/*`,
`src/pdf/synctex.rs` tests (portable helpers, Windows pipe test, path assertions).

**VHS:** `vhs_tests/runner/` (new Go runner: tape parser, ConPTY driver, CVT rendering,
screenshot, compare, report), `vhs_tests/run.ps1`/`run.cmd` wrapper (new), additive `@win…` lines
in a subset of `tapes/*.tape`, `vhs_tests/README`/`PLAN.md` update.

## Appendix B — Key references

* Upstream issue #187 "v0.3.12 fails to compile on Windows"; PR #178 "Fix native Windows build by
  gating Unix-only PDF IPC/SHM paths" (closed); PR #210 "Windows support" (open, MinGW build).
* Fork branches `feat/add-windows-build`, `feat/add-windows-build-with-pdf` (this repo).
* mupdf-sys 0.6.0 `build.rs` / `msbuild.rs` / `make.rs` (MSBuild path for MSVC, Make path otherwise).
* WezTerm Windows: ConPTY 1.22+ needed for kitty APC passthrough (wezterm#1673 discussion);
  WezTerm supports kitty graphics SHM on Windows (PR #1810); Windows Terminal sixel since 1.22
  (stable 1.24 current); Windows Terminal does not support kitty graphics.
* VHS v2.0.0 (Dec 2026) + CVT (Go VT emulator with kitty graphics + sixel) + xpty/ConPTY.

---

## 8. Implementation status (living log)

**Branch:** `feat/windows-port` (this repo) · **Last updated:** 2026-12-28
**CI status:** `Windows (GNU) build & tests` green on run
[52274509211](https://github.com/jhumru/bookokrat/actions/runs/52274509211) (commit `bd19883`):
3 feature-config checks, **full `cargo test --locked`**, `tools/` Python smoke step, release build,
package + smoke test, artifact upload. macOS host full `cargo test --locked` also green.

### Done and verified

* **Build (Phase 0/1):** PR #210 commits cherry-picked (EPUB-only + PJ/DJVU feature builds, DjVu
  feature split, POSIX SHM/poll gating with chunked fallback, crossterm input on Windows). MSYS2
  UCRT64 workflow `.github/workflows/windows-mingw.yml` (cached with `Swatinem/rust-cache`);
  Windows job added to `release.yml` (ZIP + sha256); `tools/package_windows.sh`.
* **Platform helpers:** `src/platform.rs` — Windows shell = PowerShell (`-EncodedCommand`, literal
  single-quote escaping) used by `lookup_command`, SyncTeX editor launch and the SyncTeX test file
  (now in `env::temp_dir()`); `open` crate with `shellexecute-on-windows` for files/URLs.
* **Piped input:** `materialize` enabled on Windows; `CONIN$`/`CONOUT$` + `SetStdHandle` reattach.
* **Terminal probe & picker:** `src/win_console.rs` writes DA1 / CSI 16 t / CSI 14 t / DSR to
  `CONOUT$` and reassembles replies from `CONIN$` synthetic key records (preserving real input,
  consuming WezTerm's key-up twins, temporarily enabling VT output mode, restoring it). Verified
  against **Windows Terminal 1.25** (`?61;4;…;c` sixel, cell 10×20, window 1200×600) and
  **WezTerm 20240203** (`?61;6;…;c`, cell 8×16). `terminal::query_picker()` replaces all direct
  `Picker::from_query_stdio()` call sites on Windows; `TerminalKind::WindowsTerminal` added.
* **PDF on Sixel:** PDF annotations now enabled for Sixel (overlays are baked into tiles like
  iTerm2) — verified with visual selection, comment input and saved comment in Windows Terminal.
* **Windows key events:** `key_event_to_input` strips SHIFT for all `Char` events (Shift+'?'
  produced by Windows consoles now triggers `?` help).
* **SyncTeX:** named-pipe transport (`\\.\pipe\bookokrat-stx-<stem>-<hash>`), wake-on-drop,
  HRESULT→Win32 error mapping, ready handshake, Windows round-trip test. Real-world: forward search
  from CLI jumped the running Windows Terminal instance to page 3 and showed the HUD.
* **Windows path identity fixes (real bugs found by tests/real runs):** folder-library listed paths
  use the plain spelling (no `\\?\`), bookmark `absolute_path` stored plain and `listed_path`
  canonicalises it, TOC hrefs normalise `\` → `/` (epub crate joins NCX paths with `PathBuf` on
  Windows, which had broken active-chapter marking and TOC jumps).
* **Test portability:** `.gitattributes` (LF everywhere), `/dev/null` bookmark dummies → `None`
  (ephemeral), clipboard test via PowerShell, lookup popup snapshot enabled on Windows,
  cross-platform path assertions.
* **Real-world evidence:** `evidence/phase0/` and `evidence/phase2/` + `evidence/README.md`
  (Windows Terminal 1.25, WezTerm stable 20240203 and nightly 20261223; 1920×1080 screenshots,
  captured via SSH → scheduled task → SendKeys → CopyFromScreen).
* **Phase 2 — terminal capabilities, images, PDF (done):**
  * Windows Terminal now counts as true-color (`WT_SESSION` implies 24-bit SGR; WT sets neither
    `COLORTERM` nor `TERM`) — log shows `truecolor=true`.
  * WezTerm version gate on Windows: builds before `2025-02-08` bundled a pre-1.22 ConPTY that
    drops inline images. Old builds now degrade gracefully: EPUB illustrations via half-block
    mosaic, PDF/DJVU hidden + warning toast `WezTerm builds on Windows before 2025-02 …` (text in
    `bookokrat.log`). Nightly `20261223-231546` (ConPTY 1.22.2502.04002) passes the gate and
    renders PDF pages through iTerm2 inline images; `Iterm2` protocol and `truecolor=true`.
  * EPUB SVG illustrations render via Sixel in WT; `--no-images` shows the
    `[image: …]` placeholder (EPUB) and exits with an explanatory CLI error (PDF/DJVU).
  * PDF in WT (Sixel): dual-page, `space g` goto page, themed rendering (`I`), invert (`i`),
    zoom (`=`), enhance (`e`), encrypted PDF password prompt + unlock + rendered page,
    `--watch` reload on NTFS (A→B→C), annotations/comments/selection (phase 0).
  * Clipboard `space c` copies the chapter (verified via `Get-Clipboard`: 12 814 chars).
  * Settings popup + default config template are Windows-aware (PowerShell lookup examples,
    named-pipe Neovim SyncTeX syntax, `%TEMP%` test file); unix text unchanged.
  * CI runs `tools/` fixture scripts under Windows Python (`reportlab` installed) — green.
  * `readme.txt`/`README.md` document PowerShell shell, named pipe SyncTeX, Sixel/WezTerm matrix.
* **Phase 4 spike (S0.4, passing):** headless Go spike (`vhs_tests/win/`) spawns `bookokrat.exe` in
  a real pseudo console via `xpty`/ConPTY, feeds output to CVT (`charm.land/cvt v1.1.0`) and reads
  the screen. Finding: the in-box ConPTY (conhost 10.0.26100.1) strips Sixel/Kitty sequences
  (0 DCS reached the harness even with `BOOKOKRAT_PROTOCOL=sixel`); loading WezTerm's bundled
  `conpty.dll` + `OpenConsole.exe` (1.22.2502.04002) next to the harness fixes it — bookokrat's
  probe detects Sixel and 54 strips arrive as 54 `ImagePlacement`s in CVT. `internal/conpty` loads
  `conpty.dll` from `$VHS_CONPTY_DLL` or beside the executable, falling back to kernel32 ConPTY.
* **Phase 4 — Windows VHS runner (implemented, `vhs_tests/win/`):**
  * `cmd/vhs-win` + `internal/harness`: full `.tape` DSL (keys/type/rapid/repeat/ctrl/esc/
    return/tab/shift_tab, shell via Git Bash, mouse cells & px incl. drag/double/triple/wheel,
    resize, wait, desc/screenshot, pdf/file/nofile/appenv/terminal/window, `@win` conditional
    lines); headless ConPTY session (bundled `conpty.dll` 1.22 from WezTerm); CVT screen capture;
    PNG renderer (Consolas 18px, geometric box-drawing/block glyphs, Sixel/Kitty images above
    the text layer, cursor); RMSE compare (default threshold 0.02) + diff images; HTML report;
    `--update`, `--list`, `--raw`, `--env`, `--input-grace`.
  * Settling heuristics replace macOS window sleeps: waits for first content, quiet output,
    and no visible `[ LOADING ]` badge (cells covered by Sixel don't count); waits for a
    reaction to unacknowledged input / successful shell activity (slow PDF decrypt/load).
  * Geometry 160×45 cells at 10×20 px (cell size reported to the app via CVT's CSI 16 t reply,
    so Sixel strips are 1:1 with cells). 15 of the 22 tapes run on Windows and pass end-to-end on
    `MUNSHIJI` (12 with screenshots + 3 demos with 0 shots; 5 kitty/wezterm-restricted tapes and
    2 docsite fixtures not in the repo are skipped).
  * Additive `@win …` lines added to `pdf_links.tape`, `pdf_mouse_gestures.tape` (pixel coords
    for the 160×45 geometry) and `pdf_synctex.tape` (`synctex_forward.ps1` over the named pipe).
  * **bookokrat bug found & fixed:** on Sixel, jumping (SyncTeX forward) to a page that had
    already been pre-encoded as a neighbour with the predicted top-of-page viewport left the UI
    stuck on the previous page: the converter skipped re-sending (`sent_for_viewport` /
    `last_viewport_by_page` matched) while the UI suppressed redraws waiting for a frame.
    `NavigateTo` now clears those records for the target page on non-Kitty protocols, so
    navigation always yields a fresh frame.
  * Windows goldens: 123 PNGs (12 tapes) blessed on `windows-latest` via workflow_dispatch
    `bless_vhs=true` (initial run
    [52288571176](https://github.com/jhumru/bookokrat/actions/runs/52288571176); re-blessed with
    the render-state settle markers in run
    [52299224350](https://github.com/jhumru/bookokrat/actions/runs/52299224350)) and committed
    under `vhs_tests/golden/win/` (`.gitignore` exception; macOS goldens stay in their separate
    snapshots repo). Windows CI job builds the runner with Go, fetches the WezTerm ConPTY bundle,
    runs the tapes (auto when goldens exist, or with `--update` + artifact upload for
    `bless_vhs=true`) and uploads the report.
  * Cross-machine check: a clean full run of the same runner on `MUNSHIJI` against the
    CI-blessed goldens passes all 12 screenshot tapes (15/15 runnable tapes; 7 skips as
    designed), including `pdf_render_stress` 20/20. The slower box exposed two non-Kitty timing
    bugs, both fixed in the app: scroll/pan keys pressed while a zoom re-render was in flight
    were clamped against stale page geometry (dropping pan / under-scrolling), and the
    render-state waiting markers missed page jumps/scale changes so the runner could settle on
    a loading frame. Navigation offsets are now clamped once fresh current-scale geometry
    arrives, and waiting markers cover render/viewport changes. CI run
    [52312826257](https://github.com/jhumru/bookokrat/actions/runs/52312826257) is green against
    the unchanged goldens.

### Open findings / next

* **WezTerm stable 20240203 on Windows** cannot display inline images (bundled pre-1.22 ConPTY);
  handled by the version gate above (EPUB half-blocks, PDF blocked with notice). Terminal matrix:
  Windows Terminal 1.22+ (Sixel) is the Windows graphics default; WezTerm nightly/newer = iTerm2;
  legacy conhost = text/EPUB half-blocks.
* Remaining verification: real-terminal mouse-driven flows (TOC clicks, drag selection) on
  Windows Terminal, lookup/SyncTeX editor launch in real PowerShell, DJVU real-terminal render,
  rest of `FEATURE_PARITY.md` R rows.
