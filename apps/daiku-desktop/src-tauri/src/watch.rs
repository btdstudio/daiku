//! The per-workspace watcher: one supervised `daiku watch --json --escape`
//! child per open root (S-0042). Each stdout line becomes a `workspace-changed`
//! payload through an [`EventSink`]. A child that ends is started again after a
//! backoff. [`WatchRegistry`] holds one worker per authorized open root and is
//! reconciled by the `sync_watchers` command. Nothing is written under a
//! workspace.

use std::collections::HashMap;
use std::io::{BufRead, BufReader, Read};
use std::process::{Child, ChildStdin};
use std::sync::{Arc, Condvar, Mutex, MutexGuard};
use std::thread;
use std::time::{Duration, Instant};

use serde::Serialize;
use serde_json::Value;
use tauri::{AppHandle, Emitter, Manager, State};

use crate::sidecar::Sidecar;
use crate::view_state::ViewStateStore;

/// The first wait before a child that ended is started again.
const BACKOFF_MIN: Duration = Duration::from_secs(1);

/// The longest wait between starts.
const BACKOFF_MAX: Duration = Duration::from_secs(30);

/// A child that lived this long starts the backoff over.
const BACKOFF_RESET: Duration = Duration::from_secs(60);

/// How long a stopped child gets to exit on its own before it is killed.
const STOP_GRACE: Duration = Duration::from_secs(1);

/// The `workspace-changed` invalidation payload. It names the root that
/// changed and the changes, as the CLI printed them. When `reload_all` is set,
/// it asks the frontend to refresh every query for the root instead.
#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct WorkspaceChanged {
    pub root: String,
    pub changed: Vec<Value>,
    pub reload_all: bool,
}

impl WorkspaceChanged {
    /// A reload-everything payload for `root`: an empty `changed` list and
    /// `reload_all` set.
    fn reload_all(root: &str) -> WorkspaceChanged {
        WorkspaceChanged {
            root: root.to_string(),
            changed: Vec::new(),
            reload_all: true,
        }
    }
}

/// The Tauri event a worker's payload is sent on.
pub const EVENT: &str = "workspace-changed";

/// Where payloads go. Production sends Tauri's [`EVENT`] (see
/// [`AppEventSink`]); tests use a channel-backed sink so they never need a
/// Tauri window.
pub trait EventSink: Send + Sync {
    fn emit(&self, payload: WorkspaceChanged);
}

/// The production sink: the payload becomes Tauri's [`EVENT`].
pub struct AppEventSink {
    app: AppHandle,
}

impl AppEventSink {
    pub fn new(app: AppHandle) -> AppEventSink {
        AppEventSink { app }
    }
}

impl EventSink for AppEventSink {
    fn emit(&self, payload: WorkspaceChanged) {
        let _ = self.app.emit(EVENT, payload);
    }
}

/// The way out for one worker's payloads, shut when the worker is stopped.
struct Gate {
    sink: Arc<dyn EventSink>,
    shut: Mutex<bool>,
}

impl Gate {
    fn lock(&self) -> MutexGuard<'_, bool> {
        self.shut.lock().unwrap_or_else(|e| e.into_inner())
    }

    fn shut(&self) {
        *self.lock() = true;
    }

    /// Emit unless shut. The lock is held while emitting, so nothing leaves after
    /// [`shut`](Self::shut) has returned.
    fn emit(&self, payload: WorkspaceChanged) {
        let shut = self.lock();
        if !*shut {
            self.sink.emit(payload);
        }
    }
}

/// What a worker and its supervisor thread share.
#[derive(Default)]
struct Slot {
    state: Mutex<SlotState>,
    /// Wakes the backoff sleep when the worker is stopped.
    wake: Condvar,
}

#[derive(Default)]
struct SlotState {
    stopped: bool,
    stdin: Option<ChildStdin>,
    child: Option<Child>,
}

impl Slot {
    fn lock(&self) -> MutexGuard<'_, SlotState> {
        self.state.lock().unwrap_or_else(|e| e.into_inner())
    }
}

/// A running per-root watcher. Dropping it, or calling [`Worker::stop`], shuts
/// its gate (so nothing more is emitted for this root), closes the child's
/// stdin so it exits, and hands the child to a detached reaper. It never waits.
pub struct Worker {
    gate: Arc<Gate>,
    slot: Arc<Slot>,
}

