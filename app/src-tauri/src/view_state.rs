//! `view-state.json`: the open workspaces, recents, selection, tab, focus and window
//! size, kept in the app config folder (design D1-D5). The frontend never touches the
//! file; it goes through the commands. Nothing here takes or writes under a workspace.

use std::fs;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Mutex, MutexGuard};

use serde::{Deserialize, Serialize};

use crate::envelope::shown;

/// Recents hold at most this many roots.
const RECENTS_CAP: usize = 10;
/// Open workspaces hold at most this many roots.
const OPEN_CAP: usize = 32;
const FILE: &str = "view-state.json";

#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Tab {
    Plan,
    #[default]
    Build,
}

#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Focus {
    #[default]
    Split,
    Viewer,
    Board,
}

#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Pane {
    #[default]
    Viewer,
    List,
}

/// Logical pixels.
#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Debug)]
pub struct Size {
    pub width: f64,
    pub height: f64,
}

#[derive(Serialize, Deserialize, Clone, PartialEq, Debug)]
#[serde(default, rename_all = "camelCase")]
pub struct ViewState {
    pub schema: u32,
    /// Raw roots, chip order.
    pub open: Vec<String>,
    /// Raw roots, most recent first, at most 10.
    pub recents: Vec<String>,
    pub selected: Option<String>,
    pub tab: Tab,
    pub focus: Focus,
    pub pane: Pane,
    pub window: Option<Size>,
}

impl Default for ViewState {
    fn default() -> Self {
        ViewState {
            schema: 1,
            open: Vec::new(),
            recents: Vec::new(),
            selected: None,
            tab: Tab::default(),
            focus: Focus::default(),
            pane: Pane::default(),
            window: None,
        }
    }
}

/// A root with what to show for it. `root` is raw and only ever passed back to
/// commands; `name` and `shown` are safe to display (design D6, ADR-0008).
#[derive(Serialize, Clone, PartialEq, Eq, Debug)]
#[serde(rename_all = "camelCase")]
pub struct WorkspaceRef {
    pub root: String,
    pub name: String,
    pub shown: String,
    pub is_workspace: bool,
}

/// Is `root` a daiku workspace? Reads only whether `.daiku/settings.json` is a file
/// (design D7).
pub fn probe(root: &str) -> WorkspaceRef {
    let path = Path::new(root);
    let name = path
        .file_name()
        .map(|n| n.to_string_lossy().into_owned())
        .unwrap_or_else(|| root.to_string());
    WorkspaceRef {
        root: root.to_string(),
        name: shown(&name),
        shown: shown(root),
        is_workspace: path.join(".daiku").join("settings.json").is_file(),
    }
}

pub struct ViewStateStore {
    path: Option<PathBuf>,
    state: Mutex<ViewState>,
    /// Roots the person opened this session, beyond the saved open set: a root
    /// that `probe_workspace` found to be a workspace. Commands that read a
    /// workspace accept only these and the open set (S-0020 security finding 1).
    allowed: Mutex<Vec<String>>,
    /// Set once `load_reply` has probed the saved roots. Until then the saved open
    /// set isn't trusted: it may name folders that are gone or aren't workspaces.
    checked: AtomicBool,
}

fn dedupe(roots: Vec<String>) -> Vec<String> {
    let mut seen: Vec<String> = Vec::new();
    for r in roots {
        if !seen.contains(&r) {
            seen.push(r);
        }
    }
    seen
}

impl ViewStateStore {
    /// An in-memory store that never reads or writes to disk (used for measure builds).
    #[allow(dead_code)]
    pub fn isolated() -> ViewStateStore {
        ViewStateStore {
            path: None,
            state: Mutex::new(ViewState::default()),
            allowed: Mutex::new(Vec::new()),
            checked: AtomicBool::new(true),
        }
    }

    /// Reads `<dir>/view-state.json`. A missing, unreadable or unparseable file gives
    /// the defaults and is left as it is (design D4). Never writes. Does not probe
    /// workspaces so startup is non-blocking (D4).
    #[allow(dead_code)]
    pub fn load(dir: &Path) -> ViewStateStore {
        let path = dir.join(FILE);
        let mut state = fs::read(&path)
            .ok()
            .and_then(|b| serde_json::from_slice::<ViewState>(&b).ok())
            .unwrap_or_default();
        state.open = dedupe(state.open).into_iter().take(OPEN_CAP).collect();
        state.recents = dedupe(state.recents)
            .into_iter()
            .take(RECENTS_CAP)
            .collect();
        let keep = state.selected.take().filter(|s| state.open.contains(s));
        state.selected = keep.or_else(|| state.open.first().cloned());
        ViewStateStore {
            path: Some(path),
            state: Mutex::new(state),
            allowed: Mutex::new(Vec::new()),
            checked: AtomicBool::new(false),
        }
    }

