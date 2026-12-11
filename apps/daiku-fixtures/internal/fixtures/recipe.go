package fixtures

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Shared starting workspaces, built from recipes by running the binary.
//
// workspaces/<name>/recipe.toml says how to make the workspace; tree/ and config/
// beside it are the stored result, with fixed dates and path tokens.

// Recipe is the contents of recipe.toml.
type Recipe struct {
	// From is a workspace to start from; nil when not set.
	From *string `toml:"from"`
	// Git runs in a git repo (the base commit is made before the steps).
	Git bool `toml:"git"`
	// Steps are argument lists for the binary, run in order; each must exit 0.
	Steps [][]string `toml:"steps"`
	// Files are written after the steps. A path under config/ goes to the config folder.
	Files []RecipeFile `toml:"files"`
}

// RecipeFile is a file a recipe writes.
type RecipeFile struct {
	Path *string `toml:"path"`
	Text *string `toml:"text"`
}

func loadRecipe(dir, name string) (Recipe, error) {
	if err := plainName(name); err != nil {
		return Recipe{}, errAt(dir, err)
	}
	wdir := pjoin(dir, name)
	if _, err := noSymlink(wdir); err != nil {
		return Recipe{}, err
	}
	file := pjoin(wdir, "recipe.toml")
	info, err := noSymlink(file)
	if err != nil {
		return Recipe{}, err
	}
	if info == nil {
		return Recipe{}, errAt(file, "no such recipe")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Recipe{}, errAt(file, ioErr(err))
	}
	if !isUTF8(data) {
		return Recipe{}, errAt(file, "stream did not contain valid UTF-8")
	}
	var recipe Recipe
	md, err := toml.Decode(string(data), &recipe)
	if err != nil {
		return Recipe{}, errAt(file, err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return Recipe{}, errAt(file, fmt.Sprintf("unknown field `%s`", u[0]))
	}
	for _, f := range recipe.Files {
		if f.Path == nil {
			return Recipe{}, errAt(file, "missing field `path`")
		}
		if f.Text == nil {
			return Recipe{}, errAt(file, "missing field `text`")
		}
	}
	if recipe.From != nil {
		if err := plainName(*recipe.From); err != nil {
			return Recipe{}, errAt(file, "from: "+err.Error())
		}
	}
	for _, f := range recipe.Files {
		path := *f.Path
		if err := relativePath(path); err != nil {
			return Recipe{}, errAt(file, err)
		}
		parts := strings.Split(path, "/")
		second := ""
		if len(parts) > 1 {
			second = parts[1]
		}
		bad := parts[0] == "config" && asciiLower(second) == "git"
		for _, p := range parts {
			if asciiLower(p) == ".git" {
				bad = true
			}
		}
		if bad {
			return Recipe{}, errAt(file, fmt.Sprintf("files: %s would be git's config or repo", rustDebug(path)))
		}
	}
	return recipe, nil
}

// relativePath checks a [[files]] path: relative, slash-separated, no .., . or empty
// parts.
func relativePath(path string) error {
	bad := path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, `\`) || strings.Contains(path, ":")
	if !bad {
		for _, p := range strings.Split(path, "/") {
			if p == "" || p == "." || p == ".." {
				bad = true
			}
		}
	}
	if bad {
		return fmt.Errorf("files: %s must be a relative path inside the workspace", rustDebug(path))
	}
	return nil
}

// BuildWorkspaces builds the named workspaces under dir (every recipe when names is
// empty), plus any parent they need whose tree/ is missing, parents first. It returns
// the names built, in order.
func BuildWorkspaces(bin, dir string, names []string) ([]string, error) {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return nil, errAt(bin, ioErr(err))
	}
	all := map[string]Recipe{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errAt(dir, ioErr(err))
	}
	for _, e := range entries {
		if exists(pjoin(dir, e.Name(), "recipe.toml")) {
			r, err := loadRecipe(dir, e.Name())
			if err != nil {
				return nil, err
			}
			all[e.Name()] = r
		}
	}
	for _, n := range names {
		if _, ok := all[n]; !ok {
			return nil, errAt(pjoin(dir, n), "no such recipe")
		}
	}
	wanted := names
	if len(names) == 0 {
		wanted = make([]string, 0, len(all))
		for k := range all {
			wanted = append(wanted, k)
		}
		sort.Strings(wanted)
	}

	v := &visitor{all: all, dir: dir, every: len(names) == 0, done: map[string]bool{}}
	for _, name := range wanted {
		if err := v.visit(name, true); err != nil {
			return nil, err
		}
	}
	for _, name := range v.order {
		if err := buildOne(bin, dir, name, all[name]); err != nil {
			return nil, err
		}
	}
	return v.order, nil
}

type visitor struct {
	all   map[string]Recipe
	dir   string
	every bool
	path  []string
	done  map[string]bool
	order []string
}

// visit goes depth-first by from. A parent is added when everything is being built,
// when it was asked for, or when its tree/ is missing.
func (v *visitor) visit(name string, asked bool) error {
	if v.done[name] {
		return nil
	}
	for _, p := range v.path {
		if p == name {
			v.path = append(v.path, name)
			return errAt(v.dir, "recipes loop: "+strings.Join(v.path, " -> "))
		}
	}
	recipe, ok := v.all[name]
	if !ok {
		return errAt(pjoin(v.dir, name), "no such recipe")
	}
	if !(v.every || asked || !isDir(pjoin(v.dir, name, "tree"))) {
		return nil
	}
	v.path = append(v.path, name)
	if recipe.From != nil {
		from := *recipe.From
		if _, ok := v.all[from]; !ok {
			return errAt(pjoin(v.dir, name, "recipe.toml"), fmt.Sprintf("from: no recipe named %s", rustDebug(from)))
		}
		if err := v.visit(from, false); err != nil {
			return err
		}
	}
	v.path = v.path[:len(v.path)-1]
	v.done[name] = true
	v.order = append(v.order, name)
	return nil
}

func buildOne(bin, dir, name string, recipe Recipe) error {
	wdir := pjoin(dir, name)
	start := unixNow()
	sb, err := NewSandbox()
	if err != nil {
		return err
	}
	defer sb.Close()
	if recipe.From != nil {
		pdir := pjoin(dir, *recipe.From)
		label := "workspaces/" + *recipe.From
		if err := copyTree(pjoin(pdir, "tree"), sb.Root, label, sb.Expand); err != nil {
			return err
		}
		if err := noGitConfig(pjoin(pdir, "config")); err != nil {
			return err
		}
		if err := copyTree(pjoin(pdir, "config"), sb.Config, label, sb.Expand); err != nil {
			return err
		}
	}
	env := sb.baseEnv(recipe.Git)
	if recipe.Git {
		if _, err := gitBase(sb.Root, env); err != nil {
			return err
		}
	}
	for i, step := range recipe.Steps {
		args := make([]string, len(step))
		for j, a := range step {
			args[j] = sb.Expand(a)
		}
		raw, err := spawn(bin, args, sb.Root, env, DefaultTimeout)
		if err != nil {
			return errAt(wdir, err)
		}
		if raw.exit != 0 {
			return errAt(pjoin(wdir, "recipe.toml"), fmt.Sprintf("step %d (%s) exited %d: %s",
				i+1, strings.Join(step, " "), raw.exit, strings.TrimSpace(lossy(raw.stderr))))
		}
	}
	for _, f := range recipe.Files {
		var path string
		if rest, ok := strings.CutPrefix(*f.Path, "config/"); ok {
			path = pjoin(sb.Config, rest)
		} else {
			path = pjoin(sb.Root, *f.Path)
		}
		if p := filepath.Dir(path); p != "" {
			if err := os.MkdirAll(p, 0o777); err != nil {
				return errAt(p, ioErr(err))
			}
		}
		if err := os.WriteFile(path, []byte(sb.Expand(*f.Text)), 0o666); err != nil {
			return errAt(path, ioErr(err))
		}
	}
	norm := newFixedNormalizer(sb, []int64{start, unixNow()})
	if err := store(sb.Root, pjoin(wdir, "tree"), norm, true); err != nil {
		return err
	}
	return store(sb.Config, pjoin(wdir, "config"), norm, false)
}

// store replaces to with a normalised copy of from (without .git/). Empty folders get
// the keep marker. With always false, an empty from leaves no to at all.
func store(from, to string, norm *Normalizer, always bool) error {
	info, err := noSymlink(to)
	if err != nil {
		return err
	}
	if info != nil {
		if err := os.RemoveAll(to); err != nil {
			return errAt(to, ioErr(err))
		}
	}
	var manifest []string
	files := map[string][]byte{}
	if err := walk(from, "", &manifest, files); err != nil {
		return errMsg(err)
	}
	if len(manifest) == 0 && !always {
		return nil
	}
	if err := os.MkdirAll(to, 0o777); err != nil {
		return errAt(to, ioErr(err))
	}
	dirs := map[string]bool{}
	parents := map[string]bool{}
	for _, entry := range manifest {
		rel := entryPath(entry)
		path := pjoin(to, storedPath(rel))
		if i := strings.LastIndexByte(rel, '/'); i >= 0 {
			parents[rel[:i]] = true
		} else {
			parents[""] = true
		}
		switch entry[:2] {
		case "d ":
			if err := os.MkdirAll(path, 0o777); err != nil {
				return errAt(path, ioErr(err))
			}
			dirs[rel] = true
		case "f ":
			bytes := files[rel]
			if isUTF8(bytes) {
				bytes = []byte(norm.apply(string(bytes)))
			}
			if err := os.WriteFile(path, bytes, 0o666); err != nil {
				return errAt(path, ioErr(err))
			}
		default:
			_, after, _ := strings.Cut(entry, " -> ")
			target := after
			depth := strings.Count(rel, "/")
			if !linkStaysInside(target, depth) {
				return errAt(pjoin(from, rel), fmt.Sprintf("symlink to %s leaves the workspace", target))
			}
			if err := os.Symlink(target, path); err != nil {
				return errAt(path, ioErr(err))
			}
		}
	}
	leaves := make([]string, 0, len(dirs))
	for d := range dirs {
		if !parents[d] {
			leaves = append(leaves, d)
		}
	}
	sort.Strings(leaves)
	for _, d := range leaves {
		marker := pjoin(to, d, KeepMarker)
		if err := os.WriteFile(marker, nil, 0o666); err != nil {
			return errAt(marker, ioErr(err))
		}
	}
	if len(manifest) == 0 {
		marker := pjoin(to, KeepMarker)
		if err := os.WriteFile(marker, nil, 0o666); err != nil {
			return errAt(marker, ioErr(err))
		}
	}
	return nil
}
