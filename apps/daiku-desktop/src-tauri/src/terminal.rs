//! SPIKE (never merged): the embedded terminal's backend. One PTY session per
//! open workspace root, held by [`SessionRegistry`] (the shape of
//! `watch::WatchRegistry`). A reader thread feeds a coalescing sender thread,
//! which pushes raw bytes down a `tauri::ipc::Channel`. The webview acks what it
//! has parsed; the reader blocks while too many bytes are unacked.

use std::collections::HashMap;
use std::io::{Read, Write};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Sender};
use std::sync::{Arc, Condvar, Mutex, MutexGuard};
use std::thread;
use std::time::{Duration, Instant};

use portable_pty::{Child, CommandBuilder, MasterPty, PtySize, native_pty_system};
use serde::Serialize;
use tauri::ipc::{Channel, InvokeResponseBody};
use tauri::{AppHandle, Emitter, Manager, State};

use crate::commands;

/// Minimum gap between two messages to the webview. The first chunk after
/// idle goes out at once (typing echo is never delayed); later chunks wait
/// until this long after the previous send, so a flood coalesces.
pub const COALESCE: Duration = Duration::from_millis(4);

/// The most bytes in one message to the webview.
pub const MAX_CHUNK: usize = 64 * 1024;

/// The reader blocks once sent-but-unacked plus queued bytes reach this.
pub const HIGH_WATER: usize = 100_000;

/// A blocked reader resumes once unacked plus queued bytes fall below this.
pub const LOW_WATER: usize = 10_000;

/// The most a hidden (paused) session queues for its page. Past it the queue is
/// dropped and the view is repainted from the replay buffer when shown.
pub const HIDDEN_CAP: usize = 8 * 1024 * 1024;

/// Bytes kept per session for repainting a reattached view.
pub const REPLAY_CAP: usize = 1_500_000;

/// One read from the pty.
const READ_BUF: usize = 64 * 1024;

/// The flow-control knobs, read once per process. The consts above are the
/// defaults (the build the first measurements used). To try other values without
/// a rebuild, launch with, for example:
///
/// `open --env DAIKU_SPIKE_HIGH_WATER=1000000 --env DAIKU_SPIKE_LOW_WATER=250000 daiku-spike.app`
///
/// Names: `DAIKU_SPIKE_HIGH_WATER`, `_LOW_WATER`, `_MAX_CHUNK` (bytes) and
/// `_COALESCE_MS`. A value that is missing or not a number keeps the default.
///
/// Hidden sessions: `DAIKU_SPIKE_HIDDEN_PAUSE=0` turns the pause off (a hidden
/// workspace streams like a shown one, as in the first measurements) and
/// `DAIKU_SPIKE_HIDDEN_CAP` (bytes, default 8 MiB) is how much a paused session
/// queues before it drops the queue and repaints from the replay on show.
struct Tuning {
    hide_pause: bool,
    hidden_cap: usize,
    coalesce: Duration,
    max_chunk: usize,
    high_water: usize,
    low_water: usize,
}

fn tuning() -> &'static Tuning {
    static T: std::sync::OnceLock<Tuning> = std::sync::OnceLock::new();
    T.get_or_init(|| {
        let num = |name: &str, default: usize| {
            std::env::var(name)
                .ok()
                .and_then(|v| v.trim().parse::<usize>().ok())
                .unwrap_or(default)
        };
        let t = Tuning {
            hide_pause: num("DAIKU_SPIKE_HIDDEN_PAUSE", 1) != 0,
            hidden_cap: num("DAIKU_SPIKE_HIDDEN_CAP", HIDDEN_CAP),
            coalesce: Duration::from_millis(num(
                "DAIKU_SPIKE_COALESCE_MS",
                COALESCE.as_millis() as usize,
            ) as u64),
            max_chunk: num("DAIKU_SPIKE_MAX_CHUNK", MAX_CHUNK).max(1024),
            high_water: num("DAIKU_SPIKE_HIGH_WATER", HIGH_WATER),
            low_water: num("DAIKU_SPIKE_LOW_WATER", LOW_WATER),
        };
        eprintln!(
            "daiku-spike flow control: coalesce {:?}, chunk {}, high {}, low {}, hidden pause {} (cap {})",
            t.coalesce, t.max_chunk, t.high_water, t.low_water, t.hide_pause, t.hidden_cap
        );
        t
    })
}