    /// The state with the roots that aren't workspaces dropped, and a ref for each
    /// root kept (open, then recents, without repeats). Each root is probed once,
    /// with no lock held, so call this off the main thread. Marks the saved roots as
    /// checked.
    pub fn load_reply(&self) -> (ViewState, Vec<WorkspaceRef>) {
        self.load_reply_with(probe)
    }

    fn load_reply_with(
        &self,
        probe: impl Fn(&str) -> WorkspaceRef,
    ) -> (ViewState, Vec<WorkspaceRef>) {
        let (open, recents) = {
            let state = self.lock();
            (
                dedupe(state.open.clone())
                    .into_iter()
                    .take(OPEN_CAP)
                    .collect::<Vec<_>>(),
                dedupe(state.recents.clone())
                    .into_iter()
                    .take(RECENTS_CAP)
                    .collect::<Vec<_>>(),
            )
        };
        let roots = dedupe(open.into_iter().chain(recents).collect());
        let refs: Vec<WorkspaceRef> = roots.iter().map(|r| probe(r)).collect();
        let state = self.apply(&refs);
        (state, refs.into_iter().filter(|r| r.is_workspace).collect())
    }

    /// Drops the open and recent roots that `refs` says aren't workspaces, fixes the
    /// selection and marks the store checked. It filters the state as it is now, so a
    /// root saved since the probe (no ref) is kept.
    fn apply(&self, refs: &[WorkspaceRef]) -> ViewState {
        let is_workspace = |r: &String| {
            refs.iter()
                .find(|w| &w.root == r)
                .is_none_or(|w| w.is_workspace)
        };
        let mut state = self.lock();
        state.open = dedupe(std::mem::take(&mut state.open))
            .into_iter()
            .take(OPEN_CAP)
            .filter(is_workspace)
            .collect();
        state.recents = dedupe(std::mem::take(&mut state.recents))
            .into_iter()
            .take(RECENTS_CAP)
            .filter(is_workspace)
            .collect();
        let keep = state.selected.take().filter(|s| state.open.contains(s));
        state.selected = keep.or_else(|| state.open.first().cloned());
        self.checked.store(true, Ordering::SeqCst);
        state.clone()
    }

    fn lock(&self) -> MutexGuard<'_, ViewState> {
        self.state.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// Records a root the person opened this session (a probe that found a
    /// workspace), so commands accept it before the next save lands.
    pub fn allow(&self, root: &str) {
        let mut allowed = self.allowed.lock().unwrap_or_else(|e| e.into_inner());
        if !allowed.iter().any(|r| r == root) {
            allowed.push(root.to_string());
        }
    }

    /// Whether a command may read the workspace at `root`: it was opened this session,
    /// or (once `load_reply` has checked the saved roots) it's in the open set.
    pub fn allows(&self, root: &str) -> bool {
        self.allowed
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .iter()
            .any(|r| r == root)
            || (self.checked.load(Ordering::SeqCst) && self.lock().open.iter().any(|r| r == root))
    }

    /// A copy of the current state.
    pub fn current(&self) -> ViewState {
        self.lock().clone()
    }

    /// Replaces everything but the stored window size, then writes.
    pub fn save(&self, mut view: ViewState) {
        let mut state = self.lock();
        view.window = state.window;
        *state = view;
        self.write(&state);
    }

    /// Updates the window size in memory only.
    pub fn set_window(&self, size: Size) {
        self.lock().window = Some(size);
    }

    /// Writes the current state.
    pub fn flush(&self) {
        let state = self.lock();
        self.write(&state);
    }

    /// Atomic write (design D3): a temp file beside the target, then rename. A
    /// failure is logged and ignored: view state is a convenience. If `path` is
    /// `None` (an isolated store), writes are a no-op.
    fn write(&self, state: &ViewState) {
        let Some(path) = &self.path else {
            return;
        };
        if let Err(e) = self.try_write(path, state) {
            eprintln!("daiku-app: couldn't write {}: {e}", path.display());
        }
    }

