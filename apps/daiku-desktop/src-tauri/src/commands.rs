//! The commands the frontend invokes. Each runs the `daiku` sidecar on the
//! blocking pool and returns the envelope it prints.

use serde_json::Value;
use tauri::{AppHandle, Manager, State};

use crate::envelope;
use crate::sidecar::Sidecar;
use crate::view_state::{self, ViewState, ViewStateStore, WorkspaceRef};

/// `None` when `root` is a workspace the person opened (in the open set, or probed
/// this session); otherwise the `NotOpen` Failure to return instead. Every command
/// that reads a workspace checks this first, so the page can't name any folder.
pub(crate) fn refuse(app: &AppHandle, root: &str) -> Option<Value> {
    refuse_in(app.try_state::<ViewStateStore>().as_deref(), root)
}

fn refuse_in(store: Option<&ViewStateStore>, root: &str) -> Option<Value> {
    let allowed = store.is_some_and(|store| store.allows(root));
    (!allowed).then(|| envelope::not_open(root))
}

/// `daiku <words> --json --escape <tail>` in `root`. Page strings go in `tail`
/// as single elements, the path last.
fn read(sidecar: &Sidecar, root: &str, words: &[&str], tail: &[&str]) -> Value {
    let args: Vec<&str> = words
        .iter()
        .chain(["--json", "--escape"].iter())
        .chain(tail.iter())
        .copied()
        .collect();
    sidecar.run(root, &args)
}

/// Refuses an unopened root, else runs `f` on the blocking pool. A panic or
/// cancelled task becomes a `Failure` of kind `Internal`.
async fn on_sidecar<F>(app: AppHandle, root: String, f: F) -> Value
where
    F: FnOnce(&Sidecar, &str) -> Value + Send + 'static,
{
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    let sidecar = app.state::<Sidecar>().inner().clone();
    match tauri::async_runtime::spawn_blocking(move || f(&sidecar, &root)).await {
        Ok(v) => v,
        Err(e) => envelope::internal(&e.to_string()),
    }
}

/// `daiku status` for the workspace at `root`.
#[tauri::command]
pub async fn status(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| read(sc, root, &["status"], &[])).await
}

/// `daiku tickets list`: every ticket with its fields.
#[tauri::command]
pub async fn tickets_list(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| {
        read(sc, root, &["tickets", "list"], &[])
    })
    .await
}

/// `daiku next`: what is waiting on the person, first to last.
#[tauri::command]
pub async fn next(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| read(sc, root, &["next"], &[])).await
}

/// `daiku view`: the Build and Plan views and the nudge, with every view rule applied.
#[tauri::command]
pub async fn view(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| read(sc, root, &["view"], &[])).await
}

/// `daiku artifacts <change>`: a change's existing files by phase.
#[tauri::command]
pub async fn artifacts(app: AppHandle, root: String, change: String) -> Value {
    on_sidecar(app, root, move |sc, root| {
        read(sc, root, &["artifacts"], &[&change])
    })
    .await
}

/// `daiku read <rel>`: the text of a workspace file, or a `TooLarge` Failure
/// over the CLI's 1 MiB cap.
#[tauri::command]
pub async fn read_text(app: AppHandle, root: String, rel: String) -> Value {
    on_sidecar(app, root, move |sc, root| {
        read(sc, root, &["read"], &[&rel])
    })
    .await
}

/// `daiku idea list`: the ideas, with their bodies.
#[tauri::command]
pub async fn idea_list(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| read(sc, root, &["idea", "list"], &[])).await
}

/// `daiku adr list`: the ADRs, with their raw text.
#[tauri::command]
pub async fn adr_list(app: AppHandle, root: String) -> Value {
    on_sidecar(app, root, |sc, root| read(sc, root, &["adr", "list"], &[])).await
}

/// `daiku read --change <change> <path>`: a file `artifacts` lists for `change`,
/// named by its escaped path. The CLI matches it against its own listing.
#[tauri::command]
pub async fn read_artifact(app: AppHandle, root: String, change: String, path: String) -> Value {
    on_sidecar(app, root, move |sc, root| {
        read(sc, root, &["read"], &["--change", &change, &path])
    })
    .await
}

