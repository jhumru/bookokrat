//! Small OS-specific helpers kept in one place so Unix and Windows behaviour
//! stays explicit and unit-testable.

use std::process::Command;

/// Escape `text` so it stays a literal when spliced into a shell command
/// line that already quotes it (the `{}` placeholder style, where the user's
/// template supplies the surrounding quotes).
///
/// Unicode: `'` becomes `'\''` on Unix (`sh`), `''` on Windows (PowerShell
/// single-quoted strings are fully literal: `%`, `$`, `&`, `|` are not
/// interpreted inside them).
pub fn shell_escape_for_placeholder(text: &str) -> String {
    #[cfg(windows)]
    {
        text.replace('\'', "''")
    }
    #[cfg(not(windows))]
    {
        text.replace('\'', "'\\''")
    }
}

/// Quote `text` as one literal shell word/argument.
pub fn shell_quote(text: &str) -> String {
    format!("'{}'", shell_escape_for_placeholder(text))
}

/// Expand a user-configured command template with `text`.
///
/// If the template contains `{}`, the escaped text is substituted there (the
/// template is responsible for surrounding quotes, e.g. `dict '{}'`).
/// Otherwise the quoted text is appended as the final argument.
pub fn expand_command_template(template: &str, text: &str) -> String {
    if template.contains("{}") {
        template.replace("{}", &shell_escape_for_placeholder(text))
    } else {
        format!("{} {}", template, shell_quote(text))
    }
}

/// Build a `Command` that runs `command` through the platform shell:
/// `sh -c` on Unix, Windows PowerShell on Windows.
pub fn shell_command(command: &str) -> Command {
    #[cfg(windows)]
    {
        // Windows PowerShell 5.1 ships with Windows 10/11. The script is
        // passed as UTF-16LE base64 (-EncodedCommand) so no Windows command
        // line quoting/escaping can mangle it.
        let mut cmd = Command::new("powershell.exe");
        cmd.args([
            "-NoProfile",
            "-NonInteractive",
            "-EncodedCommand",
            &encode_powershell_command(command),
        ]);
        cmd
    }
    #[cfg(not(windows))]
    {
        let mut cmd = Command::new("sh");
        cmd.arg("-c").arg(command);
        cmd
    }
}

/// Encode a command for `powershell.exe -EncodedCommand` (UTF-16LE + base64).
pub fn encode_powershell_command(command: &str) -> String {
    let mut bytes = Vec::with_capacity(command.len() * 2);
    for unit in command.encode_utf16() {
        bytes.extend_from_slice(&unit.to_le_bytes());
    }
    base64_encode(&bytes)
}

fn base64_encode(input: &[u8]) -> String {
    const TABLE: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut out = String::with_capacity(input.len().div_ceil(3) * 4);
    for chunk in input.chunks(3) {
        let b0 = chunk[0] as u32;
        let b1 = *chunk.get(1).unwrap_or(&0) as u32;
        let b2 = *chunk.get(2).unwrap_or(&0) as u32;
        let n = (b0 << 16) | (b1 << 8) | b2;
        out.push(TABLE[(n >> 18) as usize & 63] as char);
        out.push(TABLE[(n >> 12) as usize & 63] as char);
        out.push(if chunk.len() > 1 {
            TABLE[(n >> 6) as usize & 63] as char
        } else {
            '='
        });
        out.push(if chunk.len() > 2 {
            TABLE[n as usize & 63] as char
        } else {
            '='
        });
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn template_with_placeholder_keeps_template_quotes() {
        let expanded = expand_command_template("dict '{}'", "hello world");
        assert_eq!(expanded, "dict 'hello world'");
    }

    #[test]
    fn template_without_placeholder_gets_quoted_argument() {
        let expanded = expand_command_template("dict", "hello world");
        assert_eq!(expanded, "dict 'hello world'");
    }

    #[test]
    fn single_quotes_in_text_are_escaped() {
        let placeholder = shell_escape_for_placeholder("don't");
        if cfg!(windows) {
            assert_eq!(placeholder, "don''t");
            assert_eq!(shell_quote("don't"), "'don''t'");
        } else {
            assert_eq!(placeholder, "don'\\''t");
            assert_eq!(shell_quote("don't"), "'don'\\''t'");
        }
    }

    #[test]
    fn base64_matches_rfc4648_vectors() {
        assert_eq!(base64_encode(b""), "");
        assert_eq!(base64_encode(b"f"), "Zg==");
        assert_eq!(base64_encode(b"fo"), "Zm8=");
        assert_eq!(base64_encode(b"foo"), "Zm9v");
        assert_eq!(base64_encode(b"foobar"), "Zm9vYmFy");
    }

    #[test]
    fn powershell_encoding_is_utf16le_base64() {
        // "echo hi" in UTF-16LE: e\0 c\0 h\0 o\0 space\0 h\0 i\0
        assert_eq!(encode_powershell_command("echo hi"), "ZQBjAGgAbwAgAGgAaQA=");
    }
}
