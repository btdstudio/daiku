//! `view-state.json`: the open workspaces, recents, selection, tab, focus and window
//! size, kept in the app config folder (design D1-D5). The frontend never touches the
//! file; it goes through the commands. Nothing here takes or writes under a workspace.

use std::fs;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Condvar, Mutex, MutexGuard};
use std::thread;
use std::time::{Duration, Instant};

use serde::de::DeserializeOwned;
use serde::{Deserialize, Deserializer, Serialize};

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
    Terminal,
}

#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Pane {
    #[default]
    Viewer,
    List,
    Terminal,
}

/// Reads a field, falling back to `T::default()` when its value doesn't parse, so an
/// unknown value costs that field and not the whole file.
fn or_default<'de, D, T>(d: D) -> Result<T, D::Error>
where
    D: Deserializer<'de>,
    T: DeserializeOwned + Default,
{
    let v = serde_json::Value::deserialize(d)?;
    Ok(serde_json::from_value(v).unwrap_or_default())
}

/// The narrowest a saved terminal width can be (S-0028).
const TERMINAL_MIN: u32 = 360;
/// The narrowest a saved list width can be.
const LIST_MIN: u32 = 260;
/// The widest a saved pane width can be.
const WIDTH_MAX: u32 = 4000;

/// A number rounded to whole pixels when it is in `min..=WIDTH_MAX`, else `None`.
fn width_in<'de, D: Deserializer<'de>>(d: D, min: u32) -> Result<Option<u32>, D::Error> {
    let v = serde_json::Value::deserialize(d)?;
    let w = v.as_f64().filter(|n| n.is_finite()).map(f64::round);
    Ok(
        w.filter(|n| *n >= f64::from(min) && *n <= f64::from(WIDTH_MAX))
            .map(|n| n as u32),
    )
}

fn terminal_width<'de, D: Deserializer<'de>>(d: D) -> Result<Option<u32>, D::Error> {
    width_in(d, TERMINAL_MIN)
}

fn list_width<'de, D: Deserializer<'de>>(d: D) -> Result<Option<u32>, D::Error> {
    width_in(d, LIST_MIN)
}

/// The terminal pane: a saved width (`None` is the fold's default) and a collapsed flag.
#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(default)]
pub struct TerminalSize {
    #[serde(deserialize_with = "terminal_width")]
    pub width: Option<u32>,
    #[serde(deserialize_with = "or_default")]
    pub collapsed: bool,
}

/// The list pane: as the terminal, with its own minimum.
#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(default)]
pub struct ListSize {
    #[serde(deserialize_with = "list_width")]
    pub width: Option<u32>,
    #[serde(deserialize_with = "or_default")]
    pub collapsed: bool,
}

/// A bool when the value is one, else `true`: a missing or bad flag reads collapsed.
fn or_true<'de, D: Deserializer<'de>>(d: D) -> Result<bool, D::Error> {
    let v = serde_json::Value::deserialize(d)?;
    Ok(v.as_bool().unwrap_or(true))
}

/// Board's own terminal (N-0049): as the terminal pane, but it starts collapsed.
#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Eq, Debug)]
#[serde(default)]
pub struct BoardSize {
    #[serde(deserialize_with = "terminal_width")]
    pub width: Option<u32>,
    #[serde(deserialize_with = "or_true")]
    pub collapsed: bool,
}

impl Default for BoardSize {
    fn default() -> Self {
        Self {
            width: None,
            collapsed: true,
        }
    }
}

/// The viewer has no width: it is the remainder.
#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(default)]
pub struct Collapsed {
    #[serde(deserialize_with = "or_default")]
    pub collapsed: bool,
}

