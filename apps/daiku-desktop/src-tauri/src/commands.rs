//! The commands the frontend invokes. Each runs core on the blocking pool through
//! [`with_workspace`] and ends in [`envelope::reply`].

use std::path::PathBuf;

use daiku_core::artifacts::ArtifactList;
use daiku_core::{Capped, Error, Outcome, Workspace};
use serde::Serialize;
use serde_json::Value;
use tauri::{AppHandle, Manager, State};

use crate::env::app_env;
use crate::envelope;
use crate::view_state::{self, ViewState, ViewStateStore, WorkspaceRef};

/// Opens the workspace at `root`, runs `f` on the blocking pool and returns its
/// envelope. A panic or cancelled task becomes a `Failure` of kind `Internal`.
pub async fn with_workspace<T, F>(root: String, f: F) -> Value
where
    T: Serialize + Send + 'static,
    F: FnOnce(&Workspace) -> Result<Outcome<T>, Error> + Send + 'static,
{
    let job = tauri::async_runtime::spawn_blocking(move || {
        let ws = Workspace::open(PathBuf::from(root), app_env());
        envelope::reply(f(&ws))
    })
    .await;
    match job {
        Ok(v) => v,
        Err(e) => envelope::internal(&e.to_string()),
    }
}

/// The most `read_text` returns: 1 MiB. A larger file is a `TooLarge` Failure.
pub const READ_CAP: usize = 1_048_576;

/// `None` when `root` is a workspace the person opened (in the open set, or probed
/// this session); otherwise the `NotOpen` Failure to return instead. Every command
/// that reads a workspace checks this first, so the page can't name any folder.
pub(crate) fn refuse(app: &AppHandle, root: &str) -> Option<Value> {
    let allowed = app
        .try_state::<ViewStateStore>()
        .is_some_and(|store| store.allows(root));
    (!allowed).then(|| envelope::not_open(root))
}

/// `daiku status` for the workspace at `root`.
#[tauri::command]
pub async fn status(app: AppHandle, root: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, |ws| ws.status()).await
}

/// Core's `tickets_list` for the workspace at `root`: every ticket with its fields.
#[tauri::command]
pub async fn tickets_list(app: AppHandle, root: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, |ws| ws.tickets_list()).await
}

/// Core's `next` for the workspace at `root`: what is waiting on the person, first to last.
#[tauri::command]
pub async fn next(app: AppHandle, root: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, |ws| ws.next()).await
}

/// A change's existing files by phase (core's `artifacts`).
#[tauri::command]
pub async fn artifacts(app: AppHandle, root: String, change: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, move |ws| ws.artifacts(&change)).await
}

/// The text of the workspace file `rel`, or a `TooLarge` Failure over [`READ_CAP`]
/// bytes. The cap is applied while reading, so a huge file is never read whole.
#[tauri::command]
pub async fn read_text(app: AppHandle, root: String, rel: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    let job = tauri::async_runtime::spawn_blocking(move || {
        let ws = Workspace::open(PathBuf::from(root), app_env());
        read_capped(&ws, &rel)
    })
    .await;
    match job {
        Ok(v) => v,
        Err(e) => envelope::internal(&e.to_string()),
    }
}

/// The ideas of the workspace at `root`, with their bodies (core's `idea_list`).
#[tauri::command]
pub async fn idea_list(app: AppHandle, root: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, |ws| ws.idea_list()).await
}

/// The ADRs of the workspace at `root`, with their raw text (core's `adr_list`).
#[tauri::command]
pub async fn adr_list(app: AppHandle, root: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    with_workspace(root, |ws| ws.adr_list()).await
}

/// The text of a file that `artifacts` lists for `change`, named by its path as the
/// envelope shows it (escaped). The path is matched against a fresh listing, never
/// read as given: no match is `NotAnArtifact`, several are `AmbiguousArtifact`, and
/// the one match is read by its raw path, under [`READ_CAP`].
#[tauri::command]
pub async fn read_artifact(app: AppHandle, root: String, change: String, path: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    let job = tauri::async_runtime::spawn_blocking(move || {
        let ws = Workspace::open(PathBuf::from(root), app_env());
        read_listed(&ws, &change, &path)
    })
    .await;
    match job {
        Ok(v) => v,
        Err(e) => envelope::internal(&e.to_string()),
    }
}