impl Worker {
    /// Stop the worker.
    pub fn stop(self) {}

    /// The running child's pid, for tests.
    #[cfg(test)]
    fn child_id(&self) -> Option<u32> {
        self.slot.lock().child.as_ref().map(Child::id)
    }
}

impl Worker {
    /// Shuts the gate, closes stdin and returns the child, if one is running.
    fn shut_down(&mut self) -> Option<Child> {
        self.gate.shut();
        let child = {
            let mut st = self.slot.lock();
            st.stopped = true;
            st.stdin = None;
            st.child.take()
        };
        self.slot.wake.notify_all();
        child
    }
}

impl Drop for Worker {
    fn drop(&mut self) {
        if let Some(child) = self.shut_down() {
            thread::spawn(move || reap(child));
        }
    }
}

/// Waits for `child` to end; kills it after [`STOP_GRACE`].
fn reap(mut child: Child) {
    let deadline = Instant::now() + STOP_GRACE;
    while Instant::now() < deadline {
        if !matches!(child.try_wait(), Ok(None)) {
            return;
        }
        thread::sleep(Duration::from_millis(10));
    }
    let _ = child.kill();
    let _ = child.wait();
}

/// Start a worker for `root`, emitting payloads to `sink`.
pub fn spawn_worker(root: String, sink: Arc<dyn EventSink>, sidecar: Sidecar) -> Worker {
    let gate = Arc::new(Gate {
        sink,
        shut: Mutex::new(false),
    });
    let slot = Arc::new(Slot::default());
    let (g, s) = (gate.clone(), slot.clone());
    thread::spawn(move || supervise(&root, &g, &s, &sidecar));
    Worker { gate, slot }
}

/// Runs a child, reads its lines, and starts it again after a backoff until the
/// worker is stopped.
fn supervise(root: &str, gate: &Gate, slot: &Slot, sidecar: &Sidecar) {
    let mut backoff = BACKOFF_MIN;
    let mut failing = false;
    loop {
        if slot.lock().stopped {
            return;
        }
        match sidecar.spawn_watch(root) {
            Err(_) => {
                // One reload per run of failures.
                if !failing {
                    gate.emit(WorkspaceChanged::reload_all(root));
                    failing = true;
                }
            }
            Ok(mut child) => {
                failing = false;
                let stdout = child.stdout.take();
                {
                    let mut st = slot.lock();
                    if st.stopped {
                        drop(st);
                        thread::spawn(move || reap(child));
                        return;
                    }
                    st.stdin = child.stdin.take();
                    st.child = Some(child);
                }
                let started = Instant::now();
                if let Some(out) = stdout {
                    read_lines(root, gate, out);
                }
                let ended = {
                    let mut st = slot.lock();
                    st.stdin = None;
                    st.child.take()
                };
                if let Some(child) = ended {
                    reap(child);
                }
                if started.elapsed() >= BACKOFF_RESET {
                    backoff = BACKOFF_MIN;
                }
            }
        }
        let st = slot.lock();
        let (st, _) = slot
            .wake
            .wait_timeout_while(st, backoff, |s| !s.stopped)
            .unwrap_or_else(|e| e.into_inner());
        if st.stopped {
            return;
        }
        drop(st);
        backoff = (backoff * 2).min(BACKOFF_MAX);
    }
}

/// Emits one payload per line of the child's stdout until EOF.
fn read_lines(root: &str, gate: &Gate, out: impl Read) {
    let mut reader = BufReader::new(out);
    let mut line = Vec::new();
    loop {
        line.clear();
        match reader.read_until(b'\n', &mut line) {
            Ok(0) | Err(_) => return,
            Ok(_) => gate.emit(parse_line(root, &line)),
        }
    }
}

/// `{"schema":1,"data":{"changed":[...],"reloadAll":b}}` as a payload. A line
/// that isn't that (not JSON, an error envelope, the wrong shape) reloads all.
fn parse_line(root: &str, line: &[u8]) -> WorkspaceChanged {
    let parsed = serde_json::from_slice::<Value>(line).ok().and_then(|v| {
        if v["schema"] != 1 {
            return None;
        }
        let data = v.get("data")?;
        Some(WorkspaceChanged {
            root: root.to_string(),
            changed: data.get("changed")?.as_array()?.clone(),
            reload_all: data.get("reloadAll")?.as_bool()?,
        })
    });
    parsed.unwrap_or_else(|| WorkspaceChanged::reload_all(root))
}

