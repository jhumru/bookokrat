# Real-world verification evidence

Screenshots captured from the interactive desktop session (1920×1080) of the Windows 11 test box
`MUNSHIJI` (Ryzen 3 3250U, Windows 11 Home 25H2 build 26200, **Windows Terminal 1.25.3131.0**,
WezTerm stable 20240203-110809-5046fc22, WezTerm nightly 20261223-231546-5bd1a6af). The binaries
under test are `windows-latest` CI artifacts (`cargo test --locked` green); the desktop was driven
over SSH via a scheduled task in session 1 (SendKeys / screen capture, see `PLAN.md` §4.4).

## Phase 0 — first real-terminal smoke (`evidence/phase0/`)

Binary: CI artifact of commit `0c7956e`, GitHub Actions run
[52262176527](https://github.com/jhumru/bookokrat/actions/runs/52262176527).

| File | Scenario | Expected / observed |
|---|---|---|
| `wt_epub_zen_mode.png` | Windows Terminal, EPUB `digital_frontier.epub`, `space z` | Sidebar hidden, full-width chapter text, progress % |
| `wt_help_popup.png` | EPUB, `?` (Shift+/ — verifies shifted-punctuation key events) | Help popup with CP437 ANSI art; TOC current chapter marked `* Chapter 2` in red |
| `wt_chapter_search.png` | EPUB, `/ tech` | Bottom search bar, `5 matches`, current hit highlighted in yellow, chapter scrolled to match |
| `wt_piped_stdin_epub.png` | `type digital_frontier.epub \| bookokrat.exe --test-mode -` then `j j`, `space z` | Piped document opened, console input reattached (`CONIN$`), keys scroll + toggle zen |
| `wt_pdf_sixel_page2.png` | Windows Terminal, PDF `vhs_test.pdf` auto-detected Sixel, `l` | Page `[2/20] Table of Contents` rendered through Sixel |
| `wt_pdf_visual_selection_sixel.png` | PDF, `n` normal mode, moves, `v` visual, movement keys | Orange selection overlay baked into the Sixel tile; `VISUAL` badge |
| `wt_pdf_comment_input_sixel.png` | then `a`, type `note1` | "Add Comment (Esc to save)" box with typed text; selection preserved |
| `wt_pdf_comment_saved_sixel.png` | then `Esc` | HUD `Saved comment`, annotation highlight stays on the page; `NORMAL` badge |
| `wt_synctex_forward_page3.png` | PDF with `.synctex.gz`; CLI `bookokrat.exe --synctex-forward 48:1:test_comprehensive.tex test_comprehensive.pdf` | Jumped to `[3/20] Document Structure! [SyncTeX]`, HUD `SyncTeX: test_comprehensive.tex:48 -> page 3`; listener on `\\.\pipe\bookokrat-stx-…` |
| `wezterm_help_popup_text.png` | WezTerm stable, EPUB, `?` | Text UI + help popup + TOC highlight work. Inline images are blank in WezTerm 20240203 on Windows (pre-1.22 bundled ConPTY drops them); text/keys fine |

Also verified over SSH without screenshots: `--version`, `--help`, `print --info/--toc`, `extract -o`,
piped input via `type file | bookokrat print --info -` (creates
`%LOCALAPPDATA%\bookokrat\stdin\stdin-<hash>.epub`).

## Phase 2 — terminal detection, images, PDF features (`evidence/phase2/`)

Binary: CI artifact of commit `f5f856f` (run
[52273782512](https://github.com/jhumru/bookokrat/actions/runs/52273782512)) for everything except
the settings popup shot, which uses `bd19883` (run
[52274509211](https://github.com/jhumru/bookokrat/actions/runs/52274509211), adds the Windows
lookup/SyncTeX hints and the CI `tools/` smoke step).

| File | Scenario | Expected / observed |
|---|---|---|
| `wt_pdf_sixel_dual_page.png` | WT, `vhs_test.pdf`, `space D` | Two Sixel pages side by side (cover + TOC) with TOC sidebar; `truecolor=true` in `bookokrat.log` for Windows Terminal now |
| `wt_pdf_goto12_checkerboard.png` | `space g` `12` Enter | Jumped to `[12/20] Chapter 4: Bitmap Images`, TOC `* Chapter 4`; checkerboard bitmap + vector text in Sixel |
| `wt_pdf_themed_zoom_checkerboard.png` | `I` (themed render) + `=` zoom-in (and `i` invert measured separately in `wt_pdf_invert.png`) | Dark themed page, zoom HUD `60%`, checkerboard re-rendered in theme colours; invert and enhance re-renders also verified |
| `wt_pdf_invert.png` | `i` invert | Inverted page colours via Sixel re-render |
| `wt_pdf_password_prompt.png` | WT, `tests/testdata/encrypted/vhs_password.pdf` (password `bookokrat`) | "Password required — vhs_password.pdf is password-protected. Password: <cursor>" prompt over the book list |
| `wt_pdf_password_unlocked_sixel.png` | typed `bookokrat` + Enter | Decrypted and rendered: `[1/4] Section 1: Opening`, "PASSWORD TEST / UNLOCKED / PAGE 1 / 4", 4-section TOC |
| `wt_pdf_watch_reload_version_b.png` | `--test-mode --watch vhs_reload.pdf`, overwrite with `vhs_reload_b.pdf` | Title `[1/2] [watching]`, page content re-rendered to "VERSION B"; c swap also reloaded |
| `wt_epub_svg_image_sixel.png` | WT, EPUB chapter 2 scrolled to the `tech_lab.svg` illustration | SVG illustration rasterised and drawn via Sixel inside the chapter; zen-mode variant also verified |
| `wt_epub_no_images_placeholder.png` | `--test-mode --no-images digital_frontier.epub` | Illustration replaced by grey `[image: University Computer Lab]` placeholder; `--no-images` PDF exits with `PDF and DjVu pages are images, so they can't be opened with --no-images` |
| `wt_settings_integrations_windows_hints.png` | `space s`, Tab ×2 (Integrations) | Windows hints: `Start-Process "https://…/dictionary/{}"`, `nvim --server \\.\pipe\nvim.pipe …`, `nvim --listen \\.\pipe\nvim.pipe` |
| `wezterm_stable_pdf_blocked_warning.png` | WezTerm stable 20240203, opening `vhs_test.pdf` | PDF/DJVU hidden from book list (`graphics=false`); help bar shows `[WARNING] WezTerm builds on Windows before 2025-02 cannot display inline i…` (5 s toast; full text in `bookokrat.log`) |
| `wezterm_stable_epub_halfblocks.png` | WezTerm stable 20240203, EPUB chapter 2 at the illustration | Degrades to half-block mosaic rendering of the SVG illustration (EPUB protocol `Halfblocks`) |
| `wezterm_nightly_pdf_iterm2.png` | WezTerm nightly 20261223, `vhs_test.pdf`, `l` | Full PDF page `[2/20] Table of Contents` via iTerm2 inline images; version gate ≥ 2025-02-08 passes (protocol `Iterm2`) |

Not captured as an image: `space c` on Windows Terminal copied the whole chapter to the Windows
clipboard (`Get-Clipboard` after exit: 12 814 chars starting `CHAPTER 2: THE ALGORITHM`); `space
s` → Integrations popup, `esc`, `j/k` etc. all worked in the same session.

## Phase 4 — Windows VHS runner (headless ConPTY + CVT)

`vhs_tests/win/` runs the `vhs_tests/tapes/` corpus headlessly: the app runs inside a pseudo
console (bundled WezTerm `conpty.dll`/`OpenConsole.exe` 1.22, because the in-box ConPTY strips
Sixel), its output feeds the CVT terminal emulator and each `screenshot` renders the emulated
cells + images (Consolas 18 px, geometric box/block glyphs) to PNG. See `vhs_tests/win/README.md`.

* 123 Windows goldens for 12 tapes live in `vhs_tests/golden/win/`; they were blessed on
  `windows-latest` with the CI-built package via a `workflow_dispatch` run with `bless_vhs=true`
  (initial [52288571176](https://github.com/jhumru/bookokrat/actions/runs/52288571176);
  re-blessed with the render-state settle markers in
  [52299224350](https://github.com/jhumru/bookokrat/actions/runs/52299224350)) and the normal
  Windows workflow now compares against them on every push (latest green run
  [52312826257](https://github.com/jhumru/bookokrat/actions/runs/52312826257)).
* Tapes that are kitty/wezterm-only or need local-only fixtures are skipped with a note (7 skips);
  the 15 runnable tapes include the three `demo_*` tapes (no screenshots) and 12 screenshot tapes.
  Additive `@win` lines supply pixel coordinates for the fixed 160×45 / 10×20 px geometry in
  `pdf_links.tape` and `pdf_mouse_gestures.tape`, and a PowerShell helper (`synctex_forward.ps1`)
  sends forward-search requests over the named pipe in `pdf_synctex.tape`.
* Cross-machine check (fixed package `7418442`): a clean full run of the same runner on `MUNSHIJI`
  against the CI-blessed goldens passes all 12 screenshot tapes (15/15 runnable tapes; RMSE within
  the 2% threshold), including `pdf_render_stress` 20/20, mouse drags/clicks, comments, marks,
  SyncTeX jumps, reload and password flows. The slower box exposed two non-Kitty timing bugs that
  were fixed in the app:
  * scroll/pan keys pressed while a zoom re-render was in flight were clamped against stale page
    geometry (pan dropped / scroll under-clamped); offsets are now clamped once fresh
    current-scale geometry arrives, so input is not lost;
  * render-state waiting markers missed page jumps (`page_before` was read after the handler had
    already changed the page) and zoom `RenderScale` actions, so the runner could settle on a
    loading frame (`farjump_zoom_race`); waiting markers now cover render/viewport changes and
    pages are tracked before the handler runs.
* Bug found by the runner and fixed in `src/pdf/converter.rs`: jumping to a page that had already
  been Sixel-pre-encoded as a neighbour left the UI stuck on the previous page (converter skipped
  re-sending the frame for the predicted viewport while the UI waited for a frame before
  redrawing). `NavigateTo` now clears the pre-encode records for the target page on non-Kitty
  protocols.