    fn try_write(&self, path: &Path, state: &ViewState) -> std::io::Result<()> {
        let dir = path.parent().unwrap_or(Path::new("."));
        fs::create_dir_all(dir)?;
        let tmp = dir.join(format!("{FILE}.tmp"));
        let json = serde_json::to_vec_pretty(state).map_err(std::io::Error::other)?;
        fs::write(&tmp, json)?;
        fs::rename(&tmp, path)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use tempfile::TempDir;

    fn workspace(parent: &Path, name: &str) -> String {
        let root = parent.join(name);
        fs::create_dir_all(root.join(".daiku")).unwrap();
        fs::write(root.join(".daiku/settings.json"), "{}").unwrap();
        root.to_string_lossy().into_owned()
    }

    fn names(dir: &Path) -> Vec<String> {
        let mut v: Vec<String> = fs::read_dir(dir)
            .unwrap()
            .map(|e| e.unwrap().file_name().to_string_lossy().into_owned())
            .collect();
        v.sort();
        v
    }

    #[test]
    fn missing_file_gives_defaults_and_writes_nothing() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path());
        assert_eq!(store.current(), ViewState::default());
        assert!(names(cfg.path()).is_empty());
    }

    #[test]
    fn corrupt_file_gives_defaults_and_is_untouched() {
        let cfg = TempDir::new().unwrap();
        let bytes: &[u8] = b"{ not json \xff\xfe";
        fs::write(cfg.path().join(FILE), bytes).unwrap();
        let store = ViewStateStore::load(cfg.path());
        assert_eq!(store.current(), ViewState::default());
        assert_eq!(fs::read(cfg.path().join(FILE)).unwrap(), bytes);
    }

    #[test]
    fn round_trip_keeps_everything() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let b = workspace(ws.path(), "b");
        let store = ViewStateStore::load(cfg.path());
        store.set_window(Size {
            width: 1100.0,
            height: 700.0,
        });
        let view = ViewState {
            open: vec![a.clone(), b.clone()],
            recents: vec![b.clone(), a.clone()],
            selected: Some(b.clone()),
            tab: Tab::Plan,
            focus: Focus::Board,
            pane: Pane::List,
            ..ViewState::default()
        };
        store.save(view);
        let want = store.current();
        assert_eq!(
            want.window,
            Some(Size {
                width: 1100.0,
                height: 700.0
            })
        );
        let again = ViewStateStore::load(cfg.path());
        assert_eq!(again.current(), want);
        assert_eq!(names(cfg.path()), vec![FILE.to_string()]);
    }

    #[test]
    fn load_reply_drops_gone_and_non_workspaces_and_moves_selected() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let gone = workspace(ws.path(), "gone");
        let real = workspace(ws.path(), "real");
        let plain = ws.path().join("plain");
        fs::create_dir(&plain).unwrap();
        let plain = plain.to_string_lossy().into_owned();
        fs::remove_dir_all(&gone).unwrap();
        let view = ViewState {
            open: vec![gone.clone(), plain.clone(), real.clone(), real.clone()],
            recents: vec![gone.clone(), real.clone(), plain],
            selected: Some(gone),
            ..ViewState::default()
        };
        fs::write(cfg.path().join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let store = ViewStateStore::load(cfg.path());
        let (got, refs) = store.load_reply();
        assert_eq!(refs.len(), 1);
        assert_eq!(refs[0].root, real);
        assert_eq!(got.open, vec![real.clone()]);
        assert_eq!(got.recents, vec![real.clone()]);
        assert_eq!(got.selected, Some(real));
    }

    #[test]
    fn load_reply_leaves_no_selection_when_nothing_is_open() {
        let cfg = TempDir::new().unwrap();
        let view = ViewState {
            open: vec!["/no/such/folder".into()],
            selected: Some("/no/such/folder".into()),
            ..ViewState::default()
        };
        fs::write(cfg.path().join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let (got, _) = ViewStateStore::load(cfg.path()).load_reply();
        assert!(got.open.is_empty());
        assert_eq!(got.selected, None);
    }

    #[test]
    fn save_keeps_the_stored_window() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path());
        store.set_window(Size {
            width: 900.0,
            height: 600.0,
        });
        store.save(ViewState {
            window: Some(Size {
                width: 1.0,
                height: 2.0,
            }),
            ..ViewState::default()
        });
        let want = Some(Size {
            width: 900.0,
            height: 600.0,
        });
        assert_eq!(store.current().window, want);
        assert_eq!(ViewStateStore::load(cfg.path()).current().window, want);
    }

    #[test]
    fn probe_shows_a_visible_escape_and_keeps_the_root() {
        let ws = TempDir::new().unwrap();
        let root = ws.path().join("we\u{1b}ird");
        fs::create_dir(&root).unwrap();
        let raw = root.to_string_lossy().into_owned();
        let got = probe(&raw);
        assert_eq!(got.root, raw);
        assert_eq!(got.name, "we\\x1bird");
        assert!(got.shown.ends_with("we\\x1bird"));
        assert!(!got.shown.contains('\u{1b}'));
        assert!(!got.is_workspace);
    }

    #[test]
    fn probe_of_a_workspace_and_a_plain_folder() {
        let ws = TempDir::new().unwrap();
        let real = workspace(ws.path(), "real");
        assert!(probe(&real).is_workspace);
        assert_eq!(probe(&real).name, "real");
        assert!(!probe(&ws.path().to_string_lossy()).is_workspace);
    }

    #[test]
    fn save_writes_nothing_under_a_workspace() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let before = names(Path::new(&a));
        let before_daiku = names(&Path::new(&a).join(".daiku"));
        let store = ViewStateStore::load(cfg.path());
        store.save(ViewState {
            open: vec![a.clone()],
            recents: vec![a.clone()],
            selected: Some(a.clone()),
            ..ViewState::default()
        });
        store.flush();
        assert_eq!(names(Path::new(&a)), before);
        assert_eq!(names(&Path::new(&a).join(".daiku")), before_daiku);
        assert_eq!(names(ws.path()), vec!["a".to_string()]);
    }

    #[test]
    fn allows_only_open_or_opened_roots() {
        let dir = tempfile::TempDir::new().unwrap();
        let ws = workspace(dir.path(), "ws");
        let store = ViewStateStore::load(&dir.path().join("cfg"));
        assert!(!store.allows(&ws));
        assert!(!store.allows("/"));
        store.allow(&ws);
        assert!(store.allows(&ws));
        assert!(!store.allows("/"));
        store.load_reply();
        let other = workspace(dir.path(), "other");
        let mut view = store.current();
        view.open = vec![other.clone()];
        store.save(view);
        assert!(store.allows(&other));
    }

    #[test]
    fn open_cap_truncates_to_thirty_two() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let roots: Vec<String> = (0..40)
            .map(|i| workspace(ws.path(), &format!("ws{i}")))
            .collect();
        let view = ViewState {
            open: roots,
            ..ViewState::default()
        };
        fs::write(cfg.path().join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let store = ViewStateStore::load(cfg.path());
        assert_eq!(store.current().open.len(), 32);
        assert_eq!(store.load_reply().0.open.len(), 32);
    }

    #[test]
    fn load_does_not_probe_filesystem() {
        let cfg = TempDir::new().unwrap();
        let view = ViewState {
            open: vec!["/non/existent/path/ws".to_string()],
            ..ViewState::default()
        };
        fs::write(cfg.path().join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let store = ViewStateStore::load(cfg.path());
        assert_eq!(
            store.current().open,
            vec!["/non/existent/path/ws".to_string()]
        );
        assert!(store.load_reply().0.open.is_empty());
    }

    #[test]
    fn isolated_store_never_reads_or_writes_file() {
        let store = ViewStateStore::isolated();
        assert_eq!(store.current(), ViewState::default());
        store.set_window(Size {
            width: 1000.0,
            height: 600.0,
        });
        store.save(ViewState {
            open: vec!["/some/root".to_string()],
            ..ViewState::default()
        });
        store.flush();
        assert_eq!(store.current().open, vec!["/some/root".to_string()]);
    }

    #[test]
    fn load_reply_probes_each_root_once() {
        use std::cell::Cell;
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let b = workspace(ws.path(), "b");
        let view = ViewState {
            open: vec![a.clone(), b.clone(), a.clone()],
            recents: vec![b.clone(), a.clone()],
            ..ViewState::default()
        };
        fs::write(cfg.path().join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let store = ViewStateStore::load(cfg.path());
        let calls = Cell::new(0);
        let (state, refs) = store.load_reply_with(|r| {
            calls.set(calls.get() + 1);
            probe(r)
        });
        assert_eq!(calls.get(), 2);
        assert_eq!(
            refs.iter().map(|r| r.root.clone()).collect::<Vec<_>>(),
            vec![a.clone(), b.clone()]
        );
        assert_eq!(state.open, vec![a, b]);
    }

    #[test]
    fn allows_refuses_a_saved_root_until_load_reply() {
        let dir = TempDir::new().unwrap();
        let cfg = dir.path().join("cfg");
        let ws = workspace(dir.path(), "ws");
        let view = ViewState {
            open: vec![ws.clone()],
            ..ViewState::default()
        };
        fs::create_dir_all(&cfg).unwrap();
        fs::write(cfg.join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        let store = ViewStateStore::load(&cfg);
        assert!(!store.allows(&ws));
        store.load_reply();
        assert!(store.allows(&ws));
        assert!(ViewStateStore::isolated().checked.load(Ordering::SeqCst));
    }

    #[test]
    fn apply_keeps_a_root_saved_after_the_probe() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let late = "/saved/after/the/probe".to_string();
        let store = ViewStateStore::load(cfg.path());
        let refs = vec![probe(&a)];
        store.save(ViewState {
            open: vec![a.clone(), late.clone()],
            selected: Some(late.clone()),
            ..ViewState::default()
        });
        let got = store.apply(&refs);
        assert_eq!(got.open, vec![a, late.clone()]);
        assert_eq!(got.selected, Some(late));
        assert_eq!(store.current(), got);
    }
}
