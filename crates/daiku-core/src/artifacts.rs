//! A change's files by phase, and confined reads (S-0016).
//!
//! The phase-to-file mapping is daiku's own knowledge of the rooms' naming, so it
//! lives here and not in a client. [`Workspace::artifacts`] lists the files a
//! change has, one phase at a time; [`Workspace::read_text`] reads one workspace
//! file and refuses anything outside the root or through a symlink, and
//! [`Workspace::read_text_capped`] does the same but never reads past a cap.
//! Neither writes, and the mapping never reads a file's contents. Files in a change's own
//! folders that no phase lists come back as its other files (N-0039).

use std::collections::HashSet;
use std::io::Read;
use std::path::Path;

use schemars::JsonSchema;
use serde::Serialize;

use crate::state::store::at;
use crate::state::{BUILD_LOOP, Change, Store};
use crate::text::Text;
use crate::{Error, Outcome, Warning, Workspace, gofmt, write};

/// One existing file a change produced, and the phase it belongs to.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, JsonSchema)]
#[serde(rename_all = "camelCase")]
pub struct Artifact {
    pub phase: String,
    /// Workspace-relative, `/`-separated.
    pub path: String,
}

/// The result of a capped read: the text, or the size of a file over the cap.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub enum Capped {
    Text(Text),
    /// Over the cap. `bytes` is the file's length when opened, or `cap + 1` if it
    /// grew past the cap while being read.
    TooLarge {
        bytes: u64,
    },
}

/// Read `r` (a file of `len` bytes) unless it is over `cap`. A `len` over the
/// cap reads nothing. Otherwise at most `cap + 1` bytes are read, so a file that
/// grew past the cap is still bounded.
fn read_bounded(r: impl Read, len: u64, cap: usize) -> std::io::Result<Capped> {
    let cap64 = cap as u64;
    if len > cap64 {
        return Ok(Capped::TooLarge { bytes: len });
    }
    let mut buf = Vec::with_capacity(len as usize);
    r.take(cap64.saturating_add(1)).read_to_end(&mut buf)?;
    if buf.len() > cap {
        return Ok(Capped::TooLarge {
            bytes: len.max(cap64.saturating_add(1)),
        });
    }
    Ok(Capped::Text(buf.into()))
}

/// A change's files in phase order, with the phases of its machine.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, JsonSchema)]
#[serde(rename_all = "camelCase")]
pub struct ArtifactList {
    pub change: Change,
    /// The machine's phase names in order (plan: eight, build: nine).
    pub phases: Vec<String>,
    /// Within a phase, paths are sorted bytewise.
    pub artifacts: Vec<Artifact>,
    /// Files in the change's own folders that no phase lists, sorted bytewise.
    /// Dot-entries and symlinks are skipped; at most 1000.
    pub other: Vec<String>,
}

/// The most other files one change lists.
const OTHER_CAP: usize = 1000;
/// The most directory entries read for one change, skipped ones included.
const ENTRY_BUDGET: usize = 10_000;

/// Where a phase's files are.
enum Pattern {
    /// One file.
    Exact(String),
    /// The files directly in `dir` ending in `ext`, but not those named in
    /// `except`. It doesn't recurse.
    Dir {
        dir: String,
        ext: &'static str,
        except: &'static [&'static str],
    },
    /// The change's `sources`.
    Sources,
}

type PhaseMap = Vec<(&'static str, Vec<Pattern>)>;

fn exact(rel: String) -> Vec<Pattern> {
    vec![Pattern::Exact(rel)]
}

fn dir(dir: String, except: &'static [&'static str]) -> Vec<Pattern> {
    vec![Pattern::Dir {
        dir,
        ext: ".md",
        except,
    }]
}