/// The Tauri event sent when a session's process exits on its own.
pub const EXIT_EVENT: &str = "terminal-exit";

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
struct ExitPayload {
    root: String,
    code: Option<u32>,
}

type OnExit = Box<dyn FnOnce(Option<u32>) + Send>;

#[derive(Default)]
struct Queue {
    /// Bytes read and not yet sent to the webview.
    pending: Vec<u8>,
    /// Bytes sent and not yet acked.
    unacked: usize,
    /// Recent output, for repainting a reattached view.
    replay: Vec<u8>,
    sink: Option<Channel<InvokeResponseBody>>,
    /// The reader hit EOF or the session was ended.
    closed: bool,
    /// The page's terminal is not shown: nothing is sent, output queues.
    hidden: bool,
    /// While hidden, the queue passed the cap and was dropped: on show, the
    /// page is reset and repainted from the replay buffer.
    overflow: bool,
}

struct Shared {
    state: Mutex<Queue>,
    /// Wakes the sender: new data, a new sink, or closed.
    data: Condvar,
    /// Wakes the reader: bytes acked, a sink dropped, or closed.
    space: Condvar,
    /// `end` was called: the exit was ours, so no exit event.
    ended: AtomicBool,
}

impl Shared {
    fn lock(&self) -> MutexGuard<'_, Queue> {
        self.state.lock().unwrap_or_else(|e| e.into_inner())
    }
}

/// A live PTY and its threads.
pub struct Session {
    shared: Arc<Shared>,
    input: Sender<Vec<u8>>,
    master: Mutex<Box<dyn MasterPty + Send>>,
    child: Arc<Mutex<Box<dyn Child + Send + Sync>>>,
    pid: Option<u32>,
}

impl Session {
    /// Spawn `cmd` on a new pty of `cols` x `rows`. `on_exit` runs once, from the
    /// reader thread, when the output ends (the process exited or was ended).
    pub fn spawn(
        cmd: CommandBuilder,
        cols: u16,
        rows: u16,
        on_exit: OnExit,
    ) -> Result<Session, String> {
        let pair = native_pty_system()
            .openpty(PtySize {
                rows,
                cols,
                pixel_width: 0,
                pixel_height: 0,
            })
            .map_err(|e| e.to_string())?;
        let child = pair.slave.spawn_command(cmd).map_err(|e| e.to_string())?;
        // The parent's slave fd must close, or the reader never sees EOF.
        drop(pair.slave);
        let pid = child.process_id();
        let mut reader = pair.master.try_clone_reader().map_err(|e| e.to_string())?;
        let mut writer = pair.master.take_writer().map_err(|e| e.to_string())?;
        let child = Arc::new(Mutex::new(child));
        let shared = Arc::new(Shared {
            state: Mutex::new(Queue::default()),
            data: Condvar::new(),
            space: Condvar::new(),
            ended: AtomicBool::new(false),
        });

        // Input: one writer thread keeps keystrokes in order and keeps a full
        // pty buffer from blocking a command.
        let (input, rx) = mpsc::channel::<Vec<u8>>();
        thread::Builder::new()
            .name("pty-writer".into())
            .spawn(move || {
                while let Ok(bytes) = rx.recv() {
                    if writer
                        .write_all(&bytes)
                        .and_then(|()| writer.flush())
                        .is_err()
                    {
                        break;
                    }
                }
            })
            .map_err(|e| e.to_string())?;

        let s = shared.clone();
        let c = child.clone();
        thread::Builder::new()
            .name("pty-reader".into())
            .spawn(move || {
                read_loop(&mut reader, &s);
                let code = reap(&c);
                if !s.ended.load(Ordering::SeqCst) {
                    on_exit(code);
                }
            })
            .map_err(|e| e.to_string())?;

        let s = shared.clone();
        thread::Builder::new()
            .name("pty-sender".into())
            .spawn(move || send_loop(&s))
            .map_err(|e| e.to_string())?;

        Ok(Session {
            shared,
            input,
            master: Mutex::new(pair.master),
            child,
            pid,
        })
    }

