//! ADR-0008 escaping for strings the app shows: the `Document` mode of core's
//! `display`, on valid UTF-8 only.

use std::borrow::Cow;

/// The characters a terminal could act on, plus the invisible ones.
fn escaped(c: char) -> bool {
    matches!(c as u32,
        0x00..=0x08 | 0x0A..=0x1F | 0x7F..=0x9F | 0x2028 | 0x2029
        | 0x061C | 0x200E | 0x200F | 0x202A..=0x202E | 0x2066..=0x2069
        | 0x200B | 0xFEFF | 0xE0000..=0xE007F)
}

/// `c`'s escape, in Go's quoting forms.
fn escape(c: char) -> String {
    match c {
        '\u{7}' => "\\a".into(),
        '\u{8}' => "\\b".into(),
        '\u{c}' => "\\f".into(),
        '\n' => "\\n".into(),
        '\r' => "\\r".into(),
        '\u{b}' => "\\v".into(),
        c if (c as u32) < 0x20 || c as u32 == 0x7f => format!("\\x{:02x}", c as u32),
        c if (c as u32) < 0x10000 => format!("\\u{:04x}", c as u32),
        c => format!("\\U{:08x}", c as u32),
    }
}

/// Control and invisible characters as visible escapes. `\n`, `\t` and a `\r`
/// before `\n` stay. Borrowed when nothing changes.
pub fn shown(s: &str) -> Cow<'_, str> {
    let mut out: Option<String> = None;
    let mut chars = s.char_indices().peekable();
    while let Some((i, c)) = chars.next() {
        let kept = match c {
            '\n' => true,
            '\r' => matches!(chars.peek(), Some((_, '\n'))),
            c => !escaped(c),
        };
        if kept {
            if let Some(o) = out.as_mut() {
                o.push(c);
            }
        } else {
            out.get_or_insert_with(|| s[..i].to_string())
                .push_str(&escape(c));
        }
    }
    out.map_or(Cow::Borrowed(s), Cow::Owned)
}

#[cfg(test)]
mod tests {
    use super::*;

    const CASES: &[&str] = &[
        "Fix \u{1b}[2J login",
        "\u{7}\u{8}\u{c}\u{b}\u{0}\u{1f}\u{7f}",
        "a\tb",
        "a\nb",
        "a\r\nb",
        "a\rb",
        "a\r",
        "\r\r\n",
        "x\u{85}y\u{9b}z",
        "\u{2028}\u{2029}",
        "ab\u{202e}cd\u{2066}\u{200f}\u{61c}",
        "a\u{200b}b\u{feff}",
        "x\u{e0041}\u{e007f}",
        "C:\\x \"q\"",
        "\u{1f468}\u{200d}\u{1f469} caf\u{e9} \u{6f22}\u{a0}",
        "",
    ];

    /// ADR-0008: what the Document mode escapes and keeps.
    #[test]
    fn escapes_what_a_terminal_acts_on() {
        for (input, want) in [
            ("Fix \u{1b}[2J login", "Fix \\x1b[2J login"),
            (
                "\u{7}\u{8}\u{c}\u{b}\u{0}\u{1f}\u{7f}",
                "\\a\\b\\f\\v\\x00\\x1f\\x7f",
            ),
            ("a\tb", "a\tb"),
            ("a\nb", "a\nb"),
            ("a\r\nb", "a\r\nb"),
            ("a\rb", "a\\rb"),
            ("a\r", "a\\r"),
            ("x\u{85}y\u{9b}z", "x\\u0085y\\u009bz"),
            ("\u{2028}\u{2029}", "\\u2028\\u2029"),
            (
                "ab\u{202e}cd\u{2066}\u{200f}\u{61c}",
                "ab\\u202ecd\\u2066\\u200f\\u061c",
            ),
            ("a\u{200b}b\u{feff}", "a\\u200bb\\ufeff"),
            ("x\u{e0041}\u{e007f}", "x\\U000e0041\\U000e007f"),
            ("C:\\x \"q\"", "C:\\x \"q\""),
            (
                "\u{1f468}\u{200d}\u{1f469} caf\u{e9} \u{6f22}\u{a0}",
                "\u{1f468}\u{200d}\u{1f469} caf\u{e9} \u{6f22}\u{a0}",
            ),
            ("", ""),
        ] {
            assert_eq!(shown(input), want, "{input:?}");
        }
    }

    #[test]
    fn borrows_clean_text() {
        assert!(matches!(shown("plain\ttext\n"), Cow::Borrowed(_)));
        assert!(matches!(shown("a\u{1b}"), Cow::Owned(_)));
    }

    /// Agrees with core's `display`. Delete with the core dependency (T7).
    #[test]
    fn matches_core_display() {
        use daiku_core::text::{Display, display};
        for input in CASES {
            let core = String::from_utf8(display(input.as_bytes(), Display::Document).into_owned())
                .unwrap();
            assert_eq!(shown(input), core, "{input:?}");
        }
        // Every char, alone and before a newline.
        for cp in 0..=0x10FFFFu32 {
            let Some(c) = char::from_u32(cp) else {
                continue;
            };
            for s in [format!("a{c}b"), format!("{c}\nz")] {
                let core = String::from_utf8(display(s.as_bytes(), Display::Document).into_owned())
                    .unwrap();
                assert_eq!(shown(&s), core, "{s:?}");
            }
        }
    }
}