/// Pane widths and collapsed flags in logical pixels (S-0028). Validated per field.
#[derive(Serialize, Deserialize, Clone, Copy, Default, PartialEq, Eq, Debug)]
#[serde(default)]
pub struct Panes {
    #[serde(deserialize_with = "or_default")]
    pub terminal: TerminalSize,
    #[serde(deserialize_with = "or_default")]
    pub list: ListSize,
    #[serde(deserialize_with = "or_default")]
    pub viewer: Collapsed,
    #[serde(deserialize_with = "or_default")]
    pub board: BoardSize,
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
    #[serde(default, deserialize_with = "or_default")]
    pub tab: Tab,
    #[serde(default, deserialize_with = "or_default")]
    pub focus: Focus,
    #[serde(default, deserialize_with = "or_default")]
    pub pane: Pane,
    pub window: Option<Size>,
    #[serde(deserialize_with = "or_default")]
    pub panes: Panes,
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
            panes: Panes::default(),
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

/// The most a load waits for the probes, in all. A root that misses it stays held.
const PROBE_DEADLINE: Duration = Duration::from_millis(500);
/// The most probes in flight at once. A launch can probe every saved root, with room to spare.
const PROBE_LIMIT: usize = OPEN_CAP + RECENTS_CAP + 22;
const _: () = assert!(PROBE_LIMIT > OPEN_CAP + RECENTS_CAP);

/// The outcome of probing one root within the deadline.
#[derive(Debug)]
enum Settled {
    Done(WorkspaceRef),
    /// Still being probed, or the probe couldn't start.
    Pending,
}

type Probe = Arc<dyn Fn(&str) -> WorkspaceRef + Send + Sync>;

/// Where a shared probe stands.
enum Outcome {
    Running,
    /// Answered before its deadline.
    Found(WorkspaceRef),
    /// Missed its deadline, panicked or never started. Nobody may read a result.
    Gone,
}

/// One probe in flight, shared by every load that reaches its root before it ends.
struct InFlight {
    root: String,
    /// The deadline of the load that started the probe. Joiners wait no longer.
    end: Instant,
    outcome: Mutex<Outcome>,
    done: Condvar,
}

/// Owns a probe's cell for its thread. On drop, even by a panic, it frees any
/// waiters and removes the cell from `probing`.
struct Slot {
    probing: Arc<Mutex<Vec<Arc<InFlight>>>>,
    cell: Arc<InFlight>,
}

impl Slot {
    /// Records the result, but only if it beat the deadline (R5).
    fn finish(&self, found: WorkspaceRef) {
        let mut outcome = locked(&self.cell.outcome);
        if matches!(*outcome, Outcome::Running) {
            *outcome = if Instant::now() <= self.cell.end {
                Outcome::Found(found)
            } else {
                Outcome::Gone
            };
        }
        self.cell.done.notify_all();
    }
}

impl Drop for Slot {
    fn drop(&mut self) {
        {
            let mut outcome = locked(&self.cell.outcome);
            if matches!(*outcome, Outcome::Running) {
                *outcome = Outcome::Gone;
            }
            self.cell.done.notify_all();
        }
        locked(&self.probing).retain(|c| !Arc::ptr_eq(c, &self.cell));
    }
}

/// Three sets say which roots commands may read:
/// - held: saved at load and not yet checked. Never allowed.
/// - trusted: open roots that `load_reply` found to be workspaces.
/// - allowed: roots the person picked this session.
pub struct ViewStateStore {
    path: Option<PathBuf>,
    state: Mutex<ViewState>,
    /// Roots the person opened this session: a root that `probe_workspace` found
    /// to be a workspace. Always allowed (S-0020 security finding 1).
    allowed: Mutex<Vec<String>>,
    /// Saved roots that a probe found to be workspaces. Allowed while still open.
    trusted: Mutex<Vec<String>>,
    /// Saved roots whose probe hasn't settled. They stay in the stored state, but
    /// the page never sees them and no command reads them (N-0026).
    held: Mutex<Vec<String>>,
    /// Probes in flight: at most one per root, at most `limit` in all. A load that
    /// reaches a root already here joins the probe instead of skipping the root.
    probing: Arc<Mutex<Vec<Arc<InFlight>>>>,
    deadline: Duration,
    limit: usize,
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

fn locked<T>(m: &Mutex<T>) -> MutexGuard<'_, T> {
    m.lock().unwrap_or_else(|e| e.into_inner())
}

impl ViewStateStore {
    /// An in-memory store that never reads or writes to disk (used for measure builds).
    #[allow(dead_code)]
    pub fn isolated() -> ViewStateStore {
        ViewStateStore {
            path: None,
            state: Mutex::new(ViewState::default()),
            allowed: Mutex::new(Vec::new()),
            trusted: Mutex::new(Vec::new()),
            held: Mutex::new(Vec::new()),
            probing: Arc::new(Mutex::new(Vec::new())),
            deadline: PROBE_DEADLINE,
            limit: PROBE_LIMIT,
        }
    }

    /// Reads `<dir>/view-state.json`. A missing, unreadable or unparseable file gives
    /// the defaults and is left as it is (design D4). Never writes. Does not probe
    /// workspaces so startup is non-blocking (D4). Every saved root starts held.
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
        let held = dedupe(state.open.iter().chain(&state.recents).cloned().collect());
        ViewStateStore {
            path: Some(path),
            state: Mutex::new(state),
            allowed: Mutex::new(Vec::new()),
            trusted: Mutex::new(Vec::new()),
            held: Mutex::new(held),
            probing: Arc::new(Mutex::new(Vec::new())),
            deadline: PROBE_DEADLINE,
            limit: PROBE_LIMIT,
        }
    }

    #[cfg(test)]
    fn with_deadline(mut self, deadline: Duration) -> ViewStateStore {
        self.deadline = deadline;
        self
    }

    #[cfg(test)]
    fn with_limit(mut self, limit: usize) -> ViewStateStore {
        self.limit = limit;
        self
    }

    /// The state the page may see, and a ref for each workspace root among the
    /// saved roots (open, then recents, without repeats). The state leaves out the
    /// roots that are dropped, and the ones whose probe didn't settle within the
    /// deadline (those stay held). Probes run on their own threads, with no lock
    /// held, so call this off the main thread.
    pub fn load_reply(&self) -> (ViewState, Vec<WorkspaceRef>) {
        self.load_reply_with(Arc::new(probe))
    }

    fn load_reply_with(&self, probe: Probe) -> (ViewState, Vec<WorkspaceRef>) {
        let roots = {
            let state = self.lock();
            dedupe(
                dedupe(state.open.clone())
                    .into_iter()
                    .take(OPEN_CAP)
                    .chain(dedupe(state.recents.clone()).into_iter().take(RECENTS_CAP))
                    .collect(),
            )
        };
        let settled = self.probe_bounded(&roots, probe);
        let state = self.apply(&settled);
        let refs = settled
            .into_iter()
            .filter_map(|s| match s {
                Settled::Done(r) if r.is_workspace => Some(r),
                _ => None,
            })
            .collect();
        (self.visible(&state), refs)
    }

