//! Test helpers: the real sidecar, throwaway workspaces and shell stubs.
//! Nothing here sets environment variables.

use std::path::{Path, PathBuf};
use std::process::Command;

use tempfile::TempDir;

/// The sidecar the tests run: `DAIKU_BIN` when set and non-empty, else the one
/// `build.rs` built.
pub fn daiku() -> PathBuf {
    let path = match std::env::var_os("DAIKU_BIN") {
        Some(p) if !p.is_empty() => PathBuf::from(p),
        _ => PathBuf::from(env!("DAIKU_SIDECAR")),
    };
    assert!(
        path.is_file(),
        "no daiku binary for the tests: DAIKU_BIN or the built sidecar, tried {}",
        path.display()
    );
    path
}

/// A temp folder holding a workspace made by the real binary.
pub struct Workspace {
    dir: TempDir,
}

impl Workspace {
    /// `daiku init --no-git` in a fresh temp folder.
    pub fn new() -> Workspace {
        let ws = Workspace {
            dir: TempDir::new().unwrap(),
        };
        ws.run(&["init", "--no-git"]);
        ws
    }

    pub fn path(&self) -> &Path {
        self.dir.path()
    }

    pub fn root(&self) -> String {
        self.path().to_string_lossy().into_owned()
    }

    /// Runs `daiku <args>` in the workspace; panics with both streams on a
    /// non-zero exit. Returns stdout.
    pub fn run(&self, args: &[&str]) -> String {
        let out = Command::new(daiku())
            .args(args)
            .current_dir(self.path())
            .output()
            .unwrap();
        assert!(
            out.status.success(),
            "daiku {args:?} failed ({}):\nstdout: {}\nstderr: {}",
            out.status,
            String::from_utf8_lossy(&out.stdout),
            String::from_utf8_lossy(&out.stderr)
        );
        String::from_utf8_lossy(&out.stdout).into_owned()
    }

    /// `daiku <args> --json` parsed, for a command that answers with data.
    pub fn json(&self, args: &[&str]) -> serde_json::Value {
        let mut all = args.to_vec();
        all.push("--json");
        serde_json::from_str(&self.run(&all)).unwrap()
    }

    /// A plan change; returns its name (for example `1-auth`).
    pub fn change_new(&self, title: &str) -> String {
        self.run(&["change", "new", title, "--body", "goal"]);
        let v = self.json(&["status"]);
        v["data"]["active"]["change"]["name"]
            .as_str()
            .unwrap_or_else(|| panic!("no active change in {v}"))
            .to_string()
    }

    pub fn gate(&self, phase: &str, status: &str) {
        self.run(&["gate", phase, status]);
    }

    pub fn repo_add(&self, name: &str) {
        self.run(&["repo", "add", name, "https://example.com/x.git"]);
    }

    /// An inbox task; `repo_add` first.
    pub fn ticket_new(&self, title: &str, repo: &str) {
        self.run(&["tickets", "new", "task", title, "--repo", repo, "--inbox"]);
    }

    /// Writes `rel` under the workspace, making folders.
    pub fn put(&self, rel: &str, bytes: &[u8]) {
        let p = self.path().join(rel);
        std::fs::create_dir_all(p.parent().unwrap()).unwrap();
        std::fs::write(p, bytes).unwrap();
    }
}

/// A `#!/bin/sh` script in its own temp folder, mode 755.
#[cfg(unix)]
pub fn stub(body: &str) -> (TempDir, PathBuf) {
    use std::os::unix::fs::PermissionsExt;
    let dir = TempDir::new().unwrap();
    let path = dir.path().join("daiku");
    std::fs::write(&path, format!("#!/bin/sh\n{body}\n")).unwrap();
    std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o755)).unwrap();
    (dir, path)
}

/// A stub that appends its argv (one per line, after a `--` marker line) and
/// its working directory to `record`, then prints `envelope`.
#[cfg(unix)]
pub fn recording_stub(record: &Path, envelope: &str) -> (TempDir, PathBuf) {
    stub(&format!(
        "{{ echo '--'; for a in \"$@\"; do printf '%s\\n' \"$a\"; done; echo \"pwd:$(pwd -P)\"; }} >> '{}'\ncat <<'EOF_ENVELOPE'\n{}\nEOF_ENVELOPE",
        record.display(),
        envelope
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_sidecar_answers_status_in_a_workspace() {
        let ws = Workspace::new();
        let v = ws.json(&["status"]);
        assert_eq!(v["schema"], 1, "{v}");
        assert!(v.get("data").is_some(), "{v}");
    }

    #[test]
    fn workspace_helpers_build_changes_repos_and_tickets() {
        let ws = Workspace::new();
        let change = ws.change_new("Auth");
        ws.gate("intake", "await-approval");
        ws.repo_add("api");
        ws.ticket_new("Fix typo", "api");
        ws.put("notes/a.md", b"hi");
        assert_eq!(
            std::fs::read(Path::new(&ws.root()).join("notes/a.md")).unwrap(),
            b"hi"
        );
        let v = ws.json(&["tickets", "list"]);
        assert_eq!(v["data"]["tickets"][0]["title"], "Fix typo", "{v}");
        let v = ws.json(&["artifacts", &change]);
        assert!(v["data"]["artifacts"].is_array(), "{v}");
    }

    #[cfg(unix)]
    #[test]
    fn a_recording_stub_records_argv_and_cwd() {
        let tmp = TempDir::new().unwrap();
        let record = tmp.path().join("rec");
        let (_dir, bin) = recording_stub(&record, r#"{"schema":1,"data":{}}"#);
        let out = Command::new(&bin)
            .args(["a b", "-x"])
            .current_dir(tmp.path())
            .output()
            .unwrap();
        assert_eq!(
            String::from_utf8_lossy(&out.stdout).trim(),
            r#"{"schema":1,"data":{}}"#
        );
        let got = std::fs::read_to_string(&record).unwrap();
        let cwd = tmp.path().canonicalize().unwrap();
        assert_eq!(got, format!("--\na b\n-x\npwd:{}\n", cwd.display()));
    }
}
