package ship

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write makes dir/rel with text, and its folders.
func write(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// found is the lookup's result as "rel|text", or "" for none.
func found(t *testing.T, dir string) string {
	t.Helper()
	f, _, err := FindRepoTemplate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		return ""
	}
	return f.Rel + "|" + f.Text
}

func TestRepoTemplateLookupFollowsGitHubPrecedence(t *testing.T) {
	dir := t.TempDir()
	if got := found(t, dir); got != "" {
		t.Fatalf("empty repo = %q", got)
	}
	write(t, dir, "docs/pull_request_template.md", "docs")
	if got := found(t, dir); got != "docs/pull_request_template.md|docs" {
		t.Fatalf("docs = %q", got)
	}
	write(t, dir, "Pull_Request_Template.MD", "root")
	if got := found(t, dir); got != "Pull_Request_Template.MD|root" {
		t.Fatalf("root = %q", got)
	}
	write(t, dir, ".github/PULL_REQUEST_TEMPLATE.md", "github")
	if got := found(t, dir); got != ".github/PULL_REQUEST_TEMPLATE.md|github" {
		t.Fatalf(".github = %q", got)
	}
}

func TestRepoTemplateLookupIgnoresAFolderOfTemplates(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".github/PULL_REQUEST_TEMPLATE/a.md", "a")
	write(t, dir, "pull_request_template.md/x", "a directory named like a template")
	if got := found(t, dir); got != "" {
		t.Fatalf("found %q", got)
	}
}

func TestRepoTemplateThatIsNotUTF8IsAnErrorNamingThePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pull_request_template.md"), []byte{0xff, 0xfe}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := FindRepoTemplate(dir)
	if err == nil || !strings.HasPrefix(err.Error(), "daiku: cannot read pull_request_template.md: ") {
		t.Fatalf("err = %v", err)
	}
}

func TestRepoTemplateOverTheSizeLimitIsAnError(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".github/pull_request_template.md", strings.Repeat("x", MaxRepoTemplateBytes+1))
	_, _, err := FindRepoTemplate(dir)
	want := "daiku: cannot read .github/pull_request_template.md: template exceeds 65536 bytes"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
}

func TestRepoTemplateAtTheSizeLimitIsAccepted(t *testing.T) {
	dir := t.TempDir()
	text := strings.Repeat("x", MaxRepoTemplateBytes)
	write(t, dir, ".github/pull_request_template.md", text)
	if got := found(t, dir); got != ".github/pull_request_template.md|"+text {
		t.Fatal("a template at the limit wasn't used")
	}
}

// The repo's template, then the workspace's, then the embedded default.
func TestTemplateSourcePicksRepoThenWorkspaceThenDefault(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	write(t, root, WorkspaceTemplate, "workspace\n\n{{links}}\n")
	write(t, repo, ".github/pull_request_template.md", "repo\n")
	tpl, _, err := TemplateSource(root, repo)
	if err != nil || tpl != (Template{OriginRepo, ".github/pull_request_template.md", "repo\n"}) {
		t.Fatalf("repo = %+v, %v", tpl, err)
	}
	if err := os.Remove(filepath.Join(repo, ".github", "pull_request_template.md")); err != nil {
		t.Fatal(err)
	}
	tpl, _, err = TemplateSource(root, repo)
	if err != nil || tpl != (Template{OriginWorkspace, WorkspaceTemplate, "workspace\n\n{{links}}\n"}) {
		t.Fatalf("workspace = %+v, %v", tpl, err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(WorkspaceTemplate))); err != nil {
		t.Fatal(err)
	}
	tpl, _, err = TemplateSource(root, repo)
	if err != nil || tpl.Origin != OriginDefault || tpl.Path != WorkspaceTemplate || !strings.HasPrefix(tpl.Text, "## Summary\n") {
		t.Fatalf("default = %+v, %v", tpl, err)
	}
}

func TestPRTemplatePutsTheLinksIn(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	write(t, root, WorkspaceTemplate, "workspace\n\n{{links}}\n")
	tpl, _, err := PRTemplate(root, repo, published(t), "plan/specs/3-release")
	if err != nil || !strings.HasPrefix(tpl.Text, "workspace\n\n<!-- daiku:links -->\nImplements S-0014: ") {
		t.Fatalf("with a ticket = %q, %v", tpl.Text, err)
	}
	tpl, _, err = PRTemplate(root, repo, nil, "")
	if err != nil || tpl.Text != "workspace\n" {
		t.Fatalf("without a ticket = %q, %v", tpl.Text, err)
	}
}