    /// Point the output at `sink`: repaint it with the replay buffer, then stream.
    pub fn attach(&self, sink: Channel<InvokeResponseBody>) {
        let mut st = self.shared.lock();
        st.pending = st.replay.clone();
        st.unacked = 0;
        st.hidden = false;
        st.overflow = false;
        st.sink = Some(sink);
        self.shared.data.notify_all();
        self.shared.space.notify_all();
    }

    pub fn write(&self, bytes: Vec<u8>) {
        let _ = self.input.send(bytes);
    }

    pub fn resize(&self, cols: u16, rows: u16) {
        let master = self.master.lock().unwrap_or_else(|e| e.into_inner());
        let _ = master.resize(PtySize {
            rows,
            cols,
            pixel_width: 0,
            pixel_height: 0,
        });
    }

    /// The webview parsed `bytes` more output.
    pub fn ack(&self, bytes: usize) {
        let mut st = self.shared.lock();
        st.unacked = st.unacked.saturating_sub(bytes);
        self.shared.space.notify_all();
    }

    /// The page shows (`false`) or hides (`true`) this session's terminal. A hidden
    /// session is not sent to, so its output costs the webview nothing, and the
    /// program keeps running (the reader never blocks on a hidden session). On
    /// show the queue is flushed in order; if it overflowed, the page is reset
    /// (an in-band RIS) and repainted from the replay buffer.
    pub fn set_hidden(&self, hidden: bool) {
        if !tuning().hide_pause {
            return;
        }
        let mut st = self.shared.lock();
        if st.hidden == hidden {
            return;
        }
        st.hidden = hidden;
        if !hidden && st.overflow {
            st.overflow = false;
            let mut repaint = b"\x1bc".to_vec();
            repaint.extend_from_slice(&st.replay);
            st.pending = repaint;
        }
        self.shared.data.notify_all();
        self.shared.space.notify_all();
    }

    /// Whether the output has ended (the process is gone).
    pub fn is_closed(&self) -> bool {
        self.shared.lock().closed
    }

    #[cfg(test)]
    pub fn pid(&self) -> Option<u32> {
        self.pid
    }

    /// Kill the process group (hangup, then kill after a grace) and reap.
    pub fn end(&self) {
        self.shared.ended.store(true, Ordering::SeqCst);
        if let Some(pid) = self.pid {
            // The child is a session leader (portable-pty calls setsid), so
            // its pid is its process group's id.
            let pgid = pid as libc::pid_t;
            unsafe { libc::killpg(pgid, libc::SIGHUP) };
            let deadline = Instant::now() + Duration::from_millis(400);
            loop {
                if self.child_gone() || Instant::now() >= deadline {
                    break;
                }
                thread::sleep(Duration::from_millis(10));
            }
            if !self.child_gone() {
                unsafe { libc::killpg(pgid, libc::SIGKILL) };
                let _ = self.child.lock().unwrap_or_else(|e| e.into_inner()).wait();
            }
        }
        let mut st = self.shared.lock();
        st.closed = true;
        st.sink = None;
        self.shared.data.notify_all();
        self.shared.space.notify_all();
    }

    fn child_gone(&self) -> bool {
        let mut child = self.child.lock().unwrap_or_else(|e| e.into_inner());
        matches!(child.try_wait(), Ok(Some(_)) | Err(_))
    }
}

/// Reap the child after EOF; its exit code, if it exits within a short wait.
fn reap(child: &Arc<Mutex<Box<dyn Child + Send + Sync>>>) -> Option<u32> {
    for _ in 0..200 {
        let status = child.lock().unwrap_or_else(|e| e.into_inner()).try_wait();
        match status {
            Ok(Some(s)) => return Some(s.exit_code()),
            Ok(None) => thread::sleep(Duration::from_millis(10)),
            Err(_) => return None,
        }
    }
    None
}

