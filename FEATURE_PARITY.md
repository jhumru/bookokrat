# Bookokrat Windows Port — Feature Parity Checklist

Definition: a feature is at **parity** when it behaves the same on native Windows (x86_64, Windows 10 1809+ /
Windows 11) as on macOS/Linux, including keyboard, mouse, and terminal-graphics behaviour, and is covered by
at least one of: an automated test that runs on Windows (`cargo test`), the Windows VHS runner, or a scripted
real-terminal check on the local Windows box with screenshot evidence.

Priorities: **P0** = must hit for parity · **P1** = should hit / best-effort where the OS limits us ·
**P2** = stretch / optional.

Verification codes: `T` = `cargo test` on windows-latest (unit / SVG snapshot / integration) · `C` = CLI smoke in
CI · `V` = Windows VHS headless runner + Windows goldens · `R` = real-terminal run on `MUNSHIJI` (Windows
Terminal 1.25 / WezTerm stable) with screenshot · `M` = manual check.

**Status 2026-12-28** (details in `PLAN.md` §8 and `evidence/README.md`; CI run
[52312826257](https://github.com/jhumru/bookokrat/actions/runs/52312826257) green):

* `T`/`C` covered across the suite: full `cargo test --locked` on `windows-latest` (695+ lib tests, keybinding
  tests, SVG snapshots, doc tests) plus release build, package/smoke and `tools/` scripts smoke.
* `V` (Windows VHS runner, `vhs_tests/win/`): headless ConPTY (bundled WezTerm `conpty.dll` 1.22) + CVT
  emulator + PNG renderer, full tape DSL + additive `@win` lines; 12 screenshot tapes (123 goldens, blessed on
  `windows-latest` in run 52288571176 and re-blessed with render-state settle markers in run 52299224350) cover
  PDF rendering/navigation/comments/marks/links/mouse/scroll/password/reload/SyncTeX, normal-mode and EPUB demo
  flows. Kitty/WezTerm-only tapes are skipped by design. A clean cross-machine run on `MUNSHIJI` matches all 12
  screenshot tapes (15/15 runnable tapes) against those CI-blessed goldens, including `pdf_render_stress` 20/20.
* `R` verified on real terminals so far: EPUB reading/zen/help/search/active TOC, EPUB SVG images via Sixel and
  `--no-images` placeholder, piped stdin, PDF Sixel rendering, visual selection + comment save, normal mode,
  dual page, goto page, themed/invert/zoom/enhance, encrypted PDF prompt/unlock, `--watch` reload on NTFS,
  SyncTeX forward search over the named pipe (incl. repeat jumps after the NavigateTo re-render fix),
  clipboard copy (`Space+c`), settings popup Integrations tab, WezTerm stable graceful degradation (half-block
  EPUB images, PDF blocked notice) and WezTerm nightly iTerm2 PDF rendering.
* Not yet verified / remaining: mouse-driven flows on the real Windows Terminal desktop (drag/click covered
  headlessly via `@win` pixel coords in VHS), `lookup_command` and SyncTeX editor launching in real PowerShell
  (unit/snapshot covered), DJVU real-terminal render, remaining `R`-marked rows above.

---

## 1. Functional parity

### 1.1 Document formats & reading

| ID | Capability (as shipped today) | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-01 | **EPUB 2/3 reading** via HTML5ever → Markdown AST → terminal renderer: chapters, headings h1–h6, paragraphs, lists, definition lists, blockquotes, code blocks + language-detected syntax highlighting, tables (incl. complex/nested/line breaks), inline styles (bold/italic/underline/strike, sub/sup), links & internal anchors, horizontal rules, images (below), MathML → ASCII/Unicode rendering + LaTeX fallback | Identical rendered output to macOS for the whole snapshot corpus; UTF-8 and wide/CJK/emoji widths correct on Windows consoles | T (SVG snapshots), R | P0 |
| F-02 | **HTML books** (`.html`/`.htm`) opened like EPUB | Opens and renders same as Linux/macOS | T, R | P0 |
| F-03 | **EPUB images**: extracted to cache, async background loading, dynamic sizing (adaptive height), placeholders, inline rendering, full-screen image popup, SVG (resvg) | Images render with the terminal's protocol (Sixel on Windows Terminal, iTerm2 on WezTerm, halfblocks fallback); popup + keyboard/click dismiss work | V, R | P0 |
| F-04 | **EPUB dual-column (spread) layout** with page grid, comments, zen interaction | Same layout snapshots; works with any width | T, R | P0 |
| F-05 | **PDF reading** (MuPDF): page & continuous-scroll render modes; zoom in/out/reset/fit-width/fit-height/enhance; pan; dual page; invert images; themed vs original rendering; enhance; link highlighting; printed-page ↔ PDF-page mapping; `--page` / `Space+g` / `[n]gg`; TOC; password prompt (retry on wrong password); reload on watch | All PDF features above work through at least the Sixel path (Windows Terminal) and iTerm2 path (WezTerm) with usable performance; page text selection/links/comments pixel-accurate | V, R, T | P0 |
| F-06 | **PDF watch / auto-reload** (`--watch`, `Space+w`, `notify` file watcher, HUD/status, keep scroll position, reload on quick successive writes) | File replace/re-save in place triggers reload on NTFS; no locked-file errors | V, R, T | P0 |
| F-07 | **DJVU reading** (pure-Rust `djvu` crate): page render, outline/TOC, text/line bounds for selection, search pages, dual page, zoom | Renders like PDF across Windows Terminal/WezTerm; TOC & navigation work | V, R, T | P0 |
| F-08 | **PDF/DJVU page search & book-wide search** (text extraction, result navigation, highlighting) | Same search popup behaviour; matches found & jump works | T, R | P0 |
| F-09 | **Folder navigation & library modes**: flat dir, folders as rows (show_folders), folder = own library via `LibraryStore`, go-back row, Calibre library mode (Author/Title metadata), EPUB bundle (exploded `.epub` dir), multiple source dirs, folder trail | Works with `\` paths, drive roots (`C:\`, `D:\`), UNC paths, case-insensitive FS; no duplicate/missing rows | T, R | P0 |
| F-10 | **Piped input**: `bookokrat -`, `type x.pdf \| bookokrat -`, pipe path args; content-hash cache copy, format sniffing, identical-byte reuse, LRU/size eviction, piped library bookmarks/comments, `stdin` display name | Piped docs open, bookmarks/comments persist per hash; eviction works with NTFS timestamps | T, R, C | P0 |
| F-11 | **CLI surface**: `[FILE]`, `-d/--directory`, `--chapter`, `--page`, `--zen-mode`, `--no-images`, `-c/--continue-reading`, `--test-mode`, `--watch`, `--synctex-forward`, `--print-default-keybindings[-grouped]`, `print` (`--toc/--info/--chapter/--pages/--file -`), `extract -o`, `--version`, `--help` | Same flags, same validation errors/exit codes; `print`/`extract` produce byte-identical output to macOS/Linux for fixtures | C, T, R | P0 |
| F-12 | **Library browsing & persistence**: auto-discover EPUB/PDF/DJVU/HTML, sort orders, auto-resume last position per book, reading progress & time remaining, recent-book auto-load, reading history global across libraries, book stats popup, start-up recent book in subdirectory | Same behaviour with Windows paths; history file shared across libraries incl. UNC/drive paths | T, V, R | P0 |

### 1.2 Navigation & interaction

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-20 | **Vim navigation everywhere**: `j/k`, `Ctrl+d/u`, `Ctrl+f/b`, PgUp/PgDn, `gg/G`, counts, `{/}`, `h/l`, `Tab` focus switch, panel resize (`<`/`>`, `Space+<`/`>`), margin `+/-` | Works with Windows key events (press/release dedupe, numpad/arrow/PgUp/PgDn) | T, V, R | P0 |
| F-21 | **TOC panel**: hierarchical expand/collapse (`h/l`, `H/L`), TOC search (`/`, `n/N`), Enter jump, active chapter highlight, back to book list | Same as Linux/macOS; TOC from PDF/DJVU/EPUB parsed identically | T, V, R | P0 |
| F-22 | **Normal mode**: motions (`h/j/k/l`, `w/W/b/e`, `0/^/$`, `f/F/t/T/;`, `{/}`, `gg/G`, counts), char/line visual mode, yank + motions, `Enter` link follow, `K` annotation peek, `n` toggle | Identical state machine; no Windows-only key handling gaps (AltGr etc. in text inputs) | T, V, R | P0 |
| F-23 | **Jump list**: `Ctrl+o` / `Ctrl+i` through chapter jumps, link follows, searches, marks | Works | T, R | P0 |
| F-24 | **Marks**: local `m<a-z>` / `` `a `` / `'a`, global `m<A-Z>` in `marks_global.json`, marks popup (Current Book / Global tabs, delete `dd`, snippets, jump, click) | Same storage schemas & popup; global marks resolve across different drives/libraries | T, R | P0 |
| F-25 | **Search**: chapter `/` (fuzzy + highlight), `n/N`, book-wide `Space+F` / `Space+f` popup (type, Enter, j/k, g/G, Space, Esc), search over justified text | Works incl. Unicode input & IME-committed text in search field | T, V, R | P0 |
| F-26 | **Zen mode**, zen border toggle, sync terminal title (book name + `[SyncTeX]` / `[SyncTeX: watching]`), force redraw `Ctrl+l`, focus/visibility events | Works in Windows Terminal & WezTerm; title updates via OSC | T, V, R | P0 |
| F-27 | **Configurable keybindings**: `keybindings.toml` load/override/nop/errors popup, reload `Ctrl+R`, flat + grouped TOML, `--print-default-keybindings*` | Same parser/errors; config discovered at `%APPDATA%\bookokrat\keybindings.toml`; all actions bound & working | T, R | P0 |
| F-28 | **Settings popup** (`Space+s`, `Ctrl+s`): PDF support, render mode, scroll/page, all tabs (General/PDF/Integrations/Themes), persistence, first-launch defaults, settings migration + targeted YAML updates that preserve user comments | Opens & edits on Windows; writes to `%APPDATA%`; migration from legacy paths works | T, R | P0 |
| F-29 | **Themes**: built-in (Oceanic Next, Catppuccin Mocha, Kanagawa, Kanagawa Dragon), custom Base16 themes, theme selector popup (`Space+t`), truecolor detection + 256-color fallback | Same palettes & fallback; colors match SVG goldens | T, V, R | P0 |
| F-30 | **Help popup** (`?`): CP437 ANSI-art help, search within help, keyboard reference, settings hints | Renders identically; Windows-specific notes added where needed | T, V, R | P0 |

### 1.3 Annotations, comments & export

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-31 | **Text selection**: mouse drag, double-click word, triple-click paragraph/line, keyboard visual selection, auto-scroll past edges, selection across paragraphs/line breaks; PDF pixel selection | Selection coordinates map correctly (cell & SGR-pixel), no Windows-specific mouse coordinate offset | T, V, R | P0 |
| F-32 | **Inline comments/highlights (EPUB)**: `a` add/edit on selection (vendored textarea: typing Unicode, arrows, Home/End, Esc save, Ctrl+Enter), highlight palette, inline rendering & underlines, `dd` delete, `K`/`Space+k` peek, `Space+i` hide/show bodies, persistence in `<data>/bookokrat/libraries/<slug>/comments/` YAML, comments across paragraphs/lists/quotes/code/sections | Same YAML files/format; typing text in comment box works with Windows input (incl. AltGr = Ctrl+Alt chars); no key repeat bugs | T, V, R | P0 |
| F-33 | **PDF annotations**: pixel-targeted comments/highlights, comment rows, palette, delete, viewer, comment navigation (`Ctrl+n/p` etc.) | Works on Sixel & iTerm2 paths; geometry correct at all zooms | T, V, R | P0 |
| F-34 | **Comments viewer** (`Space+a`): chapter/global modes, search scope toggle `?`, `/` search, `Tab` focus, `h/l` chapter switch, `Enter`/click jump, `dd` delete, export all annotations to Markdown (`Space+e`) | Same UI & export files | T, R | P0 |
| F-35 | **Clipboard & copy**: `c`/`Ctrl+C` copy selection, `Space+c` copy chapter / extract PDF page text, `Space+C` copy TOC item, `Space+z` debug transcript, clipboard paste into comment notebook | `arboard` works in Windows Terminal & WezTerm; copy/paste verified both directions | T, R | P0 |
| F-36 | **Export annotations to Markdown** (file paths, grouping, escaping, images) | Output updates existing export on disk; Windows path handling | T, R | P0 |

### 1.4 Integrations

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-40 | **SyncTeX forward search**: `bookokrat --synctex-forward LINE:COL:FILE doc.pdf` reaches the running instance for that PDF and scrolls/highlights; auto-detect `.synctex` / `.synctex.gz`; works with VimTeX (`\lv`) & any editor | Windows local IPC (named pipe) round-trips; title `[SyncTeX]`; missing instance error is clear; sidecar path resolution handles relative & `C:/…` paths | T, R | P0 |
| F-41 | **SyncTeX inverse search**: `Ctrl+click`, right-click, `gd` in normal mode (also on selected text) → resolve source file/line → launch configured `synctex_editor` template with `{file}/{line}/{column}`; rebasing of missing source paths; Settings popup section + "Test editor" | Editor launches on Windows via `cmd /C` (Neovim `--server \\.\pipe\…` or `nvim +line file`); docs show Windows example | T, R | P0 |
| F-42 | **`lookup_command`** (`Space+l`): fire-and-forget and popup modes, `{}` substitution, quoting/escaping of selected text, popup scrollable output, errors surfaced | Runs through `cmd /C` with Windows-safe quoting; test with a real command on Windows; injection-safe for text with `& | < > ^ % " '` | T, R | P0 |
| F-43 | **Open external viewer** (`Space+o`): Calibre `ebook-viewer` if present, else system default handler for the file type | Uses `ShellExecuteW`/`open` crate; paths with spaces/`&`/Unicode open correctly; failure reported in HUD | T, R | P0 |
| F-44 | **Open URLs / links** (`o`/Enter on links): external links in default browser, internal anchors in-app with breadcrumb | URLs with `&`/query strings open intact; internal anchors work | T, R | P0 |
| F-45 | **File-watch toggle & HUD notifications**: toasts, error/warn/info notifications, HUD messages, title updates | Same UI timing; no flicker on Windows terminal | T, V, R | P0 |

### 1.5 Terminal & graphics protocols on Windows

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-50 | **Terminal detection & policy** on Windows: Windows Terminal (Sixel via DA1 probe), WezTerm (iTerm2 by default; Kitty if a capable build is detected), VS Code / mintty / conhost classification, `BOOKOKRAT_PROTOCOL` override, `--no-images` | Logged caps correct on `MUNSHIJI` for WT 1.25 & WezTerm 20240203; unknown terminals degrade gracefully | T, R | P0 |
| F-51 | **Sixel rendering**: EPUB images (vendored `icy_sixel`) and PDF/DJVU pages through the Sixel converter (tiles, neighbor prefetch, `sixel_margin_scroll` DECSLRM path) in Windows Terminal | PDF/DJVU pages + EPUB images visible and correctly sized in WT 1.25; scroll-mode page strips scroll without re-sending | V, R | P0 |
| F-52 | **iTerm2 inline-image rendering**: EPUB images and PDF/DJVU tiled viewport rendering (incl. tiles, pan, zoom) in WezTerm | PDF/DJVU pages + EPUB images render correctly in WezTerm stable on Windows; text overlays (selection/comments) align | V, R | P0 |
| F-53 | **Kitty graphics path** on Windows: chunked transfer (no POSIX SHM) for EPUB/PDF; probes gated; optional Windows named shared memory (`t=s`) for a Kitty-capable Windows terminal | Chunked upload works where terminal delivers APC (newer ConPTY); graceful fallback to iTerm2/Sixel when not; SHM stretch only if real terminal supports it | V, R | P1 (SHM P2) |
| F-54 | **Halfblocks / text-only fallback**: EPUB images via halfblocks where supported, text-only with `--no-images`; PDF/DJVU blocked with clear message on non-graphics terminals (legacy conhost) | No crash or garbled output in conhost; PDF message shown | T, R | P0 |
| F-55 | **Cell / pixel metrics**: term cell pixel size determined for PDF tiling, selection, comment rows & link hit-testing on Windows terminals; SGR-pixel mouse (`?1016`) used where available | Selection/links/comments land on the right glyphs in WT (sixel) & WezTerm (iTerm2) at default & resized windows | R | P0 |
| F-56 | **Mouse support**: wheel scroll (smooth/batched), click focus, border drag resize, double/triple-click, click images/popups, link click, sub-cell pixel hit-testing where supported; terminal mouse modes enabled/restored | All mouse gestures work in Windows Terminal & WezTerm, including after resize/quit/panic | V, R, T | P0 |
| F-57 | **Resize & redraw**: console resize events re-layout EPUB/PDF (tile re-render, viewport update), clear/recover (`Ctrl+l`), synchronized output (?2026) where supported | Resizing WT/WezTerm window keeps correct layout and no stale tiles/artifacts | V, R | P0 |
| F-58 | **Suspend (`Ctrl+z`)**: Unix job-control feature | On Windows shows a clear "not supported on Windows" message instead of silently doing nothing; key stays bound/customisable | T, R | P1 (exception) |
| F-59 | **Terminal title** sync (OSC 0/2), cursor hide/show, alternate screen, raw mode, keyboard flags teardown on exit/panic | Terminal left clean after normal exit, error exit, panic (panic hook), `q`, `Ctrl+C` | T, R | P0 |

### 1.6 Data, config & persistence

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-60 | **Windows data locations**: config `%APPDATA%\bookokrat\{config.yaml,keybindings.toml}`; library data `%APPDATA%\bookokrat\libraries\<slug>\{bookmarks.json,comments/}`; global marks `%APPDATA%\bookokrat\marks_global.json`; cache `%LOCALAPPDATA%\bookokrat\…\temp_images`; piped docs `%LOCALAPPDATA%\bookokrat\stdin`; log `%LOCALAPPDATA%\bookokrat\bookokrat.log`; nothing written into working dirs | First launch creates config + keybindings; all paths as documented; works when `APPDATA`/`LOCALAPPDATA` redirected | T, R | P0 |
| F-61 | **Settings YAML**: same schema, targeted in-place updates preserving comments/unknown keys, versioned migrations, custom themes, lookup/synctex keys, `lookup_display`; legacy `~/.bookokrat_settings.yaml` migration with confirm prompt | Existing config file copied from Linux/macOS parses; migration prompt works on Windows | T, R | P0 |
| F-62 | **Data migrations**: `config_migration` framework + legacy `FileMoveMigration` (bookmarks.json, `.bookokrat_comments/`, `temp_images` in working dir) + dialog-anchor migration; atomic writes & conflict detection; rollback-safe failures | Migrations work across drives/volumes on Windows, no data loss, no half-written files | T, R | P0 |
| F-63 | **Backward/forward compatibility**: new optional fields only; old app can read new files & vice versa; unknown fields tolerated; no comment-format changes | Schema round-trip tests pass; existing fixture files load identically | T | P0 |
| F-64 | **Library slug & path identity**: stable slug from abs path; `\\?\` verbatim prefix stripped; drive-case normalisation; UNC/drive-root libraries; folders nested below root map to own libraries | Unit tests for `C:\`, `c:\`, `\\?\C:\`, UNC, trailing sep, forward/back slashes | T | P0 |
| F-65 | **Global state**: reading history across libraries, recent-book autoload, piped library paths, image cache invalidation by mtime, per-book keys (path-based) | Works on Windows file timestamps; no collisions under case-insensitivity | T, R | P0 |

### 1.7 Packaging & distribution

| ID | Capability | Definition of done on Windows | Verify | Pri |
|---|---|---|---|---|
| F-70 | **Build from source**: documented one-command build with Rust GNU toolchain + MinGW (WinLibs/UCRT64) + MSYS2 clang/libclang for bindgen; full features (`pdf,djvu,svg` default) including MuPDF; EPUB-only build with `--no-default-features` | Fresh clone builds on `windows-latest` and on `MUNSHIJI` following README only | C | P0 |
| F-71 | **Release artifact**: ZIP with `bookokrat.exe` + required runtime DLLs (discovered via `objdump -p`), SHA-256, attached to GitHub Release | Extract ZIP to clean folder on `MUNSHIJI`, run `--version`, `--help`, `print`, `extract`, launch TUI without MSYS2/Rust on PATH | C, R | P0 |
| F-72 | **CI**: `windows-latest` workflow on PR/push: feature-matrix check, `cargo test`, clippy `-D warnings`, package + smoke, VHS runner (Phase 4) | Workflow green; cached; artefacts uploaded | C | P0 |
| F-73 | **Run contexts**: from cmd, PowerShell, Windows Terminal, WezTerm; `-d` from another drive; paths with spaces/Unicode; long paths; UNC share; Git Bash/mintty (best effort) | Manual checklist on `MUNSHIJI` | R | P1 |

### 1.8 Explicit OS exceptions / non-goals (native Windows)

| Item | Behaviour on Windows |
|---|---|
| `Ctrl+Z` suspend / `fg` resume | Not available; shows info message |
| tmux passthrough, tmux placeholder anchors, kitty remote-control harness | N/A (no tmux natively); Unix code untouched |
| Kitty POSIX shared-memory upload (`shm_open`) | Replaced by chunked transfer; Windows named SHM optional stretch (F-53) |
| WSL | Still runs the Linux build unchanged; not part of the Windows port |

---

## 2. Non-functional parity

### 2.1 Platform compatibility

| ID | Requirement | Target / acceptance | Verify | Pri |
|---|---|---|---|---|
| N-01 | OS support | Windows 10 1809+ x64 & Windows 11; primary real box: Windows 11 Home 25H2 (26200) on `MUNSHIJI`; CI: `windows-latest` (Server 2025) | C, R | P0 |
| N-02 | Terminal support matrix | Windows Terminal ≥ 1.22 for Sixel (1.25 tested); WezTerm stable for iTerm2 path (20240203 tested; newer/nightly optionally Kitty); legacy conhost text-only EPUB, PDF blocked with message; VS Code/mintty classified sanely | R, T | P0 |
| N-03 | Unicode & text fidelity | UTF-8 everywhere: wide CJK, emoji, combining marks, CP437 help art, box drawing, braille, Unicode paths & file names, comments in any script; no mojibake in cmd/PowerShell/Terminal | T, V, R | P0 |
| N-04 | Path handling | Spaces, non-ASCII, long paths (>260 via long-path-aware APIs), UNC, drive roots, case-insensitive collisions, relative vs absolute, forward/back slashes; `\\?\` prefix handled | T, R | P0 |
| N-05 | Locale & timezone | History timestamps & "last read" formatting locale-independent (fixed test with non-UTC TZ); no assumptions about decimal separators, code page, or console font | T | P0 |
| N-06 | Config/data schema compatibility | Same YAML/JSON files usable across OSes (commands/paths aside); no format/location changes to comments; migrations tested | T | P0 |

### 2.2 Performance & responsiveness

| ID | Requirement | Target / acceptance | Verify | Pri |
|---|---|---|---|---|
| N-10 | Startup latency | Comparable to Linux/macOS on same hardware class: TUI first frame in < 500 ms after process start with small library, background scanning for large dirs; no blocking probe hangs | R, M | P0 |
| N-11 | Interaction latency | Key-to-frame < 50 ms in EPUB & PDF normal navigation; smooth hold-to-scroll acceleration; PDF page turns bounded by protocol (Sixel encode vs iTerm2 tiles), no main-thread blocking | R, V | P0 |
| N-12 | Rendering throughput | 60 fps target for scrolling/animation where the protocol allows; background PDF render workers + LRU page cache + prefetch/neighbour encoding; image decode off the UI thread | R | P0 |
| N-13 | Large inputs | 10k-node EPUB, 1000+ page PDF, multi-thousand-book / Calibre library: no UI freeze, bounded memory, progressive rendering | T, R | P0 |
| N-14 | Memory footprint & leaks | No growth over long sessions (page through 200+ PDF pages, browse many chapters, open/close books repeatedly); kitty image cache eviction, sixel cache bounds, image cache cleanup; process exits cleanly | R, M | P0 |
| N-15 | Idle CPU | ≤ ~1% CPU while idle (no busy-poll of console input, tick loop only renders on change/damage, watcher idle) | R | P0 |
| N-16 | Thread/process lifecycle | Worker threads, watcher threads, named-pipe listeners, conversion threads all terminate on book close / mode switch / quit; no zombie child processes from open/lookup | T, R | P0 |
| N-17 | Build size & time | Release zip reasonable (< ~30 MB); CI build cached and within runner limits; clean build documented | C | P1 |

### 2.3 Reliability & robustness

| ID | Requirement | Target / acceptance | Verify | Pri |
|---|---|---|---|---|
| N-20 | Crash-free operation | No panics across the test corpus, fuzzed/edge inputs (corrupt EPUB, truncated PDF, missing file, encrypted PDF wrong/empty password, 0-byte file, huge image, non-UTF8 file names, empty library, unreadable dir); no unwrap on OS-specific paths | T, R | P0 |
| N-21 | Terminal restoration | On quit, `q`, Ctrl+C, error exit and panic: raw mode off, alt screen left, mouse capture off, cursor visible, keyboard flags popped; verified in Windows Terminal & WezTerm | T, R | P0 |
| N-22 | File locking / atomicity | No leaked handles blocking rename/replace/delete: PDF `--watch` reload, temp image cache, comment/bookmark writes, config migration; atomic replace on Windows (MoveFileEx semantics / retry); safe concurrent instances on same book | T, R | P0 |
| N-23 | Concurrency safety | Bookmarks/comments/settings shared safely across background loader + UI; no lost updates on throttled save; single-instance or multi-instance behaviour well-defined | T, R | P0 |
| N-24 | Input fidelity | Press/release dedupe; modifiers (Ctrl/Alt/Shift), AltGr chars, dead keys, IME composition, paste (bracketed paste), focus in/out, mouse tracking modes (SGR, SGR-pixels, legacy); keys never stuck after mode changes | T, V, R | P0 |
| N-25 | Graceful degradation | Missing graphics (conhost), disabled images, clipboard unavailable, no console (`CONIN$` missing), no editor/lookup binary, no internet: clear messages, no crash | T, R | P0 |
| N-26 | Diagnostics | Log file at Windows location with useful startup caps (terminal kind, protocol, probes), errors logged not swallowed; `--test-mode` writes nothing to user dirs; logs don't leak content | R, T | P1 |
| N-27 | Security | No shell injection in `lookup_command`/SyncTeX/editor templates (Windows escaping correct); world-readable data dirs acceptable (no secrets); offsets/temp files cleaned | T | P0 |

### 2.4 Engineering quality & verification

| ID | Requirement | Target / acceptance | Verify | Pri |
|---|---|---|---|---|
| N-30 | Contained platform code | All Windows-specific code behind small platform modules or `cfg(windows)` blocks; Unix/macOS/Linux code paths unchanged (same tests/snapshots pass there); no forked copies of modules | Review + T | P0 |
| N-31 | Test-suite parity | Entire `cargo test` suite runs & passes on Windows (default + `--no-default-features`); Windows-specific tests added for shell quoting, named pipe, paths, piped cache; existing goldens untouched; `.gitattributes` keeps LF | C | P0 |
| N-32 | Lint & format | `cargo fmt --check` and `cargo clippy -- -D warnings` clean for Windows + Unix feature combos | C | P0 |
| N-33 | CI reliability | Deterministic, cached, non-flaky `windows-latest` workflow; runs on PR & main; release job adds Windows ZIP+SHA | C | P0 |
| N-34 | Real-world verification loop | Reproducible SSH workflow to `MUNSHIJI`: build/copy binary, drive Windows Terminal/WezTerm via scripted desktop task, capture screenshots, archive evidence per phase; every R-marked item checked before sign-off | R | P0 |
| N-35 | Visual regression parity | Same `.tape` corpus executed on Windows VHS runner; additive `@win` coordinate lines only; Windows goldens captured on the runner and blessed by user; HTML report + image diff parity | V | P0 |
| N-36 | Documentation parity | README, `readme.txt`, in-app help, settings hints updated: Windows install/build, terminal matrix, SyncTeX named-pipe example, data paths, OS exceptions, dev/test commands | Review | P0 |
| N-37 | Upstreamability | Diff stays minimal and conceptually upstreamable (PR #210 ideas credited); no unnecessary feature-flag churn; old fork branches not merged | Review | P1 |

---

## 3. Sign-off rule

The port is "feature parity" when **every P0 item** above is ticked with its verification artifact (test name,
CI run, VHS golden, or real-terminal screenshot), **P1 items** are either ticked or explicitly waived in writing,
and the parity checklist has been reviewed on the local Windows machine (`MUNSHIJI`) in Windows Terminal and
WezTerm.
