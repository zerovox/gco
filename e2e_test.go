package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var binDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gco-test")
	if err != nil {
		panic(err)
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "gco"), ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	binDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// sandbox is an isolated home, root and set of upstream repositories.
type sandbox struct {
	t         *testing.T
	root      string
	upstream  string
	gitconfig string
	env       []string
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &sandbox{t: t, root: home + "/root", upstream: home + "/upstream", gitconfig: home + "/gitconfig"}
	mkdirs(t, home, "root", "upstream/me")
	s.env = []string{
		"HOME=" + home, "PATH=" + binDir + ":" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + s.gitconfig, "TERM=dumb",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	}
	s.config("[gco]\n\troot = " + s.root + "\n[protocol \"file\"]\n\tallow = always\n" +
		"[url \"" + s.upstream + "/\"]\n\tinsteadOf = https://example.test/\n")
	s.sh(s.upstream, "git init -q me/repo && cd me/repo && git commit -q --allow-empty -m one")
	return s
}

func (s *sandbox) config(text string) {
	f, err := os.OpenFile(s.gitconfig, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		s.t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(text)
}

func (s *sandbox) sh(dir, script string) string {
	s.t.Helper()
	stdout, stderr, code := s.exec(dir, "sh", "-c", script)
	if code != 0 {
		s.t.Fatalf("%s: exit %d\n%s", script, code, stderr)
	}
	return stdout
}

func (s *sandbox) exec(dir, name string, args ...string) (stdout, stderr string, code int) {
	s.t.Helper()
	cmd := exec.Command(name, args...)
	if name == "gco" {
		cmd.Path = filepath.Join(binDir, "gco")
		cmd.Err = nil
	}
	cmd.Dir, cmd.Env = dir, s.env
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		s.t.Fatal(err)
	}
	return o.String(), e.String(), cmd.ProcessState.ExitCode()
}

func (s *sandbox) gco(args ...string) (stdout, stderr string, code int) {
	s.t.Helper()
	return s.exec(s.root, "gco", args...)
}

func TestGet(t *testing.T) {
	s := newSandbox(t)
	want := s.root + "/example.test/me/repo"
	for _, message := range []string{"cloning", "already cloned"} {
		stdout, stderr, code := s.gco("get", "https://example.test/me/repo")
		if code != 0 || stdout != want+"\n" || !strings.Contains(stderr, message) {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	}
	if !isRepo(want) {
		t.Error("not cloned")
	}
	if stdout, _, _ := s.gco("list"); stdout != "example.test/me/repo\n" {
		t.Errorf("list: %q", stdout)
	}
}

func TestGetPassesArgsToGit(t *testing.T) {
	s := newSandbox(t)
	s.sh(s.upstream+"/me/repo", "git checkout -q -b other && git commit -q --allow-empty -m two && git checkout -q -")
	if _, stderr, code := s.gco("get", "https://example.test/me/repo", "--", "--branch", "other"); code != 0 {
		t.Fatal(stderr)
	}
	if got := s.sh(s.root+"/example.test/me/repo", "git branch --show-current"); got != "other\n" {
		t.Errorf("on branch %q", got)
	}
}

func TestGetFailureLeavesNothingBehind(t *testing.T) {
	s := newSandbox(t)
	mkdirs(t, s.root, "example.test")
	stdout, _, code := s.gco("get", "https://example.test/nobody/nothing")
	if code != 1 || stdout != "" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
	if _, err := os.Stat(s.root + "/example.test/nobody"); err == nil {
		t.Error("left an empty owner directory")
	}
	if _, err := os.Stat(s.root + "/example.test"); err != nil {
		t.Error("removed a directory that was already there")
	}
}

func TestGetBrokenSubmoduleKeepsClone(t *testing.T) {
	s := newSandbox(t)
	s.sh(s.upstream, "git init -q me/sub && git -C me/sub commit -q --allow-empty -m sub")
	s.sh(s.upstream+"/me/repo", "git submodule --quiet add https://example.test/me/sub sub && git commit -q -m sub && rm -rf ../sub")
	stdout, stderr, code := s.gco("get", "https://example.test/me/repo")
	if code != 1 || stdout != s.root+"/example.test/me/repo\n" || !strings.Contains(stderr, "submodule") {
		t.Errorf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

// loginServer is an HTTPS git host where everything needs a login. SSH to it
// is faked by running the command locally.
func loginServer(s *sandbox) (url string) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	s.t.Cleanup(server.Close)
	server.Config.ErrorLog = nil
	s.config("[http]\n\tsslVerify = false\n")
	ssh := filepath.Join(filepath.Dir(s.root), "fake-ssh")
	os.WriteFile(ssh, []byte("#!/bin/sh\nshift\ncd '"+s.upstream+"' && eval \"$@\"\n"), 0o755)
	s.env = append(s.env, "GIT_SSH="+ssh, "GIT_SSH_VARIANT=simple")
	return server.URL
}

func TestGetFallsBackToSSH(t *testing.T) {
	s := newSandbox(t)
	url := loginServer(s)
	start := time.Now()
	stdout, stderr, code := s.gco("get", url+"/me/repo")
	if code != 0 || stdout != s.root+"/127.0.0.1/me/repo\n" || !strings.Contains(stderr, "trying git@127.0.0.1:me/repo") {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if got := s.sh(strings.TrimSpace(stdout), "git remote get-url origin"); got != "git@127.0.0.1:me/repo\n" {
		t.Errorf("origin is %q", got)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestGetFailsWhenNeitherWorks(t *testing.T) {
	s := newSandbox(t)
	url := loginServer(s)
	stdout, stderr, code := s.gco("get", url+"/me/missing")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "gco.127.0.0.1.protocol") {
		t.Errorf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

func TestGetProtocolSetting(t *testing.T) {
	s := newSandbox(t)
	url := loginServer(s)
	s.config("[gco \"127.0.0.1\"]\n\tprotocol = ssh\n")
	if _, stderr, code := s.gco("get", url+"/me/repo"); code != 0 || strings.Contains(stderr, "no saved HTTPS login") {
		t.Errorf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestShells(t *testing.T) {
	scripts := map[string]string{
		"zsh":  "alias gco='git checkout'\neval \"$(command gco init zsh)\"\n",
		"bash": "shopt -s expand_aliases\nalias gco='git checkout'\neval \"$(command gco init bash)\"\n",
		"fish": "alias gco='git checkout'\ncommand gco init fish | source\n",
	}
	const script = `
gco get https://example.test/me/repo; pwd
cd /; gco get --no-cd https://example.test/me/repo; pwd
gco cd rep; pwd
cd /; gco cd nothing-like-this; echo "status $STATUS"; pwd
gco get --help
gco root
`
	for shell, setup := range scripts {
		t.Run(shell, func(t *testing.T) {
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip(shell + " isn't installed")
			}
			s := newSandbox(t)
			status := "$?"
			if shell == "fish" {
				status = "$status"
			}
			args := map[string][]string{"zsh": {"-f"}, "bash": {"--norc"}, "fish": {"--no-config"}}[shell]
			file := filepath.Join(filepath.Dir(s.root), "script")
			os.WriteFile(file, []byte(setup+strings.ReplaceAll(script, "$STATUS", status)), 0o644)
			stdout, stderr, _ := s.exec("/", shell, append(args, file)...)
			repo := s.root + "/example.test/me/repo"
			want := repo + "\n/\n" + repo + "\nstatus 1\n/\n" + usage + s.root + "\n"
			if stdout != want {
				t.Errorf("got:\n%s\nwant:\n%s\nstderr:\n%s", stdout, want, stderr)
			}
		})
	}
}
