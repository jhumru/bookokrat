# Real-world verification evidence

Screenshots captured from the interactive desktop session (1920×1080) of the Windows 11 test box
`MUNSHIJI` (Ryzen 3 3250U, Windows 11 Home 25H2 build 26200, **Windows Terminal 1.25.3131.0**,
WezTerm 20240203-110809-5046fc22). The binary under test is the `windows-latest` CI artifact
(commit `0c7956e`, GitHub Actions run
[52262176527](https://github.com/jhumru/bookokrat/actions/runs/52262176527), `cargo test --locked`
green). The desktop was driven over SSH via a scheduled task in session 1 (SendKeys / screen capture,
see `PLAN.md` §4.4).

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
| `wezterm_help_popup_text.png` | WezTerm, EPUB, `?` | Text UI + help popup + TOC highlight work. **Inline images are blank in WezTerm 20240203 on Windows** (its bundled pre-1.22 ConPTY drops them — same for iTerm2 and Sixel); text/keys fine |

Also verified over SSH without screenshots: `--version`, `--help`, `print --info/--toc`, `extract -o`,
piped input via `type file | bookokrat print --info -` (creates
`%LOCALAPPDATA%\bookokrat\stdin\stdin-<hash>.epub`).