/// Read the pty until EOF, queueing output and blocking over the high watermark.
fn read_loop(reader: &mut dyn Read, shared: &Shared) {
    let mut buf = vec![0u8; READ_BUF];
    loop {
        let n = match reader.read(&mut buf) {
            Ok(0) | Err(_) => break,
            Ok(n) => n,
        };
        let mut st = shared.lock();
        st.replay.extend_from_slice(&buf[..n]);
        if st.replay.len() > REPLAY_CAP * 2 {
            let cut = st.replay.len() - REPLAY_CAP;
            st.replay.drain(..cut);
        }
        if st.sink.is_some() && st.hidden {
            // Paused: keep the stream in order up to the cap, then rely on the
            // replay buffer. Never block the program.
            if st.overflow {
                continue;
            }
            if st.pending.len() + n > tuning().hidden_cap {
                st.pending.clear();
                st.overflow = true;
            } else {
                st.pending.extend_from_slice(&buf[..n]);
            }
        } else if st.sink.is_some() {
            st.pending.extend_from_slice(&buf[..n]);
            shared.data.notify_all();
            let t = tuning();
            if st.pending.len() + st.unacked >= t.high_water {
                // A hidden session never blocks: set_hidden wakes this wait.
                while !st.closed
                    && st.sink.is_some()
                    && !st.hidden
                    && st.pending.len() + st.unacked > t.low_water
                {
                    st = shared.space.wait(st).unwrap_or_else(|e| e.into_inner());
                }
            }
        }
    }
    let mut st = shared.lock();
    st.closed = true;
    shared.data.notify_all();
}

/// Send queued output in coalesced messages.
fn send_loop(shared: &Shared) {
    let t = tuning();
    let mut last = Instant::now() - t.coalesce;
    let mut st = shared.lock();
    loop {
        while st.pending.is_empty() || st.sink.is_none() || st.hidden {
            if st.closed {
                return;
            }
            st = shared.data.wait(st).unwrap_or_else(|e| e.into_inner());
        }
        let since = last.elapsed();
        if since < t.coalesce && st.pending.len() < t.max_chunk && !st.closed {
            st = shared
                .data
                .wait_timeout(st, t.coalesce - since)
                .unwrap_or_else(|e| e.into_inner())
                .0;
            continue;
        }
        let n = st.pending.len().min(t.max_chunk);
        let chunk: Vec<u8> = st.pending.drain(..n).collect();
        st.unacked += n;
        let Some(sink) = st.sink.clone() else {
            continue;
        };
        drop(st);
        let sent = sink.send(InvokeResponseBody::Raw(chunk));
        last = Instant::now();
        st = shared.lock();
        if sent.is_err() {
            // The webview is gone: stop streaming; a later attach repaints.
            st.sink = None;
            st.unacked = 0;
            shared.space.notify_all();
        }
    }
}

/// One session per workspace root.
#[derive(Default)]
pub struct SessionRegistry {
    sessions: Mutex<HashMap<String, Arc<Session>>>,
}

impl SessionRegistry {
    fn lock(&self) -> MutexGuard<'_, HashMap<String, Arc<Session>>> {
        self.sessions.lock().unwrap_or_else(|e| e.into_inner())
    }

    fn get(&self, root: &str) -> Option<Arc<Session>> {
        self.lock().get(root).cloned()
    }

    /// End every session whose root is not in `roots`.
    pub fn sync(&self, roots: &[String]) {
        let gone: Vec<Arc<Session>> = {
            let mut map = self.lock();
            let drop_keys: Vec<String> =
                map.keys().filter(|k| !roots.contains(k)).cloned().collect();
            drop_keys.iter().filter_map(|k| map.remove(k)).collect()
        };
        for s in gone {
            thread::spawn(move || s.end());
        }
    }

    /// End every session and wait (app exit).
    pub fn end_all(&self) {
        let all: Vec<Arc<Session>> = self.lock().drain().map(|(_, s)| s).collect();
        for s in all {
            s.end();
        }
    }
}

/// The login shell in `root`, as the spike's terminals run it.
fn shell_command(root: &str) -> CommandBuilder {
    let mut cmd = CommandBuilder::new_default_prog();
    cmd.cwd(root);
    cmd.env("TERM", "xterm-256color");
    cmd.env("COLORTERM", "truecolor");
    cmd.env("TERM_PROGRAM", "daiku");
    cmd
}

fn clamp(v: u16, default: u16) -> u16 {
    if v == 0 { default } else { v.min(1000) }
}

