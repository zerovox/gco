package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestParseRemote(t *testing.T) {
	tests := []struct{ in, rel, url, ssh string }{
		{"https://github.com/acme/widget.git", "github.com/acme/widget", "https://github.com/acme/widget.git", "git@github.com:acme/widget.git"},
		{"https://github.com/acme/widget", "github.com/acme/widget", "https://github.com/acme/widget", "git@github.com:acme/widget"},
		{"https://github.com/acme/widget/tree/main/shell?tab=readme#top", "github.com/acme/widget", "https://github.com/acme/widget", "git@github.com:acme/widget"},
		{"https://GitHub.com/acme/widget/", "github.com/acme/widget", "https://GitHub.com/acme/widget", "git@github.com:acme/widget"},
		{"acme/widget", "github.com/acme/widget", "https://github.com/acme/widget", "git@github.com:acme/widget"},
		{"github.com/acme/.github", "github.com/acme/.github", "https://github.com/acme/.github", "git@github.com:acme/.github"},
		{"git@github.com:acme/widget.git", "github.com/acme/widget", "git@github.com:acme/widget.git", "git@github.com:acme/widget.git"},
		{"ssh://git@git.example.com:2222/a/b.git", "git.example.com/a/b", "ssh://git@git.example.com:2222/a/b.git", "ssh://git@git.example.com:2222/a/b.git"},
		{"https://gitlab.com/group/sub/repo/-/tree/main", "gitlab.com/group/sub/repo", "https://gitlab.com/group/sub/repo", "git@gitlab.com:group/sub/repo"},
		{"https://git.example.org/abc123", "git.example.org/abc123", "https://git.example.org/abc123", "git@git.example.org:abc123"},
	}
	for _, tt := range tests {
		r, err := parseRemote(tt.in)
		if err != nil {
			t.Errorf("%s: %v", tt.in, err)
			continue
		}
		if r.Rel() != tt.rel || r.URL != tt.url {
			t.Errorf("%s: got %s, %s; want %s, %s", tt.in, r.Rel(), r.URL, tt.rel, tt.url)
		}
		if got := r.WithProtocol("ssh").URL; got != tt.ssh {
			t.Errorf("%s: over ssh got %s, want %s", tt.in, got, tt.ssh)
		}
	}

	r, _ := parseRemote("git@github.com:acme/widget.git")
	if got := r.WithProtocol("https").URL; got != "https://github.com/acme/widget.git" {
		t.Errorf("over https got %s", got)
	}
	r, _ = parseRemote("https://me:secret@example.com/a/b")
	if got := r.Redacted(); got != "https://me:xxxxx@example.com/a/b" {
		t.Errorf("redacted to %s", got)
	}
}

func TestParseRemoteRejects(t *testing.T) {
	for _, in := range []string{
		"", "widget", "https://github.com/acme", "https://github.com/", "file:///etc/passwd",
		"ext::sh -c id", "https://example.com/../../etc", "https://example.com/a/%2e%2e/%2e%2e/b",
		"https://example.com/a/.git", "git@example.com:../../x", "ssh://-oProxyCommand=id/a/b", "../x", "/tmp/x",
	} {
		if r, err := parseRemote(in); err == nil {
			t.Errorf("%q: accepted as %+v", in, r)
		}
	}
}