/// The plan mapping for the change `name` (`<c>`).
fn plan_map(name: &str) -> PhaseMap {
    vec![
        ("intake", vec![Pattern::Sources]),
        ("research", dir(format!("plan/01_research/{name}"), &[])),
        (
            "explore",
            dir(format!("plan/02_explore/{name}"), &["synthesis.md"]),
        ),
        (
            "synthesis",
            exact(format!("plan/02_explore/{name}/synthesis.md")),
        ),
        (
            "spec",
            exact(format!("plan/specs/{name}/functional-spec.md")),
        ),
        (
            "architecture",
            exact(format!("plan/specs/{name}/architecture.md")),
        ),
        ("breakdown", dir(format!("plan/specs/{name}/tickets"), &[])),
        ("publish", vec![]),
    ]
}

/// The build mapping for the change folder `d` (`build/<repo>/changes/<id>`).
fn build_map(d: &str) -> PhaseMap {
    vec![
        ("ticket", vec![Pattern::Sources]),
        ("requirements", exact(format!("{d}/requirements.md"))),
        ("design", exact(format!("{d}/design.md"))),
        ("tasks", exact(format!("{d}/tasks.json"))),
        ("implement", vec![]),
        ("test", exact(format!("{d}/test-results.md"))),
        ("review", exact(format!("{d}/code-review.md"))),
        ("security", exact(format!("{d}/security-review.md"))),
        ("ship", vec![]),
    ]
}

/// `rel` cleaned, if it is a regular file under `root` that is local and has no
/// symlink below the root; otherwise `None`, as for a missing file.
fn confine(root: &Path, rel: &str) -> Option<String> {
    let rel = gofmt::to_slash(&gofmt::clean(rel));
    if !gofmt::is_local(&rel) || write::through_symlink(root, &rel).is_some() {
        return None;
    }
    let meta = std::fs::symlink_metadata(at(root, &rel)).ok()?;
    meta.file_type().is_file().then_some(rel)
}

/// The confined files one pattern names, unsorted.
fn gather(root: &Path, c: &Change, p: &Pattern) -> Vec<String> {
    match p {
        Pattern::Exact(rel) => confine(root, rel).into_iter().collect(),
        Pattern::Sources => c.sources.iter().filter_map(|s| confine(root, s)).collect(),
        Pattern::Dir { dir, ext, except } => {
            if write::through_symlink(root, dir).is_some() {
                return Vec::new();
            }
            let Ok(entries) = std::fs::read_dir(at(root, dir)) else {
                return Vec::new();
            };
            entries
                .flatten()
                .filter_map(|e| e.file_name().into_string().ok())
                .filter(|n| n.ends_with(ext) && !except.contains(&n.as_str()))
                .filter_map(|n| confine(root, &format!("{dir}/{n}")))
                .collect()
        }
    }
}

/// The folders whose files can be other files: a build's change folder, or a
/// plan's research, explore and specs folders.
fn other_roots(c: &Change, build_dir: Option<&str>) -> Vec<String> {
    match build_dir {
        Some(d) => vec![d.to_string()],
        None => ["plan/01_research", "plan/02_explore", "plan/specs"]
            .iter()
            .map(|r| format!("{r}/{}", c.name))
            .collect(),
    }
}

/// A bounded, deterministic walk for files no phase claims.
struct Walk {
    cap: usize,
    budget: usize,
    found: Vec<String>,
    stopped: bool,
}

impl Walk {
    fn new(cap: usize, budget: usize) -> Self {
        Walk {
            cap,
            budget,
            found: Vec::new(),
            stopped: false,
        }
    }