    /// Probes each root on its own thread and waits for them until a deadline. A
    /// root already being probed joins that probe and waits only until its
    /// deadline, which can be a few ms past this load's. A root past the `limit`
    /// in flight isn't probed at all: it's `Pending`, in list order. A late
    /// result is thrown away, so a probe can't add trust after its deadline.
    fn probe_bounded(&self, roots: &[String], probe: Probe) -> Vec<Settled> {
        let end = Instant::now() + self.deadline;
        let cells: Vec<Option<Arc<InFlight>>> = roots
            .iter()
            .map(|root| {
                let mut set = locked(&self.probing);
                if let Some(cell) = set.iter().find(|c| &c.root == root) {
                    return Some(Arc::clone(cell));
                }
                if set.len() >= self.limit {
                    return None;
                }
                let cell = Arc::new(InFlight {
                    root: root.clone(),
                    end,
                    outcome: Mutex::new(Outcome::Running),
                    done: Condvar::new(),
                });
                set.push(Arc::clone(&cell));
                let slot = Slot {
                    probing: Arc::clone(&self.probing),
                    cell: Arc::clone(&cell),
                };
                let probe = Arc::clone(&probe);
                // A failed spawn drops the closure and its slot, which takes
                // `probing`, so release the lock first.
                drop(set);
                let _ = thread::Builder::new()
                    .name("daiku-probe".into())
                    .spawn(move || {
                        let found = probe(&slot.cell.root);
                        slot.finish(found);
                    });
                Some(cell)
            })
            .collect();
        cells
            .into_iter()
            .map(|cell| {
                let Some(cell) = cell else {
                    return Settled::Pending;
                };
                let wait = cell.end.saturating_duration_since(Instant::now());
                let guard = locked(&cell.outcome);
                let guard = cell
                    .done
                    .wait_timeout_while(guard, wait, |o| matches!(o, Outcome::Running))
                    .unwrap_or_else(|e| e.into_inner())
                    .0;
                match &*guard {
                    Outcome::Found(r) => Settled::Done(r.clone()),
                    _ => Settled::Pending,
                }
            })
            .collect()
    }

    /// Probes one root through the same guard and deadline.
    /// A root already being probed gets that probe's result. `Err("still checking
    /// ...")` if the probe misses its deadline or the limit is reached.
    pub fn probe_one(&self, root: &str) -> Result<WorkspaceRef, String> {
        self.probe_one_with(root, Arc::new(probe))
    }

    fn probe_one_with(&self, root: &str, probe: Probe) -> Result<WorkspaceRef, String> {
        match self.probe_bounded(&[root.to_string()], probe).pop() {
            Some(Settled::Done(r)) => Ok(r),
            _ => Err(format!("still checking {}", shown(root))),
        }
    }

    /// Applies the probe results to the stored state. A workspace root is trusted
    /// if it's open, and no longer held. A root that isn't a workspace is dropped
    /// from open, recents and held. A pending root stays held. It filters the state
    /// as it is now, so a root saved since the probe (no result, not held) is kept.
    /// Returns the full state, held roots included.
    fn apply(&self, settled: &[Settled]) -> ViewState {
        let mut state = self.lock();
        let mut held = locked(&self.held);
        let mut trusted = locked(&self.trusted);
        let mut dropped: Vec<&str> = Vec::new();
        for s in settled {
            let Settled::Done(r) = s else { continue };
            held.retain(|h| h != &r.root);
            if !r.is_workspace {
                dropped.push(&r.root);
            } else if state.open.contains(&r.root) && !trusted.contains(&r.root) {
                trusted.push(r.root.clone());
            }
        }
        let keep = |r: &String| !dropped.contains(&r.as_str());
        state.open = dedupe(std::mem::take(&mut state.open))
            .into_iter()
            .take(OPEN_CAP)
            .filter(keep)
            .collect();
        state.recents = dedupe(std::mem::take(&mut state.recents))
            .into_iter()
            .take(RECENTS_CAP)
            .filter(keep)
            .collect();
        let sel = state.selected.take().filter(|s| state.open.contains(s));
        state.selected = sel.or_else(|| state.open.first().cloned());
        state.clone()
    }

    /// `state` without the held roots, with the selection moved off a held root.
    fn visible(&self, state: &ViewState) -> ViewState {
        let held = locked(&self.held).clone();
        let mut view = state.clone();
        view.open.retain(|r| !held.contains(r));
        view.recents.retain(|r| !held.contains(r));
        let sel = view.selected.take().filter(|s| view.open.contains(s));
        view.selected = sel.or_else(|| view.open.first().cloned());
        view
    }