func TestParseConfig(t *testing.T) {
	env := map[string]string{}
	parse := func(out string) Config {
		t.Helper()
		c, err := parseConfig(out, func(k string) string { return env[k] }, "/home/me")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	check := func(got Config, want ...string) {
		t.Helper()
		if !reflect.DeepEqual(got.Roots, want) {
			t.Errorf("got roots %v, want %v", got.Roots, want)
		}
	}
	check(parse(""), "/home/me/src")
	check(parse("ghq.root\n/a\x00ghq.root\n/b/\x00"), "/b", "/a")
	check(parse("ghq.root\n/a\x00gco.root\n/c\x00"), "/c")
	env["GHQ_ROOT"] = "/x:/y"
	check(parse("ghq.root\n/a\x00"), "/x", "/y")
	check(parse("gco.root\n/c\x00"), "/c")
	env["GCO_ROOT"] = "/z"
	check(parse("gco.root\n/c\x00"), "/z")

	c := parse("gco.protocol\nhttps\x00gco.github.com.protocol\nSSH\x00core.sshcommand\nssh -v\x00http.lowspeedtime\n5\x00")
	if c.protocolFor("github.com") != "ssh" || c.protocolFor("gitlab.com") != "https" || !c.HasSSHCommand || !c.HasLowSpeed {
		t.Errorf("got %+v", c)
	}
	for _, bad := range []string{"gco.protocol\nftp\x00", "gco.root\nrelative\x00"} {
		if _, err := parseConfig(bad, func(string) string { return "" }, "/home/me"); err == nil {
			t.Errorf("%q: accepted", bad)
		}
	}
}

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func rels(repos []Repo) []string {
	out := []string{}
	for _, r := range repos {
		out = append(out, r.Rel)
	}
	return out
}

func TestFindRepos(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root,
		"github.com/a/one/.git", "github.com/a/one/vendor/nested/.git", // nested inside a repo
		"github.com/a/.github/.git",
		"git.example.com/single/.git",
		"gitlab.com/group/sub/deep/repo/.git",
		"github.com/a/project/src/x/.git", // below a project without git
		".Trashes/x/y/.git",
		"github.com/a/node_modules/x/.git",
		"github.com/a/locked",
	)
	os.WriteFile(filepath.Join(root, "github.com/a/project/package.json"), nil, 0o644)
	os.WriteFile(filepath.Join(root, "github.com/a/notes.txt"), nil, 0o644)
	mkdirs(t, root, "github.com/a/worktree")
	os.WriteFile(filepath.Join(root, "github.com/a/worktree/.git"), []byte("gitdir: x"), 0o644)
	os.Symlink(filepath.Join(root, "github.com/a/one"), filepath.Join(root, "github.com/a/link"))
	os.Symlink(root, filepath.Join(root, "github.com/a/loop"))
	os.Chmod(filepath.Join(root, "github.com/a/locked"), 0)
	t.Cleanup(func() { os.Chmod(filepath.Join(root, "github.com/a/locked"), 0o755) })

	want := []string{"git.example.com/single", "github.com/a/.github", "github.com/a/link", "github.com/a/one",
		"github.com/a/worktree", "gitlab.com/group/sub/deep/repo"}
	if got := rels(findRepos([]string{root, "/does/not/exist"})); !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

var sample = []Repo{
	{"/r", "github.com/me/paper-plane"},
	{"/r", "github.com/me/notes"},
	{"/r", "github.com/me/site"},
	{"/r", "github.com/me/site-admin"},
	{"/r", "github.com/other/notes"},
	{"/r", "gitlab.com/papers/Tools"},
}

func TestMatch(t *testing.T) {
	tests := []struct {
		query string
		best  int
		want  []string
	}{
		{"pap", 1, []string{"github.com/me/paper-plane", "gitlab.com/papers/Tools"}},
		{"plane", 1, []string{"github.com/me/paper-plane"}},
		{"site", 1, []string{"github.com/me/site", "github.com/me/site-admin"}},
		{"si", 2, []string{"github.com/me/site", "github.com/me/site-admin"}},
		{"notes", 2, []string{"github.com/me/notes", "github.com/other/notes"}},
		{"other/notes", 1, []string{"github.com/other/notes"}},
		{"TOOLS", 1, []string{"gitlab.com/papers/Tools"}},
		{"ppn", 1, []string{"github.com/me/paper-plane"}},
		{"git", 0, []string{}},
		{"gitlab.com/", 1, []string{"gitlab.com/papers/Tools"}},
	}
	for _, tt := range tests {
		matches, best := match(sample, tt.query)
		if got := rels(matches); !slices.Equal(got, tt.want) || best != tt.best {
			t.Errorf("%q: got %v (best %d), want %v (best %d)", tt.query, got, best, tt.want, tt.best)
		}
	}
}

func TestCompletions(t *testing.T) {
	tests := map[string][]string{
		"pap":         {"paper-plane"},
		"pla":         {"paper-plane"},
		"site":        {"site", "site-admin"},
		"not":         {"me/notes", "other/notes"},
		"other/":      {"other/notes"},
		"gitlab.com":  {"Tools"},
		"gitlab.com/": {"gitlab.com/papers/Tools"},
		"zzz":         nil,
	}
	for query, want := range tests {
		if got := completions(sample, query); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", query, got, want)
		}
	}
	if got := completions(sample, ""); len(got) != len(sample) {
		t.Errorf("empty query: got %v", got)
	}
}