    /// Walks `rel` (under `root`) depth-first, names sorted bytewise. Symlinks,
    /// dot-entries and non-UTF-8 names are skipped, and never followed.
    fn dir(&mut self, root: &Path, rel: &str, claimed: &HashSet<&str>) {
        if write::through_symlink(root, rel).is_some() {
            return;
        }
        let Ok(entries) = std::fs::read_dir(at(root, rel)) else {
            return;
        };
        let mut names = Vec::new();
        for e in entries.flatten() {
            if self.budget == 0 {
                self.stopped = true;
                break;
            }
            self.budget -= 1;
            if let Ok(n) = e.file_name().into_string()
                && !n.starts_with('.')
            {
                names.push(n);
            }
        }
        names.sort();
        for n in names {
            if self.stopped {
                return;
            }
            let child = format!("{rel}/{n}");
            let Ok(meta) = std::fs::symlink_metadata(at(root, &child)) else {
                continue;
            };
            let kind = meta.file_type();
            if kind.is_dir() {
                self.dir(root, &child, claimed);
            } else if kind.is_file()
                && let Some(path) = confine(root, &child)
                && !claimed.contains(path.as_str())
            {
                if self.found.len() >= self.cap {
                    self.stopped = true;
                    return;
                }
                self.found.push(path);
            }
        }
    }
}

/// The warning for a walk that stopped early with `n` files listed.
fn cap_warning(change: &str, n: usize) -> Warning {
    Warning {
        message: format!("{change}: too many files to list; showing the first {n} other files"),
    }
}

impl Workspace {
    /// A change's existing files by phase. An unknown change is `UnknownChange`;
    /// a phase with no files contributes nothing. It reads no file's contents and
    /// writes nothing, whatever the change's gates say.
    pub fn artifacts(&self, change: &str) -> Result<Outcome<ArtifactList>, Error> {
        let store = Store::reader(self.root(), self.env());
        let c = store.find(change)?;
        let build_dir = if c.loop_ == BUILD_LOOP {
            Some(store.rel_dir(&c)?)
        } else {
            None
        };
        let map = match &build_dir {
            Some(d) => build_map(d),
            None => plan_map(&c.name),
        };
        let mut artifacts = Vec::new();
        for phase in c.machine().names() {
            let patterns = map
                .iter()
                .find(|(name, _)| *name == phase)
                .map_or(&[][..], |(_, p)| p.as_slice());
            let mut paths: Vec<String> = patterns
                .iter()
                .flat_map(|p| gather(self.root(), &c, p))
                .collect();
            paths.sort();
            paths.dedup();
            artifacts.extend(paths.into_iter().map(|path| Artifact {
                phase: phase.to_string(),
                path,
            }));
        }
        let phases = c.machine().names().map(str::to_string).collect();
        let claimed: HashSet<&str> = artifacts.iter().map(|a| a.path.as_str()).collect();
        let mut walk = Walk::new(OTHER_CAP, ENTRY_BUDGET);
        for root in other_roots(&c, build_dir.as_deref()) {
            walk.dir(self.root(), &root, &claimed);
        }
        let stopped = walk.stopped;
        let mut other = walk.found;
        other.sort();
        let mut warnings = store.take_warnings();
        if stopped {
            warnings.push(cap_warning(&c.name, other.len()));
        }
        Ok(Outcome {
            value: ArtifactList {
                change: c,
                phases,
                artifacts,
                other,
            },
            warnings,
        })
    }

    /// The bytes of the workspace file `rel`, which keeps non-UTF-8 bytes. `\` is
    /// read as `/`. A path that is absolute, empty, climbs out with `..` or has a
    /// `.` or `..` segment is `ReadOutside`; a symlink anywhere below the root is
    /// `ReadThroughSymlink`; a missing or unreadable file is `CannotRead`. A root
    /// that is itself reached through a symlink is fine.
    pub fn read_text(&self, rel: &str) -> Result<Text, Error> {
        match self.read_text_capped(rel, usize::MAX)? {
            Capped::Text(t) => Ok(t),
            Capped::TooLarge { bytes } => Err(Error::CannotRead {
                path: rel.replace('\\', "/"),
                detail: format!("{bytes} bytes is too large"),
            }),
        }
    }