/// `daiku read --ticket <path>`: a ticket `tickets list` shows, named by its
/// escaped path.
#[tauri::command]
pub async fn read_ticket(app: AppHandle, root: String, path: String) -> Value {
    on_sidecar(app, root, move |sc, root| {
        read(sc, root, &["read"], &["--ticket", &path])
    })
    .await
}

/// The saved view state with a [`WorkspaceRef`] for every root in it. Plain values,
/// not the envelope: these aren't core calls. The probing runs on the blocking pool,
/// with no lock held, and each root is probed once.
#[tauri::command]
pub async fn view_state_load(app: AppHandle) -> Result<Value, String> {
    let (state, refs) =
        tauri::async_runtime::spawn_blocking(move || app.state::<ViewStateStore>().load_reply())
            .await
            .map_err(|e| e.to_string())?;
    Ok(serde_json::json!({ "state": state, "refs": refs }))
}

/// Replaces the saved view state (the window size stays Rust's) and writes it.
#[tauri::command]
pub fn view_state_save(store: State<ViewStateStore>, state: ViewState) {
    store.save(state);
}

/// Is the folder at `root` a daiku workspace? Only checks for
/// `.daiku/settings.json`; runs no process and writes nothing. A workspace is
/// allowed for the other commands from then on (the person picked it). The check
/// is bounded: a root already being probed gets that probe's result, and a root
/// whose probe misses the deadline gives `Err("still checking ...")`.
#[tauri::command]
pub async fn probe_workspace(app: AppHandle, root: String) -> Result<WorkspaceRef, String> {
    tauri::async_runtime::spawn_blocking(move || match app.try_state::<ViewStateStore>() {
        Some(store) => store.probe_one(&root).inspect(|r| {
            if r.is_workspace {
                store.allow(&r.root);
            }
        }),
        // A store always exists in the shipped app, so this unbounded fallback isn't reached.
        None => Ok(view_state::probe(&root)),
    })
    .await
    .map_err(|e| e.to_string())?
}

/// The workspace to open at start. Only a `measure` build reads one; otherwise
/// `None`, and the person picks (design D7).
#[tauri::command]
pub fn measure_root() -> Option<String> {
    #[cfg(feature = "measure")]
    {
        std::env::var("DAIKU_APP_MEASURE_ROOT").ok()
    }
    #[cfg(not(feature = "measure"))]
    {
        None
    }
}

/// How long after the first `status` data the app waits for a painted frame before
/// it reports `ready ... timer`. `scripts/cold-start.sh` caps a run at 10 s: keep
/// that cap well above this plus start-up (N-0032).
#[cfg(feature = "measure")]
const MEASURE_FALLBACK: std::time::Duration = std::time::Duration::from_secs(3);

/// Set by whichever of ready or failed finishes the run first.
#[cfg(feature = "measure")]
static FINISHED: std::sync::atomic::AtomicBool = std::sync::atomic::AtomicBool::new(false);

/// `ready <epoch-ms> <source>`, where `source` is `raf` or `timer`.
#[cfg(feature = "measure")]
fn ready_line(ms: u128, source: &str) -> String {
    format!("ready {ms} {source}")
}

/// True for the first caller on `flag` only.
#[cfg(feature = "measure")]
fn claim(flag: &std::sync::atomic::AtomicBool) -> bool {
    !flag.swap(true, std::sync::atomic::Ordering::SeqCst)
}

/// The stderr line for a failed ready. `reason` comes from the page, so it is escaped.
#[cfg(feature = "measure")]
fn failed_line(reason: &str) -> String {
    format!("measure: {}", envelope::shown(reason))
}

/// Stay mode: `DAIKU_APP_MEASURE_STAY=1` (and only that value).
#[cfg(feature = "measure")]
fn stays(v: Option<&str>) -> bool {
    v == Some("1")
}

/// Whether this run stays up after `ready`, read once. Used by the probe runs.
#[cfg(feature = "measure")]
pub fn stay_mode() -> bool {
    static STAY: std::sync::OnceLock<bool> = std::sync::OnceLock::new();
    *STAY.get_or_init(|| stays(std::env::var("DAIKU_APP_MEASURE_STAY").ok().as_deref()))
}