// A template linked to a file outside the repo is skipped with a warning, and
// the lookup falls through to the workspace's template.
func TestARepoTemplateLinkedOutsideTheRepoIsIgnoredWithAWarning(t *testing.T) {
	root, repo, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, outside, "secret.txt", "TOP SECRET\n")
	if err := os.MkdirAll(filepath.Join(repo, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(repo, ".github", "pull_request_template.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	write(t, root, WorkspaceTemplate, "workspace\n\n{{links}}\n")
	f, warnings, err := FindRepoTemplate(repo)
	want := "pr template .github/pull_request_template.md points outside the repo; ignored"
	if err != nil || f != nil || len(warnings) != 1 || warnings[0] != want {
		t.Fatalf("found %v, warnings %v, err %v", f, warnings, err)
	}
	tpl, warnings, err := PRTemplate(root, repo, published(t), "")
	if err != nil || tpl.Origin != OriginWorkspace || strings.Contains(tpl.Text, "SECRET") || len(warnings) != 1 {
		t.Fatalf("tpl = %+v, warnings %v, err %v", tpl, warnings, err)
	}
}

// A link that stays inside the repo is used, under the link's own path.
func TestARepoTemplateLinkedInsideTheRepoIsUsed(t *testing.T) {
	repo := t.TempDir()
	write(t, repo, "docs/pr.md", "inside\n")
	if err := os.MkdirAll(filepath.Join(repo, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "docs", "pr.md"), filepath.Join(repo, ".github", "pull_request_template.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	f, warnings, err := FindRepoTemplate(repo)
	if err != nil || f == nil || *f != (Found{".github/pull_request_template.md", "inside\n"}) || len(warnings) != 0 {
		t.Fatalf("found %v, warnings %v, err %v", f, warnings, err)
	}
}

// A mention of a marker or the placeholder inside prose is just text.
func TestRenderBodyIgnoresMentionsThatAreNotAloneOnALine(t *testing.T) {
	prose := "Summary: `<!-- daiku:links -->` marks the block and `{{links}}` is its slot.\n\n## Changes\n\n- one\n- two\n"
	text := prose + "\n<!-- daiku:links -->\nstale\n<!-- /daiku:links -->\n\nAfter.\n"
	want := prose + "\n<!-- daiku:links -->\nnew\n<!-- /daiku:links -->\n\nAfter.\n"
	if got := RenderBody(text, "new\n"); got != want {
		t.Fatalf("got %q", got)
	}
	// Only mentions: a block is appended and the mentions stay.
	want = prose + "\n<!-- daiku:links -->\nnew\n<!-- /daiku:links -->\n"
	if got := RenderBody(prose, "new\n"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRenderBodyRefreshesTheLastOfTwoBlocksAndKeepsLineEndings(t *testing.T) {
	text := "<!-- daiku:links -->\r\nfirst\r\n<!-- /daiku:links -->\r\nmid\r\n  <!-- daiku:links -->  \r\nsecond\r\n<!-- /daiku:links -->\r\nend\r\n"
	want := "<!-- daiku:links -->\r\nfirst\r\n<!-- /daiku:links -->\r\nmid\r\n<!-- daiku:links -->\nnew\n<!-- /daiku:links -->\r\nend\r\n"
	if got := RenderBody(text, "new\n"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRenderBodyReplacesAPlaceholderLineWithSpacesAroundIt(t *testing.T) {
	want := "## L\n\n<!-- daiku:links -->\nx\n<!-- /daiku:links -->\n\nsee {{links}} here\n"
	if got := RenderBody("## L\n\n   {{links}}  \n\nsee {{links}} here\n", "x\n"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRenderBodyWithEmptyLinksAddsNoMarkers(t *testing.T) {
	if got := RenderBody("a\n\n{{links}}\n\nb\n", ""); got != "a\n\n\n\nb\n" {
		t.Fatalf("placeholder = %q", got)
	}
	if got := RenderBody("a\n\n\n", ""); got != "a\n" {
		t.Fatalf("plain = %q", got)
	}
	if got := RenderBody("", "x\n"); got != "<!-- daiku:links -->\nx\n<!-- /daiku:links -->\n" {
		t.Fatalf("empty body = %q", got)
	}
}
