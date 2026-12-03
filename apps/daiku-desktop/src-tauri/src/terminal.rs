//! The backend for the embedded terminal.
//!
//! One PTY session per open workspace root, held by [`SessionRegistry`] (the
//! shape of `watch::WatchRegistry`). A reader thread feeds a coalescing sender
//! thread, which pushes raw bytes down a `tauri::ipc::Channel`. The webview acks
//! what it has parsed, and the reader blocks while too many bytes are unacked.
//!
//! Terminal input and output are never logged or written to disk.

mod modes;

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

use crate::commands::refuse;
use modes::ModeTracker;

/// Minimum gap between two messages to the webview. The first chunk after
/// idle goes out at once (typing echo is never delayed). Later chunks wait
/// until this long after the previous send, so a flood coalesces.
pub const COALESCE: Duration = Duration::from_millis(4);

/// The most bytes in one message to the webview.
pub const MAX_CHUNK: usize = 262_144;

/// The reader blocks once sent-but-unacked plus queued bytes reach this.
pub const HIGH_WATER: usize = 1_000_000;

/// A blocked reader resumes once unacked plus queued bytes fall below this.
pub const LOW_WATER: usize = 250_000;

/// The most a hidden session queues for its page. Past it the queue is
/// dropped and the view is repainted from the replay buffer when shown.
pub const HIDDEN_CAP: usize = 8 * 1024 * 1024;

/// Bytes kept per session for repainting a view.
pub const REPLAY_CAP: usize = 1_500_000;

/// How long an ended session gets to exit after SIGHUP before SIGKILL.
pub const END_GRACE: Duration = Duration::from_millis(400);

/// One read from the pty.
const READ_BUF: usize = 64 * 1024;

/// The Tauri event sent when a session's process exits on its own.
pub const EXIT_EVENT: &str = "terminal-exit";

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
struct ExitPayload {
    root: String,
    code: Option<i32>,
}

type OnExit = Box<dyn FnOnce(Option<i32>) + Send>;

#[derive(Default)]
struct Queue {
    /// Bytes read and not yet sent to the webview.
    pending: Vec<u8>,
    /// Bytes sent and not yet acked.
    unacked: usize,
    /// Recent output, for repainting a view.
    replay: Vec<u8>,
    /// The replay buffer was cut, so it starts mid-line.
    trimmed: bool,
    /// The DEC private modes the program has set.
    modes: ModeTracker,
    sink: Option<Channel<InvokeResponseBody>>,
    /// The reader hit EOF or the session was ended.
    closed: bool,
    /// The page's terminal is not shown: nothing is sent, output queues.
    hidden: bool,
    /// While hidden, the queue passed the cap and was dropped. On show, the
    /// page is reset and repainted.
    overflow: bool,
}

impl Queue {
    /// Replace the pending bytes with a full repaint: reset, replay, modes.
    /// Returns whether anything was queued (the program should then redraw).
    fn repaint(&mut self) -> bool {
        self.pending.clear();
        if self.replay.is_empty() {
            return false;
        }
        let start = if self.trimmed {
            self.replay
                .iter()
                .position(|&b| b == b'\n')
                .map_or(0, |i| i + 1)
        } else {
            0
        };
        self.pending.extend_from_slice(b"\x1bc");
        self.pending.extend_from_slice(&self.replay[start..]);
        self.pending.extend_from_slice(&self.modes.restore());
        true
    }
}

struct Shared {
    state: Mutex<Queue>,
    /// Wakes the sender: new data, a new sink, or closed.
    data: Condvar,
    /// Wakes the reader: bytes acked, a sink dropped, or closed.
    space: Condvar,
    /// `hangup` was called: the exit was ours, so no exit event.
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
    /// The process groups `hangup` signalled, for `finish` to check and kill.
    groups: Mutex<Vec<libc::pid_t>>,
}

