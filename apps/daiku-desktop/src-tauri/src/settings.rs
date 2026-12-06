//! `settings.json` in the app config folder (N-0047): the theme and the terminal
//! font. The page never reads the file; it asks `settings_load`, which returns
//! clean values plus warnings. The file is untrusted input and is never written.

// The measure build isolates settings and starts no watcher.
#![cfg_attr(feature = "measure", allow(dead_code))]

use std::fs;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::time::Duration;

use notify::{EventKind, RecursiveMode};
use notify_debouncer_full::{DebounceEventResult, new_debouncer};
use serde::Serialize;
use serde_json::Value;
use tauri::AppHandle;

use crate::envelope::shown;

pub const FILE: &str = "settings.json";
/// The largest file read; a bigger one is refused with a warning.
pub const MAX_BYTES: u64 = 64 * 1024;
/// The Tauri event the watcher emits, with no payload.
pub const EVENT: &str = "settings-changed";

const DEFAULT_THEME: &str = "daiku";
const DEFAULT_SIZE: f64 = 12.0;
const SIZE_RANGE: (f64, f64) = (8.0, 32.0);
const FAMILY_MAX: usize = 128;
const SHOWN_MAX: usize = 80;
const DEBOUNCE: Duration = Duration::from_millis(150);

/// The theme names, shared with the page's tests (design D2).
const THEMES_JSON: &str = include_str!("../../src/theme/themes/themes.json");

fn themes() -> Vec<String> {
    serde_json::from_str(THEMES_JSON).expect("themes.json is a list of names")
}

/// What the page gets: valid values (defaults where the file said nothing usable)
/// and one warning per problem.
#[derive(Serialize, Debug, Clone, PartialEq)]
#[serde(rename_all = "camelCase")]
pub struct Loaded {
    pub theme: String,
    pub font_family: Option<String>,
    pub font_size: f64,
    pub warnings: Vec<String>,
}

impl Default for Loaded {
    fn default() -> Loaded {
        Loaded {
            theme: DEFAULT_THEME.into(),
            font_family: None,
            font_size: DEFAULT_SIZE,
            warnings: Vec::new(),
        }
    }
}

impl Loaded {
    fn with_warning(msg: String) -> Loaded {
        Loaded {
            warnings: vec![msg],
            ..Loaded::default()
        }
    }
}

/// A file value for a warning: control characters made visible, cut to 80 chars.
fn quote(s: &str) -> String {
    let s = shown(s);
    if s.chars().count() > SHOWN_MAX {
        let cut: String = s.chars().take(SHOWN_MAX).collect();
        format!("{cut}...")
    } else {
        s
    }
}

/// A JSON value as the person wrote it, for a warning.
fn quote_value(v: &Value) -> String {
    match v {
        Value::String(s) => quote(s),
        other => quote(&other.to_string()),
    }
}

/// The file's bytes, or `None` when it holds more than `cap`. The read itself is bounded,
/// so a file that grew after a size check is never read whole.
pub(crate) fn read_capped(path: &Path, cap: u64) -> std::io::Result<Option<Vec<u8>>> {
    let mut bytes = Vec::new();
    fs::File::open(path)?
        .take(cap.saturating_add(1))
        .read_to_end(&mut bytes)?;
    Ok((bytes.len() as u64 <= cap).then_some(bytes))
}