/// One worker per open workspace root. [`sync`](Self::sync) is the
/// only way the set changes: it starts added roots, leaves running ones alone
/// and stops every root that left the set or lost authorization, so a closed root
/// cannot emit once it returns. It doesn't wait for worker threads, so it's safe
/// on the main thread. Dropping the registry stops every worker, which is the
/// application-exit path.
pub struct WatchRegistry {
    sink: Arc<dyn EventSink>,
    sidecar: Sidecar,
    workers: Mutex<HashMap<String, Worker>>,
}

impl WatchRegistry {
    pub fn new(sink: Arc<dyn EventSink>, sidecar: Sidecar) -> WatchRegistry {
        WatchRegistry {
            sink,
            sidecar,
            workers: Mutex::new(HashMap::new()),
        }
    }

    fn lock(&self) -> MutexGuard<'_, HashMap<String, Worker>> {
        self.workers.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// Reconcile the workers with `roots`, the complete desired open set. A root
    /// starts only when `allowed` accepts it (the same open/probed-root rule the
    /// read commands use), so no arbitrary folder is ever watched.
    pub fn sync(&self, roots: &[String], allowed: impl Fn(&str) -> bool) {
        let mut want: Vec<&String> = Vec::new();
        for root in roots {
            if !want.contains(&root) && allowed(root) {
                want.push(root);
            }
        }
        let mut workers = self.lock();
        // Stop the removed and disallowed roots first.
        let gone: Vec<String> = workers
            .keys()
            .filter(|root| !want.contains(root))
            .cloned()
            .collect();
        for root in gone {
            if let Some(worker) = workers.remove(&root) {
                worker.stop();
            }
        }
        for root in want {
            workers.entry(root.clone()).or_insert_with(|| {
                spawn_worker(root.clone(), self.sink.clone(), self.sidecar.clone())
            });
        }
    }
}

impl WatchRegistry {
    /// Stops every worker and returns once their children are gone, for the
    /// exit path, where detached reapers might not get to run. All stdins
    /// close first, then the children get [`STOP_GRACE`] in total before the
    /// rest are killed.
    pub fn stop_all(&self) {
        let mut workers: Vec<Worker> = self.lock().drain().map(|(_, w)| w).collect();
        let mut children: Vec<Child> = workers.iter_mut().filter_map(Worker::shut_down).collect();
        let deadline = Instant::now() + STOP_GRACE;
        while Instant::now() < deadline {
            children.retain_mut(|c| matches!(c.try_wait(), Ok(None)));
            if children.is_empty() {
                return;
            }
            thread::sleep(Duration::from_millis(10));
        }
        for c in &mut children {
            let _ = c.kill();
            let _ = c.wait();
        }
    }
}

impl Drop for WatchRegistry {
    fn drop(&mut self) {
        self.lock().clear();
    }
}