impl Session {
    /// Spawn `cmd` on a new pty of `cols` x `rows`. `on_exit` runs once, from the
    /// reader thread, when the output ends (the process exited on its own).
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
            groups: Mutex::new(Vec::new()),
        })
    }

    /// Point the output at `sink`: repaint it (reset, replay, modes), then stream.
    pub fn attach(&self, sink: Channel<InvokeResponseBody>) {
        let painted = {
            let mut st = self.shared.lock();
            st.unacked = 0;
            st.hidden = false;
            st.overflow = false;
            st.sink = Some(sink);
            let painted = st.repaint();
            self.shared.data.notify_all();
            self.shared.space.notify_all();
            painted
        };
        if painted {
            self.winch();
        }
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
    /// session is not sent to, so its output costs the webview nothing. The
    /// program keeps running (the reader never blocks on a hidden session). On
    /// show the queue is flushed in order. If it overflowed, the page is
    /// repainted instead (reset, replay, modes) and the program is told to redraw.
    pub fn set_hidden(&self, hidden: bool) {
        let painted = {
            let mut st = self.shared.lock();
            if st.hidden == hidden {
                return;
            }
            st.hidden = hidden;
            let mut painted = false;
            if !hidden && st.overflow {
                st.overflow = false;
                painted = st.repaint();
            }
            self.shared.data.notify_all();
            self.shared.space.notify_all();
            painted
        };
        if painted {
            self.winch();
        }
    }

    /// Whether the output has ended (the process is gone).
    pub fn is_closed(&self) -> bool {
        self.shared.lock().closed
    }

    #[cfg(test)]
    pub fn pid(&self) -> Option<u32> {
        self.pid
    }

    /// SIGWINCH to the terminal's foreground group, else to the shell.
    fn winch(&self) {
        let leader = {
            let master = self.master.lock().unwrap_or_else(|e| e.into_inner());
            master.process_group_leader()
        };
        let group = leader
            .filter(|&g| g > 0)
            .or(self.pid.map(|p| p as libc::pid_t));
        if let Some(g) = group {
            // SAFETY: killpg only sends a signal.
            unsafe { libc::killpg(g, libc::SIGWINCH) };
        }
    }

    /// Mark the session ended and send SIGHUP to the shell's group and to the
    /// terminal's foreground group when they differ. An interactive shell runs
    /// each job in its own group, so the shell's group alone misses the job.
    pub fn hangup(&self) {
        self.shared.ended.store(true, Ordering::SeqCst);
        // Stop streaming and wake a reader blocked on flow control. It must
        // keep draining the pty, or an exiting process hangs on its output.
        {
            let mut st = self.shared.lock();
            st.sink = None;
            self.shared.data.notify_all();
            self.shared.space.notify_all();
        }
        let Some(pid) = self.pid else { return };
        // Already reaped: the pid may be reused, so signal nothing.
        if self.child_gone() {
            return;
        }
        // The child is a session leader (portable-pty calls setsid), so its
        // pid is its process group's id.
        let shell = pid as libc::pid_t;
        let foreground = {
            let master = self.master.lock().unwrap_or_else(|e| e.into_inner());
            master.process_group_leader()
        };
        let mut groups = vec![shell];
        if let Some(g) = foreground.filter(|&g| g > 0 && g != shell) {
            groups.push(g);
        }
        for &g in &groups {
            // SAFETY: killpg only sends a signal.
            unsafe { libc::killpg(g, libc::SIGHUP) };
        }
        *self.groups.lock().unwrap_or_else(|e| e.into_inner()) = groups;
    }

    /// Wait until `deadline` for the shell and its groups to go, then SIGKILL
    /// each group still alive, reap the shell, and close the output.
    pub fn finish(&self, deadline: Instant) {
        let groups = self
            .groups
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .clone();
        loop {
            if (self.child_gone() && !groups.iter().any(|&g| group_alive(g)))
                || Instant::now() >= deadline
            {
                break;
            }
            thread::sleep(Duration::from_millis(10));
        }
        for &g in &groups {
            if group_alive(g) {
                // SAFETY: killpg only sends a signal.
                unsafe { libc::killpg(g, libc::SIGKILL) };
            }
        }
        if !self.child_gone() {
            let _ = self.child.lock().unwrap_or_else(|e| e.into_inner()).wait();
        }
        let mut st = self.shared.lock();
        st.closed = true;
        st.sink = None;
        self.shared.data.notify_all();
        self.shared.space.notify_all();
    }

    /// End the session: hang up, give it `END_GRACE`, then kill and reap.
    pub fn end(&self) {
        self.hangup();
        self.finish(Instant::now() + END_GRACE);
    }

    fn child_gone(&self) -> bool {
        let mut child = self.child.lock().unwrap_or_else(|e| e.into_inner());
        matches!(child.try_wait(), Ok(Some(_)) | Err(_))
    }
}

/// Whether any process is left in `group`. EPERM counts as alive: macOS gives
/// it for a process that is still exiting.
fn group_alive(group: libc::pid_t) -> bool {
    // SAFETY: signal 0 only checks that the group exists.
    let r = unsafe { libc::killpg(group, 0) };
    r == 0 || std::io::Error::last_os_error().raw_os_error() != Some(libc::ESRCH)
}