/// The text of a ticket that `tickets_list` lists, named by its path as the
/// envelope shows it (escaped). As in [`read_artifact`], the path is matched
/// against a fresh listing, never read as given: no match is `NotATicket`, several
/// are `AmbiguousTicket`, and the one match is read by its raw path, under
/// [`READ_CAP`].
#[tauri::command]
pub async fn read_ticket(app: AppHandle, root: String, path: String) -> Value {
    if let Some(no) = refuse(&app, &root) {
        return no;
    }
    let job = tauri::async_runtime::spawn_blocking(move || {
        let ws = Workspace::open(PathBuf::from(root), app_env());
        read_listed_ticket(&ws, &path)
    })
    .await;
    match job {
        Ok(v) => v,
        Err(e) => envelope::internal(&e.to_string()),
    }
}

/// The raw path of the one listed ticket whose escaped path is `path`, or the
/// Failure to return instead.
fn find_ticket<'a>(raw: impl Iterator<Item = &'a str>, path: &str) -> Result<&'a str, Value> {
    let mut matches = raw.filter(|r| envelope::shown(r) == path);
    match (matches.next(), matches.next()) {
        (Some(r), None) => Ok(r),
        (None, _) => Err(envelope::not_a_ticket(path)),
        (Some(_), Some(_)) => Err(envelope::ambiguous_ticket(path)),
    }
}

fn read_listed_ticket(ws: &Workspace, path: &str) -> Value {
    match ws.tickets_list() {
        Err(e) => envelope::reply::<()>(Err(e)),
        Ok(out) => {
            let listed = out.value.tickets.iter().map(|t| t.path.as_str());
            match find_ticket(listed, path) {
                Ok(raw) => read_capped(ws, raw),
                Err(failure) => failure,
            }
        }
    }
}

/// The raw path of the one listed file of `change` (a phase file or an other file)
/// whose escaped path is `path`, or the Failure to return instead.
fn find_artifact(list: &ArtifactList, change: &str, path: &str) -> Result<String, Value> {
    let mut matches = list
        .artifacts
        .iter()
        .map(|a| a.path.as_str())
        .chain(list.other.iter().map(String::as_str))
        .filter(|p| envelope::shown(p) == path);
    match (matches.next(), matches.next()) {
        (Some(p), None) => Ok(p.to_string()),
        (None, _) => Err(envelope::not_an_artifact(path, change)),
        (Some(_), Some(_)) => Err(envelope::ambiguous_artifact(path, change)),
    }
}

fn read_listed(ws: &Workspace, change: &str, path: &str) -> Value {
    match ws.artifacts(change) {
        Err(e) => envelope::reply::<()>(Err(e)),
        Ok(out) => match find_artifact(&out.value, change, path) {
            Ok(raw) => read_capped(ws, &raw),
            Err(failure) => failure,
        },
    }
}