/// Start (or reattach to) the session for `root` and stream its output to
/// `on_data`. Only a root the person opened gets a shell.
#[tauri::command]
pub async fn term_start(
    app: AppHandle,
    registry: State<'_, SessionRegistry>,
    root: String,
    cols: u16,
    rows: u16,
    on_data: Channel<InvokeResponseBody>,
) -> Result<(), String> {
    if commands::refuse(&app, &root).is_some() {
        return Err("not an open workspace".into());
    }
    if let Some(s) = registry.get(&root)
        && !s.is_closed()
    {
        s.resize(clamp(cols, 80), clamp(rows, 24));
        s.attach(on_data);
        return Ok(());
    }
    let (cols, rows) = (clamp(cols, 80), clamp(rows, 24));
    let cmd = shell_command(&root);
    let handle = app.clone();
    let exit_root = root.clone();
    let on_exit: OnExit = Box::new(move |code| {
        let _ = handle.emit(
            EXIT_EVENT,
            ExitPayload {
                root: exit_root,
                code,
            },
        );
    });
    let session =
        tauri::async_runtime::spawn_blocking(move || Session::spawn(cmd, cols, rows, on_exit))
            .await
            .map_err(|e| e.to_string())??;
    let session = Arc::new(session);
    session.attach(on_data);
    if let Some(old) = registry.lock().insert(root, session) {
        thread::spawn(move || old.end());
    }
    Ok(())
}

/// Keystrokes and pasted text from the terminal.
#[tauri::command]
pub fn term_write(registry: State<'_, SessionRegistry>, root: String, data: String) {
    if let Some(s) = registry.get(&root) {
        s.write(data.into_bytes());
    }
}

/// Raw bytes (xterm's binary input, such as legacy mouse reports).
#[tauri::command]
pub fn term_write_bytes(registry: State<'_, SessionRegistry>, root: String, data: Vec<u8>) {
    if let Some(s) = registry.get(&root) {
        s.write(data);
    }
}

#[tauri::command]
pub fn term_resize(registry: State<'_, SessionRegistry>, root: String, cols: u16, rows: u16) {
    if let Some(s) = registry.get(&root) {
        s.resize(clamp(cols, 80), clamp(rows, 24));
    }
}

/// The terminal for `root` was shown or hidden (see `Session::set_hidden`).
#[tauri::command]
pub fn term_set_hidden(registry: State<'_, SessionRegistry>, root: String, hidden: bool) {
    if let Some(s) = registry.get(&root) {
        s.set_hidden(hidden);
    }
}

/// Flow control: the webview parsed `bytes` more output.
#[tauri::command]
pub fn term_ack(registry: State<'_, SessionRegistry>, root: String, bytes: usize) {
    if let Some(s) = registry.get(&root) {
        s.ack(bytes);
    }
}

