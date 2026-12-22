package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

var errInterrupted = errors.New("interrupted")

// clone fetches the repository into dir. If the URL wasn't forced to a
// protocol and HTTPS needs a login that isn't stored, it retries over SSH
// instead of waiting on a prompt.
func clone(cfg Config, r Remote, dir string, forced bool, gitArgs []string) error {
	undo := missingParents(dir)
	err := tryClone(cfg, r, dir, forced, gitArgs)
	if errors.Is(err, errNeedsLogin) {
		ssh := r.WithProtocol("ssh")
		logf("no saved HTTPS login for %s, trying %s", r.Host, ssh.URL)
		if err = tryClone(cfg, ssh, dir, true, gitArgs); err != nil && !errors.Is(err, errInterrupted) && !isRepo(dir) {
			err = fmt.Errorf("couldn't clone over HTTPS or SSH\n"+
				"  to log in over HTTPS:   gco get --https %s\n"+
				"  to always use one way:  git config --global gco.%s.protocol https (or ssh)", r.Redacted(), r.Host)
		}
	}
	if err != nil {
		for _, d := range undo {
			os.Remove(d) // only succeeds if empty
		}
	}
	return err
}

var errNeedsLogin = errors.New("login needed")

func tryClone(cfg Config, r Remote, dir string, interactive bool, gitArgs []string) error {
	args := append([]string{"clone", "--recursive"}, gitArgs...)
	var env []string

	// Give up on dead connections rather than hanging, unless the user has
	// their own settings for this.
	if !cfg.HasSSHCommand && os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		env = append(env, "GIT_SSH_COMMAND=ssh -o ConnectTimeout=10 -o ServerAliveInterval=15 -o ServerAliveCountMax=4")
	}
	if !cfg.HasLowSpeed && os.Getenv("GIT_HTTP_LOW_SPEED_LIMIT") == "" && os.Getenv("GIT_HTTP_LOW_SPEED_TIME") == "" {
		env = append(env, "GIT_HTTP_LOW_SPEED_LIMIT=1", "GIT_HTTP_LOW_SPEED_TIME=60")
	}

	watchLogin := !interactive && r.Scheme == "https"
	var tail tailBuffer
	stderr := io.Writer(os.Stderr)
	if watchLogin {
		// LC_ALL=C so that the messages can be recognised.
		env = append(env, "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C")
		stderr = io.MultiWriter(os.Stderr, &tail)
		if isTerminal(os.Stderr) {
			args = append(args, "--progress")
		}
	}

	cmd := exec.Command("git", append(args, "--", r.URL, dir)...)
	cmd.Env = gitEnv(env...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stderr // our stdout is only for the resulting path
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second // don't wait on daemons that keep stderr open

	// Ctrl-C reaches git as well; wait for it to clean up after itself.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case len(interrupt) > 0:
		return errInterrupted
	case !errors.As(err, &exit):
		return fmt.Errorf("running git: %w", err)
	case isRepo(dir):
		return errors.New("cloned, but git reported an error afterwards (see above)\n" +
			"  if it was a submodule:  git submodule update --init --recursive")
	case watchLogin && tail.needsLogin():
		return errNeedsLogin
	}
	return errors.New("git clone failed")
}

// tailBuffer keeps the last few KB written to it.
type tailBuffer struct{ data []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	if extra := len(t.data) - 8192; extra > 0 {
		t.data = append(t.data[:0], t.data[extra:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) needsLogin() bool {
	for _, s := range []string{"could not read Username", "could not read Password", "Authentication failed"} {
		if strings.Contains(string(t.data), s) {
			return true
		}
	}
	return false
}

// missingParents lists the parents of dir that don't exist yet, deepest first.
func missingParents(dir string) []string {
	var missing []string
	for d := filepath.Dir(dir); d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		}
		missing = append(missing, d)
	}
	return missing
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
