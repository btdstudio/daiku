//! The envelopes the app makes itself (`Internal`, `NotOpen`), with every string
//! made safe to show (ADR-0008). Everything else comes from the sidecar.

use serde_json::{Map, Value};

/// A `Failure` of kind `Internal`, for what isn't a core error.
pub fn internal(message: &str) -> Value {
    escape(serde_json::json!({
        "schema": 1,
        "error": { "kind": "Internal", "message": message },
    }))
}

/// A `Failure` of kind `NotOpen`: a command asked for a root the person hasn't
/// opened (S-0020 security finding 1).
pub fn not_open(root: &str) -> Value {
    escape(serde_json::json!({
        "schema": 1,
        "error": {
            "kind": "NotOpen",
            "message": format!("daiku-desktop: won't read {root}: it isn't an open workspace"),
        },
    }))
}

pub(crate) fn shown(s: &str) -> String {
    crate::text::shown(s).into_owned()
}

/// Every string and object key through `text::shown`: control and
/// invisible characters become visible escapes; `\n` and `\t` stay.
pub fn escape(v: Value) -> Value {
    match v {
        Value::String(s) => Value::String(shown(&s)),
        Value::Array(a) => Value::Array(a.into_iter().map(escape).collect()),
        Value::Object(o) => Value::Object(
            o.into_iter()
                .map(|(k, v)| (shown(&k), escape(v)))
                .collect::<Map<_, _>>(),
        ),
        other => other,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn escape_covers_strings_and_keys() {
        let v = escape(serde_json::json!({
            "esc": "a\u{1b}b",
            "lines": "line1\nline2",
            "tab": "x\ty",
            "k\u{1b}": ["v\u{1b}", 1],
        }));
        assert_eq!(v["esc"], "a\\x1bb");
        assert_eq!(v["lines"], "line1\nline2");
        assert_eq!(v["tab"], "x\ty");
        assert_eq!(v["k\\x1b"][0], "v\\x1b");
        assert_eq!(v["k\\x1b"][1], 1);
        assert!(v.get("k\u{1b}").is_none());
    }

    #[test]
    fn internal_escapes_the_message() {
        let v = internal("bad\u{1b}[31m input");
        assert_eq!(v["schema"], 1);
        assert_eq!(v["error"]["kind"], "Internal");
        let msg = v["error"]["message"].as_str().unwrap();
        assert!(msg.contains("\\x1b[31m"), "{msg}");
        assert!(!msg.contains('\u{1b}'));
    }

    #[test]
    fn not_open_names_the_root_escaped() {
        let v = not_open("/tmp/a\u{1b}b");
        assert_eq!(v["error"]["kind"], "NotOpen");
        let msg = v["error"]["message"].as_str().unwrap();
        assert!(msg.contains("/tmp/a\\x1bb"), "{msg}");
        assert!(!msg.contains('\u{1b}'));
    }
}