/// End one root's session.
#[tauri::command]
pub async fn term_end(registry: State<'_, SessionRegistry>, root: String) -> Result<(), String> {
    let session = registry.lock().remove(&root);
    if let Some(s) = session {
        tauri::async_runtime::spawn_blocking(move || s.end())
            .await
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

/// Reconcile sessions with the open set: end those whose root left it. Called
/// next to `sync_watchers`.
#[tauri::command]
pub fn sync_sessions(app: AppHandle, registry: State<'_, SessionRegistry>, roots: Vec<String>) {
    let allowed: Vec<String> = roots
        .into_iter()
        .filter(|r| {
            app.try_state::<crate::view_state::ViewStateStore>()
                .is_some_and(|store| store.allows(r))
        })
        .collect();
    registry.sync(&allowed);
}

#[cfg(test)]
mod tests {
    use super::*;

    fn collecting_sink() -> (Channel<InvokeResponseBody>, Arc<Mutex<Vec<u8>>>) {
        let got = Arc::new(Mutex::new(Vec::new()));
        let g = got.clone();
        let ch = Channel::new(move |body| {
            if let InvokeResponseBody::Raw(b) = body {
                g.lock().unwrap().extend_from_slice(&b);
            }
            Ok(())
        });
        (ch, got)
    }

    fn wait_for(mut f: impl FnMut() -> bool) -> bool {
        for _ in 0..300 {
            if f() {
                return true;
            }
            thread::sleep(Duration::from_millis(20));
        }
        false
    }

    fn alive(pid: u32) -> bool {
        unsafe { libc::kill(pid as libc::pid_t, 0) == 0 }
    }

    #[test]
    fn output_arrives_and_exit_is_reported() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", "echo hi; exit 3"]);
        let exited = Arc::new(Mutex::new(None));
        let e = exited.clone();
        let s =
            Session::spawn(cmd, 80, 24, Box::new(move |c| *e.lock().unwrap() = Some(c))).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| got
            .lock()
            .unwrap()
            .windows(2)
            .any(|w| w == b"hi")));
        assert!(wait_for(|| exited.lock().unwrap().is_some()));
        assert_eq!(*exited.lock().unwrap(), Some(Some(3)));
        s.end();
    }

    #[test]
    fn input_round_trips_and_end_kills_the_process_group() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", "sleep 60 & read x; echo got:$x; wait"]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        s.write(b"ping\n".to_vec());
        assert!(wait_for(|| {
            String::from_utf8_lossy(&got.lock().unwrap()).contains("got:ping")
        }));
        let pid = s.pid().unwrap();
        assert!(alive(pid));
        s.end();
        assert!(!alive(pid), "shell still exists after end");
        // The background sleep was in the same group: nothing is left in it.
        assert!(wait_for(
            || unsafe { libc::killpg(pid as libc::pid_t, 0) } == -1
        ));
    }

    #[test]
    fn reader_blocks_over_the_high_watermark_until_acked() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", "head -c 3000000 /dev/zero | tr '\\0' x"]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| got.lock().unwrap().len() >= tuning().low_water));
        thread::sleep(Duration::from_millis(300));
        // Nothing acked: only a bounded amount went out.
        let unacked_cap = tuning().high_water + 2 * tuning().max_chunk + READ_BUF;
        assert!(
            got.lock().unwrap().len() <= unacked_cap,
            "{}",
            got.lock().unwrap().len()
        );
        // Ack everything as it arrives until all 3 MB is through.
        let mut acked = 0;
        assert!(wait_for(|| {
            let len = got.lock().unwrap().len();
            s.ack(len - acked);
            acked = len;
            len >= 3_000_000
        }));
        s.end();
    }

    #[test]
    fn a_hidden_session_holds_output_until_shown() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", "sleep 0.4; echo late; sleep 60"]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        s.set_hidden(true);
        thread::sleep(Duration::from_millis(1200));
        assert!(
            !String::from_utf8_lossy(&got.lock().unwrap()).contains("late"),
            "output reached a hidden page"
        );
        s.set_hidden(false);
        assert!(wait_for(
            || String::from_utf8_lossy(&got.lock().unwrap()).contains("late")
        ));
        s.end();
    }

    #[test]
    fn a_hidden_flood_overflows_to_a_reset_and_replay() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args([
            "-c",
            "sleep 0.3; head -c 12000000 /dev/zero | tr '\\0' x; echo done; sleep 60",
        ]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        s.set_hidden(true);
        // The program is never blocked: it reaches "done" while hidden.
        assert!(wait_for(|| {
            let st = s.shared.lock();
            st.overflow && st.replay.windows(4).any(|w| w == b"done")
        }));
        assert!(
            got.lock().unwrap().len() < 100_000,
            "a hidden page was sent the flood"
        );
        s.set_hidden(false);
        assert!(wait_for(|| {
            let g = got.lock().unwrap();
            g.windows(2).any(|w| w == b"\x1bc") && g.ends_with(b"done\r\n")
        }));
        s.end();
    }

    #[test]
    fn hiding_a_session_blocked_at_the_high_water_unblocks_it() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args([
            "-c",
            "head -c 3000000 /dev/zero | tr '\\0' x; echo done; sleep 60",
        ]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        // Shown and never acked: the reader blocks at the high watermark.
        assert!(wait_for(|| got.lock().unwrap().len() >= tuning().low_water));
        thread::sleep(Duration::from_millis(300));
        s.set_hidden(true);
        // Hidden: the program must run to the end.
        assert!(wait_for(|| {
            let st = s.shared.lock();
            st.replay.windows(4).any(|w| w == b"done")
        }));
        s.end();
    }

    #[test]
    fn replay_repaints_a_reattached_view() {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", "echo first; sleep 60"]);
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| got
            .lock()
            .unwrap()
            .windows(5)
            .any(|w| w == b"first")));
        let (ch2, got2) = collecting_sink();
        s.attach(ch2);
        assert!(wait_for(|| got2
            .lock()
            .unwrap()
            .windows(5)
            .any(|w| w == b"first")));
        s.end();
    }
}
