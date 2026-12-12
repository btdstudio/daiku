//! The `daiku` sidecar: found once, run with an argument array in the
//! workspace folder, and trusted only for the envelope it prints.

use std::ffi::OsString;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, ExitStatus, Stdio};
use std::sync::mpsc;
use std::thread;
use std::time::{Duration, Instant};

use serde_json::Value;

use crate::envelope::internal;
#[cfg(debug_assertions)]
use crate::text;

/// How long a read may run before the app kills it.
pub const READ_TIMEOUT: Duration = Duration::from_secs(10);

/// How long to wait for a pipe to drain after the child has ended.
const DRAIN: Duration = Duration::from_secs(1);

/// Where the `daiku` binary is. Resolved once; never searched on `PATH`.
#[derive(Debug, Clone)]
pub struct Sidecar {
    pub path: PathBuf,
}

impl Sidecar {
    /// `DAIKU_BIN`, else the `daiku` beside this executable.
    pub fn resolve() -> Sidecar {
        let exe_dir = std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(Path::to_path_buf))
            .unwrap_or_else(|| PathBuf::from("."));
        Sidecar::resolve_from(std::env::var_os("DAIKU_BIN"), &exe_dir)
    }

    /// `env` is `DAIKU_BIN`. Set and non-empty, it is kept exactly as given; a
    /// path that isn't absolute is refused when run, never searched on `PATH`.
    pub fn resolve_from(env: Option<OsString>, exe_dir: &Path) -> Sidecar {
        let path = match env {
            Some(p) if !p.is_empty() => PathBuf::from(p),
            _ => exe_dir.join(if cfg!(windows) { "daiku.exe" } else { "daiku" }),
        };
        Sidecar { path }
    }

    /// Runs `daiku <args>` with `root` as the working directory and returns
    /// the envelope it prints. Anything that isn't a valid envelope, a
    /// timeout, and a `Usage` failure come back as `Internal`.
    pub fn run(&self, root: &str, args: &[&str]) -> Value {
        let command = args.first().copied().unwrap_or("");
        if let Some(refused) = self.relative() {
            return refused;
        }
        if !self.path.exists() {
            return self.missing();
        }
        let mut child = match Command::new(&self.path)
            .args(args)
            .current_dir(root)
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
        {
            Ok(c) => c,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return self.missing(),
            Err(e) => return fail(command, &format!("could not start: {e}")),
        };
        let out = pipe(child.stdout.take());
        let err = pipe(child.stderr.take());
        let deadline = Instant::now() + READ_TIMEOUT;
        let status = loop {
            match child.try_wait() {
                Ok(Some(s)) => break s,
                Ok(None) if Instant::now() >= deadline => {
                    let _ = child.kill();
                    let _ = child.wait();
                    return fail(
                        command,
                        &format!("timed out after {} s", READ_TIMEOUT.as_secs()),
                    );
                }
                Ok(None) => thread::sleep(Duration::from_millis(5)),
                Err(e) => {
                    let _ = child.kill();
                    let _ = child.wait();
                    return fail(command, &format!("wait failed: {e}"));
                }
            }
        };
        let stdout = out.recv_timeout(DRAIN).unwrap_or_default();
        let stderr = err.recv_timeout(DRAIN).unwrap_or_default();
        #[cfg(debug_assertions)]
        if !stderr.is_empty() {
            eprintln!(
                "daiku-desktop: daiku {command} stderr: {}",
                text::shown(&String::from_utf8_lossy(&stderr))
            );
        }
        #[cfg(not(debug_assertions))]
        drop(stderr);
        check(command, status, &stdout)
    }

    /// `daiku watch --json --escape` in `root`, with stdin open so the caller
    /// can end it by closing the pipe. stderr is dropped.
    pub fn spawn_watch(&self, root: &str) -> std::io::Result<Child> {
        if self.relative().is_some() {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                "DAIKU_BIN must be an absolute path",
            ));
        }
        Command::new(&self.path)
            .args(["watch", "--json", "--escape"])
            .current_dir(root)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()
    }

    /// The `Internal` failure for a path that isn't absolute, which `Command`
    /// would search for on `PATH` when it is a bare name.
    fn relative(&self) -> Option<Value> {
        (!self.path.is_absolute()).then(|| {
            internal(&format!(
                "daiku-desktop: DAIKU_BIN must be an absolute path: {}",
                self.path.display()
            ))
        })
    }

    fn missing(&self) -> Value {
        internal(&format!(
            "daiku-desktop: no daiku sidecar at {}",
            self.path.display()
        ))
    }
}