/// Read `rel` through core's capped read, so a file over [`READ_CAP`] is never
/// read whole: it is a `TooLarge` Failure naming its size. Bytes that aren't valid
/// UTF-8 are a `NotText` Failure, checked before the envelope's lossy escaping.
fn read_capped(ws: &Workspace, rel: &str) -> Value {
    match ws.read_text_capped(rel, READ_CAP) {
        Err(e) => envelope::reply::<()>(Err(e)),
        Ok(Capped::TooLarge { bytes }) => envelope::too_large(bytes),
        Ok(Capped::Text(text)) => {
            if std::str::from_utf8(text.as_bytes()).is_err() {
                return envelope::not_text();
            }
            envelope::reply(Ok(Outcome::new(text)))
        }
    }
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
    use daiku_core::changes::ChangeNewOptions;
    use daiku_core::scaffold::InitOptions;
    use tempfile::TempDir;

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

    fn workspace() -> (TempDir, Workspace) {
        let dir = TempDir::new().unwrap();
        let ws = Workspace::open(dir.path(), app_env());
        ws.init(&InitOptions {
            no_git: true,
            force: false,
            vcs: "none".into(),
            version: "dev".into(),
        })
        .unwrap();
        (dir, ws)
    }

    fn put(dir: &TempDir, rel: &str, bytes: &[u8]) {
        let p = dir.path().join(rel);
        std::fs::create_dir_all(p.parent().unwrap()).unwrap();
        std::fs::write(p, bytes).unwrap();
    }

    #[test]
    fn read_text_escapes_and_keeps_newlines_and_tabs() {
        let (dir, ws) = workspace();
        put(&dir, "a.md", b"x\x1b[31m\n\ty\n");
        let v = read_capped(&ws, "a.md");
        assert_eq!(v["data"], "x\\x1b[31m\n\ty\n");
    }

    #[test]
    fn read_text_cap_is_inclusive() {
        let (dir, ws) = workspace();
        put(&dir, "ok.md", &vec![b'a'; READ_CAP]);
        let v = read_capped(&ws, "ok.md");
        assert_eq!(v["data"].as_str().unwrap().len(), READ_CAP);
        put(&dir, "big.md", &vec![b'a'; READ_CAP + 1]);
        let v = read_capped(&ws, "big.md");
        assert_eq!(v["error"]["kind"], "TooLarge");
        assert!(v["error"]["message"].as_str().unwrap().contains("1.0 MiB"));
        assert_eq!(v["error"]["bytes"], READ_CAP as u64 + 1);
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_text_refuses_non_utf8_and_keeps_bom_and_empty() {
        let (dir, ws) = workspace();
        put(&dir, "bin.dat", b"\xff\xfe a");
        let v = read_capped(&ws, "bin.dat");
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
        put(&dir, "bom.md", b"\xef\xbb\xbfhi");
        assert!(read_capped(&ws, "bom.md")["data"].is_string());
        put(&dir, "empty.md", b"");
        assert_eq!(read_capped(&ws, "empty.md")["data"], "");
    }

    #[test]
    fn read_text_refuses_outside_paths() {
        let (_dir, ws) = workspace();
        let v = read_capped(&ws, "../outside");
        assert_eq!(v["error"]["kind"], "ReadOutside");
    }

    #[test]
    fn artifacts_lists_the_intake_and_refuses_unknown_changes() {
        let (_dir, ws) = workspace();
        let made = ws.change_new(&ChangeNewOptions {
            title: "Auth".into(),
            repos: vec![],
            rev: String::new(),
            body: "goal".into(),
            idea: 0,
            version: "dev".into(),
        });
        let change = made.result.unwrap().value.change.name;
        let v = envelope::reply(ws.artifacts(&change));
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
        let v = envelope::reply(ws.artifacts("nope"));
        assert_eq!(v["error"]["kind"], "UnknownChange");
    }

    #[test]
    fn tickets_list_returns_the_envelope_of_the_list() {
        let (_dir, ws) = workspace();
        let v = envelope::reply(ws.tickets_list());
        assert_eq!(v["data"]["tickets"].as_array().unwrap().len(), 0);
        ws.repo_add("api", "https://example.com/api.git", None, "main")
            .unwrap();
        ws.tickets_new(&daiku_core::tickets::TicketNewOptions {
            typ: "task".into(),
            title: "Fix typo".into(),
            parent: String::new(),
            repo: "api".into(),
            depends_on: vec![],
            requirements: vec![],
            inbox: true,
        })
        .unwrap();
        let v = envelope::reply(ws.tickets_list());
        let tickets = v["data"]["tickets"].as_array().unwrap();
        assert_eq!(tickets.len(), 1);
        assert_eq!(tickets[0]["title"], "Fix typo");
        assert_eq!(tickets[0]["inbox"], true);
    }

    #[test]
    fn next_returns_the_envelope_of_the_list() {
        let (_dir, ws) = workspace();
        let v = envelope::reply(ws.next());
        assert_eq!(v["data"]["items"].as_array().unwrap().len(), 0, "{v}");
        ws.change_new(&ChangeNewOptions {
            title: "Auth".into(),
            repos: vec![],
            rev: String::new(),
            body: "goal".into(),
            idea: 0,
            version: "dev".into(),
        })
        .result
        .unwrap();
        ws.gate("intake", "await-approval", "", false).unwrap();
        let v = envelope::reply(ws.next());
        assert_eq!(v["data"]["items"][0]["kind"], "approve", "{v}");
        assert_eq!(v["data"]["items"][0]["phase"], "intake", "{v}");
    }

    /// A plan with an `intake` and a `research` folder, ready for files.
    fn plan(ws: &Workspace) -> String {
        let made = ws.change_new(&ChangeNewOptions {
            title: "Auth".into(),
            repos: vec![],
            rev: String::new(),
            body: "goal".into(),
            idea: 0,
            version: "dev".into(),
        });
        made.result.unwrap().value.change.name
    }

    #[test]
    fn read_artifact_opens_an_esc_named_file_by_its_escaped_path() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        put(
            &dir,
            &format!("plan/01_research/{change}/a\u{1b}b.md"),
            b"x\x1b[31m\nbody\n",
        );
        let v = read_listed(
            &ws,
            &change,
            &format!("plan/01_research/{change}/a\\x1bb.md"),
        );
        assert_eq!(v["data"], "x\\x1b[31m\nbody\n", "{v}");
        // The intake lists too, by its plain path.
        let list = ws.artifacts(&change).unwrap().value;
        let intake = list
            .artifacts
            .iter()
            .find(|a| a.phase == "intake")
            .unwrap()
            .path
            .clone();
        let body = read_listed(&ws, &change, &intake);
        assert!(body["data"].as_str().unwrap().ends_with("goal\n"), "{body}");
    }

    #[test]
    fn read_artifact_refuses_an_unlisted_path() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        put(&dir, "secret.md", b"no");
        for path in [
            "secret.md",
            "../secret.md",
            "STATE.json",
            "",
            "plan/00_intake",
        ] {
            let v = read_listed(&ws, &change, path);
            assert_eq!(v["error"]["kind"], "NotAnArtifact", "{path}: {v}");
            assert!(v.get("data").is_none());
        }
    }

    #[test]
    fn read_artifact_reads_an_other_file_but_not_a_dotfile() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        let spec = format!("plan/specs/{change}");
        put(&dir, &format!("{spec}/make-tile.py"), b"print(1)\n");
        put(&dir, &format!("{spec}/.scratch"), b"no");
        let v = read_listed(&ws, &change, &format!("{spec}/make-tile.py"));
        assert_eq!(v["data"], "print(1)\n", "{v}");
        let v = read_listed(&ws, &change, &format!("{spec}/.scratch"));
        assert_eq!(v["error"]["kind"], "NotAnArtifact", "{v}");
    }

    #[test]
    fn read_artifact_refuses_two_files_with_one_escaped_path() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        // A literal backslash-x1b and a real ESC both show as `a\x1bb.md`.
        put(
            &dir,
            &format!("plan/01_research/{change}/a\\x1bb.md"),
            b"one",
        );
        put(
            &dir,
            &format!("plan/01_research/{change}/a\u{1b}b.md"),
            b"two",
        );
        let v = read_listed(
            &ws,
            &change,
            &format!("plan/01_research/{change}/a\\x1bb.md"),
        );
        assert_eq!(v["error"]["kind"], "AmbiguousArtifact", "{v}");
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_artifact_keeps_the_cap_and_unknown_changes() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        put(
            &dir,
            &format!("plan/01_research/{change}/big.md"),
            &vec![b'a'; READ_CAP + 1],
        );
        let v = read_listed(&ws, &change, &format!("plan/01_research/{change}/big.md"));
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        put(
            &dir,
            &format!("plan/01_research/{change}/bin.md"),
            b"\xff\xfe a",
        );
        let v = read_listed(&ws, &change, &format!("plan/01_research/{change}/bin.md"));
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
        let v = read_listed(&ws, "nope", "x");
        assert_eq!(v["error"]["kind"], "UnknownChange");
    }

    #[test]
    fn idea_list_and_adr_list_return_their_envelopes() {
        let (_dir, ws) = workspace();
        let v = envelope::reply(ws.idea_list());
        assert_eq!(v["data"].as_array().map(Vec::len), Some(0), "{v}");
        let v = envelope::reply(ws.adr_list());
        assert_eq!(v["data"].as_array().map(Vec::len), Some(0), "{v}");
    }

    /// `refuse` answers an unopened root with this Failure before core runs.
    #[test]
    fn an_unopened_root_is_the_not_open_failure() {
        let v = envelope::not_open("/somewhere/else");
        assert_eq!(v["error"]["kind"], "NotOpen");
        assert!(v.get("data").is_none());
    }

    #[test]
    fn read_ticket_opens_an_escaped_path_and_refuses_unlisted_ones() {
        let (dir, ws) = workspace();
        let rel = "plan/specs/a\u{200b}b/tickets/S-1.md";
        put(&dir, rel, b"body");
        let shown = envelope::shown(rel);
        assert_ne!(shown, rel);
        assert_eq!(find_ticket([rel].into_iter(), &shown).unwrap(), rel);

        let none = find_ticket([rel].into_iter(), "a.md").unwrap_err();
        assert_eq!(none["error"]["kind"], "NotATicket");
        let two = find_ticket([rel, shown.as_str()].into_iter(), &shown).unwrap_err();
        assert_eq!(two["error"]["kind"], "AmbiguousTicket");

        put(&dir, "a.md", b"not a ticket");
        let v = read_listed_ticket(&ws, "a.md");
        assert_eq!(v["error"]["kind"], "NotATicket");

        ws.repo_add("api", "https://example.com/api.git", None, "main")
            .unwrap();
        ws.tickets_new(&daiku_core::tickets::TicketNewOptions {
            typ: "task".into(),
            title: "Fix typo".into(),
            parent: String::new(),
            repo: "api".into(),
            depends_on: vec![],
            requirements: vec![],
            inbox: true,
        })
        .unwrap();
        let list = envelope::reply(ws.tickets_list());
        let path = list["data"]["tickets"][0]["path"].as_str().unwrap();
        let v = read_listed_ticket(&ws, path);
        assert!(v["data"].as_str().unwrap().contains("Fix typo"), "{v}");
    }

    /// A sparse file of 64 MiB, which `read_capped` must refuse unread.
    fn put_sparse(dir: &TempDir, rel: &str, head: &[u8]) {
        put(dir, rel, head);
        let f = std::fs::OpenOptions::new()
            .write(true)
            .open(dir.path().join(rel))
            .unwrap();
        f.set_len(64 * 1024 * 1024).unwrap();
    }

    #[test]
    fn read_artifact_refuses_an_over_cap_other_file_by_its_size() {
        let (dir, ws) = workspace();
        let change = plan(&ws);
        let rel = format!("plan/01_research/{change}/huge.bin");
        put_sparse(&dir, &rel, b"x");
        let list = ws.artifacts(&change).unwrap().value;
        assert_eq!(
            list.other,
            vec![rel.clone()],
            "an other file, not a phase file"
        );
        let v = read_listed(&ws, &change, &rel);
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        assert!(v["error"]["message"].as_str().unwrap().contains("64.0 MiB"));
        assert!(v.get("data").is_none());
    }

    /// The kind only: `tickets_list` still loads the ticket whole first (N-0066).
    #[test]
    fn read_ticket_answers_too_large_for_an_over_cap_ticket() {
        let (dir, ws) = workspace();
        ws.repo_add("api", "https://example.com/api.git", None, "main")
            .unwrap();
        ws.tickets_new(&daiku_core::tickets::TicketNewOptions {
            typ: "task".into(),
            title: "Fix typo".into(),
            parent: String::new(),
            repo: "api".into(),
            depends_on: vec![],
            requirements: vec![],
            inbox: true,
        })
        .unwrap();
        let list = envelope::reply(ws.tickets_list());
        let path = list["data"]["tickets"][0]["path"]
            .as_str()
            .unwrap()
            .to_string();
        let head = std::fs::read(dir.path().join(&path)).unwrap();
        put_sparse(&dir, &path, &head);
        let v = read_listed_ticket(&ws, &path);
        assert_eq!(v["error"]["kind"], "TooLarge", "{v}");
        assert!(v["error"]["message"].as_str().unwrap().contains("64.0 MiB"));
    }

    #[test]
    fn read_ticket_answers_not_text_for_a_non_utf8_ticket() {
        let (dir, ws) = workspace();
        ws.repo_add("api", "https://example.com/api.git", None, "main")
            .unwrap();
        ws.tickets_new(&daiku_core::tickets::TicketNewOptions {
            typ: "task".into(),
            title: "Fix typo".into(),
            parent: String::new(),
            repo: "api".into(),
            depends_on: vec![],
            requirements: vec![],
            inbox: true,
        })
        .unwrap();
        let list = envelope::reply(ws.tickets_list());
        let path = list["data"]["tickets"][0]["path"]
            .as_str()
            .unwrap()
            .to_string();
        let mut bytes = std::fs::read(dir.path().join(&path)).unwrap();
        bytes.extend_from_slice(b"\xff\xfe a");
        put(&dir, &path, &bytes);
        let v = read_listed_ticket(&ws, &path);
        assert_eq!(v["error"]["kind"], "NotText", "{v}");
        assert!(v.get("data").is_none());
    }
}