/// Prints the ready line and exits, unless the run already finished or stays up.
#[cfg(feature = "measure")]
fn finish(source: &str) {
    use std::io::Write;
    if !claim(&FINISHED) {
        return;
    }
    let ms = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_millis())
        .unwrap_or(0);
    let mut out = std::io::stdout();
    let _ = writeln!(out, "{}", ready_line(ms, source));
    let _ = out.flush();
    if !stay_mode() {
        std::process::exit(0);
    }
}

/// `text` as stdout lines, each escaped (the page supplies it).
#[cfg(feature = "measure")]
fn report_lines(text: &str) -> Vec<String> {
    text.lines().map(envelope::shown).collect()
}

/// Prints a probe report to stdout. Only in a `measure` build.
#[cfg(feature = "measure")]
#[tauri::command]
pub fn measure_report(text: String) {
    use std::io::Write;
    let mut out = std::io::stdout();
    for line in report_lines(&text) {
        let _ = writeln!(out, "{line}");
    }
    let _ = out.flush();
}

/// Called once a painted frame shows the workspace: prints `ready <epoch-ms> raf` and
/// exits. Only in a `measure` build.
#[cfg(feature = "measure")]
#[tauri::command]
pub fn measure_ready() {
    finish("raf");
}

/// Called when the first `status` data is on screen: starts the fallback. If no frame
/// paints within `MEASURE_FALLBACK`, prints `ready <epoch-ms> timer` and exits. It runs
/// in Rust because the webview may throttle page timers when the window can't paint.
/// Only in a `measure` build.
#[cfg(feature = "measure")]
#[tauri::command]
pub fn measure_shown() {
    std::thread::spawn(|| {
        std::thread::sleep(MEASURE_FALLBACK);
        finish("timer");
    });
}

/// Called when the page can't signal ready: writes the reason to stderr and exits 1.
/// Only in a `measure` build.
#[cfg(feature = "measure")]
#[tauri::command]
pub fn measure_failed(reason: String) {
    use std::io::Write;
    if !claim(&FINISHED) {
        return;
    }
    let mut err = std::io::stderr();
    let _ = writeln!(err, "{}", failed_line(&reason));
    let _ = err.flush();
    std::process::exit(1);
}

#[cfg(all(test, feature = "measure"))]
mod measure_tests {
    use super::*;
    use std::sync::atomic::AtomicBool;

    #[test]
    fn ready_line_names_the_source() {
        assert_eq!(ready_line(42, "raf"), "ready 42 raf");
        assert_eq!(ready_line(42, "timer"), "ready 42 timer");
    }

    #[test]
    fn claim_succeeds_once() {
        let flag = AtomicBool::new(false);
        assert!(claim(&flag));
        assert!(!claim(&flag));
    }

    #[test]
    fn stays_only_for_one() {
        assert!(!stays(None));
        assert!(stays(Some("1")));
        assert!(!stays(Some("0")));
        assert!(!stays(Some("yes")));
    }

    #[test]
    fn report_lines_escape_control_characters() {
        let lines = report_lines("probe a\nbad\u{1b}[31m");
        assert_eq!(lines.len(), 2);
        assert!(lines.iter().all(|l| !l.contains('\u{1b}')));
    }