/// Reap the child after EOF. Its exit code, if it exits within a short wait.
/// `None` when a signal ended it or the wait failed.
fn reap(child: &Arc<Mutex<Box<dyn Child + Send + Sync>>>) -> Option<i32> {
    for _ in 0..200 {
        let status = child.lock().unwrap_or_else(|e| e.into_inner()).try_wait();
        match status {
            Ok(Some(s)) => {
                return if s.signal().is_some() {
                    None
                } else {
                    Some(s.exit_code() as i32)
                };
            }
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
        st.modes.feed(&buf[..n]);
        st.replay.extend_from_slice(&buf[..n]);
        if st.replay.len() > REPLAY_CAP * 2 {
            let cut = st.replay.len() - REPLAY_CAP;
            st.replay.drain(..cut);
            st.trimmed = true;
        }
        if st.sink.is_some() && st.hidden {
            // Paused: keep the stream in order up to the cap, then rely on the
            // replay buffer. Never block the program.
            if st.overflow {
                continue;
            }
            if st.pending.len() + n > HIDDEN_CAP {
                st.pending.clear();
                st.overflow = true;
            } else {
                st.pending.extend_from_slice(&buf[..n]);
            }
        } else if st.sink.is_some() {
            st.pending.extend_from_slice(&buf[..n]);
            shared.data.notify_all();
            if st.pending.len() + st.unacked >= HIGH_WATER {
                // A hidden session never blocks: set_hidden wakes this wait.
                while !st.closed
                    && st.sink.is_some()
                    && !st.hidden
                    && st.pending.len() + st.unacked > LOW_WATER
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
    let mut last = Instant::now() - COALESCE;
    let mut st = shared.lock();
    loop {
        while st.pending.is_empty() || st.sink.is_none() || st.hidden {
            if st.closed {
                return;
            }
            st = shared.data.wait(st).unwrap_or_else(|e| e.into_inner());
        }
        let since = last.elapsed();
        if since < COALESCE && st.pending.len() < MAX_CHUNK && !st.closed {
            st = shared
                .data
                .wait_timeout(st, COALESCE - since)
                .unwrap_or_else(|e| e.into_inner())
                .0;
            continue;
        }
        let n = st.pending.len().min(MAX_CHUNK);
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
            // The webview is gone: stop streaming. A later attach repaints.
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
    /// Held across `start_or_attach`, so one root never spawns twice at once.
    starting: Mutex<()>,
}

impl SessionRegistry {
    fn lock(&self) -> MutexGuard<'_, HashMap<String, Arc<Session>>> {
        self.sessions.lock().unwrap_or_else(|e| e.into_inner())
    }

    pub fn get(&self, root: &str) -> Option<Arc<Session>> {
        self.lock().get(root).cloned()
    }

    /// Start (or re-attach to) the session for `root` and stream it to `sink`.
    /// A root that `allowed` refuses gets nothing, and `spawn` is not called.
    pub fn start_or_attach(
        &self,
        root: &str,
        cols: u16,
        rows: u16,
        sink: Channel<InvokeResponseBody>,
        allowed: impl Fn(&str) -> bool,
        spawn: impl FnOnce() -> Result<Session, String>,
    ) -> Result<(), String> {
        if !allowed(root) {
            return Err("not an open workspace".into());
        }
        let _starting = self.starting.lock().unwrap_or_else(|e| e.into_inner());
        let (cols, rows) = (clamp(cols, 80), clamp(rows, 24));
        if let Some(s) = self.get(root)
            && !s.is_closed()
        {
            s.resize(cols, rows);
            s.attach(sink);
            return Ok(());
        }
        let session = Arc::new(spawn()?);
        session.attach(sink);
        if let Some(old) = self.lock().insert(root.to_string(), session) {
            thread::spawn(move || old.end());
        }
        Ok(())
    }

    /// End every session whose root is not in `open`, or that `allowed` refuses.
    /// Never starts one. Each ends on its own thread, so this returns at once.
    pub fn sync(&self, open: &[String], allowed: impl Fn(&str) -> bool) {
        let gone: Vec<Arc<Session>> = {
            let mut map = self.lock();
            let drop_keys: Vec<String> = map
                .keys()
                .filter(|k| !open.contains(k) || !allowed(k))
                .cloned()
                .collect();
            drop_keys.iter().filter_map(|k| map.remove(k)).collect()
        };
        for s in gone {
            thread::spawn(move || s.end());
        }
    }

    /// Mark every session hidden (the window was closed to the Dock).
    /// Unused under `measure`, where closing the window really closes it.
    #[cfg_attr(feature = "measure", allow(dead_code))]
    pub fn hide_all(&self) {
        let all: Vec<Arc<Session>> = self.lock().values().cloned().collect();
        for s in all {
            s.set_hidden(true);
        }
    }

    /// End every session and wait (app exit). All get one shared grace.
    pub fn end_all(&self) {
        let all: Vec<Arc<Session>> = self.lock().drain().map(|(_, s)| s).collect();
        for s in &all {
            s.hangup();
        }
        let deadline = Instant::now() + END_GRACE;
        for s in &all {
            s.finish(deadline);
        }
    }
}

impl Drop for SessionRegistry {
    fn drop(&mut self) {
        self.end_all();
    }
}

/// `$SHELL` when it is an absolute path listed in `etc_shells` (the text of
/// `/etc/shells`). Comments and blank lines are ignored, entries are trimmed.
fn pick_shell(env_shell: Option<&str>, etc_shells: &str) -> Option<String> {
    let shell = env_shell?.trim();
    if !shell.starts_with('/') {
        return None;
    }
    etc_shells
        .lines()
        .map(str::trim)
        .filter(|l| !l.is_empty() && !l.starts_with('#'))
        .any(|l| l == shell)
        .then(|| shell.to_string())
}

/// The person's login shell in `root`. The program never comes from the
/// workspace: it is `$SHELL` if listed in `/etc/shells`, else the account's shell.
fn shell_command(root: &str) -> CommandBuilder {
    let env_shell = std::env::var("SHELL").ok();
    let etc_shells = std::fs::read_to_string("/etc/shells").unwrap_or_default();
    shell_command_with(root, env_shell.as_deref(), &etc_shells)
}

fn shell_command_with(root: &str, env_shell: Option<&str>, etc_shells: &str) -> CommandBuilder {
    // new_default_prog runs $SHELL from this builder's env as a login shell, and
    // falls back to the passwd shell when it is unset.
    let mut cmd = CommandBuilder::new_default_prog();
    match pick_shell(env_shell, etc_shells) {
        Some(shell) => cmd.env("SHELL", shell),
        None => cmd.env_remove("SHELL"),
    }
    cmd.cwd(root);
    cmd.env("TERM", "xterm-256color");
    cmd.env("COLORTERM", "truecolor");
    cmd.env("TERM_PROGRAM", "daiku");
    cmd
}

fn clamp(v: u16, default: u16) -> u16 {
    if v == 0 { default } else { v.min(1000) }
}

/// Start (or re-attach to) the session for `root` and stream its output to
/// `on_output`. Only a root the person opened gets a shell.
#[tauri::command]
pub async fn term_start(
    app: AppHandle,
    root: String,
    cols: u16,
    rows: u16,
    on_output: Channel<InvokeResponseBody>,
) -> Result<(), String> {
    if refuse(&app, &root).is_some() {
        return Err("not an open workspace".into());
    }
    let handle = app.clone();
    tauri::async_runtime::spawn_blocking(move || {
        let registry = handle.state::<SessionRegistry>();
        let allowed = |r: &str| refuse(&handle, r).is_none();
        let spawn = || {
            let cmd = shell_command(&root);
            let (h, exit_root) = (handle.clone(), root.clone());
            let on_exit: OnExit = Box::new(move |code| {
                let _ = h.emit(
                    EXIT_EVENT,
                    ExitPayload {
                        root: exit_root,
                        code,
                    },
                );
            });
            Session::spawn(cmd, clamp(cols, 80), clamp(rows, 24), on_exit)
        };
        registry.start_or_attach(&root, cols, rows, on_output, allowed, spawn)
    })
    .await
    .map_err(|e| e.to_string())?
}

/// The session for `root`, when the root is open and has one.
fn session_for(app: &AppHandle, registry: &SessionRegistry, root: &str) -> Option<Arc<Session>> {
    if refuse(app, root).is_some() {
        return None;
    }
    registry.get(root)
}

/// Keystrokes and pasted text from the terminal.
#[tauri::command]
pub fn term_write(
    app: AppHandle,
    registry: State<'_, SessionRegistry>,
    root: String,
    data: String,
) {
    if let Some(s) = session_for(&app, &registry, &root) {
        s.write(data.into_bytes());
    }
}

/// Raw bytes (xterm's binary input, such as legacy mouse reports).
#[tauri::command]
pub fn term_write_bytes(
    app: AppHandle,
    registry: State<'_, SessionRegistry>,
    root: String,
    data: Vec<u8>,
) {
    if let Some(s) = session_for(&app, &registry, &root) {
        s.write(data);
    }
}

#[tauri::command]
pub fn term_resize(
    app: AppHandle,
    registry: State<'_, SessionRegistry>,
    root: String,
    cols: u16,
    rows: u16,
) {
    if let Some(s) = session_for(&app, &registry, &root) {
        s.resize(clamp(cols, 80), clamp(rows, 24));
    }
}

/// Flow control: the webview parsed `bytes` more output.
#[tauri::command]
pub fn term_ack(app: AppHandle, registry: State<'_, SessionRegistry>, root: String, bytes: usize) {
    if let Some(s) = session_for(&app, &registry, &root) {
        s.ack(bytes);
    }
}

/// The terminal for `root` was shown or hidden (see `Session::set_hidden`).
#[tauri::command]
pub fn term_set_hidden(
    app: AppHandle,
    registry: State<'_, SessionRegistry>,
    root: String,
    hidden: bool,
) {
    if let Some(s) = session_for(&app, &registry, &root) {
        s.set_hidden(hidden);
    }
}

/// Reconcile sessions with the open set: end those whose root left it. Called
/// next to `sync_watchers`.
#[tauri::command]
pub fn sync_sessions(app: AppHandle, registry: State<'_, SessionRegistry>, open: Vec<String>) {
    registry.sync(&open, |r| refuse(&app, r).is_none());
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::ops::Deref;
    use std::sync::atomic::AtomicUsize;

    type Got = Arc<Mutex<Vec<u8>>>;
    type Chunks = Arc<Mutex<Vec<usize>>>;

    fn collecting_sink() -> (Channel<InvokeResponseBody>, Got, Chunks) {
        let got: Got = Arc::new(Mutex::new(Vec::new()));
        let chunks: Chunks = Arc::new(Mutex::new(Vec::new()));
        let (g, c) = (got.clone(), chunks.clone());
        let ch = Channel::new(move |body| {
            if let InvokeResponseBody::Raw(b) = body {
                c.lock().unwrap().push(b.len());
                g.lock().unwrap().extend_from_slice(&b);
            }
            Ok(())
        });
        (ch, got, chunks)
    }

    /// Poll `f` for up to 6 s.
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
        // SAFETY: signal 0 only checks that the process exists.
        unsafe { libc::kill(pid as libc::pid_t, 0) == 0 }
    }

    fn text(got: &Got) -> String {
        String::from_utf8_lossy(&got.lock().unwrap()).into_owned()
    }

    fn has(got: &Got, needle: &str) -> bool {
        text(got).contains(needle)
    }

    /// The pid printed as `tag:<digits>` on its own line, once it has arrived.
    /// The shell's echo of the command (`tag:$$`) has no digits and is skipped.
    fn pid_after(got: &Got, tag: &str) -> Option<u32> {
        let t = text(got);
        let key = format!("{tag}:");
        t.match_indices(&key).find_map(|(i, _)| {
            let rest = &t[i + key.len()..];
            let digits: String = rest.chars().take_while(char::is_ascii_digit).collect();
            let done = rest[digits.len()..].starts_with(['\r', '\n']);
            if done { digits.parse().ok() } else { None }
        })
    }

    /// A session that is ended when the test ends, even on a failed assert.
    struct Ended(Session);

    impl Deref for Ended {
        type Target = Session;
        fn deref(&self) -> &Session {
            &self.0
        }
    }

    impl Drop for Ended {
        fn drop(&mut self) {
            self.0.end();
        }
    }

    fn sh(script: &str) -> CommandBuilder {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.args(["-c", script]);
        cmd
    }

    fn spawn(cmd: CommandBuilder) -> Ended {
        Ended(Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap())
    }

    fn spawn_sh(script: &str) -> Ended {
        spawn(sh(script))
    }

    /// An interactive shell whose foreground job ignores SIGHUP, with the
    /// job's pid.
    fn stubborn() -> (Session, Got, u32) {
        let mut cmd = CommandBuilder::new("/bin/sh");
        cmd.arg("-i");
        let s = Session::spawn(cmd, 80, 24, Box::new(|_| {})).unwrap();
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        s.write(b"sh -c 'trap \"\" HUP; echo job:$$; while :; do sleep 1; done'\n".to_vec());
        assert!(
            wait_for(|| pid_after(&got, "job").is_some()),
            "{:?}",
            text(&got)
        );
        let job = pid_after(&got, "job").unwrap();
        (s, got, job)
    }

    // AC2

    #[test]
    fn a_flood_never_acked_stays_under_the_high_water() {
        let s = spawn_sh("head -c 3000000 /dev/zero | tr '\\0' x");
        let (ch, got, chunks) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| got.lock().unwrap().len() >= LOW_WATER));
        // Prove it stays bounded: nothing is acked, so nothing more may flow.
        thread::sleep(Duration::from_millis(300));
        let cap = HIGH_WATER + MAX_CHUNK + READ_BUF;
        let len = got.lock().unwrap().len();
        assert!(len <= cap, "{len} > {cap}");
        assert!(chunks.lock().unwrap().iter().all(|&n| n <= MAX_CHUNK));
    }

    #[test]
    fn acking_drains_a_3_mb_flood_in_bounded_chunks() {
        let s = spawn_sh("head -c 3000000 /dev/zero | tr '\\0' x");
        let (ch, got, chunks) = collecting_sink();
        s.attach(ch);
        let mut acked = 0;
        assert!(wait_for(|| {
            let len = got.lock().unwrap().len();
            s.ack(len - acked);
            acked = len;
            len >= 3_000_000
        }));
        let max = chunks.lock().unwrap().iter().copied().max().unwrap();
        assert!(max <= MAX_CHUNK, "chunk of {max}");
    }

    // AC3

    #[test]
    fn a_hidden_session_holds_output_until_shown_in_order() {
        let s = spawn_sh("sleep 0.2; echo one; echo two; sleep 60");
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        s.set_hidden(true);
        // The replay and the queue are fed together, so "two" in the replay
        // means it was queued, and held.
        assert!(wait_for(|| s.shared.lock().replay.ends_with(b"two\r\n")));
        assert!(
            got.lock().unwrap().is_empty(),
            "output reached a hidden page"
        );
        s.set_hidden(false);
        assert!(wait_for(|| has(&got, "one\r\ntwo\r\n")));
    }

    #[test]
    fn hiding_a_session_blocked_at_the_high_water_unblocks_it() {
        let s = spawn_sh("head -c 3000000 /dev/zero | tr '\\0' x; echo done; sleep 60");
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        // Shown and never acked: the reader blocks at the high watermark.
        assert!(wait_for(|| got.lock().unwrap().len() >= LOW_WATER));
        thread::sleep(Duration::from_millis(300));
        s.set_hidden(true);
        // Hidden: the program must run to the end.
        assert!(wait_for(|| s.shared.lock().replay.ends_with(b"done\r\n")));
    }

    // AC4

    #[test]
    fn replay_repaints_a_reattached_view() {
        let s = spawn_sh("printf '\\033[?2004h'; echo first; sleep 60");
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| has(&got, "first")));
        let (ch2, got2, _) = collecting_sink();
        s.attach(ch2);
        assert!(wait_for(|| has(&got2, "first")));
        let g = got2.lock().unwrap();
        assert!(g.starts_with(b"\x1bc"));
        assert!(g.ends_with(b"\x1b[?2004h"));
    }

    #[test]
    fn a_hidden_flood_repaints_with_reset_tail_and_modes() {
        let s = spawn_sh(
            "sleep 0.3; printf '\\033[?1049h\\033[?2004h\\033[?1006h'; \
             yes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx | head -c 12000000; echo done; sleep 60",
        );
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        s.set_hidden(true);
        // The program is never blocked: it reaches "done" while hidden.
        assert!(wait_for(|| {
            let st = s.shared.lock();
            st.overflow && st.replay.ends_with(b"done\r\n")
        }));
        assert!(
            got.lock().unwrap().len() < 100_000,
            "a hidden page was sent the flood"
        );
        s.set_hidden(false);
        let tail = b"done\r\n\x1b[?1049h\x1b[?1006h\x1b[?2004h";
        assert!(wait_for(|| got.lock().unwrap().ends_with(tail)));
        let g = got.lock().unwrap();
        assert!(g.starts_with(b"\x1bc"));
        assert!(
            g.len() < HIDDEN_CAP,
            "repaint should be the replay, not the queue"
        );
    }

    #[test]
    fn showing_after_an_overflow_sends_sigwinch_to_the_program() {
        let s = spawn_sh(
            "trap 'echo winch' WINCH; sleep 0.3; \
             yes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx | head -c 12000000; echo done; \
             while :; do sleep 0.1; done",
        );
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        s.set_hidden(true);
        assert!(wait_for(|| {
            let st = s.shared.lock();
            st.overflow && st.replay.windows(4).any(|w| w == b"done")
        }));
        assert!(!has(&got, "winch"));
        s.set_hidden(false);
        assert!(wait_for(|| has(&got, "winch")));
    }

    // AC6

    #[test]
    fn end_kills_a_background_job_in_the_shells_group() {
        let s = spawn_sh("sleep 60 & echo bg:$!; wait");
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        assert!(wait_for(|| pid_after(&got, "bg").is_some()));
        let bg = pid_after(&got, "bg").unwrap();
        let shell = s.pid().unwrap();
        assert!(alive(bg) && alive(shell));
        s.end();
        assert!(!alive(shell), "shell still exists after end");
        assert!(wait_for(|| !alive(bg)), "background job survived");
    }

    #[test]
    fn end_kills_a_foreground_job_that_ignores_hangup_after_the_grace() {
        let (s, _got, job) = stubborn();
        assert!(alive(job));
        let started = Instant::now();
        s.end();
        let took = started.elapsed();
        assert!(wait_for(|| !alive(job)), "foreground job survived");
        assert!(took >= END_GRACE - Duration::from_millis(50), "{took:?}");
        assert!(wait_for(|| !alive(s.pid().unwrap())));
    }

    #[test]
    fn a_shell_that_exits_on_hangup_ends_well_before_the_grace() {
        let s = spawn_sh("sleep 60");
        let (ch, _got, _) = collecting_sink();
        s.attach(ch);
        let started = Instant::now();
        s.end();
        let took = started.elapsed();
        assert!(took < END_GRACE / 2, "{took:?}");
    }

    #[test]
    fn ending_a_shell_that_already_exited_signals_nothing() {
        let s = spawn_sh("exit 0");
        assert!(wait_for(|| s.is_closed()));
        assert!(wait_for(|| s.child_gone()));
        let started = Instant::now();
        s.end();
        let took = started.elapsed();
        assert!(s.groups.lock().unwrap().is_empty());
        assert!(took < END_GRACE / 4, "{took:?}");
    }

    #[test]
    fn ending_a_live_session_does_not_call_on_exit() {
        let called = Arc::new(AtomicBool::new(false));
        let c = called.clone();
        let s = Session::spawn(
            sh("sleep 60"),
            80,
            24,
            Box::new(move |_| c.store(true, Ordering::SeqCst)),
        )
        .unwrap();
        s.end();
        assert!(wait_for(|| s.is_closed()));
        thread::sleep(Duration::from_millis(300));
        assert!(!called.load(Ordering::SeqCst));
    }

    // R2, AC1

    #[test]
    fn pick_shell_accepts_only_an_absolute_listed_path() {
        let list = "# comment\n\n/bin/sh\n  /bin/zsh  \n#/bin/fish\n";
        assert_eq!(
            pick_shell(Some("/bin/sh"), list).as_deref(),
            Some("/bin/sh")
        );
        assert_eq!(
            pick_shell(Some("/bin/zsh"), list).as_deref(),
            Some("/bin/zsh")
        );
        assert_eq!(pick_shell(Some("/bin/bash"), list), None);
        assert_eq!(pick_shell(Some("sh"), "sh\n"), None);
        assert_eq!(pick_shell(None, list), None);
        assert_eq!(pick_shell(Some("/bin/fish"), list), None);
        assert_eq!(
            pick_shell(Some(" /bin/sh "), list).as_deref(),
            Some("/bin/sh")
        );
    }

    #[test]
    fn the_shell_runs_as_a_login_shell_in_the_root_with_the_terminal_variables() {
        let dir = tempfile::tempdir().unwrap();
        let root = dir.path().canonicalize().unwrap();
        let mut cmd = shell_command_with(root.to_str().unwrap(), Some("/bin/sh"), "/bin/sh\n");
        // Keep the login shell out of the developer's profile.
        cmd.env("HOME", root.to_str().unwrap());
        let s = spawn(cmd);
        let (ch, got, _) = collecting_sink();
        s.attach(ch);
        s.write(b"echo \"$0|$PWD|$TERM|$COLORTERM|$TERM_PROGRAM\"; exit\n".to_vec());
        let want = format!("-sh|{}|xterm-256color|truecolor|daiku", root.display());
        assert!(wait_for(|| has(&got, &want)), "{}", text(&got));
    }

    fn open_all(_: &str) -> bool {
        true
    }

    fn spawn_fn(script: &'static str) -> impl FnOnce() -> Result<Session, String> {
        move || Session::spawn(sh(script), 80, 24, Box::new(|_| {}))
    }

    // R1, R7, R8, R9, R10

    #[test]
    fn a_refused_root_starts_nothing() {
        let reg = SessionRegistry::default();
        let (ch, _, _) = collecting_sink();
        let called = Mutex::new(false);
        let r = reg.start_or_attach(
            "/nope",
            80,
            24,
            ch,
            |_| false,
            || {
                *called.lock().unwrap() = true;
                Session::spawn(sh("sleep 60"), 80, 24, Box::new(|_| {}))
            },
        );
        assert_eq!(r.unwrap_err(), "not an open workspace");
        assert!(!*called.lock().unwrap());
        assert!(reg.get("/nope").is_none());
    }

    #[test]
    fn concurrent_starts_for_one_root_spawn_once() {
        let reg = SessionRegistry::default();
        let count = Arc::new(AtomicUsize::new(0));
        let results: Vec<Result<(), String>> = thread::scope(|sc| {
            let handles: Vec<_> = (0..2)
                .map(|_| {
                    sc.spawn(|| {
                        let (ch, _, _) = collecting_sink();
                        let count = count.clone();
                        reg.start_or_attach("/r", 80, 24, ch, open_all, move || {
                            count.fetch_add(1, Ordering::SeqCst);
                            thread::sleep(Duration::from_millis(100));
                            Session::spawn(sh("sleep 60"), 80, 24, Box::new(|_| {}))
                        })
                    })
                })
                .collect();
            handles.into_iter().map(|h| h.join().unwrap()).collect()
        });
        assert!(results.iter().all(Result::is_ok), "{results:?}");
        assert_eq!(count.load(Ordering::SeqCst), 1);
    }

    #[test]
    fn re_attaching_keeps_the_same_shell() {
        let reg = SessionRegistry::default();
        let (ch, _, _) = collecting_sink();
        reg.start_or_attach("/r", 80, 24, ch, open_all, spawn_fn("sleep 60"))
            .unwrap();
        let first = reg.get("/r").unwrap().pid();
        let (ch, _, _) = collecting_sink();
        let again = reg.start_or_attach("/r", 100, 30, ch, open_all, || {
            Err("must not spawn".to_string())
        });
        assert!(again.is_ok());
        assert_eq!(reg.get("/r").unwrap().pid(), first);
    }

    #[test]
    fn an_exit_reports_its_code_and_the_next_start_spawns_a_new_shell() {
        let reg = SessionRegistry::default();
        let code = Arc::new(Mutex::new(None));
        let c = code.clone();
        let (ch, _, _) = collecting_sink();
        reg.start_or_attach("/r", 80, 24, ch, open_all, move || {
            Session::spawn(
                sh("exit 3"),
                80,
                24,
                Box::new(move |x| *c.lock().unwrap() = Some(x)),
            )
        })
        .unwrap();
        let first = reg.get("/r").unwrap().pid();
        assert!(wait_for(|| code.lock().unwrap().is_some()));
        assert_eq!(*code.lock().unwrap(), Some(Some(3)));
        assert!(wait_for(|| reg.get("/r").unwrap().is_closed()));
        let (ch, _, _) = collecting_sink();
        reg.start_or_attach("/r", 80, 24, ch, open_all, spawn_fn("sleep 60"))
            .unwrap();
        assert_ne!(reg.get("/r").unwrap().pid(), first);
    }

    #[test]
    fn a_killed_shell_reports_no_code() {
        let code = Arc::new(Mutex::new(None));
        let c = code.clone();
        let s = Ended(
            Session::spawn(
                sh("exec sleep 60"),
                80,
                24,
                Box::new(move |x| *c.lock().unwrap() = Some(x)),
            )
            .unwrap(),
        );
        let pid = s.pid().unwrap();
        // SAFETY: a test signalling its own child.
        unsafe { libc::kill(pid as libc::pid_t, libc::SIGKILL) };
        assert!(wait_for(|| code.lock().unwrap().is_some()));
        assert_eq!(*code.lock().unwrap(), Some(None));
    }

    #[test]
    fn sync_ends_a_dropped_root_and_leaves_the_other() {
        let reg = SessionRegistry::default();
        for r in ["/a", "/b"] {
            let (ch, _, _) = collecting_sink();
            reg.start_or_attach(r, 80, 24, ch, open_all, spawn_fn("sleep 60"))
                .unwrap();
        }
        let a = reg.get("/a").unwrap().pid().unwrap();
        let b = reg.get("/b").unwrap().pid().unwrap();
        reg.sync(&["/b".to_string()], open_all);
        assert!(wait_for(|| !alive(a)));
        assert!(alive(b));
        assert!(reg.get("/a").is_none());
        // A root that is open but not allowed is ended too.
        reg.sync(&["/b".to_string()], |_| false);
        assert!(wait_for(|| !alive(b)));
    }

    #[test]
    fn sync_never_starts_a_session() {
        let reg = SessionRegistry::default();
        reg.sync(&["/new".to_string()], open_all);
        assert!(reg.get("/new").is_none());
    }

    #[test]
    fn hide_all_hides_every_session_and_none_dies() {
        let reg = SessionRegistry::default();
        for r in ["/a", "/b"] {
            let (ch, _, _) = collecting_sink();
            reg.start_or_attach(r, 80, 24, ch, open_all, spawn_fn("sleep 60"))
                .unwrap();
        }
        reg.hide_all();
        for r in ["/a", "/b"] {
            let s = reg.get(r).unwrap();
            assert!(s.shared.lock().hidden);
            assert!(alive(s.pid().unwrap()));
        }
    }

    #[test]
    fn end_all_shares_one_grace_and_leaves_nothing_alive() {
        let reg = SessionRegistry::default();
        let mut jobs = Vec::new();
        let mut shells = Vec::new();
        for r in ["/a", "/b", "/c"] {
            let (s, _got, job) = stubborn();
            shells.push(s.pid().unwrap());
            jobs.push(job);
            let s = Arc::new(s);
            reg.lock().insert(r.to_string(), s);
        }
        let started = Instant::now();
        reg.end_all();
        let took = started.elapsed();
        assert!(took < END_GRACE * 2, "{took:?}");
        assert!(
            wait_for(|| jobs.iter().all(|&j| !alive(j))),
            "a job survived"
        );
        assert!(wait_for(|| shells.iter().all(|&p| !alive(p))));
    }
}
