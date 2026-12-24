package ship

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/scaffold"
	"github.com/btdstudio/daiku/internal/text"
)

// The links block markers and the placeholder. Each counts only when alone on a
// line.
const (
	LinksPlaceholder = "{{links}}"
	LinksOpen        = "<!-- daiku:links -->"
	LinksClose       = "<!-- /daiku:links -->"
)

// WorkspaceTemplate is the workspace's template, and where the embedded default
// would be written.
const WorkspaceTemplate = "build/05_ship/templates/pull-request.md"

// MaxRepoTemplateBytes is the largest repo template read: 64 KiB.
const MaxRepoTemplateBytes = 64 * 1024

// Where a template came from.
const (
	OriginRepo      = "repo"
	OriginWorkspace = "workspace"
	OriginDefault   = "default"
)

// Found is a repo's template: its path relative to the repo, with "/", and text.
type Found struct{ Rel, Text string }

// Template is a chosen template. Path is relative to the repo for a repo
// template and to the workspace otherwise.
type Template struct{ Origin, Path, Text string }

// lineContent is line without its line ending.
func lineContent(line string) string { return strings.TrimRight(line, "\r\n") }

// splitLines splits s after each "\n", keeping the endings.
func splitLines(s string) []string {
	var lines []string
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

// RenderBody puts links into body, a template or a text an agent filled in. The
// markers and {{links}} count only when alone on their line (spaces ignored).
// A marked block has its contents replaced (the last one, with several); else
// each {{links}} line is replaced by the block; else the block is appended after
// a blank line. Empty links add no markers. The result ends with one newline.
func RenderBody(body, links string) string {
	links = strings.Trim(links, "\n")
	marked := LinksOpen + "\n" + links + "\n" + LinksClose
	var out string
	if head, tail, ok := splitBlock(body); ok {
		if links == "" {
			out = body
		} else {
			out = head + marked + tail
		}
	} else if hasPlaceholder(body) {
		block := ""
		if links != "" {
			block = marked
		}
		var b strings.Builder
		for _, l := range splitLines(body) {
			if strings.TrimSpace(l) == LinksPlaceholder {
				b.WriteString(block + l[len(lineContent(l)):])
			} else {
				b.WriteString(l)
			}
		}
		out = b.String()
	} else if links == "" {
		out = body
	} else if trimmed := strings.TrimRight(body, "\n"); trimmed == "" {
		out = marked
	} else {
		out = trimmed + "\n\n" + marked
	}
	return strings.TrimRight(out, "\n") + "\n"
}

func hasPlaceholder(body string) bool {
	for _, l := range splitLines(body) {
		if strings.TrimSpace(l) == LinksPlaceholder {
			return true
		}
	}
	return false
}

// splitBlock is the text before the last marked block and the text after it.
// The block runs from the start of its opening line to the end of its closing
// line's content, so the line ending after it stays in the tail.
func splitBlock(body string) (head, tail string, ok bool) {
	open, at := -1, 0
	start, end := 0, 0
	for _, line := range splitLines(body) {
		content := lineContent(line)
		trimmed := strings.TrimSpace(content)
		if trimmed == LinksOpen {
			open = at
		} else if trimmed == LinksClose && open >= 0 {
			start, end, ok = open, at+len(content), true
			open = -1
		}
		at += len(line)
	}
	if !ok {
		return "", "", false
	}
	return body[:start], body[end:], true
}

// readRepoTemplate reads a resolved repo template, bounded so an oversized file
// is never loaded whole. rel names it in errors.
func readRepoTemplate(path, rel string) (string, error) {
	fail := func(detail string) error {
		return errs.New("CannotRead", fmt.Sprintf("daiku: cannot read %s: %s", rel, detail))
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fail(text.PathErrorText(err))
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxRepoTemplateBytes+1))
	if err != nil {
		return "", fail(text.PathErrorText(err))
	}
	if len(data) > MaxRepoTemplateBytes {
		return "", fail(fmt.Sprintf("template exceeds %d bytes", MaxRepoTemplateBytes))
	}
	if !utf8.Valid(data) {
		return "", fail("not valid UTF-8")
	}
	return string(data), nil
}

// resolve is p with links followed, made absolute.
func resolve(p string) (string, error) {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	return filepath.Abs(r)
}

// inside reports whether file is root or below it, by path component.
func inside(root, file string) bool {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// FindRepoTemplate is the repo's own template: the first regular file named
// pull_request_template.md (any case) in .github/, the repo root, then docs/.
// A folder of templates is ignored, and so is a folder that can't be read. A
// match that resolves outside the repo (a link elsewhere) is skipped with a
// warning, since the body is published. A match that can't be read is an error.
// A nil Found means there is none.
func FindRepoTemplate(repoDir string) (*Found, []string, error) {
	var warnings []string
	root, rootErr := resolve(repoDir)
	for _, folder := range []string{".github", "", "docs"} {
		dir := filepath.Join(repoDir, folder)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.ToLower(name) != "pull_request_template.md" {
				continue
			}
			if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() {
				continue
			}
			rel := name
			if folder != "" {
				rel = folder + "/" + name
			}
			file, err := resolve(filepath.Join(dir, name))
			if rootErr != nil || err != nil || !inside(root, file) {
				warnings = append(warnings, fmt.Sprintf("pr template %s points outside the repo; ignored", rel))
				continue
			}
			body, err := readRepoTemplate(file, rel)
			if err != nil {
				return nil, warnings, err
			}
			return &Found{Rel: rel, Text: body}, warnings, nil
		}
	}
	return nil, warnings, nil
}

// TemplateSource is the first template that exists, before the links go in: the
// repo's, then the workspace's, then the copy embedded in the binary.
func TemplateSource(root, repoDir string) (Template, []string, error) {
	found, warnings, err := FindRepoTemplate(repoDir)
	if err != nil {
		return Template{}, warnings, err
	}
	if found != nil {
		return Template{OriginRepo, found.Rel, found.Text}, warnings, nil
	}
	data, err := workspace.ReadFile(filepath.Join(root, filepath.FromSlash(WorkspaceTemplate)))
	switch {
	case err == nil:
		if !utf8.Valid(data) {
			return Template{}, warnings, errs.New("CannotRead", fmt.Sprintf("daiku: cannot read %s: not valid UTF-8", WorkspaceTemplate))
		}
		return Template{OriginWorkspace, WorkspaceTemplate, string(data)}, warnings, nil
	case !errors.Is(err, fs.ErrNotExist):
		return Template{}, warnings, errs.New("CannotRead", fmt.Sprintf("daiku: cannot read %s: %s", WorkspaceTemplate, text.PathErrorText(err)))
	}
	def, err := fs.ReadFile(scaffold.BuildFS, "05_ship/templates/pull-request.md")
	if err != nil {
		return Template{}, warnings, fmt.Errorf("daiku: the embedded PR template is missing: %w", err)
	}
	return Template{OriginDefault, WorkspaceTemplate, string(def)}, warnings, nil
}

// PRTemplate is the template `daiku pr --template` prints: TemplateSource with
// the ticket's links in place. Without a ticket there are no links.
func PRTemplate(root, repoDir string, t *ticket.Ticket, planFolder string) (Template, []string, error) {
	links := ""
	if t != nil {
		links = PRBody(t, planFolder)
	}
	tpl, warnings, err := TemplateSource(root, repoDir)
	if err != nil {
		return Template{}, warnings, err
	}
	tpl.Text = RenderBody(tpl.Text, links)
	return tpl, warnings, nil
}