    fn lock(&self) -> MutexGuard<'_, ViewState> {
        locked(&self.state)
    }

    /// Records a root the person opened this session (a probe that found a
    /// workspace), so commands accept it before the next save lands. It's no
    /// longer held.
    pub fn allow(&self, root: &str) {
        locked(&self.held).retain(|r| r != root);
        let mut allowed = locked(&self.allowed);
        if !allowed.iter().any(|r| r == root) {
            allowed.push(root.to_string());
        }
    }

    /// Whether a command may read the workspace at `root`: it was opened this
    /// session, or it was checked by `load_reply` and is still in the open set. A
    /// held root is never allowed.
    pub fn allows(&self, root: &str) -> bool {
        if locked(&self.allowed).iter().any(|r| r == root) {
            return true;
        }
        let trusted = locked(&self.trusted).iter().any(|r| r == root);
        trusted && self.lock().open.iter().any(|r| r == root)
    }

    /// A copy of the current state, held roots included.
    pub fn current(&self) -> ViewState {
        self.lock().clone()
    }

    /// Replaces everything but the stored window size, then writes. The page can't
    /// add trust: its open roots are kept only if allowed or trusted. Held roots
    /// are put back, so an unchecked root isn't lost.
    pub fn save(&self, view: ViewState) {
        let mut state = self.lock();
        let held = locked(&self.held).clone();
        let ok =
            |r: &String| locked(&self.allowed).contains(r) || locked(&self.trusted).contains(r);
        let open = merge_held(
            &state.open,
            &held,
            dedupe(view.open).into_iter().filter(ok).collect(),
            OPEN_CAP,
        );
        let recents = merge_held(&state.recents, &held, dedupe(view.recents), RECENTS_CAP);
        let sel = view.selected.filter(|s| open.contains(s) && ok(s));
        let selected = sel.or_else(|| open.iter().find(|r| ok(r)).cloned());
        *state = ViewState {
            open,
            recents,
            selected,
            window: state.window,
            ..view
        };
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
            eprintln!("daiku-desktop: couldn't write {}: {e}", path.display());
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

/// Merges the page's `kept` roots with the stored list. Held roots keep their
/// stored slots; the page's roots fill the other slots in the page's order, then
/// the rest follow. Over `cap`, page roots are cut from the end first, so a held
/// root is never dropped for a page root.
fn merge_held(stored: &[String], held: &[String], kept: Vec<String>, cap: usize) -> Vec<String> {
    let mut page = kept.into_iter().filter(|r| !held.contains(r));
    let mut out: Vec<(String, bool)> = Vec::new();
    for r in stored {
        if held.contains(r) {
            if !out.iter().any(|(o, _)| o == r) {
                out.push((r.clone(), true));
            }
        } else if let Some(p) = page.next() {
            out.push((p, false));
        }
    }
    out.extend(page.map(|p| (p, false)));
    while out.len() > cap {
        match out.iter().rposition(|(_, h)| !h) {
            Some(i) => out.remove(i),
            None => {
                out.truncate(cap);
                break;
            }
        };
    }
    out.into_iter().map(|(r, _)| r).collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::mpsc;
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
        // Save keeps only allowed or trusted roots (N-0026), so allow them first.
        store.allow(&a);
        store.allow(&b);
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
    fn terminal_values_round_trip_with_schema_one() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path());
        store.save(ViewState {
            focus: Focus::Terminal,
            pane: Pane::Terminal,
            ..ViewState::default()
        });
        let want = store.current();
        assert_eq!(
            (want.focus, want.pane, want.schema),
            (Focus::Terminal, Pane::Terminal, 1)
        );
        let text = fs::read_to_string(cfg.path().join(FILE)).unwrap();
        assert!(
            text.contains("\"focus\": \"terminal\"") || text.contains("\"focus\":\"terminal\"")
        );
        assert_eq!(ViewStateStore::load(cfg.path()).current(), want);
    }

    #[test]
    fn unknown_values_cost_only_their_field() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let json = serde_json::json!({
            "schema": 1,
            "open": [a],
            "recents": [a],
            "selected": a,
            "tab": "plan",
            "focus": "sideways",
            "pane": 7,
        });
        fs::write(cfg.path().join(FILE), json.to_string()).unwrap();
        let got = ViewStateStore::load(cfg.path()).current();
        assert_eq!(got.focus, Focus::Split);
        assert_eq!(got.pane, Pane::Viewer);
        assert_eq!(got.tab, Tab::Plan);
        assert_eq!(got.open, vec![a.clone()]);
        assert_eq!(got.recents, vec![a.clone()]);
        assert_eq!(got.selected, Some(a));
    }

    #[test]
    fn a_file_without_the_terminal_values_loads_as_before() {
        let cfg = TempDir::new().unwrap();
        let json = r#"{"schema":1,"open":[],"recents":[],"selected":null,"tab":"build","focus":"board","pane":"list","window":null}"#;
        fs::write(cfg.path().join(FILE), json).unwrap();
        let got = ViewStateStore::load(cfg.path()).current();
        assert_eq!((got.focus, got.pane), (Focus::Board, Pane::List));
    }

    #[test]
    fn saved_split_and_viewer_focus_still_load() {
        let cfg = TempDir::new().unwrap();
        for (saved, want) in [("split", Focus::Split), ("viewer", Focus::Viewer)] {
            let json = format!(
                r#"{{"schema":1,"open":[],"recents":[],"selected":null,"tab":"build","focus":"{saved}","pane":"viewer","window":null}}"#
            );
            fs::write(cfg.path().join(FILE), json).unwrap();
            let got = ViewStateStore::load(cfg.path()).current();
            assert_eq!(got.focus, want);
            assert!(got.panes.board.collapsed);
        }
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
        store.allow(&a); // save filters to allowed or trusted roots (N-0026)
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
        // The page can't add trust by saving (AC1).
        assert!(!store.allows(&other));
        assert!(!store.current().open.contains(&other));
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
        store.allow("/some/root"); // save filters to allowed or trusted roots (N-0026)
        store.save(ViewState {
            open: vec!["/some/root".to_string()],
            ..ViewState::default()
        });
        store.flush();
        assert_eq!(store.current().open, vec!["/some/root".to_string()]);
    }

    #[test]
    fn load_reply_probes_each_root_once() {
        use std::sync::atomic::{AtomicUsize, Ordering};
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
        let calls = Arc::new(AtomicUsize::new(0));
        let n = Arc::clone(&calls);
        let (state, refs) = store.load_reply_with(Arc::new(move |r| {
            n.fetch_add(1, Ordering::SeqCst);
            probe(r)
        }));
        assert_eq!(calls.load(Ordering::SeqCst), 2);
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
    }

    #[test]
    fn apply_keeps_a_root_saved_after_the_probe() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let late = "/saved/after/the/probe".to_string();
        let store = ViewStateStore::load(cfg.path());
        let settled = vec![Settled::Done(probe(&a))];
        // The picker allowed the late root, so save keeps it (N-0026).
        store.allow(&a);
        store.allow(&late);
        store.save(ViewState {
            open: vec![a.clone(), late.clone()],
            selected: Some(late.clone()),
            ..ViewState::default()
        });
        let got = store.apply(&settled);
        assert_eq!(got.open, vec![a, late.clone()]);
        assert_eq!(got.selected, Some(late));
        assert_eq!(store.current(), got);
    }

    /// A store whose saved state has `open` and `recents`,
    /// with a 300 ms probe deadline.
    fn stored(cfg: &Path, open: &[&String], recents: &[&String]) -> ViewStateStore {
        let view = ViewState {
            open: open.iter().map(|r| r.to_string()).collect(),
            recents: recents.iter().map(|r| r.to_string()).collect(),
            ..ViewState::default()
        };
        fs::write(cfg.join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        ViewStateStore::load(cfg).with_deadline(Duration::from_millis(300))
    }

    #[test]
    fn a_saved_root_is_held_until_load_reply_finds_a_workspace() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let store = stored(cfg.path(), &[&a], &[]);
        assert_eq!(*locked(&store.held), vec![a.clone()]);
        assert!(!store.allows(&a));
        store.load_reply();
        assert!(locked(&store.held).is_empty());
        assert!(store.allows(&a));
        assert!(!locked(&store.allowed).contains(&a));
    }

    /// Adds a workspace the page names but nobody probed or allowed.
    fn save_with_extra(store: &ViewStateStore, extra: &str) {
        let mut view = store.current();
        view.open.push(extra.to_string());
        view.tab = Tab::Plan;
        view.focus = Focus::Board;
        view.pane = Pane::List;
        store.save(view);
    }

    #[test]
    fn save_drops_an_untrusted_root_and_keeps_the_rest() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let b = workspace(ws.path(), "b");
        let evil = workspace(ws.path(), "evil");
        let store = stored(cfg.path(), &[&a, &b], &[]);
        store.load_reply();
        save_with_extra(&store, &evil);
        let got = store.current();
        assert_eq!(got.open, vec![a.clone(), b.clone()]);
        assert!(!store.allows(&evil));
        // AC1a: the other changes in the same save are kept.
        assert_eq!(
            (got.tab, got.focus, got.pane),
            (Tab::Plan, Focus::Board, Pane::List)
        );
        assert!(store.allows(&a) && store.allows(&b));
    }

    #[test]
    fn picked_and_checked_roots_both_survive_a_save() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let picked = workspace(ws.path(), "picked");
        let store = stored(cfg.path(), &[&a], &[]);
        store.load_reply();
        store.allow(&picked);
        let mut view = store.current();
        view.open.push(picked.clone());
        view.selected = Some(picked.clone());
        store.save(view);
        assert_eq!(store.current().open, vec![a.clone(), picked.clone()]);
        assert_eq!(store.current().selected, Some(picked.clone()));
        assert!(store.allows(&a) && store.allows(&picked));
        let again = ViewStateStore::load(cfg.path());
        assert_eq!(again.current().open, vec![a, picked]);
    }

    /// A probe that blocks on `gate` for `hung` and answers normally otherwise.
    /// Dropping the sender releases every blocked thread.
    fn hanging(hung: &str) -> (Probe, mpsc::Sender<()>, Arc<std::sync::atomic::AtomicUsize>) {
        use std::sync::atomic::{AtomicUsize, Ordering};
        let (gate, wait) = mpsc::channel::<()>();
        let wait = Mutex::new(wait);
        let calls = Arc::new(AtomicUsize::new(0));
        let (hung, n) = (hung.to_string(), Arc::clone(&calls));
        let f: Probe = Arc::new(move |r: &str| {
            if r == hung {
                n.fetch_add(1, Ordering::SeqCst);
                let _ = wait.lock().unwrap().recv(); // returns on release
            }
            probe(r)
        });
        (f, gate, calls)
    }

    type Gate = Arc<(Mutex<bool>, std::sync::Condvar)>;

    /// A probe that blocks every call on a gate until `release`, safe for many
    /// waiting threads. Records the roots it was called for, in call order.
    fn gated() -> (Probe, Gate, Arc<Mutex<Vec<String>>>) {
        let gate: Gate = Arc::new((Mutex::new(false), std::sync::Condvar::new()));
        let called = Arc::new(Mutex::new(Vec::new()));
        let (g, c) = (Arc::clone(&gate), Arc::clone(&called));
        let f: Probe = Arc::new(move |r: &str| {
            locked(&c).push(r.to_string());
            let mut open = locked(&g.0);
            while !*open {
                open = g.1.wait(open).unwrap_or_else(|e| e.into_inner());
            }
            drop(open);
            probe(r)
        });
        (f, gate, called)
    }

    fn release(gate: &Gate) {
        *locked(&gate.0) = true;
        gate.1.notify_all();
    }

    /// Waits until `probing` is empty, so no probe thread outlives the test.
    fn drained(store: &ViewStateStore) {
        let end = Instant::now() + Duration::from_secs(5);
        while !locked(&store.probing).is_empty() {
            assert!(Instant::now() < end, "probe threads didn't finish");
            thread::sleep(Duration::from_millis(5));
        }
    }

    #[test]
    fn a_held_recent_survives_a_full_page_of_recents() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let hung = workspace(ws.path(), "hung");
        let store = stored(cfg.path(), &[], &[&hung]);
        let (f, gate, _) = hanging(&hung);
        store.load_reply_with(f);
        let mut view = store.current();
        view.recents = (0..10).map(|i| format!("/r/{i}")).collect();
        store.save(view);
        let got = store.current().recents;
        assert!(got.contains(&hung));
        assert!(got.len() <= 10);
        assert_eq!(got[0], hung);
        assert_eq!(
            got[1..],
            (0..9).map(|i| format!("/r/{i}")).collect::<Vec<_>>()[..]
        );
        let on_disk: ViewState =
            serde_json::from_slice(&fs::read(cfg.path().join(FILE)).unwrap()).unwrap();
        assert!(on_disk.recents.contains(&hung));
        drop(gate);
        drained(&store);
    }

    #[test]
    fn a_held_open_root_keeps_its_first_slot() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let hung = workspace(ws.path(), "hung");
        let a = workspace(ws.path(), "a");
        let b = workspace(ws.path(), "b");
        let store = stored(cfg.path(), &[&hung, &a], &[]);
        let (f, gate, _) = hanging(&hung);
        store.load_reply_with(f);
        store.allow(&b);
        let mut view = store.current();
        view.open = vec![b.clone(), a.clone()];
        store.save(view);
        assert_eq!(store.current().open, vec![hung.clone(), b, a]);
        drop(gate);
        drained(&store);
    }

    #[test]
    fn a_hung_root_doesnt_hold_up_the_load_and_stays_held() {
        use std::sync::atomic::Ordering;
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let good = workspace(ws.path(), "good");
        let hung = workspace(ws.path(), "hung");
        let store = stored(cfg.path(), &[&hung, &good], &[]);
        let (f, gate, calls) = hanging(&hung);
        // (a) AC3, AC3a: replies within the 300 ms deadline plus 250 ms.
        let t = Instant::now();
        let (state, refs) = store.load_reply_with(Arc::clone(&f));
        let took = t.elapsed();
        eprintln!("hung-probe load_reply took {took:?}");
        assert!(took < Duration::from_millis(300 + 250), "took {took:?}");
        assert_eq!(
            refs.iter().map(|r| &r.root).collect::<Vec<_>>(),
            vec![&good]
        );
        assert_eq!(state.open, vec![good.clone()]);
        assert_eq!(state.selected, Some(good.clone()));
        // (b) AC4, AC4a: not allowed, still stored, and it survives a save.
        assert!(!store.allows(&hung));
        assert!(store.allows(&good));
        assert_eq!(store.current().open, vec![hung.clone(), good.clone()]);
        let mut view = store.current();
        view.open.retain(|r| r != &hung);
        store.save(view);
        assert_eq!(store.current().open, vec![hung.clone(), good.clone()]);
        let on_disk: ViewState =
            serde_json::from_slice(&fs::read(cfg.path().join(FILE)).unwrap()).unwrap();
        assert!(on_disk.open.contains(&hung));
        assert!(!store.allows(&hung));
        // (c) AC6: a second load and probe_one start no second probe.
        let (_, refs2) = store.load_reply_with(Arc::clone(&f));
        assert_eq!(refs2.len(), 1); // only good: the hung root is still held
        assert!(store.probe_one_with(&hung, Arc::clone(&f)).is_err());
        assert_eq!(calls.load(Ordering::SeqCst), 1);
        // (d) AC4b: release, and the late result adds no trust.
        drop(gate);
        drained(&store);
        assert!(locked(&store.probing).is_empty());
        assert!(!store.allows(&hung));
        assert!(locked(&store.held).contains(&hung));
        // (e) AC4c: probing again finds the workspace; allow() releases the root.
        let r = store.probe_one_with(&hung, Arc::new(probe)).unwrap();
        assert!(r.is_workspace);
        store.allow(&r.root);
        assert!(store.allows(&hung));
        assert!(!locked(&store.held).contains(&hung));
    }

    #[test]
    fn probe_one_error_for_a_hung_root_is_escaped() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path()).with_deadline(Duration::from_millis(50));
        let root = "/odd/we\u{1b}ird".to_string();
        let (f, gate, _) = hanging(&root);
        let err = store.probe_one_with(&root, f).unwrap_err();
        assert!(err.starts_with("still checking "));
        assert!(err.contains("\\x1b"));
        assert!(!err.chars().any(char::is_control));
        drop(gate);
        drained(&store);
    }

    /// A store with one saved open workspace, selected, on the Plan tab.
    fn saved_plan_tab(cfg: &Path, root: &str) -> ViewStateStore {
        let view = ViewState {
            open: vec![root.to_string()],
            selected: Some(root.to_string()),
            tab: Tab::Plan,
            ..ViewState::default()
        };
        fs::write(cfg.join(FILE), serde_json::to_vec(&view).unwrap()).unwrap();
        ViewStateStore::load(cfg).with_deadline(Duration::from_millis(300))
    }

    /// Runs two loads on one store, the second once the first's probe is running.
    /// `between` runs after both have started. Returns each reply and how long it took.
    fn two_loads(
        store: &ViewStateStore,
        f: &Probe,
        called: &Arc<Mutex<Vec<String>>>,
        between: impl FnOnce(),
    ) -> [((ViewState, Vec<WorkspaceRef>), Duration); 2] {
        let timed = || {
            let t = Instant::now();
            let reply = store.load_reply_with(Arc::clone(f));
            (reply, t.elapsed())
        };
        thread::scope(|sc| {
            let first = sc.spawn(timed);
            let end = Instant::now() + Duration::from_secs(5);
            while locked(called).is_empty() {
                assert!(Instant::now() < end, "the probe never started");
                thread::sleep(Duration::from_millis(2));
            }
            let second = sc.spawn(timed);
            between();
            [first.join().unwrap(), second.join().unwrap()]
        })
    }

    #[test]
    fn two_loads_share_a_probe_that_answers_in_time() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let store = saved_plan_tab(cfg.path(), &a);
        let (f, gate, called) = gated();
        let replies = two_loads(&store, &f, &called, || {
            thread::sleep(Duration::from_millis(60));
            release(&gate);
        });
        for ((state, refs), _) in &replies {
            assert_eq!(state.open, vec![a.clone()]);
            assert_eq!(state.selected, Some(a.clone()));
            assert_eq!(state.tab, Tab::Plan);
            assert_eq!(refs.iter().map(|r| &r.root).collect::<Vec<_>>(), vec![&a]);
        }
        assert_eq!(*locked(&called), vec![a.clone()]);
        assert!(store.allows(&a));
        assert!(locked(&store.held).is_empty());
        drained(&store);
    }

    #[test]
    fn two_loads_share_a_probe_that_misses_the_deadline() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let store = saved_plan_tab(cfg.path(), &a);
        let (f, gate, called) = gated();
        let replies = two_loads(&store, &f, &called, || {});
        for ((state, refs), took) in &replies {
            assert!(state.open.is_empty() && state.selected.is_none());
            assert!(refs.is_empty());
            assert!(*took < Duration::from_millis(300 + 250), "took {took:?}");
        }
        assert_eq!(store.current().open, vec![a.clone()]);
        assert_eq!(store.current().selected, Some(a.clone()));
        assert!(locked(&store.held).contains(&a));
        // The late result adds no trust.
        release(&gate);
        drained(&store);
        assert!(!store.allows(&a));
        assert!(locked(&store.held).contains(&a));
        assert_eq!(*locked(&called), vec![a.clone()]);
    }

    #[test]
    fn a_late_joiner_waits_only_until_the_first_probes_deadline() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let a = workspace(ws.path(), "a");
        let store = saved_plan_tab(cfg.path(), &a);
        let (f, gate, called) = gated();
        let timed = || {
            let t = Instant::now();
            let reply = store.load_reply_with(Arc::clone(&f));
            (reply, t.elapsed())
        };
        let (first, second) = thread::scope(|sc| {
            let first = sc.spawn(timed);
            let end = Instant::now() + Duration::from_secs(5);
            while locked(&called).is_empty() {
                assert!(Instant::now() < end, "the probe never started");
                thread::sleep(Duration::from_millis(2));
            }
            thread::sleep(Duration::from_millis(250));
            let second = sc.spawn(timed);
            (first.join().unwrap(), second.join().unwrap())
        });
        // B starts ~250 ms in, so it should wait ~50 ms more. A fresh 300 ms
        // budget would take ~300 ms. 200 ms leaves ~150 ms of slack for a slow wake.
        let (reply, took) = second;
        assert!(took < Duration::from_millis(200), "joiner took {took:?}");
        for (state, refs) in [first.0, reply] {
            assert!(state.open.is_empty() && state.selected.is_none());
            assert!(refs.is_empty());
        }
        assert_eq!(*locked(&called), vec![a.clone()]);
        release(&gate);
        drained(&store);
    }

    #[test]
    fn a_panicking_probe_frees_its_slot() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path()).with_deadline(Duration::from_millis(100));
        let f: Probe = Arc::new(|_| panic!("probe failed"));
        assert!(store.probe_one_with("/x", f).is_err());
        drained(&store);
    }

    #[test]
    fn a_probe_past_the_limit_isnt_started() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path())
            .with_deadline(Duration::from_millis(50))
            .with_limit(2);
        let (f, gate, called) = gated();
        assert!(store.probe_one_with("/x/1", Arc::clone(&f)).is_err());
        assert!(store.probe_one_with("/x/2", Arc::clone(&f)).is_err());
        let err = store.probe_one_with("/x/3", Arc::clone(&f)).unwrap_err();
        assert!(err.starts_with("still checking "));
        assert_eq!(locked(&called).len(), 2);
        assert_eq!(locked(&store.probing).len(), 2);
        release(&gate);
        drained(&store);
    }

    #[test]
    fn roots_past_the_limit_stay_held_and_arent_retried() {
        let cfg = TempDir::new().unwrap();
        let ws = TempDir::new().unwrap();
        let roots: Vec<String> = ["a", "b", "c"]
            .iter()
            .map(|n| workspace(ws.path(), n))
            .collect();
        let store = stored(cfg.path(), &[&roots[0], &roots[1], &roots[2]], &[]).with_limit(2);
        let (f, gate, called) = gated();
        let (state, refs) = store.load_reply_with(Arc::clone(&f));
        // AC1a: the first two in list order got the slots.
        let mut got = locked(&called).clone();
        got.sort();
        assert_eq!(got, roots[..2].to_vec());
        assert!(refs.is_empty() && state.open.is_empty());
        for r in &roots {
            assert!(locked(&store.held).contains(r));
            assert!(!store.allows(r));
        }
        release(&gate);
        drained(&store);
        // AC1b: the refused root isn't retried, and none of them gained trust.
        assert_eq!(locked(&called).len(), 2);
        assert!(locked(&store.held).contains(&roots[2]));
        assert!(!store.allows(&roots[2]));
    }

    #[test]
    fn a_full_launch_probes_every_saved_root_at_the_real_limit() {
        let cfg = TempDir::new().unwrap();
        let open: Vec<String> = (0..OPEN_CAP).map(|i| format!("/o/{i}")).collect();
        let recents: Vec<String> = (0..RECENTS_CAP).map(|i| format!("/r/{i}")).collect();
        let store = stored(
            cfg.path(),
            &open.iter().collect::<Vec<_>>(),
            &recents.iter().collect::<Vec<_>>(),
        );
        let (f, gate, called) = gated();
        let t = Instant::now();
        store.load_reply_with(f);
        let took = t.elapsed();
        assert!(took < Duration::from_millis(300 + 250), "took {took:?}");
        assert_eq!(locked(&called).len(), OPEN_CAP + RECENTS_CAP);
        assert_eq!(locked(&store.held).len(), OPEN_CAP + RECENTS_CAP);
        release(&gate);
        drained(&store);
    }

    fn panes_of(json: serde_json::Value) -> Panes {
        serde_json::from_value::<ViewState>(serde_json::json!({ "panes": json }))
            .unwrap()
            .panes
    }

    #[test]
    fn panes_round_trip_through_save_and_load() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path());
        let panes = Panes {
            terminal: TerminalSize {
                width: Some(620),
                collapsed: false,
            },
            list: ListSize {
                width: Some(300),
                collapsed: true,
            },
            viewer: Collapsed { collapsed: false },
            board: BoardSize {
                width: Some(700),
                collapsed: false,
            },
        };
        store.save(ViewState {
            panes,
            ..ViewState::default()
        });
        assert_eq!(store.current().panes, panes);
        let again = ViewStateStore::load(cfg.path());
        assert_eq!(again.current().panes, panes);
        assert_eq!(again.current().schema, 1);
        let text = fs::read_to_string(cfg.path().join(FILE)).unwrap();
        assert!(text.contains("\"panes\""));
    }

    #[test]
    fn missing_board_loads_collapsed() {
        let p = panes_of(serde_json::json!({ "terminal": { "collapsed": false } }));
        assert_eq!(
            p.board,
            BoardSize {
                width: None,
                collapsed: true
            }
        );
        assert!(!p.terminal.collapsed);
    }

    #[test]
    fn board_round_trips_open() {
        let p = panes_of(serde_json::json!({ "board": { "collapsed": false, "width": 700 } }));
        assert_eq!(p.board.width, Some(700));
        assert!(!p.board.collapsed);
    }

    #[test]
    fn bad_board_costs_only_board() {
        let p = panes_of(serde_json::json!({
            "terminal": { "width": 500, "collapsed": true },
            "list": { "width": 300 },
            "board": { "collapsed": "x", "width": 10 },
        }));
        assert_eq!(
            p.board,
            BoardSize {
                width: None,
                collapsed: true
            }
        );
        assert_eq!(p.terminal.width, Some(500));
        assert!(p.terminal.collapsed);
        assert_eq!(p.list.width, Some(300));
        let p = panes_of(serde_json::json!({ "board": "x" }));
        assert_eq!(p.board, BoardSize::default());
        let p = panes_of(serde_json::json!({ "board": {} }));
        assert!(p.board.collapsed);
    }

    #[test]
    fn missing_panes_load_as_defaults() {
        let cfg = TempDir::new().unwrap();
        let json = serde_json::json!({ "schema": 1, "tab": "plan" });
        fs::write(cfg.path().join(FILE), json.to_string()).unwrap();
        let got = ViewStateStore::load(cfg.path()).current();
        assert_eq!(got.panes, Panes::default());
        assert_eq!(got.tab, Tab::Plan);
        assert_eq!(got.schema, 1);
    }

    #[test]
    fn out_of_range_widths_drop_per_field() {
        let p = panes_of(serde_json::json!({
            "terminal": { "width": 359, "collapsed": true },
            "list": { "width": 4001 },
            "viewer": { "collapsed": true },
        }));
        assert_eq!(p.terminal.width, None);
        assert!(p.terminal.collapsed);
        assert_eq!(p.list.width, None);
        assert!(p.viewer.collapsed);
        let p = panes_of(serde_json::json!({
            "terminal": { "width": 360 },
            "list": { "width": 259 },
        }));
        assert_eq!(p.terminal.width, Some(360));
        assert_eq!(p.list.width, None);
        let p = panes_of(serde_json::json!({ "list": { "width": 260 } }));
        assert_eq!(p.list.width, Some(260));
        let p = panes_of(serde_json::json!({ "list": { "width": 4000 } }));
        assert_eq!(p.list.width, Some(4000));
    }

    #[test]
    fn negative_string_and_float_widths() {
        let p = panes_of(serde_json::json!({
            "terminal": { "width": -500 },
            "list": { "width": "340" },
        }));
        assert_eq!(p.terminal.width, None);
        assert_eq!(p.list.width, None);
        let p = panes_of(serde_json::json!({
            "terminal": { "width": 620.6 },
            "list": { "width": 300.2 },
        }));
        assert_eq!(p.terminal.width, Some(621));
        assert_eq!(p.list.width, Some(300));
        let p = panes_of(serde_json::json!({ "terminal": { "width": null } }));
        assert_eq!(p.terminal.width, None);
    }

    #[test]
    fn non_bool_collapsed_drops_to_false() {
        let p = panes_of(serde_json::json!({
            "terminal": { "width": 500, "collapsed": "yes" },
            "list": { "collapsed": 1 },
            "viewer": { "collapsed": null },
        }));
        assert!(!p.terminal.collapsed);
        assert_eq!(p.terminal.width, Some(500));
        assert!(!p.list.collapsed);
        assert!(!p.viewer.collapsed);
    }

    #[test]
    fn wrong_shape_panes_cost_only_panes() {
        for bad in [
            serde_json::json!("x"),
            serde_json::json!(7),
            serde_json::json!([1]),
            serde_json::json!({ "terminal": 5, "list": "x", "viewer": [] }),
        ] {
            let v: ViewState =
                serde_json::from_value(serde_json::json!({ "tab": "plan", "panes": bad })).unwrap();
            assert_eq!(v.panes, Panes::default());
            assert_eq!(v.tab, Tab::Plan);
        }
    }

    #[test]
    fn save_validates_panes_like_load() {
        let cfg = TempDir::new().unwrap();
        let store = ViewStateStore::load(cfg.path());
        let view: ViewState = serde_json::from_value(serde_json::json!({
            "panes": { "terminal": { "width": 10 }, "list": { "width": 280, "collapsed": true } },
        }))
        .unwrap();
        store.save(view);
        let p = store.current().panes;
        assert_eq!(p.terminal.width, None);
        assert_eq!(p.list.width, Some(280));
        assert!(p.list.collapsed);
    }
}