/// Reconcile the watchers with `roots`, the complete set of open workspaces. A
/// plain lifecycle command like `view_state_save`, not an envelope: the
/// frontend calls it after load, open and close. Only roots the read commands
/// accept are watched; watch failures reach the views as `reload_all` events.
#[tauri::command]
pub fn sync_watchers(app: AppHandle, registry: State<'_, WatchRegistry>, roots: Vec<String>) {
    registry.sync(&roots, |root| {
        app.try_state::<ViewStateStore>()
            .is_some_and(|store| store.allows(root))
    });
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::Path;
    use std::sync::mpsc::{self, RecvTimeoutError};

    use crate::test_support::{self, Workspace, stub};

    /// How long a test waits for an event it expects.
    const EVENTUAL: Duration = Duration::from_secs(20);

    /// How long a test watches for an event that must not arrive.
    const QUIET: Duration = Duration::from_millis(800);

    const RELOAD: &str = r#"{"schema":1,"data":{"changed":[],"reloadAll":true}}"#;

    /// The test event sink: payloads go down a channel instead of to Tauri.
    struct ChannelSink(mpsc::Sender<WorkspaceChanged>);

    impl EventSink for ChannelSink {
        fn emit(&self, payload: WorkspaceChanged) {
            let _ = self.0.send(payload);
        }
    }

    fn real() -> Sidecar {
        Sidecar {
            path: test_support::daiku(),
        }
    }

    fn registry(sidecar: Sidecar) -> (WatchRegistry, mpsc::Receiver<WorkspaceChanged>) {
        let (tx, rx) = mpsc::channel();
        (WatchRegistry::new(Arc::new(ChannelSink(tx)), sidecar), rx)
    }

    fn open(registry: &WatchRegistry, roots: &[&str]) {
        let roots: Vec<String> = roots.iter().map(|r| r.to_string()).collect();
        registry.sync(&roots, |_| true);
    }

    /// The next payload for `root` before `deadline`, ignoring other roots'.
    fn next_for(
        rx: &mpsc::Receiver<WorkspaceChanged>,
        root: &str,
        deadline: Instant,
    ) -> Option<WorkspaceChanged> {
        loop {
            let left = deadline.checked_duration_since(Instant::now())?;
            match rx.recv_timeout(left.min(Duration::from_millis(250))) {
                Ok(p) if p.root == root => return Some(p),
                Ok(_) | Err(RecvTimeoutError::Timeout) => {}
                Err(RecvTimeoutError::Disconnected) => return None,
            }
        }
    }

    fn next_reload(rx: &mpsc::Receiver<WorkspaceChanged>, root: &str) -> bool {
        let deadline = Instant::now() + EVENTUAL;
        std::iter::from_fn(|| next_for(rx, root, deadline)).any(|p| p.reload_all)
    }

    /// Waits until every root has sent a reload-all.
    fn all_reload(rx: &mpsc::Receiver<WorkspaceChanged>, roots: &[&str]) -> bool {
        let deadline = Instant::now() + EVENTUAL;
        let mut left: Vec<&str> = roots.to_vec();
        while !left.is_empty() {
            let Some(wait) = deadline.checked_duration_since(Instant::now()) else {
                return false;
            };
            match rx.recv_timeout(wait) {
                Ok(p) if p.reload_all => left.retain(|r| *r != p.root),
                Ok(_) => {}
                Err(_) => return false,
            }
        }
        true
    }

    /// Every payload for `root` that arrives within `wait`.
    fn drain_for(
        rx: &mpsc::Receiver<WorkspaceChanged>,
        root: &str,
        wait: Duration,
    ) -> Vec<WorkspaceChanged> {
        let deadline = Instant::now() + wait;
        std::iter::from_fn(|| next_for(rx, root, deadline)).collect()
    }

    fn state() -> Vec<Value> {
        vec![serde_json::json!({"kind": "state"})]
    }

    /// Writes `STATE.json` until a payload for `root` carries exactly the state
    /// change, or fails. A change that lands before the child has registered is
    /// missed, so the write repeats.
    fn state_event(rx: &mpsc::Receiver<WorkspaceChanged>, ws: &Workspace, root: &str) {
        let deadline = Instant::now() + EVENTUAL;
        for attempt in 1.. {
            ws.put("STATE.json", format!("{{\"n\":{attempt}}}").as_bytes());
            let until = (Instant::now() + Duration::from_secs(2)).min(deadline);
            while let Some(p) = next_for(rx, root, until) {
                if !p.reload_all && p.changed == state() {
                    return;
                }
            }
            assert!(Instant::now() < deadline, "no state event for {root}");
        }
    }

    /// Whether process `pid` is gone. A zombie counts as alive, so this also
    /// shows the child was reaped.
    fn gone(pid: u32) -> bool {
        let deadline = Instant::now() + Duration::from_secs(5);
        while Instant::now() < deadline {
            if unsafe { libc::kill(pid as i32, 0) } == -1 {
                return true;
            }
            thread::sleep(Duration::from_millis(25));
        }
        false
    }

    fn pid_of(registry: &WatchRegistry, root: &str) -> u32 {
        let deadline = Instant::now() + EVENTUAL;
        loop {
            if let Some(pid) = registry.lock().get(root).and_then(Worker::child_id) {
                return pid;
            }
            assert!(Instant::now() < deadline, "no child for {root}");
            thread::sleep(Duration::from_millis(20));
        }
    }

    #[test]
    fn parse_line_maps_data_and_reloads_all_for_anything_else() {
        let p = parse_line(
            "/r",
            br#"{"schema":1,"data":{"changed":[{"kind":"idea","id":2}],"reloadAll":false}}"#,
        );
        assert_eq!(p.root, "/r");
        assert!(!p.reload_all);
        assert_eq!(
            p.changed,
            vec![serde_json::json!({"kind": "idea", "id": 2})]
        );
        assert!(parse_line("/r", RELOAD.as_bytes()).reload_all);
        for bad in [
            &b"not json"[..],
            b"",
            b"{}",
            b"[]",
            br#"{"schema":2,"data":{"changed":[],"reloadAll":false}}"#,
            br#"{"schema":1,"data":{"changed":[]}}"#,
            br#"{"schema":1,"data":{"changed":{},"reloadAll":false}}"#,
            br#"{"schema":1,"error":{"kind":"Internal","message":"x"}}"#,
            b"\xff\xfe",
        ] {
            assert_eq!(
                parse_line("/r", bad),
                WorkspaceChanged::reload_all("/r"),
                "{bad:?}"
            );
        }
    }

    #[test]
    fn workspace_changed_serializes_camel_case() {
        let payload = WorkspaceChanged {
            root: "/ws".into(),
            changed: state(),
            reload_all: false,
        };
        let json = serde_json::to_value(payload).unwrap();
        assert_eq!(json["root"], "/ws");
        assert_eq!(json["reloadAll"], false);
        assert_eq!(json["changed"][0]["kind"], "state");
        assert!(json.get("reload_all").is_none());
    }

    #[test]
    fn a_stopped_worker_emits_nothing() {
        let (tx, rx) = mpsc::channel();
        let gate = Arc::new(Gate {
            sink: Arc::new(ChannelSink(tx)),
            shut: Mutex::new(false),
        });
        let worker = Worker {
            gate: gate.clone(),
            slot: Arc::new(Slot::default()),
        };
        gate.emit(WorkspaceChanged::reload_all("/a"));
        assert!(rx.try_recv().is_ok());
        worker.stop();
        gate.emit(WorkspaceChanged::reload_all("/a"));
        assert!(rx.try_recv().is_err());
    }

    #[test]
    fn a_state_write_emits_state_and_one_write_one_event() {
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(real());
        open(&registry, &[&root]);
        // Syncing the same root again starts no second worker.
        open(&registry, &[&root]);
        assert_eq!(registry.lock().len(), 1);
        assert!(next_reload(&rx, &root), "no first reload");

        state_event(&rx, &ws, &root);
        drain_for(&rx, &root, QUIET);
        ws.put("STATE.json", b"{\"once\":1}");
        let p = next_for(&rx, &root, Instant::now() + EVENTUAL).expect("no event");
        assert_eq!(p.changed, state());
        assert!(!p.reload_all);
        assert!(drain_for(&rx, &root, QUIET).is_empty(), "emitted twice");
    }

    /// AC12: one child per root, started in that root, events kept apart.
    #[test]
    fn two_roots_get_two_children_and_stay_isolated() {
        let (a, b) = (Workspace::new(), Workspace::new());
        let (ra, rb) = (a.root(), b.root());
        let (registry, rx) = registry(real());
        open(&registry, &[&ra, &rb]);
        assert_eq!(registry.lock().len(), 2);
        assert_ne!(pid_of(&registry, &ra), pid_of(&registry, &rb));
        assert!(all_reload(&rx, &[&ra, &rb]), "no first reload for both");

        state_event(&rx, &a, &ra);
        let seen = drain_for(&rx, &rb, QUIET);
        assert!(
            seen.iter().all(|p| p.changed != state()),
            "b saw a's change: {seen:?}"
        );
        state_event(&rx, &b, &rb);
    }

    /// AC12: each child runs with its root as the working directory.
    #[cfg(unix)]
    #[test]
    fn each_child_starts_in_its_root() {
        let rec = tempfile::TempDir::new().unwrap();
        let record = rec.path().join("rec");
        let (_d, bin) = stub(&format!(
            "pwd -P >> '{}'\necho '{RELOAD}'\ncat > /dev/null",
            record.display()
        ));
        let (a, b) = (Workspace::new(), Workspace::new());
        let (ra, rb) = (a.root(), b.root());
        let (registry, rx) = registry(Sidecar { path: bin });
        open(&registry, &[&ra, &rb]);
        assert!(all_reload(&rx, &[&ra, &rb]));
        let mut got: Vec<String> = std::fs::read_to_string(&record)
            .unwrap()
            .lines()
            .map(String::from)
            .collect();
        let canon = |p: &Path| p.canonicalize().unwrap().to_string_lossy().into_owned();
        let mut want = vec![canon(a.path()), canon(b.path())];
        got.sort();
        want.sort();
        assert_eq!(got, want);
    }

    /// AC13: a removed root emits nothing more and its child ends.
    #[test]
    fn a_closed_root_stops_its_events_and_its_child() {
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(real());
        open(&registry, &[&root]);
        assert!(next_reload(&rx, &root));
        state_event(&rx, &ws, &root);
        let pid = pid_of(&registry, &root);

        registry.sync(&[], |_| true);
        assert!(registry.lock().is_empty());
        assert!(gone(pid), "child {pid} still alive after the root closed");
        drain_for(&rx, &root, QUIET);
        for i in 0..3 {
            ws.put("STATE.json", format!("{{\"after\":{i}}}").as_bytes());
            thread::sleep(Duration::from_millis(300));
        }
        assert!(
            drain_for(&rx, &root, QUIET).is_empty(),
            "a closed root emitted"
        );
    }

    /// AC13 with a stub that only ends on stdin EOF (the kill path is the
    /// reaper's, after the grace).
    #[cfg(unix)]
    #[test]
    fn a_stub_that_reads_stdin_ends_when_the_root_closes() {
        let rec = tempfile::TempDir::new().unwrap();
        let pidfile = rec.path().join("pid");
        let (_d, bin) = stub(&format!(
            "echo $$ > '{}'\necho '{RELOAD}'\nwhile read l; do :; done",
            pidfile.display()
        ));
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(Sidecar { path: bin });
        open(&registry, &[&root]);
        assert!(next_reload(&rx, &root));
        let pid: u32 = std::fs::read_to_string(&pidfile)
            .unwrap()
            .trim()
            .parse()
            .unwrap();
        registry.sync(&[], |_| true);
        assert!(gone(pid));
    }

    /// AC13: a child that ignores stdin is killed after the grace.
    #[cfg(unix)]
    #[test]
    fn a_child_that_ignores_stdin_is_killed_after_the_grace() {
        let (_d, bin) = stub(&format!("echo '{RELOAD}'\nexec sleep 60"));
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(Sidecar { path: bin });
        open(&registry, &[&root]);
        assert!(next_reload(&rx, &root));
        let pid = pid_of(&registry, &root);
        let at = Instant::now();
        registry.sync(&[], |_| true);
        assert!(at.elapsed() < Duration::from_millis(500), "sync blocked");
        assert!(gone(pid));
    }

    /// R13: `stop_all` leaves no child behind when it returns, and no events.
    #[test]
    fn stop_all_ends_every_child_before_it_returns() {
        let (a, b) = (Workspace::new(), Workspace::new());
        let (ra, rb) = (a.root(), b.root());
        let (registry, rx) = registry(real());
        open(&registry, &[&ra, &rb]);
        assert!(all_reload(&rx, &[&ra, &rb]));
        let pids = [pid_of(&registry, &ra), pid_of(&registry, &rb)];

        registry.stop_all();
        assert!(registry.lock().is_empty());
        for pid in pids {
            assert_eq!(unsafe { libc::kill(pid as i32, 0) }, -1, "{pid} alive");
        }
        drain_for(&rx, &ra, QUIET);
        a.put("STATE.json", b"{\"x\":1}");
        b.put("STATE.json", b"{\"x\":1}");
        assert!(drain_for(&rx, &ra, QUIET).is_empty());
        assert!(drain_for(&rx, &rb, QUIET).is_empty());
    }

    /// R13: a child that ignores stdin is killed within the one grace.
    #[cfg(unix)]
    #[test]
    fn stop_all_kills_children_that_ignore_stdin_within_one_grace() {
        let (_d, bin) = stub(&format!("echo '{RELOAD}'\nexec sleep 60"));
        let (a, b) = (Workspace::new(), Workspace::new());
        let (ra, rb) = (a.root(), b.root());
        let (registry, rx) = registry(Sidecar { path: bin });
        open(&registry, &[&ra, &rb]);
        assert!(all_reload(&rx, &[&ra, &rb]));
        let pids = [pid_of(&registry, &ra), pid_of(&registry, &rb)];
        let at = Instant::now();
        registry.stop_all();
        assert!(
            at.elapsed() < Duration::from_millis(1800),
            "{:?}",
            at.elapsed()
        );
        for pid in pids {
            assert_eq!(unsafe { libc::kill(pid as i32, 0) }, -1, "{pid} alive");
        }
    }

    /// AC14: a child killed from outside is started again with a reload-all.
    #[test]
    fn a_killed_child_is_restarted_with_a_reload_all() {
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(real());
        open(&registry, &[&root]);
        assert!(next_reload(&rx, &root));
        let first = pid_of(&registry, &root);
        drain_for(&rx, &root, QUIET);

        unsafe { libc::kill(first as i32, libc::SIGKILL) };
        assert!(next_reload(&rx, &root), "no reload from the new child");
        let second = pid_of(&registry, &root);
        assert_ne!(first, second);
        state_event(&rx, &ws, &root);
    }

    /// AC14: a child that exits at once is not restarted faster than the
    /// backoff: starts at 0 s, 1 s and 3 s, so at most three in 3.5 s.
    #[cfg(unix)]
    #[test]
    fn an_exit_at_once_child_is_retried_no_faster_than_the_backoff() {
        let rec = tempfile::TempDir::new().unwrap();
        let count = rec.path().join("count");
        let (_d, bin) = stub(&format!("echo x >> '{}'\nexit 0", count.display()));
        let ws = Workspace::new();
        let (registry, _rx) = registry(Sidecar { path: bin });
        open(&registry, &[&ws.root()]);
        thread::sleep(Duration::from_millis(3500));
        registry.sync(&[], |_| true);
        let starts = std::fs::read_to_string(&count).unwrap().lines().count();
        assert!((2..=3).contains(&starts), "{starts} starts in 3.5 s");
    }

    /// R14: a relative `DAIKU_BIN` fails to spawn: one reload-all, no child.
    #[test]
    fn a_relative_daiku_bin_reloads_all_once() {
        let ws = Workspace::new();
        let root = ws.root();
        let sc = Sidecar::resolve_from(Some("daiku".into()), Path::new("/x"));
        let (registry, rx) = registry(sc);
        open(&registry, &[&root]);
        let got = drain_for(&rx, &root, Duration::from_millis(2500));
        assert_eq!(got.len(), 1, "{got:?}");
        assert!(got[0].reload_all);
    }

    /// A spawn failure reloads all once, then backs off.
    #[test]
    fn a_spawn_failure_reloads_all_once_per_streak() {
        let ws = Workspace::new();
        let root = ws.root();
        let missing = ws.path().join("no/daiku");
        let (registry, rx) = registry(Sidecar { path: missing });
        open(&registry, &[&root]);
        let got = drain_for(&rx, &root, Duration::from_millis(2500));
        assert_eq!(got.len(), 1, "{got:?}");
        assert!(got[0].reload_all);
    }

    /// AC15: bad lines are three reload-alls and nothing else.
    #[cfg(unix)]
    #[test]
    fn bad_lines_give_reload_all_and_no_change() {
        let (_d, bin) = stub(
            r#"echo 'not json'
echo '{"schema":1,"data":{"changed":[{"kind":"state"}]}}'
echo '{"schema":1,"error":{"kind":"Internal","message":"x"}}'
cat > /dev/null"#,
        );
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(Sidecar { path: bin });
        open(&registry, &[&root]);
        let got = drain_for(&rx, &root, Duration::from_millis(1500));
        assert_eq!(got.len(), 3, "{got:?}");
        assert!(got.iter().all(|p| p.reload_all && p.changed.is_empty()));
    }

    /// AC9: a root that isn't allowed starts nothing.
    #[cfg(unix)]
    #[test]
    fn an_unopened_root_starts_nothing() {
        let rec = tempfile::TempDir::new().unwrap();
        let record = rec.path().join("rec");
        let (_d, bin) = stub(&format!(
            "echo x >> '{}'\ncat > /dev/null",
            record.display()
        ));
        let ws = Workspace::new();
        let root = ws.root();
        let (registry, rx) = registry(Sidecar { path: bin });
        registry.sync(std::slice::from_ref(&root), |_| false);
        assert!(registry.lock().is_empty());
        assert!(drain_for(&rx, &root, QUIET).is_empty());
        assert!(!record.exists());
    }
}
