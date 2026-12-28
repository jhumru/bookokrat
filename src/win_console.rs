//! Windows console capability probe.
//!
//! On Windows there is no terminal reply byte stream on stdin: replies to
//! escape-sequence queries arrive as synthetic `KEY_EVENT` records on the
//! console input queue (virtual key code 0). This module writes queries to
//! `CONOUT$` and reassembles the reply characters from `CONIN$`, consuming
//! only the synthetic records so real user input is preserved.

use std::io;
use std::sync::OnceLock;
use std::time::{Duration, Instant};

use windows::Win32::Foundation::{GENERIC_READ, GENERIC_WRITE, HANDLE};
use windows::Win32::Storage::FileSystem::{
    CreateFileW, FILE_FLAGS_AND_ATTRIBUTES, FILE_SHARE_READ, FILE_SHARE_WRITE, OPEN_EXISTING,
    WriteFile,
};
use windows::Win32::System::Console::{
    CONSOLE_MODE, CONSOLE_SCREEN_BUFFER_INFO, ENABLE_VIRTUAL_TERMINAL_PROCESSING, GetConsoleMode,
    GetConsoleScreenBufferInfo, GetNumberOfConsoleInputEvents, INPUT_RECORD, KEY_EVENT,
    ReadConsoleInputW, SetConsoleMode, WriteConsoleInputW,
};
use windows::core::PCWSTR;

const QUERIES: &[u8] = b"\x1b[c\x1b[16t\x1b[14t\x1b[5n";
const DSR_REPLY: &str = "\x1b[0n";
const PROBE_TIMEOUT: Duration = Duration::from_millis(500);
const DSR_SETTLE: Duration = Duration::from_millis(25);

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct ConsoleProbe {
    /// Primary Device Attributes reply advertised sixel (attribute 4).
    pub sixel: bool,
    /// Cell size in pixels `(width, height)` from `CSI 16 t`.
    pub cell_px: Option<(u16, u16)>,
    /// Text-area size in pixels `(width, height)` from `CSI 14 t`.
    pub window_px: Option<(u16, u16)>,
}

static PROBE: OnceLock<Option<ConsoleProbe>> = OnceLock::new();
static CELL_PX: OnceLock<Option<(u16, u16)>> = OnceLock::new();

/// Probe the hosting terminal once per process. Returns `None` when there is
/// no console or the terminal ignored every query.
pub fn probe() -> Option<ConsoleProbe> {
    *PROBE.get_or_init(|| probe_uncached().ok())
}

/// Cell size in pixels, probing the terminal if necessary and falling back to
/// window pixel size divided by the console window's cell dimensions.
pub fn cell_px() -> Option<(u16, u16)> {
    *CELL_PX.get_or_init(|| {
        if let Some(cell) = probe().and_then(|p| p.cell_px) {
            return Some(cell);
        }
        derive_cell_from_window()
    })
}

fn open_console(device: &str) -> io::Result<HANDLE> {
    let wide: Vec<u16> = device.encode_utf16().chain(std::iter::once(0)).collect();
    let handle = unsafe {
        CreateFileW(
            PCWSTR(wide.as_ptr()),
            (GENERIC_READ | GENERIC_WRITE).0,
            FILE_SHARE_READ | FILE_SHARE_WRITE,
            None,
            OPEN_EXISTING,
            FILE_FLAGS_AND_ATTRIBUTES(0),
            HANDLE::default(),
        )
    }
    .map_err(|e| io::Error::from_raw_os_error(e.code().0))?;
    Ok(handle)
}

