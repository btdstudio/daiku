package repos

import (
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/env/envtest"
)

const credsMsg = "daiku: remote has credentials in it, and REPOS.json is committed; remove them"

func TestRedactRemote(t *testing.T) {
	for _, c := range [][2]string{
		{"https://x-access-token:s3cr3t@github.com/org/api.git", "https://***@github.com/org/api.git"},
		{"https://tok@github.com/org/api.git", "https://***@github.com/org/api.git"},
		{"http://user:pa%40ss@host:8080/x?y=1", "http://***@host:8080/x?y=1"},
		{"HTTPS://u:p@Host/x", "HTTPS://***@Host/x"},
		{"https://u:p w@host/x", "https://***@host/x"},
		{"https://u:p#ss@host/x", "https://***@host/x"},
		{" https://u:p@host/x", " https://***@host/x"},
		{"\thttps://u:p@host/x", "\thttps://***@host/x"},
		{"https://a@b:c@host/x", "https://***@host/x"},
		{"ssh://git@github.com/org/api.git", "ssh://git@github.com/org/api.git"},
		{"ssh://u:p@host/x", "ssh://***@host/x"},
		{"git+https://tok@host/x", "git+https://***@host/x"},
		{"https:///tok@host/x", "https:///***@host/x"},
		{"'https:///tok@host/x'", "'https:///***@host/x'"},
		{"https :///tok@host/x", "https :///***@host/x"},
		{"https:///host/a@b", "https:///host/a@b"},
		{"file:///srv/u@b/x", "file:///srv/u@b/x"},
		{"git://u:p@host/x", "git://***@host/x"},
		{"git@github.com:org/api.git", "git@github.com:org/api.git"},
		{"https://github.com/org/api.git", "https://github.com/org/api.git"},
		{"https://github.com/org/a@b", "https://github.com/org/a@b"},
		{"/srv/git/api.git", "/srv/git/api.git"},
		{"C:\\src\\api", "C:\\src\\api"},
		{"file:///srv/git/api.git", "file:///srv/git/api.git"},
		{"1x://u:p@host/x", "1x://***@host/x"},
		{"-ssh://u:p@h/x", "-ssh://***@h/x"},
		{"ext::https://tok@h/x", "ext::https://***@h/x"},
		{"\x01https://tok@h/x", "\x01https://***@h/x"},
		{"-ssh://git@h/x", "-ssh://***@h/x"},
		{"", ""},
	} {
		if got := RedactRemote(c[0]); got != c[1] {
			t.Errorf("RedactRemote(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestMaskUserinfo(t *testing.T) {
	for _, c := range [][2]string{
		{"ext::sh -c \"git clone https://tok@h/x; git clone ssh://u:p@g/y\"", "ext::sh -c \"git clone https://***@h/x; git clone ssh://***@g/y\""},
		{"a://u@h/x b://v@h", "a://***@h/x b://***@h"},
		{"git@github.com:org/x.git", "git@github.com:org/x.git"},
		{"https://h/x", "https://h/x"},
		{"-ssh://h", "-ssh://h"},
		{"https://h/a@b", "https://h/a@b"},
		{"https://a@b@h/x", "https://***@h/x"},
		{"", ""},
	} {
		if got := maskUserinfo(c[0]); got != c[1] {
			t.Errorf("maskUserinfo(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

// Every class from Rust's check_remote test: true means refused.
func TestCheckRemoteClasses(t *testing.T) {
	for remote, refused := range map[string]bool{
		"https://u@h/x": true, "https://u:p@h/x": true, "https://:p@h/x": true, "https://@h/x": true,
		"https://u:@h/x": true, "https://u:p:q@h/x": true, "https://a%40b:c@h/x": true, "https://u@v@h/x": true,
		"https://u!$&'()*+,;=@h/x": true, "https://u/x@h/y": false, "HTTPS://U:P@H/x": true, "HtTp://u@h/x": true,
		"git://u@h/x": false, "file://u@h/x": false, "https://u@[::1]/x": true, "https://u@[::1]:80/x": true,
		"https://u@h:80/x": true, "https://u@h:/x": true, "https://u@h<x/x": true, "https://u@/x": true,
		"https://u@ü/x": true, "https:u@h/x": false, "https:/u@h/x": false, "https:///u@h/x": true,
		"//u:p@h/x": false, "git@github.com:org/x.git": false, "u:p@h:o/r": false, "/local/x": false,
		"x.git": false, "https://h/x?u@h": false, "https://u@h?x": true, "https://u@h#x": true,
		"https://u@h/x ": true, "": true, "-x": true, "--upload-pack=x": true, "ext::sh -c x": true, "fd::3": true,
	} {
		if err := checkRemote("daiku", remote); (err != nil) != refused {
			t.Errorf("checkRemote(%q) = %v, refused want %v", remote, err, refused)
		}
	}
}

func TestCheckRemoteCredentialForms(t *testing.T) {
	for _, remote := range []string{
		"https://u:p@h%41/x", "https://u@h%41", "HTTPS://:p@h%41/x.git", "http://a%40b:c@h%41/",
		"ssh://u:p@h/x", "ftp://u:p@h/x", "https://h#u:p@h",
		"https://a%zzb@h/x", "https://u v@h/x", "https://ü@h/x", "https://u@[::1/x", "https://u@h:x/x",
		"https://u@h b/x", "https://u@h{x/x", "https://u@h%zz/x", "https://u@h%/x", "https://u@h\x7f/x",
		" https://u@h/x", "https://u@h/x\n",
		"https://tok@h b/x", "HTTPS://tok@h b/x", "https://@h b/x", "https://u:p@h b/x", "https://h?u@h/x",
		"https://tok@h\x01/x", "\thttps://tok@h/x",
		"git+https://tok@h/x", "GIT+HTTP://tok@h/x",
		"https:///tok@h/x", "HTTP:////u:p@h/x", "'https:///tok@h/x'",
		// A scheme that can't be read: a password, http(s), or no scheme at all.
		"1ssh://u:p@h/x", "a_b://u:p@h/x", "'ssh://u:p@h/x'",
		"'https://tok@h/x'", "<https://tok@h/x>", "'HTTP://tok@h/x'",
		"://tok@h/x", "://git@h/x", "'://git@h/x'",
		"https ://tok@h/x", "ssh ://u:p@h/x", " ://tok@h/x",
	} {
		if err := checkRemote("daiku", remote); err == nil || err.Error() != credsMsg {
			t.Errorf("checkRemote(%q) = %v", remote, err)
		}
	}
	for _, ok := range []string{"https://h%41/x", "https://h b/x", "https://h/x?u@h", "ssh://git@h/x", "git://u@h/x", "git@github.com:org/x.git",
		"'ssh://git@h/x'", "a_b://git@h/x", "1ssh://git@h/x", "https://proxy/https://tok@h/x", "'https://h/x'", "://h/x", "1ssh://h/a:b@c", "ssh ://git@h/x",
		"https:///h/x", "https:///h/a@b", "file:///srv/u@h/x", "'file:///a:b@c/x'",
	} {
		if err := checkRemote("daiku", ok); err != nil {
			t.Errorf("checkRemote(%q) = %v", ok, err)
		}
	}
}

func TestCheckRemoteMasksWhatItQuotes(t *testing.T) {
	for remote, want := range map[string]string{
		"\x01https://tok@h/x":  `daiku: invalid remote "\x01https://***@h/x"`,
		"https://h/x\x01":      `daiku: invalid remote "https://h/x\x01"`,
		"\thttps://h/x":        `daiku: invalid remote "\thttps://h/x"`,
		"https://h/x\n":        `daiku: invalid remote "https://h/x\n"`,
		"-ssh://u:p@h/x":       `daiku: invalid remote "-ssh://***@h/x"`,
		"-ssh://git@h/x":       `daiku: invalid remote "-ssh://***@h/x"`,
		"-https://tok@h/x":     `daiku: invalid remote "-https://***@h/x"`,
		"ext::https://tok@h/x": `daiku: remote helpers aren't allowed: "ext::https://***@h/x"`,
		"-x":                   `daiku: invalid remote "-x"`,
		"--upload-pack=x":      `daiku: invalid remote "--upload-pack=x"`,
		"":                     `daiku: a remote is required`,
	} {
		got := checkRemote("daiku", remote).Error()
		if got != want {
			t.Errorf("checkRemote(%q) = %s, want %s", remote, got, want)
		}
		if strings.Contains(got, "tok@") || strings.Contains(got, "u:p@") {
			t.Errorf("credential shown: %s", got)
		}
	}
}

func TestAddRefusedRemoteLeavesRegistryAlone(t *testing.T) {
	r, _ := Load(t.TempDir(), "daiku")
	for _, remote := range []string{"https://tok@h b/x", "\x01https://tok@h/x"} {
		if err := r.Add("x", remote, ""); err == nil || len(r.Repos) != 0 {
			t.Fatalf("Add(%q) = %v, repos %v", remote, err, r.Repos)
		}
	}
}

func TestCloneRefusesHostileRemotesBeforeAnyProcess(t *testing.T) {
	for _, c := range []struct{ remote, want string }{
		{"--upload-pack=touch pwned", `daiku: invalid remote "--upload-pack=touch pwned"`},
		{"ssh://u:p@h/x", credsMsg},
		{"https://tok@h b/x", credsMsg},
		{"\x01https://tok@h/x", `daiku: invalid remote "\x01https://***@h/x"`},
	} {
		e, proc := envtest.New(t)
		r, _ := Load(t.TempDir(), "daiku")
		r.Repos["x"] = Repo{Remote: c.remote, DefaultBranch: "main"}
		err := r.Clone("x", "x", e.Dirs, e.Process)
		if err == nil || err.Error() != c.want {
			t.Errorf("Clone(%q) = %v, want %s", c.remote, err, c.want)
		}
		if len(proc.Calls) != 0 || len(r.Paths) != 0 {
			t.Errorf("Clone(%q) ran %v", c.remote, proc.Calls)
		}
	}
	e, _ := envtest.New(t)
	r, _ := Load(t.TempDir(), "daiku")
	if err := r.Clone("nope", "x", e.Dirs, e.Process); err == nil || err.Error() != "daiku: unknown repo \"nope\"; run `daiku repo add`" {
		t.Fatalf("err = %v", err)
	}
}

func TestDoctorMasksCredentialsInAMismatch(t *testing.T) {
	for origin, secret := range map[string]string{
		"https://x-access-token:s3cr3t@github.com/org/other.git": "s3cr3t",
		"https://user:pa%40ss@github.com/org/other.git":          "pa%40ss",
		"https://tok@github.com/org/other.git":                   "tok",
	} {
		e, proc := envtest.New(t)
		dir := t.TempDir()
		r, _ := Load(t.TempDir(), "daiku")
		r.Repos["api"] = Repo{Remote: "https://github.com/org/api", DefaultBranch: "main"}
		r.Paths["api"] = dir
		proc.Reply(env.Output{Stdout: []byte(origin + "\n")})
		got := r.Doctor(e.Dirs, e.Process)
		want := "remote mismatch: " + dir + " has origin https://***@github.com/org/other.git, registered as https://github.com/org/api"
		if len(got) != 1 || got[0].Detail != want || strings.Contains(got[0].Detail, secret) {
			t.Errorf("%s: %+v", origin, got)
		}
	}
	// Credentials aside, the same repo is not a mismatch.
	e, proc := envtest.New(t)
	r, _ := Load(t.TempDir(), "daiku")
	r.Repos["api"] = Repo{Remote: "https://github.com/org/api", DefaultBranch: "main"}
	r.Paths["api"] = t.TempDir()
	proc.Reply(env.Output{Stdout: []byte("https://tok@github.com/org/api.git\n")})
	if got := r.Doctor(e.Dirs, e.Process); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