    #[test]
    fn failed_line_escapes_control_characters() {
        let line = failed_line("bad\u{1b}[31m");
        assert!(line.starts_with("measure: "));
        assert!(!line.contains('\u{1b}'));
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::test_support::{self, Workspace, recording_stub};

    const CAP: usize = 1_048_576;

    fn real() -> Sidecar {
        Sidecar {
            path: test_support::daiku(),
        }
    }

    fn cmd(ws: &Workspace, words: &[&str], tail: &[&str]) -> Value {
        read(&real(), &ws.root(), words, tail)
    }

    fn read_text(ws: &Workspace, rel: &str) -> Value {
        cmd(ws, &["read"], &[rel])
    }

    fn read_artifact(ws: &Workspace, change: &str, path: &str) -> Value {
        cmd(ws, &["read"], &["--change", change, path])
    }

    fn read_ticket(ws: &Workspace, path: &str) -> Value {
        cmd(ws, &["read"], &["--ticket", path])
    }

    /// A workspace with one inbox ticket; returns its path as the listing shows it.
    fn with_ticket(title: &str) -> (Workspace, String) {
        let ws = Workspace::new();
        ws.repo_add("api");
        ws.ticket_new(title, "api");
        let list = cmd(&ws, &["tickets", "list"], &[]);
        let path = list["data"]["tickets"][0]["path"]
            .as_str()
            .unwrap()
            .to_string();
        (ws, path)
    }

    /// A sparse file of 64 MiB.
    fn put_sparse(ws: &Workspace, rel: &str, head: &[u8]) {
        ws.put(rel, head);
        let f = std::fs::OpenOptions::new()
            .write(true)
            .open(ws.path().join(rel))
            .unwrap();
        f.set_len(64 * 1024 * 1024).unwrap();
    }

    /// `measure_report` exists only under the `measure` feature (N1, AC4).
    #[test]
    fn measure_report_is_cfg_gated() {
        let src = include_str!("commands.rs");
        let at = src.find("pub fn measure_report").unwrap();
        let before: Vec<&str> = src[..at].lines().rev().take(3).collect();
        assert!(
            before.contains(&"#[cfg(feature = \"measure\")]"),
            "{before:?}"
        );
    }

    #[test]
    fn read_text_escapes_and_keeps_newlines_and_tabs() {
        let ws = Workspace::new();
        ws.put("a.md", b"x\x1b[31m\n\ty\n");
        assert_eq!(read_text(&ws, "a.md")["data"], "x\\x1b[31m\n\ty\n");
    }

    #[test]
    fn read_text_cap_is_inclusive() {
        let ws = Workspace::new();
        ws.put("ok.md", &vec![b'a'; CAP]);
        assert_eq!(read_text(&ws, "ok.md")["data"].as_str().unwrap().len(), CAP);
        ws.put("big.md", &vec![b'a'; CAP + 1]);
        let v = read_text(&ws, "big.md");
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        assert!(v["error"]["message"].as_str().unwrap().contains("1.0 MiB"));
        assert_eq!(v["error"]["bytes"], CAP as u64 + 1);
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_text_refuses_non_utf8_and_keeps_bom_and_empty() {
        let ws = Workspace::new();
        ws.put("bin.dat", b"\xff\xfe a");
        let v = read_text(&ws, "bin.dat");
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
        ws.put("bom.md", b"\xef\xbb\xbfhi");
        assert!(read_text(&ws, "bom.md")["data"].is_string());
        ws.put("empty.md", b"");
        assert_eq!(read_text(&ws, "empty.md")["data"], "");
    }

    #[test]
    fn read_text_refuses_outside_paths() {
        let ws = Workspace::new();
        assert_eq!(read_text(&ws, "../outside")["error"]["kind"], "ReadOutside");
    }

    #[test]
    fn artifacts_lists_the_intake_and_refuses_unknown_changes() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        let v = cmd(&ws, &["artifacts"], &[&change]);
        let paths: Vec<_> = v["data"]["artifacts"]
            .as_array()
            .unwrap()
            .iter()
            .map(|a| a["path"].as_str().unwrap().to_string())
            .collect();
        assert!(
            paths.iter().any(|p| p.starts_with("plan/00_intake/")),
            "{paths:?}"
        );
        let v = cmd(&ws, &["artifacts"], &["nope"]);
        assert_eq!(v["error"]["kind"], "UnknownChange");
    }

    #[test]
    fn status_tickets_next_idea_and_adr_lists_answer() {
        let ws = Workspace::new();
        assert!(cmd(&ws, &["status"], &[])["data"].is_object());
        let v = cmd(&ws, &["tickets", "list"], &[]);
        assert_eq!(v["data"]["tickets"].as_array().unwrap().len(), 0, "{v}");
        let v = cmd(&ws, &["next"], &[]);
        assert_eq!(v["data"]["items"].as_array().unwrap().len(), 0, "{v}");
        ws.change_new("Auth");
        ws.gate("intake", "await-approval");
        let v = cmd(&ws, &["next"], &[]);
        assert_eq!(v["data"]["items"][0]["kind"], "approve", "{v}");
        assert_eq!(v["data"]["items"][0]["phase"], "intake", "{v}");
        let v = cmd(&ws, &["idea", "list"], &[]);
        assert_eq!(v["data"].as_array().map(Vec::len), Some(0), "{v}");
        let v = cmd(&ws, &["adr", "list"], &[]);
        assert_eq!(v["data"].as_array().map(Vec::len), Some(0), "{v}");
    }

    #[test]
    fn view_answers_with_the_columns_and_the_nudge() {
        let ws = Workspace::new();
        let v = cmd(&ws, &["view"], &[]);
        assert!(v["data"]["build"]["columns"].is_object(), "{v}");
        assert!(v["data"]["next"]["nudge"].is_object(), "{v}");
        assert_eq!(
            v["data"]["build"]["columnKinds"]["closed"]["kind"], "done",
            "{v}"
        );
    }

    #[test]
    fn tickets_list_shows_a_ticket() {
        let (ws, _) = with_ticket("Fix typo");
        let v = cmd(&ws, &["tickets", "list"], &[]);
        let t = &v["data"]["tickets"][0];
        assert_eq!(t["title"], "Fix typo", "{v}");
        assert_eq!(t["inbox"], true);
    }

    /// AC3: an ESC in a title lists as the four characters `\x1b`.
    #[test]
    fn a_ticket_title_with_esc_is_escaped_once() {
        let (ws, _) = with_ticket("a\u{1b}b");
        let v = cmd(&ws, &["tickets", "list"], &[]);
        let title = v["data"]["tickets"][0]["title"].as_str().unwrap();
        assert_eq!(title, "a\\x1bb", "{v}");
    }

    #[test]
    fn read_artifact_opens_an_esc_named_file_by_its_escaped_path() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        ws.put(
            &format!("plan/01_research/{change}/a\u{1b}b.md"),
            b"x\x1b[31m\nbody\n",
        );
        let v = read_artifact(
            &ws,
            &change,
            &format!("plan/01_research/{change}/a\\x1bb.md"),
        );
        assert_eq!(v["data"], "x\\x1b[31m\nbody\n", "{v}");
        let list = cmd(&ws, &["artifacts"], &[&change]);
        let intake = list["data"]["artifacts"]
            .as_array()
            .unwrap()
            .iter()
            .find(|a| a["phase"] == "intake")
            .unwrap()["path"]
            .as_str()
            .unwrap()
            .to_string();
        let body = read_artifact(&ws, &change, &intake);
        assert!(body["data"].as_str().unwrap().ends_with("goal\n"), "{body}");
    }