fn probe_uncached() -> io::Result<ConsoleProbe> {
    let hin = open_console("CONIN$")?;
    let hout = open_console("CONOUT$")?;

    // Make sure the console interprets the query escapes instead of printing
    // them (legacy conhost before crossterm enables VT output processing).
    let mut saved_out_mode = CONSOLE_MODE::default();
    let have_out_mode = unsafe { GetConsoleMode(hout, &mut saved_out_mode) }.is_ok();
    if have_out_mode && !saved_out_mode.contains(ENABLE_VIRTUAL_TERMINAL_PROCESSING) {
        let _ =
            unsafe { SetConsoleMode(hout, saved_out_mode | ENABLE_VIRTUAL_TERMINAL_PROCESSING) };
    }

    let write_result = unsafe { WriteFile(hout, Some(QUERIES), None, None) }
        .map_err(|e| io::Error::from_raw_os_error(e.code().0));
    if let Err(e) = write_result {
        if have_out_mode {
            let _ = unsafe { SetConsoleMode(hout, saved_out_mode) };
        }
        return Err(e);
    }

    let deadline = Instant::now() + PROBE_TIMEOUT;
    let mut reply = String::new();
    let mut preserved: Vec<INPUT_RECORD> = Vec::new();
    let mut saw_dsr_at: Option<Instant> = None;

    loop {
        if let Some(at) = saw_dsr_at
            && at.elapsed() >= DSR_SETTLE
        {
            break;
        }
        if Instant::now() >= deadline {
            break;
        }
        let mut pending = 0u32;
        unsafe { GetNumberOfConsoleInputEvents(hin, &mut pending) }
            .map_err(|e| io::Error::from_raw_os_error(e.code().0))?;
        if pending == 0 {
            std::thread::sleep(Duration::from_millis(5));
            continue;
        }

        let mut record = [INPUT_RECORD::default(); 1];
        let mut read = 0u32;
        unsafe { ReadConsoleInputW(hin, &mut record, &mut read) }
            .map_err(|e| io::Error::from_raw_os_error(e.code().0))?;
        if read == 0 {
            continue;
        }
        let rec = record[0];
        if rec.EventType == KEY_EVENT as u16 {
            let key = unsafe { rec.Event.KeyEvent };
            // Terminal replies are synthesized with no virtual key or scan code.
            if key.wVirtualKeyCode == 0 && key.wVirtualScanCode == 0 {
                let ch = unsafe { key.uChar.UnicodeChar };
                // WezTerm also emits a key-up twin for every reply character.
                if key.bKeyDown.as_bool() && ch != 0 {
                    reply.push(char::from_u32(u32::from(ch)).unwrap_or('\u{fffd}'));
                    if saw_dsr_at.is_none() && reply.contains(DSR_REPLY) {
                        saw_dsr_at = Some(Instant::now());
                    }
                }
                continue;
            }
        }
        preserved.push(rec);
    }

    if have_out_mode {
        let _ = unsafe { SetConsoleMode(hout, saved_out_mode) };
    }
    if !preserved.is_empty() {
        let mut written = 0u32;
        let _ = unsafe { WriteConsoleInputW(hin, &preserved, &mut written) };
    }

    Ok(parse_replies(&reply))
}

/// Parse DA1 / CSI 16 t / CSI 14 t replies out of the reassembled reply text.
pub fn parse_replies(reply: &str) -> ConsoleProbe {
    let mut probe = ConsoleProbe::default();
    let mut rest = reply;
    while let Some(start) = rest.find("\x1b[") {
        let after = &rest[start + 2..];
        let Some(end) = after
            .char_indices()
            .find(|(_, c)| c.is_ascii_alphabetic())
            .map(|(i, _)| i)
        else {
            break;
        };
        let body = &after[..end];
        let final_byte = after.as_bytes()[end];
        rest = &after[end + 1..];
        match final_byte {
            b'c' => {
                if let Some(params) = body.strip_prefix('?') {
                    probe.sixel = params.split(';').any(|p| p == "4");
                }
            }
            b't' => {
                let mut nums = body.split(';');
                let op = nums.next().and_then(|s| s.parse::<u16>().ok());
                let height = nums.next().and_then(|s| s.parse::<u16>().ok());
                let width = nums.next().and_then(|s| s.parse::<u16>().ok());
                match (op, width, height) {
                    (Some(6), Some(w), Some(h)) if w > 0 && h > 0 => {
                        probe.cell_px = Some((w, h));
                    }
                    (Some(4), Some(w), Some(h)) if w > 0 && h > 0 => {
                        probe.window_px = Some((w, h));
                    }
                    _ => {}
                }
            }
            _ => {}
        }
    }
    probe
}

fn derive_cell_from_window() -> Option<(u16, u16)> {
    let probe = probe()?;
    let (win_w, win_h) = probe.window_px?;
    let hout = open_console("CONOUT$").ok()?;
    let mut info = CONSOLE_SCREEN_BUFFER_INFO::default();
    unsafe { GetConsoleScreenBufferInfo(hout, &mut info) }.ok()?;
    let cols = (info.srWindow.Right - info.srWindow.Left + 1) as u32;
    let rows = (info.srWindow.Bottom - info.srWindow.Top + 1) as u32;
    if cols == 0 || rows == 0 {
        return None;
    }
    let cell_w = u32::from(win_w) / cols;
    let cell_h = u32::from(win_h) / rows;
    if cell_w == 0 || cell_h == 0 {
        return None;
    }
    Some((cell_w as u16, cell_h as u16))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_windows_terminal_replies() {
        let reply =
            "\x1b[?61;4;6;7;14;21;22;23;24;28;32;42;52c\x1b[6;20;10t\x1b[4;600;1200t\x1b[0n";
        let p = parse_replies(reply);
        assert!(p.sixel);
        assert_eq!(p.cell_px, Some((10, 20)));
        assert_eq!(p.window_px, Some((1200, 600)));
    }

    #[test]
    fn parses_wezterm_replies_without_sixel_attribute() {
        let reply = "\x1b[?61;6;7;22;23;24;28;32;42c\x1b[6;16;8t\x1b[4;384;640t\x1b[0n";
        let p = parse_replies(reply);
        assert!(!p.sixel);
        assert_eq!(p.cell_px, Some((8, 16)));
        assert_eq!(p.window_px, Some((640, 384)));
    }

    #[test]
    fn ignores_unrelated_or_incomplete_sequences() {
        let p = parse_replies("\x1b[0n\x1b[31mhello\x1b[6;t");
        assert_eq!(p, ConsoleProbe::default());
    }
}