/// Drains a pipe on its own thread so a full pipe never stalls the child. The
/// thread outlives a timed-out run if a grandchild still holds the pipe.
fn pipe<R: Read + Send + 'static>(r: Option<R>) -> mpsc::Receiver<Vec<u8>> {
    let (tx, rx) = mpsc::channel();
    thread::spawn(move || {
        let mut buf = Vec::new();
        if let Some(mut r) = r {
            let _ = r.read_to_end(&mut buf);
        }
        let _ = tx.send(buf);
    });
    rx
}

fn fail(command: &str, cause: &str) -> Value {
    internal(&format!("daiku-desktop: daiku {command} {cause}"))
}

/// The one envelope in `stdout`, or an `Internal` naming what is wrong.
fn check(command: &str, status: ExitStatus, stdout: &[u8]) -> Value {
    let bad = |cause: &str| fail(command, &format!("{cause} ({status})"));
    if stdout.iter().all(u8::is_ascii_whitespace) {
        return bad("printed nothing");
    }
    let mut values = serde_json::Deserializer::from_slice(stdout).into_iter::<Value>();
    let value = match values.next() {
        Some(Ok(v)) => v,
        _ => return bad("printed something that isn't JSON"),
    };
    if values.next().is_some() {
        return bad("printed more than one JSON value");
    }
    let error = value.get("error");
    let shaped = value.get("schema").and_then(Value::as_i64) == Some(1)
        && (value.get("data").is_some()
            || error
                .and_then(|e| e.get("kind"))
                .is_some_and(Value::is_string));
    if !shaped {
        return bad("printed an envelope of the wrong shape");
    }
    if error.and_then(|e| e["kind"].as_str()) == Some("Usage") {
        let message = error.and_then(|e| e["message"].as_str()).unwrap_or("");
        return internal(&format!("daiku-desktop: bad daiku command: {message}"));
    }
    value
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::test_support::{self, Workspace, recording_stub, stub};
    use tempfile::TempDir;

    const OK: &str = r#"{"schema":1,"data":{}}"#;

    fn at(path: &Path) -> Sidecar {
        Sidecar {
            path: path.to_path_buf(),
        }
    }

    fn message(v: &Value) -> &str {
        assert_eq!(v["error"]["kind"], "Internal", "{v}");
        v["error"]["message"].as_str().unwrap()
    }

    #[test]
    fn resolve_from_takes_the_env_exactly_or_the_exe_dir() {
        let dir = Path::new("/x/bin");
        let set = Sidecar::resolve_from(Some("/opt/my daiku".into()), dir);
        assert_eq!(set.path, Path::new("/opt/my daiku"));
        let empty = Sidecar::resolve_from(Some("".into()), dir);
        let unset = Sidecar::resolve_from(None, dir);
        assert_eq!(empty.path, unset.path);
        assert!(unset.path.starts_with("/x/bin"));
        assert!(
            unset
                .path
                .ends_with(if cfg!(windows) { "daiku.exe" } else { "daiku" })
        );
    }

    /// R14: a bare or relative `DAIKU_BIN` is never run or searched on `PATH`.
    #[cfg(unix)]
    #[test]
    fn a_relative_daiku_bin_is_refused_and_nothing_spawns() {
        let tmp = TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        // A stub named `daiku` in the root, which `./daiku` would run.
        let (decoy, _) = recording_stub(&record, OK);
        let root = decoy.path().to_string_lossy().into_owned();
        for bin in ["daiku", "./daiku"] {
            let sc = Sidecar::resolve_from(Some(bin.into()), Path::new("/x"));
            assert_eq!(sc.path, Path::new(bin));
            let v = sc.run(&root, &["status"]);
            assert_eq!(
                message(&v),
                format!("daiku-desktop: DAIKU_BIN must be an absolute path: {bin}")
            );
            assert!(sc.spawn_watch(&root).is_err());
        }
        assert!(!record.exists());
    }

    #[test]
    fn a_missing_path_is_internal_and_names_it() {
        let dir = TempDir::new().unwrap();
        let path = dir.path().join("nope/daiku");
        let v = at(&path).run(&dir.path().to_string_lossy(), &["status"]);
        let m = message(&v);
        assert!(m.starts_with("daiku-desktop: no daiku sidecar at "), "{m}");
        assert!(m.contains(&*path.to_string_lossy()), "{m}");
    }

    #[test]
    fn the_real_binary_answers() {
        let ws = Workspace::new();
        let v = at(&test_support::daiku()).run(&ws.root(), &["status", "--json", "--escape"]);
        assert_eq!(v["schema"], 1, "{v}");
        assert!(v.get("data").is_some(), "{v}");
    }

    #[cfg(unix)]
    #[test]
    fn the_stub_gets_argv_and_cwd_exactly() {
        let tmp = TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        let (_d, bin) = recording_stub(&record, OK);
        let root = tmp.path().canonicalize().unwrap();
        let v = at(&bin).run(&root.to_string_lossy(), &["read", "a b", "-x", "$(y)"]);
        assert_eq!(v["data"], serde_json::json!({}));
        assert_eq!(
            std::fs::read_to_string(&record).unwrap(),
            format!("--\nread\na b\n-x\n$(y)\npwd:{}\n", root.display())
        );
    }

    /// AC10: each bad outcome is an Internal naming the cause.
    #[cfg(unix)]
    #[test]
    fn bad_outcomes_are_internal() {
        use std::os::unix::fs::PermissionsExt;
        let tmp = TempDir::new().unwrap();
        let root = tmp.path().to_string_lossy().into_owned();

        let plain = tmp.path().join("plain");
        std::fs::write(&plain, "#!/bin/sh\n").unwrap();
        std::fs::set_permissions(&plain, std::fs::Permissions::from_mode(0o644)).unwrap();
        let m = message(&at(&plain).run(&root, &["status"])).to_string();
        assert!(m.contains("could not start"), "{m}");

        for (body, want) in [
            ("exit 0", "printed nothing"),
            ("echo 'not json'", "isn't JSON"),
            ("echo '{}'", "wrong shape"),
            (r#"echo '{"schema":2,"data":{}}'"#, "wrong shape"),
            (r#"echo '{"schema":1,"error":{"kind":3}}'"#, "wrong shape"),
            (
                r#"echo '{"schema":1,"data":1}{"schema":1,"data":2}'"#,
                "more than one",
            ),
            ("kill -9 $$", "signal"),
        ] {
            let (_d, bin) = stub(body);
            let v = at(&bin).run(&root, &["status"]);
            let m = message(&v);
            assert!(m.starts_with("daiku-desktop: daiku status "), "{body}: {m}");
            assert!(m.contains(want), "{body}: {m}");
        }
    }

    #[cfg(unix)]
    #[test]
    fn a_valid_failure_passes_through_whatever_the_exit_code() {
        let tmp = TempDir::new().unwrap();
        let root = tmp.path().to_string_lossy().into_owned();
        let env = r#"{"schema":1,"error":{"kind":"UnknownChange","message":"no"}}"#;
        let (_d, bin) = stub(&format!("echo '{env}'\nexit 1"));
        let v = at(&bin).run(&root, &["artifacts", "x"]);
        assert_eq!(v["error"]["kind"], "UnknownChange", "{v}");
        // A success envelope with a failing exit code is returned too.
        let (_d, bin) = stub(&format!("echo '{OK}'\nexit 3"));
        assert_eq!(
            at(&bin).run(&root, &["status"])["data"],
            serde_json::json!({})
        );
    }

    /// AC8: Usage becomes Internal.
    #[cfg(unix)]
    #[test]
    fn usage_becomes_internal() {
        let tmp = TempDir::new().unwrap();
        let root = tmp.path().to_string_lossy().into_owned();
        let env = r#"{"schema":1,"error":{"kind":"Usage","message":"unknown flag -x"}}"#;
        let (_d, bin) = stub(&format!("echo '{env}'\nexit 2"));
        let v = at(&bin).run(&root, &["read", "-x"]);
        assert_eq!(
            message(&v),
            "daiku-desktop: bad daiku command: unknown flag -x"
        );
    }

    /// AC8 with the real binary: a leading-dash path never answers Usage.
    #[test]
    fn a_dash_path_against_the_real_binary_is_not_usage() {
        let ws = Workspace::new();
        let v = at(&test_support::daiku()).run(&ws.root(), &["read", "--json", "--escape", "-x"]);
        assert_ne!(v["error"]["kind"], "Usage", "{v}");
    }

    /// AC11: a hung child is killed in about 10 s, and another root answers meanwhile.
    #[cfg(unix)]
    #[test]
    fn a_hung_read_times_out_and_does_not_block_another_root() {
        let hang_root = TempDir::new().unwrap();
        let pidfile = hang_root.path().join("pid");
        let (_d, hang) = stub(&format!("echo $$ > '{}'\nexec sleep 60", pidfile.display()));
        let (_d2, quick) = stub(&format!("echo '{OK}'"));
        let hang_dir = hang_root.path().to_string_lossy().into_owned();
        let started = Instant::now();
        let t = thread::spawn(move || at(&hang).run(&hang_dir, &["status"]));
        thread::sleep(Duration::from_millis(500));
        let other = TempDir::new().unwrap();
        let v = at(&quick).run(&other.path().to_string_lossy(), &["status"]);
        assert!(v.get("data").is_some(), "{v}");
        assert!(started.elapsed() < Duration::from_secs(5));
        let v = t.join().unwrap();
        let took = started.elapsed();
        assert_eq!(
            message(&v),
            "daiku-desktop: daiku status timed out after 10 s"
        );
        assert!(
            took >= Duration::from_secs(9) && took < Duration::from_secs(15),
            "{took:?}"
        );
        // The child was killed and reaped: its pid is gone.
        let pid: i32 = std::fs::read_to_string(&pidfile)
            .unwrap()
            .trim()
            .parse()
            .unwrap();
        assert_eq!(unsafe { libc::kill(pid, 0) }, -1, "pid {pid} still alive");
    }

    /// AC18: no daiku on `PATH` or in the workspace is ever run.
    #[cfg(unix)]
    #[test]
    fn a_daiku_in_the_root_is_never_run() {
        let tmp = TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        let (decoy_dir, _decoy) = recording_stub(&record, OK);
        let root = decoy_dir.path().to_string_lossy().into_owned();
        // A sidecar path that doesn't exist, run from a root holding a `daiku`.
        let v = at(&tmp.path().join("elsewhere/daiku")).run(&root, &["status"]);
        assert!(message(&v).contains("no daiku sidecar at"));
        assert!(!record.exists());
        // Resolution lands beside the executable, not on PATH or in the root.
        let resolved = Sidecar::resolve_from(None, tmp.path());
        let v = resolved.run(&root, &["status"]);
        assert!(message(&v).contains("no daiku sidecar at"));
        assert!(!record.exists());
    }

    #[cfg(unix)]
    #[test]
    fn spawn_watch_runs_in_root_with_stdin_open() {
        let tmp = TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        let (_d, bin) = recording_stub(&record, OK);
        let root = tmp.path().canonicalize().unwrap();
        let mut child = at(&bin).spawn_watch(&root.to_string_lossy()).unwrap();
        assert!(child.stdin.is_some() && child.stdout.is_some() && child.stderr.is_none());
        drop(child.stdin.take());
        child.wait().unwrap();
        assert_eq!(
            std::fs::read_to_string(&record).unwrap(),
            format!("--\nwatch\n--json\n--escape\npwd:{}\n", root.display())
        );
    }
}