/// Reads `dir/settings.json`. Never writes. A missing file is silent.
pub fn load(dir: &Path) -> Loaded {
    let path = dir.join(FILE);
    let meta = match fs::metadata(&path) {
        Ok(m) => m,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Loaded::default(),
        Err(e) => {
            return Loaded::with_warning(format!(
                "settings.json can't be read ({}). Using defaults.",
                quote(&e.to_string())
            ));
        }
    };
    if meta.len() > MAX_BYTES {
        return Loaded::with_warning(format!(
            "settings.json is over {} KiB. Using defaults.",
            MAX_BYTES / 1024
        ));
    }
    let bytes = match read_capped(&path, MAX_BYTES) {
        Ok(Some(b)) => b,
        Ok(None) => {
            return Loaded::with_warning(format!(
                "settings.json is over {} KiB. Using defaults.",
                MAX_BYTES / 1024
            ));
        }
        Err(e) => {
            return Loaded::with_warning(format!(
                "settings.json can't be read ({}). Using defaults.",
                quote(&e.to_string())
            ));
        }
    };
    let Ok(text) = String::from_utf8(bytes) else {
        return Loaded::with_warning("settings.json is not valid UTF-8. Using defaults.".into());
    };
    let value: Value = match serde_json::from_str(&text) {
        Ok(v) => v,
        Err(e) => {
            return Loaded::with_warning(format!(
                "settings.json is not valid JSON ({}). Using defaults.",
                quote(&e.to_string())
            ));
        }
    };
    let Value::Object(obj) = value else {
        return Loaded::with_warning("settings.json is not a JSON object. Using defaults.".into());
    };

    let mut out = Loaded::default();
    if let Some(v) = obj.get("theme") {
        let names = themes();
        match v {
            Value::String(s) if names.contains(s) => out.theme = s.clone(),
            _ => out.warnings.push(format!(
                "Unknown theme {}. Using {DEFAULT_THEME}. Valid themes: {}.",
                quote_value(v),
                names.join(", ")
            )),
        }
    }
    match obj.get("terminal") {
        None => {}
        Some(Value::Object(t)) => {
            if let Some(v) = t.get("fontFamily") {
                match font_family(v) {
                    Ok(f) => out.font_family = Some(f),
                    Err(why) => out.warnings.push(format!(
                        "Terminal font {} {why}. Using the bundled font.",
                        quote_value(v)
                    )),
                }
            }
            if let Some(v) = t.get("fontSize") {
                match v.as_f64().filter(|n| {
                    v.is_number() && n.is_finite() && (SIZE_RANGE.0..=SIZE_RANGE.1).contains(n)
                }) {
                    Some(n) => out.font_size = n,
                    None => out.warnings.push(format!(
                        "Terminal font size {} must be a number from {} to {}. Using {}.",
                        quote_value(v),
                        SIZE_RANGE.0,
                        SIZE_RANGE.1,
                        DEFAULT_SIZE
                    )),
                }
            }
        }
        Some(other) => out.warnings.push(format!(
            "\"terminal\" must be an object, not {}. Using the default terminal font.",
            quote_value(other)
        )),
    }
    out
}

/// A family name that is safe to quote in CSS, or the reason it isn't.
pub(crate) fn font_family(v: &Value) -> Result<String, &'static str> {
    let Value::String(s) = v else {
        return Err("must be a string");
    };
    let s = s.trim();
    let n = s.chars().count();
    if n == 0 || n > FAMILY_MAX {
        return Err("must be 1 to 128 characters");
    }
    if s.chars()
        .any(|c| c.is_control() || matches!(c, '"' | '\'' | '\\' | ';' | '{' | '}' | '<' | '>'))
    {
        return Err("has a character that isn't allowed in a font name");
    }
    Ok(s.to_string())
}

/// The reply of `settings_load`. Under `measure` it returns defaults without
/// reading, so measurements stay comparable.
#[tauri::command]
pub fn settings_load(app: AppHandle) -> Loaded {
    #[cfg(feature = "measure")]
    {
        let _ = app;
        Loaded::default()
    }
    #[cfg(not(feature = "measure"))]
    match tauri::Manager::path(&app).app_config_dir() {
        Ok(dir) => load(&dir),
        Err(_) => Loaded::default(),
    }
}

/// Watches the config folder (not the file: editors save by rename) and calls the
/// sink once per debounced batch that touches `settings.json`.
pub struct SettingsWatcher {
    _debouncer: notify_debouncer_full::Debouncer<
        notify::RecommendedWatcher,
        notify_debouncer_full::RecommendedCache,
    >,
}