    /// [`Workspace::read_text`] with a cap: a file over `cap` bytes is
    /// `Capped::TooLarge`. The file is opened once and a regular file's length comes
    /// from that handle; at most `cap + 1` bytes are read, even if it grows meanwhile.
    pub fn read_text_capped(&self, rel: &str, cap: usize) -> Result<Capped, Error> {
        let rel = rel.replace('\\', "/");
        if !gofmt::is_local(&rel) || gofmt::clean(&rel) != rel || rel == "." {
            return Err(Error::ReadOutside { path: rel });
        }
        if let Some(link) = write::through_symlink(self.root(), &rel) {
            return Err(Error::ReadThroughSymlink { rel, link });
        }
        let read = || -> std::io::Result<Capped> {
            let file = std::fs::File::open(at(self.root(), &rel))?;
            let meta = file.metadata()?;
            // Folders and special files report sizes that aren't their content;
            // the `cap + 1` take still bounds the read.
            let len = if meta.is_file() { meta.len() } else { 0 };
            read_bounded(file, len, cap)
        };
        read().map_err(|e| Error::CannotRead {
            path: rel.clone(),
            detail: e.to_string(),
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::state::machine::{BUILD, PLAN};
    use crate::state::store::SeedOptions;
    use crate::state::{PLAN_LOOP, Store};
    use crate::testutil::{self, RealProcess, Temp};

    fn ws(t: &Temp) -> Workspace {
        t.write(".daiku/settings.json", "{\"vcs\": \"none\"}\n");
        Workspace::open(t.path(), testutil::env(t, Box::new(RealProcess)))
    }

    fn seed(t: &Temp, name: &str, loop_: &str, sources: &[&str], repos: &[&str]) {
        let w = ws(t);
        let s = Store::at(w.root(), w.env()).unwrap();
        let o = SeedOptions {
            sources: sources.iter().map(|s| s.to_string()).collect(),
            repos: repos.iter().map(|s| s.to_string()).collect(),
            ..SeedOptions::default()
        };
        s.seed(name, loop_, o).unwrap();
    }

    fn listed(w: &Workspace, name: &str) -> Vec<(String, String)> {
        w.artifacts(name)
            .unwrap()
            .value
            .artifacts
            .into_iter()
            .map(|a| (a.phase, a.path))
            .collect()
    }

    fn pairs(v: &[(&str, &str)]) -> Vec<(String, String)> {
        v.iter()
            .map(|(a, b)| (a.to_string(), b.to_string()))
            .collect()
    }

    #[test]
    fn tables_follow_the_machines() {
        let plan: Vec<_> = plan_map("1-x").iter().map(|(n, _)| *n).collect();
        assert_eq!(plan, PLAN.names().collect::<Vec<_>>());
        let build: Vec<_> = build_map("build/r/changes/S-0001")
            .iter()
            .map(|(n, _)| *n)
            .collect();
        assert_eq!(build, BUILD.names().collect::<Vec<_>>());
    }

    #[test]
    fn plan_lists_by_phase_in_order() {
        let t = Temp::new();
        seed(&t, "1-x", PLAN_LOOP, &["plan/00_intake/1.md"], &[]);
        t.write("plan/00_intake/1.md", "i");
        t.write("plan/01_research/1-x/b.md", "r");
        t.write("plan/01_research/1-x/a.md", "r");
        t.write("plan/01_research/1-x/notes.txt", "not markdown");
        t.write("plan/02_explore/1-x/core.md", "e");
        t.write("plan/02_explore/1-x/synthesis.md", "s");
        t.write("plan/specs/1-x/functional-spec.md", "f");
        t.write("plan/specs/1-x/architecture.md", "a");
        t.write("plan/specs/1-x/tickets/S-0003.md", "t");
        t.write("plan/specs/1-x/tickets/S-0001.md", "t");
        t.write("plan/specs/1-x/tickets/S-0002.md", "t");
        t.write("plan/specs/1-x/tickets/nested/S-0009.md", "t");
        t.write("plan/specs/1-x/README.md", "r");
        t.write("plan/04_architecture/adr/0001-x.md", "adr");
        let w = ws(&t);
        let list = w.artifacts("1-x").unwrap().value;
        assert_eq!(
            list.other,
            [
                "plan/01_research/1-x/notes.txt",
                "plan/specs/1-x/README.md",
                "plan/specs/1-x/tickets/nested/S-0009.md",
            ]
        );
        assert_eq!(
            list.phases,
            [
                "intake",
                "research",
                "explore",
                "synthesis",
                "spec",
                "architecture",
                "breakdown",
                "publish"
            ]
        );
        assert_eq!(list.change.name, "1-x");
        assert_eq!(
            listed(&w, "1-x"),
            pairs(&[
                ("intake", "plan/00_intake/1.md"),
                ("research", "plan/01_research/1-x/a.md"),
                ("research", "plan/01_research/1-x/b.md"),
                ("explore", "plan/02_explore/1-x/core.md"),
                ("synthesis", "plan/02_explore/1-x/synthesis.md"),
                ("spec", "plan/specs/1-x/functional-spec.md"),
                ("architecture", "plan/specs/1-x/architecture.md"),
                ("breakdown", "plan/specs/1-x/tickets/S-0001.md"),
                ("breakdown", "plan/specs/1-x/tickets/S-0002.md"),
                ("breakdown", "plan/specs/1-x/tickets/S-0003.md"),
            ])
        );
    }

    #[test]
    fn two_intake_sources_list_in_bytewise_order() {
        let t = Temp::new();
        seed(
            &t,
            "1-x",
            PLAN_LOOP,
            &["plan/00_intake/2.md", "plan/00_intake/10.md"],
            &[],
        );
        t.write("plan/00_intake/2.md", "i");
        t.write("plan/00_intake/10.md", "i");
        assert_eq!(
            listed(&ws(&t), "1-x"),
            pairs(&[
                ("intake", "plan/00_intake/10.md"),
                ("intake", "plan/00_intake/2.md"),
            ])
        );
    }

    #[test]
    fn empty_phases_and_missing_files_are_no_error() {
        let t = Temp::new();
        seed(&t, "1-x", PLAN_LOOP, &["plan/00_intake/1.md"], &[]);
        // No research folder, the intake file is gone, and nothing else exists.
        assert_eq!(listed(&ws(&t), "1-x"), pairs(&[]));
        seed(
            &t,
            "S-0001",
            BUILD_LOOP,
            &["plan/specs/1-x/tickets/S-0001.md"],
            &["app"],
        );
        let w = ws(&t);
        let list = w.artifacts("S-0001").unwrap().value;
        assert!(list.artifacts.is_empty());
        assert!(list.other.is_empty());
        assert_eq!(list.phases.len(), 9);
        // A plan folder found on disk and not recorded has no sources.
        std::fs::create_dir_all(t.p("plan/specs/7-found")).unwrap();
        assert_eq!(listed(&w, "7-found"), pairs(&[]));
    }

    #[test]
    fn build_lists_its_ticket_and_files() {
        for ticket in [
            "plan/specs/1-x/tickets/S-0001.md",
            "build/tickets/S-0001.md",
        ] {
            let t = Temp::new();
            seed(&t, "S-0001", BUILD_LOOP, &[ticket], &["app"]);
            let d = "build/app/changes/S-0001";
            t.write(ticket, "t");
            for f in ["requirements.md", "design.md", "tasks.json"] {
                t.write(&format!("{d}/{f}"), "x");
            }
            let w = ws(&t);
            assert_eq!(
                listed(&w, "S-0001"),
                pairs(&[
                    ("ticket", ticket),
                    ("requirements", &format!("{d}/requirements.md")),
                    ("design", &format!("{d}/design.md")),
                    ("tasks", &format!("{d}/tasks.json")),
                ])
            );
            for f in ["test-results.md", "code-review.md", "security-review.md"] {
                t.write(&format!("{d}/{f}"), "x");
            }
            // Files no phase lists are other files, subfolders included.
            for f in ["notes.md", "make-tile.py", "icon-preview.png", "sub/x.txt"] {
                t.write(&format!("{d}/{f}"), "x");
            }
            let list = w.artifacts("S-0001").unwrap().value;
            let want: Vec<String> = ["icon-preview.png", "make-tile.py", "notes.md", "sub/x.txt"]
                .iter()
                .map(|f| format!("{d}/{f}"))
                .collect();
            assert_eq!(list.other, want);
            let phases: Vec<_> = list.artifacts.iter().map(|a| a.phase.as_str()).collect();
            assert_eq!(
                phases,
                [
                    "ticket",
                    "requirements",
                    "design",
                    "tasks",
                    "test",
                    "review",
                    "security"
                ]
            );
            assert_eq!(
                list.phases,
                BUILD.names().map(str::to_string).collect::<Vec<_>>()
            );
        }
    }

    #[test]
    fn unconfined_candidates_are_skipped() {
        let t = Temp::new();
        seed(
            &t,
            "1-x",
            PLAN_LOOP,
            &["../x", "/etc/hosts", "plan/00_intake/1.md"],
            &[],
        );
        t.write("plan/00_intake/1.md", "i");
        let w = ws(&t);
        assert_eq!(
            listed(&w, "1-x"),
            pairs(&[("intake", "plan/00_intake/1.md")])
        );
    }

    #[cfg(unix)]
    #[test]
    fn symlinks_are_skipped() {
        use std::os::unix::fs::symlink;
        let t = Temp::new();
        seed(&t, "1-x", PLAN_LOOP, &[], &[]);
        let elsewhere = Temp::new();
        elsewhere.write("S-0001.md", "t");
        std::fs::create_dir_all(t.p("plan/specs/1-x")).unwrap();
        symlink(elsewhere.path(), t.p("plan/specs/1-x/tickets")).unwrap();
        t.write("real.md", "x");
        symlink(t.p("real.md"), t.p("plan/specs/1-x/functional-spec.md")).unwrap();
        t.write("plan/specs/1-x/architecture.md", "a");
        assert_eq!(
            listed(&ws(&t), "1-x"),
            pairs(&[("architecture", "plan/specs/1-x/architecture.md")])
        );
    }

    #[cfg(unix)]
    #[test]
    fn other_skips_dot_entries_and_symlinks() {
        use std::os::unix::fs::symlink;
        let t = Temp::new();
        seed(&t, "1-x", PLAN_LOOP, &[], &[]);
        let elsewhere = Temp::new();
        elsewhere.write("secret.txt", "s");
        t.write("plan/specs/1-x/README.md", "r");
        t.write("plan/specs/1-x/.DS_Store", "d");
        t.write("plan/specs/1-x/.hidden/x.md", "h");
        t.write("real.txt", "x");
        symlink(t.p("real.txt"), t.p("plan/specs/1-x/alias.txt")).unwrap();
        symlink(elsewhere.path(), t.p("plan/specs/1-x/linked")).unwrap();
        symlink(elsewhere.path(), t.p("plan/01_research")).unwrap();
        let list = ws(&t).artifacts("1-x").unwrap().value;
        assert_eq!(list.other, ["plan/specs/1-x/README.md"]);
    }

    #[test]
    fn walk_stops_at_the_cap_and_the_budget() {
        let t = Temp::new();
        for i in 0..5 {
            t.write(&format!("d/f{i}.txt"), "x");
        }
        let claimed = HashSet::from(["d/f0.txt"]);
        let mut w = Walk::new(10, 10);
        w.dir(t.path(), "d", &claimed);
        assert!(!w.stopped);
        assert_eq!(w.found.len(), 4);
        let mut w = Walk::new(2, 10);
        w.dir(t.path(), "d", &claimed);
        assert!(w.stopped);
        assert_eq!(w.found, ["d/f1.txt", "d/f2.txt"]);
        // A folder of dotfiles spends the entry budget and lists nothing.
        for i in 0..5 {
            t.write(&format!("dots/.f{i}"), "x");
        }
        let mut w = Walk::new(10, 3);
        w.dir(t.path(), "dots", &HashSet::new());
        assert!(w.stopped);
        assert!(w.found.is_empty());
    }

    #[test]
    fn cap_warning_text_is_exact() {
        assert_eq!(
            cap_warning("N-0037", 1000).message,
            "N-0037: too many files to list; showing the first 1000 other files"
        );
    }

    #[test]
    fn unknown_change_is_refused() {
        let t = Temp::new();
        let w = ws(&t);
        for name in ["x", "", "1-nofolder"] {
            let e = w.artifacts(name).unwrap_err();
            assert!(matches!(e, Error::UnknownChange { .. }), "{name}: {e}");
        }
    }

    #[test]
    fn read_text_refuses_paths_outside() {
        let t = Temp::new();
        let w = ws(&t);
        for rel in [
            "../outside",
            "/abs/path",
            "",
            "a/../../b",
            "a\\..\\..\\b",
            "a/./b",
            "a/../b",
            "a//b",
            "a/",
            ".",
        ] {
            let e = w.read_text(rel).unwrap_err();
            assert!(matches!(e, Error::ReadOutside { .. }), "{rel:?}: {e}");
        }
        assert_eq!(
            w.read_text("../x").unwrap_err().to_string(),
            "daiku: won't read ../x: it's outside the workspace"
        );
        // Backslashes are shown as the slashes they were read as.
        assert_eq!(
            w.read_text("a\\..\\..\\b").unwrap_err().to_string(),
            "daiku: won't read a/../../b: it's outside the workspace"
        );
        #[cfg(windows)]
        assert!(matches!(
            w.read_text("C:\\x").unwrap_err(),
            Error::ReadOutside { .. }
        ));
    }

    #[cfg(unix)]
    #[test]
    fn read_text_refuses_symlinks() {
        use std::os::unix::fs::symlink;
        let t = Temp::new();
        let elsewhere = Temp::new();
        elsewhere.write("f.md", "secret");
        symlink(elsewhere.path(), t.p("link")).unwrap();
        t.write("real/f.md", "x");
        symlink(t.p("real/f.md"), t.p("real/alias.md")).unwrap();
        let w = ws(&t);
        for rel in ["link/f.md", "real/alias.md"] {
            let e = w.read_text(rel).unwrap_err();
            assert!(matches!(e, Error::ReadThroughSymlink { .. }), "{rel}: {e}");
        }
        let msg = w.read_text("real/alias.md").unwrap_err().to_string();
        assert!(
            msg.starts_with("daiku: won't read real/alias.md: ")
                && msg.ends_with(
                    "real/alias.md is a symlink, which could lead outside the workspace"
                ),
            "{msg}"
        );
    }

    #[test]
    fn read_text_reads_bytes() {
        let t = Temp::new();
        let w = ws(&t);
        let bytes = b"ok \xff\xfe bad".to_vec();
        std::fs::create_dir_all(t.p("docs")).unwrap();
        std::fs::write(t.p("docs/x.md"), &bytes).unwrap();
        assert_eq!(w.read_text("docs/x.md").unwrap().as_bytes(), bytes);
        assert_eq!(w.read_text("docs\\x.md").unwrap().as_bytes(), bytes);
        let e = w.read_text("docs/missing.md").unwrap_err();
        assert!(matches!(e, Error::CannotRead { .. }), "{e}");
        let e = w.read_text("docs").unwrap_err();
        assert!(matches!(e, Error::CannotRead { .. }), "{e}");
    }

    #[cfg(unix)]
    #[test]
    fn read_text_allows_a_root_behind_a_symlink() {
        let t = Temp::new();
        let real = Temp::new();
        real.write("docs/x.md", "hi");
        let link = t.p("root-link");
        std::os::unix::fs::symlink(real.path(), &link).unwrap();
        let w = Workspace::open(&link, testutil::env(&t, Box::new(RealProcess)));
        assert_eq!(w.read_text("docs/x.md").unwrap().as_bytes(), b"hi");
    }

    struct Counting<R>(R, std::rc::Rc<std::cell::Cell<usize>>);
    impl<R: Read> Read for Counting<R> {
        fn read(&mut self, b: &mut [u8]) -> std::io::Result<usize> {
            let n = self.0.read(b)?;
            self.1.set(self.1.get() + n);
            Ok(n)
        }
    }

    struct Panics;
    impl Read for Panics {
        fn read(&mut self, _: &mut [u8]) -> std::io::Result<usize> {
            panic!("read past the cap");
        }
    }

    #[test]
    fn read_bounded_reads_nothing_when_len_is_over() {
        let got = read_bounded(Panics, 9, 8).unwrap();
        assert_eq!(got, Capped::TooLarge { bytes: 9 });
    }

    #[test]
    fn read_bounded_stops_one_past_the_cap() {
        let n = std::rc::Rc::new(std::cell::Cell::new(0));
        let got = read_bounded(Counting(std::io::repeat(b'x'), n.clone()), 0, 8).unwrap();
        assert_eq!(got, Capped::TooLarge { bytes: 9 });
        assert_eq!(n.get(), 9);
    }

    #[test]
    fn read_bounded_edges() {
        let at_cap = read_bounded(&[b'a'; 8][..], 8, 8).unwrap();
        assert_eq!(at_cap, Capped::Text(vec![b'a'; 8].into()));
        let over = read_bounded(&[b'a'; 9][..], 8, 8).unwrap();
        assert_eq!(over, Capped::TooLarge { bytes: 9 });
    }

    #[test]
    fn read_text_capped_bounds_a_sparse_file() {
        let t = Temp::new();
        let w = ws(&t);
        std::fs::create_dir_all(t.p("docs")).unwrap();
        let f = std::fs::File::create(t.p("docs/big.bin")).unwrap();
        f.set_len(64 * 1024 * 1024).unwrap();
        let got = w.read_text_capped("docs/big.bin", 1024 * 1024).unwrap();
        assert_eq!(got, Capped::TooLarge { bytes: 67_108_864 });
    }

    #[test]
    fn read_text_capped_matches_read_text() {
        let t = Temp::new();
        let w = ws(&t);
        let bytes = b"ok \xff\xfe bad".to_vec();
        std::fs::create_dir_all(t.p("docs")).unwrap();
        std::fs::write(t.p("docs/x.md"), &bytes).unwrap();
        let got = w.read_text_capped("docs\\x.md", 1024).unwrap();
        assert_eq!(got, Capped::Text(bytes.into()));
        for rel in ["../x", "a/./b", "docs/missing.md", "docs"] {
            assert_eq!(
                w.read_text_capped(rel, 1024).unwrap_err().to_string(),
                w.read_text(rel).unwrap_err().to_string(),
                "{rel}"
            );
        }
    }

    #[cfg(unix)]
    #[test]
    fn read_text_capped_ignores_a_folders_reported_size() {
        use std::os::unix::fs::MetadataExt;
        let t = Temp::new();
        let w = ws(&t);
        for n in ["a", "b", "c"] {
            t.write(&format!("docs/{n}.md"), "x");
        }
        assert!(std::fs::metadata(t.p("docs")).unwrap().size() > 0);
        assert_eq!(
            w.read_text_capped("docs", 0).unwrap_err().to_string(),
            w.read_text("docs").unwrap_err().to_string(),
        );
    }

    #[cfg(unix)]
    #[test]
    fn read_text_capped_refuses_symlinks() {
        let t = Temp::new();
        t.write("real/f.md", "x");
        std::os::unix::fs::symlink(t.p("real/f.md"), t.p("real/alias.md")).unwrap();
        let w = ws(&t);
        let e = w.read_text_capped("real/alias.md", 1024).unwrap_err();
        assert!(matches!(e, Error::ReadThroughSymlink { .. }), "{e}");
    }
}
