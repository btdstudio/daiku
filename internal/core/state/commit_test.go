package state

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// commitRepo makes a repo with no commits and returns its top folder. Its
// settings change how git diff prints names, which a commit must not depend on.
func commitRepo(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	run(t, top, "init", "-q")
	addConfig(t, top, "[user]\n\tname = t\n\temail = t@example.com\n"+
		"[commit]\n\tgpgsign = false\n[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"+
		"[core]\n\tquotePath = true\n[color]\n\tui = always\n"+
		"[diff]\n\trenames = copies\n\tnoprefix = true\n\tmnemonicPrefix = true\n\trelative = false\n")
	return top
}

func addConfig(t *testing.T, top, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(top, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// names splits git's -z output into sorted entries.
func names(out string) []string {
	got := strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
	slices.Sort(got)
	return got
}

// wantCommit checks HEAD's message and files, each "<status> <name from the repo's
// top>", and what is still staged. It uses plumbing, which no diff setting changes.
func wantCommit(t *testing.T, top, message string, files, staged []string) {
	t.Helper()
	if got := strings.TrimSpace(run(t, top, "log", "-1", "--format=%B")); got != message {
		t.Errorf("message = %q, want %q", got, message)
	}
	fields := strings.Split(strings.TrimSuffix(run(t, top, "diff-tree", "-r", "--root", "--no-commit-id", "--no-renames", "--name-status", "-z", "HEAD"), "\x00"), "\x00")
	var got []string
	for i := 0; i+1 < len(fields); i += 2 {
		got = append(got, fields[i]+" "+fields[i+1])
	}
	slices.Sort(got)
	slices.Sort(files)
	if !slices.Equal(got, files) {
		t.Errorf("%s: committed %q, want %q", message, got, files)
	}
	left := names(run(t, top, "diff-index", "--cached", "--no-renames", "--name-only", "-z", "HEAD"))
	if !slices.Equal(left, staged) {
		t.Errorf("%s: staged %q, want %q", message, left, staged)
	}
}

// N-0118: a commit holds the given paths and nothing else, however they're named.
func TestCommitPaths(t *testing.T) {
	// Each is a file name, or a path to one.
	odd := []string{"with space.md", "é ü 日.md", "a'b&c$(x);.md", "#h %p.md", "-dash.md", "[br].md", "{b}!^=,.md"}
	if runtime.GOOS != "windows" {
		// Windows forbids these in a file name.
		odd = append(odd, `q"uote.md`, "tab\there.md", "new\nline.md", "st*ar.md", `back\slash.md`)
	}
	for _, sub := range []string{"", "ws"} {
		t.Run("workspace="+sub, func(t *testing.T) {
			top := commitRepo(t)
			root := filepath.Join(top, sub)
			prefix := ""
			if sub != "" {
				prefix = sub + "/"
			}
			// at is the expected entries for names in the workspace.
			at := func(status string, list ...string) []string {
				var out []string
				for _, name := range list {
					out = append(out, status+" "+prefix+name)
				}
				return out
			}
			warnings := &bytes.Buffer{}
			s := store()
			s.Warn = warnings
			commit := func(message string, paths ...string) {
				t.Helper()
				if err := s.commit(root, message, paths); err != nil {
					t.Fatalf("%s: %v", message, err)
				}
			}

			// The first commit of the repo, with another file staged.
			files := append(slices.Clone(odd), "gone.md", "old.md", "d/1.md", "d/sub/2.md", "ee/x.md", "twice.md")
			for _, name := range files {
				put(t, root, name, name+"\n")
			}
			put(t, top, "other.txt", "other\n")
			run(t, top, "add", "other.txt")
			for _, dir := range []string{"empty", "e"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			paths := append(slices.Clone(odd), "gone.md", "old.md", "d/", "./ee", "e", "empty", "twice.md", "twice.md")
			commit("first", paths...)
			wantCommit(t, top, "first", at("A", files...), []string{"other.txt"})

			// Deletion, rename, changes in a folder and an ignored file inside one.
			if err := os.Remove(filepath.Join(root, "gone.md")); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(root, "old.md"), filepath.Join(root, "new.md")); err != nil {
				t.Fatal(err)
			}
			put(t, root, "d/1.md", "changed\n")
			put(t, root, "d/3.md", "3\n")
			put(t, root, "d/skip.log", "ignored\n")
			put(t, root, "ee/x.md", "changed\n")
			put(t, top, ".git/info/exclude", "*.log\n")
			paths = []string{"gone.md", "old.md", "new.md", "d", "ee", "e", "empty", "twice.md"}
			commit("second", paths...)
			want := append(at("D", "gone.md", "old.md"), at("A", "new.md", "d/3.md")...)
			want = append(want, at("M", "d/1.md", "ee/x.md")...)
			wantCommit(t, top, "second", want, []string{"other.txt"})

			// No path differs, so no commit.
			head := run(t, top, "rev-parse", "HEAD")
			commit("nothing", "new.md", "d", "e", "empty", "twice.md")
			if got := run(t, top, "rev-parse", "HEAD"); got != head {
				t.Errorf("a commit was made with nothing to commit")
			}

			// An ignored path is git's refusal.
			put(t, root, "skip.log", "ignored\n")
			if err := s.commit(root, "ignored", []string{"new.md", "skip.log"}); err == nil || !strings.Contains(err.Error(), "state saved but not committed") {
				t.Errorf("ignored path: err = %v", err)
			}
			if got := run(t, top, "rev-parse", "HEAD"); got != head {
				t.Errorf("a commit was made with an ignored path")
			}

			// A decomposed name, which git on macOS records composed.
			nfd, recorded := "e\u0301.md", "e\u0301.md"
			if runtime.GOOS == "darwin" {
				recorded = "\u00e9.md"
			}
			put(t, root, "new.md", "again\n")
			put(t, root, nfd, "nfd\n")
			commit("decomposed", "new.md", nfd)
			wantCommit(t, top, "decomposed", append(at("M", "new.md"), at("A", recorded)...), []string{"other.txt"})

			// A setting that makes git diff fail, and git commit with it: its error
			// is reported, not taken as nothing to commit.
			addConfig(t, top, "[diff]\n\torderFile = no-such-file\n")
			put(t, root, "new.md", "once more\n")
			head = run(t, top, "rev-parse", "HEAD")
			if err := s.commit(root, "broken diff", []string{"new.md", "twice.md"}); err == nil || !strings.Contains(err.Error(), "no-such-file") {
				t.Errorf("broken diff: err = %v", err)
			}
			if got := run(t, top, "rev-parse", "HEAD"); got != head {
				t.Errorf("a commit was made with a broken diff setting")
			}

			if warnings.Len() != 0 {
				t.Errorf("warnings = %q", warnings)
			}
		})
	}
}

// Outside a git repo a commit only warns. No path differing is covered above.
func TestCommitOutsideRepo(t *testing.T) {
	root := t.TempDir()
	warnings := &bytes.Buffer{}
	s := store()
	s.Warn = warnings
	put(t, root, "a.md", "a\n")
	if err := s.commit(root, "m", []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "is not in a git repo") {
		t.Fatalf("warnings = %q", warnings)
	}
}