impl SettingsWatcher {
    pub fn start(dir: PathBuf, sink: impl Fn() + Send + 'static) -> notify::Result<Self> {
        fs::create_dir_all(&dir)?;
        let mut debouncer = new_debouncer(DEBOUNCE, None, move |res: DebounceEventResult| {
            let hit = match res {
                Ok(events) => events.iter().any(|e| {
                    !matches!(e.kind, EventKind::Access(_))
                        && e.paths
                            .iter()
                            .any(|p| p.file_name().is_some_and(|n| n == FILE))
                }),
                // A watcher error: re-read to be safe.
                Err(_) => true,
            };
            if hit {
                sink();
            }
        })?;
        debouncer.watch(&dir, RecursiveMode::NonRecursive)?;
        Ok(SettingsWatcher {
            _debouncer: debouncer,
        })
    }
}

/// Starts the watcher with a sink that emits [`EVENT`] to the main window.
#[cfg(not(feature = "measure"))]
pub fn start_for(app: &AppHandle) {
    use tauri::{Emitter, Manager};
    let dir = match app.path().app_config_dir() {
        Ok(d) => d,
        Err(e) => {
            eprintln!("settings watcher: no config dir: {e}");
            return;
        }
    };
    let handle = app.clone();
    match SettingsWatcher::start(dir, move || {
        let _ = handle.emit_to("main", EVENT, ());
    }) {
        Ok(w) => {
            app.manage(w);
        }
        Err(e) => eprintln!("settings watcher: {e}"),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::mpsc;
    use std::time::Instant;

    fn write(dir: &Path, text: &str) {
        fs::write(dir.join(FILE), text).unwrap();
    }

    fn loaded(text: &str) -> Loaded {
        let d = tempfile::TempDir::new().unwrap();
        write(d.path(), text);
        load(d.path())
    }

    #[test]
    fn a_bounded_read_refuses_more_than_the_cap_and_allows_the_cap() {
        let d = tempfile::TempDir::new().unwrap();
        let f = d.path().join("x");
        fs::write(&f, [7u8; 10]).unwrap();
        assert_eq!(read_capped(&f, 10).unwrap().unwrap().len(), 10);
        assert_eq!(read_capped(&f, 9).unwrap(), None);
        assert_eq!(read_capped(&f, 0).unwrap(), None);
        fs::write(&f, []).unwrap();
        assert_eq!(read_capped(&f, 0).unwrap(), Some(Vec::new()));
        assert!(read_capped(&d.path().join("missing"), 10).is_err());
    }

    #[test]
    fn a_missing_file_gives_defaults_and_no_warning() {
        let d = tempfile::TempDir::new().unwrap();
        assert_eq!(load(d.path()), Loaded::default());
        assert_eq!(Loaded::default().font_size, 12.0);
    }

    #[test]
    fn a_good_file_applies_every_key_and_ignores_unknown_ones() {
        let l = loaded(
            r#"{"theme":"tokyo-night","extra":1,"terminal":{"fontFamily":"  MesloLGL Nerd Font Mono ","fontSize":13,"x":1}}"#,
        );
        assert_eq!(l.theme, "tokyo-night");
        assert_eq!(l.font_family.as_deref(), Some("MesloLGL Nerd Font Mono"));
        assert_eq!(l.font_size, 13.0);
        assert!(l.warnings.is_empty());
    }

    #[test]
    fn every_shipped_theme_is_accepted() {
        for name in themes() {
            let l = loaded(&format!(r#"{{"theme":"{name}"}}"#));
            assert_eq!(l.theme, name);
            assert!(l.warnings.is_empty(), "{name}");
        }
    }

    #[test]
    fn an_unknown_theme_falls_back_and_lists_the_valid_ones() {
        let l = loaded(r#"{"theme":"nope"}"#);
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.warnings.len(), 1);
        assert!(l.warnings[0].contains("nope"));
        for name in themes() {
            assert!(l.warnings[0].contains(&name), "{}", l.warnings[0]);
        }
        let l = loaded(r#"{"theme":3}"#);
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn a_bad_theme_keeps_a_good_font_family() {
        let l = loaded(r#"{"theme":"nope","terminal":{"fontFamily":"Menlo","fontSize":14}}"#);
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.font_family.as_deref(), Some("Menlo"));
        assert_eq!(l.font_size, 14.0);
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn a_bad_font_family_keeps_the_theme() {
        let l = loaded(r#"{"theme":"tokyo-night","terminal":{"fontFamily":"a;b"}}"#);
        assert_eq!(l.theme, "tokyo-night");
        assert_eq!(l.font_family, None);
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn font_families_with_unsafe_characters_are_refused() {
        for bad in [
            "a\\\"b",
            "a'b",
            "a\\\\b",
            "a;b",
            "a{b",
            "a}b",
            "a<b",
            "a>b",
            "a\\u0000b",
            "a\\nb",
            "",
            "   ",
        ] {
            let l = loaded(&format!(r#"{{"terminal":{{"fontFamily":"{bad}"}}}}"#));
            assert_eq!(l.font_family, None, "{bad:?}");
            assert_eq!(l.warnings.len(), 1, "{bad:?}");
        }
        let long = "a".repeat(129);
        let l = loaded(&format!(r#"{{"terminal":{{"fontFamily":"{long}"}}}}"#));
        assert_eq!(l.font_family, None);
        assert_eq!(l.warnings.len(), 1);
        let ok = "a".repeat(128);
        let l = loaded(&format!(r#"{{"terminal":{{"fontFamily":"{ok}"}}}}"#));
        assert_eq!(l.font_family.as_deref(), Some(ok.as_str()));
        let l = loaded(r#"{"terminal":{"fontFamily":7}}"#);
        assert_eq!(l.font_family, None);
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn font_size_accepts_8_to_32_and_names_a_bad_value() {
        for (text, want) in [("8", 8.0), ("13", 13.0), ("32", 32.0), ("13.5", 13.5)] {
            let l = loaded(&format!(r#"{{"terminal":{{"fontSize":{text}}}}}"#));
            assert_eq!(l.font_size, want, "{text}");
            assert!(l.warnings.is_empty(), "{text}");
        }
        for text in ["7", "33", "\"13\"", "null", "true", "[]", "1e999", "-1"] {
            let l = loaded(&format!(r#"{{"terminal":{{"fontSize":{text}}}}}"#));
            assert_eq!(l.font_size, 12.0, "{text}");
            assert_eq!(l.warnings.len(), 1, "{text}");
        }
        let l = loaded(r#"{"terminal":{"fontSize":33}}"#);
        assert!(l.warnings[0].contains("33"), "{}", l.warnings[0]);
    }

    #[test]
    fn terminal_must_be_an_object() {
        let l = loaded(r#"{"theme":"tokyo-night","terminal":"Menlo"}"#);
        assert_eq!(l.theme, "tokyo-night");
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn bad_json_or_a_non_object_gives_defaults_and_one_warning() {
        for text in ["{", "", "[1]", "\"x\"", "3", "null"] {
            let l = loaded(text);
            assert_eq!(l.theme, "daiku", "{text:?}");
            assert_eq!(l.font_family, None);
            assert_eq!(l.font_size, 12.0);
            assert_eq!(l.warnings.len(), 1, "{text:?}");
        }
    }

    #[test]
    fn a_file_that_is_not_utf8_gives_defaults_and_a_warning() {
        let d = tempfile::TempDir::new().unwrap();
        fs::write(d.path().join(FILE), [0x7b, 0xff, 0xfe, 0x7d]).unwrap();
        let l = load(d.path());
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn a_file_over_the_cap_is_refused() {
        let d = tempfile::TempDir::new().unwrap();
        let pad = " ".repeat(MAX_BYTES as usize);
        write(d.path(), &format!(r#"{{"theme":"tokyo-night"}}{pad}"#));
        let l = load(d.path());
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.warnings.len(), 1);
        // At the cap exactly, it is read.
        let pad = " ".repeat(MAX_BYTES as usize - r#"{"theme":"tokyo-night"}"#.len());
        write(d.path(), &format!(r#"{{"theme":"tokyo-night"}}{pad}"#));
        let l = load(d.path());
        assert_eq!(l.theme, "tokyo-night");
    }

    #[test]
    fn an_unreadable_path_gives_defaults_and_a_warning() {
        let d = tempfile::TempDir::new().unwrap();
        // A folder named settings.json can't be read as a file.
        fs::create_dir(d.path().join(FILE)).unwrap();
        let l = load(d.path());
        assert_eq!(l.theme, "daiku");
        assert_eq!(l.warnings.len(), 1);
    }

    #[test]
    fn warnings_show_control_characters_and_are_cut() {
        let l = loaded(r#"{"theme":"a\u001b[31mb"}"#);
        assert!(!l.warnings[0].contains('\u{1b}'), "{:?}", l.warnings[0]);
        let long = "x".repeat(500);
        let l = loaded(&format!(r#"{{"theme":"{long}"}}"#));
        assert!(!l.warnings[0].contains(&"x".repeat(100)));
        let l = loaded(&format!(r#"{{"terminal":{{"fontSize":"{long}"}}}}"#));
        assert!(!l.warnings[0].contains(&"x".repeat(100)));
        let l = loaded(&format!(r#"{{"terminal":{{"fontFamily":"a;{long}"}}}}"#));
        assert!(!l.warnings[0].contains(&"x".repeat(100)));
    }

    #[test]
    fn load_never_writes_the_file() {
        let d = tempfile::TempDir::new().unwrap();
        for text in ["{", r#"{"theme":"nope"}"#, r#"{"theme":"tokyo-night"}"#] {
            write(d.path(), text);
            load(d.path());
            assert_eq!(fs::read_to_string(d.path().join(FILE)).unwrap(), text);
        }
        let empty = tempfile::TempDir::new().unwrap();
        load(empty.path());
        assert!(!empty.path().join(FILE).exists());
    }

    #[test]
    fn the_theme_list_starts_with_the_default() {
        assert_eq!(themes()[0], "daiku");
    }

    // The watcher.

    const EVENTUAL: Duration = Duration::from_secs(20);
    const QUIET: Duration = Duration::from_millis(800);

    fn drain(rx: &mpsc::Receiver<()>, wait: Duration) -> usize {
        let deadline = Instant::now() + wait;
        let mut n = 0;
        while let Some(left) = deadline.checked_duration_since(Instant::now()) {
            if rx.recv_timeout(left).is_ok() {
                n += 1;
            }
        }
        n
    }

    /// Runs `act` until the sink fires, because the OS misses a change that lands
    /// before the watch is in place.
    fn fires(rx: &mpsc::Receiver<()>, mut act: impl FnMut(u32)) -> bool {
        let deadline = Instant::now() + EVENTUAL;
        for attempt in 1.. {
            act(attempt);
            if rx.recv_timeout(Duration::from_secs(2)).is_ok() {
                drain(rx, QUIET);
                return true;
            }
            if Instant::now() >= deadline {
                return false;
            }
        }
        false
    }

    #[test]
    fn the_watcher_fires_for_create_rewrite_rename_and_delete_only() {
        let d = tempfile::TempDir::new().unwrap();
        let dir = d.path().join("cfg");
        let (tx, rx) = mpsc::channel();
        let _w = SettingsWatcher::start(dir.clone(), move || {
            let _ = tx.send(());
        })
        .unwrap();
        assert!(dir.is_dir(), "the dir is created");
        let file = dir.join(FILE);

        assert!(
            fires(&rx, |n| fs::write(&file, format!("{{\"a\":{n}}}")).unwrap()),
            "create"
        );
        fs::write(&file, r#"{"theme":"tokyo-night"}"#).unwrap();
        assert!(rx.recv_timeout(EVENTUAL).is_ok(), "rewrite");
        drain(&rx, QUIET);

        let tmp = dir.join("settings.json.tmp");
        fs::write(&tmp, "{}").unwrap();
        fs::rename(&tmp, &file).unwrap();
        assert!(rx.recv_timeout(EVENTUAL).is_ok(), "rename over");
        drain(&rx, QUIET);

        fs::remove_file(&file).unwrap();
        assert!(rx.recv_timeout(EVENTUAL).is_ok(), "delete");
        drain(&rx, QUIET);

        fs::write(dir.join("view-state.json"), "{}").unwrap();
        assert_eq!(drain(&rx, QUIET), 0, "another file must not fire");
    }
}