    #[test]
    fn read_artifact_refuses_an_unlisted_path() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        ws.put("secret.md", b"no");
        for path in [
            "secret.md",
            "../secret.md",
            "STATE.json",
            "",
            "plan/00_intake",
        ] {
            let v = read_artifact(&ws, &change, path);
            assert_eq!(v["error"]["kind"], "NotAnArtifact", "{path}: {v}");
            assert!(v.get("data").is_none());
        }
    }

    #[test]
    fn read_artifact_reads_an_other_file_but_not_a_dotfile() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        let spec = format!("plan/specs/{change}");
        ws.put(&format!("{spec}/make-tile.py"), b"print(1)\n");
        ws.put(&format!("{spec}/.scratch"), b"no");
        let v = read_artifact(&ws, &change, &format!("{spec}/make-tile.py"));
        assert_eq!(v["data"], "print(1)\n", "{v}");
        let v = read_artifact(&ws, &change, &format!("{spec}/.scratch"));
        assert_eq!(v["error"]["kind"], "NotAnArtifact", "{v}");
    }

    #[test]
    fn read_artifact_refuses_two_files_with_one_escaped_path() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        // A literal backslash-x1b and a real ESC both show as `a\x1bb.md`.
        ws.put(&format!("plan/01_research/{change}/a\\x1bb.md"), b"one");
        ws.put(&format!("plan/01_research/{change}/a\u{1b}b.md"), b"two");
        let v = read_artifact(
            &ws,
            &change,
            &format!("plan/01_research/{change}/a\\x1bb.md"),
        );
        assert_eq!(v["error"]["kind"], "AmbiguousArtifact", "{v}");
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_artifact_keeps_the_cap_and_unknown_changes() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        let big = format!("plan/01_research/{change}/big.md");
        ws.put(&big, &vec![b'a'; CAP + 1]);
        assert_eq!(
            read_artifact(&ws, &change, &big)["error"]["kind"],
            "TooLarge"
        );
        let bin = format!("plan/01_research/{change}/bin.md");
        ws.put(&bin, b"\xff\xfe a");
        let v = read_artifact(&ws, &change, &bin);
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
        assert_eq!(
            read_artifact(&ws, "nope", "x")["error"]["kind"],
            "UnknownChange"
        );
    }

    #[test]
    fn read_artifact_refuses_an_over_cap_other_file_by_its_size() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        let rel = format!("plan/01_research/{change}/huge.bin");
        put_sparse(&ws, &rel, b"x");
        let list = cmd(&ws, &["artifacts"], &[&change]);
        assert_eq!(list["data"]["other"], serde_json::json!([rel]), "{list}");
        let v = read_artifact(&ws, &change, &rel);
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        assert!(v["error"]["message"].as_str().unwrap().contains("64.0 MiB"));
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_ticket_opens_a_listed_ticket_and_refuses_unlisted_ones() {
        let (ws, path) = with_ticket("Fix typo");
        let v = read_ticket(&ws, &path);
        assert!(v["data"].as_str().unwrap().contains("Fix typo"), "{v}");
        ws.put("a.md", b"not a ticket");
        for p in ["a.md", "../a.md", ""] {
            let v = read_ticket(&ws, p);
            assert_eq!(v["error"]["kind"], "NotATicket", "{p}: {v}");
        }
        let m = read_ticket(&ws, "a.md")["error"]["message"]
            .as_str()
            .unwrap()
            .to_string();
        assert!(m.starts_with("daiku:"), "{m}");
    }

    #[test]
    fn read_ticket_answers_too_large_and_not_text() {
        let (ws, path) = with_ticket("Fix typo");
        let head = std::fs::read(ws.path().join(&path)).unwrap();
        let mut bytes = head.clone();
        bytes.extend_from_slice(b"\xff\xfe a");
        ws.put(&path, &bytes);
        let v = read_ticket(&ws, &path);
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
        put_sparse(&ws, &path, &head);
        let v = read_ticket(&ws, &path);
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        assert!(v["error"]["message"].as_str().unwrap().contains("64.0 MiB"));
    }

    /// AC7: hostile strings are single argv elements, run by nothing.
    #[cfg(unix)]
    #[test]
    fn page_strings_reach_the_sidecar_as_exact_argv() {
        let tmp = tempfile::TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        let (_d, bin) = recording_stub(&record, r#"{"schema":1,"data":""}"#);
        let sc = Sidecar { path: bin };
        let root = tmp.path().canonicalize().unwrap();
        let root_s = root.to_string_lossy().into_owned();
        let hostile = [
            "a b",
            "it's \"q\"",
            "x; touch pwned",
            "$(touch pwned)",
            "-rf",
            "--json",
        ];
        let mut want = String::new();
        for h in hostile {
            read(&sc, &root_s, &["read"], &["--change", h, h]);
            read(&sc, &root_s, &["read"], &["--ticket", h]);
            read(&sc, &root_s, &["read"], &[h]);
            want.push_str(&format!(
                "--\nread\n--json\n--escape\n--change\n{h}\n{h}\npwd:{p}\n--\nread\n--json\n--escape\n--ticket\n{h}\npwd:{p}\n--\nread\n--json\n--escape\n{h}\npwd:{p}\n",
                p = root.display()
            ));
        }
        assert_eq!(std::fs::read_to_string(&record).unwrap(), want);
        assert!(!root.join("pwned").exists());
    }

    /// AC9: an unopened root is refused before anything runs.
    #[test]
    fn an_unopened_root_is_the_not_open_failure() {
        let store = ViewStateStore::isolated();
        let v = refuse_in(Some(&store), "/somewhere/else").unwrap();
        assert_eq!(v["error"]["kind"], "NotOpen");
        assert!(v.get("data").is_none());
        assert!(refuse_in(None, "/somewhere/else").is_some());
        store.allow("/somewhere/else");
        assert!(refuse_in(Some(&store), "/somewhere/else").is_none());
    }

    /// AC8: a leading-dash path never makes the page see Usage.
    #[test]
    fn a_dash_path_is_never_usage() {
        let ws = Workspace::new();
        for p in ["-x", "--json", "--escape"] {
            let v = read_text(&ws, p);
            assert_ne!(v["error"]["kind"], "Usage", "{p}: {v}");
        }
    }
}
