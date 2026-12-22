package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config is read from the user's gitconfig. The first root is the one new
// clones go into.
type Config struct {
	Roots         []string
	Protocol      string            // gco.protocol
	HostProtocol  map[string]string // gco.<host>.protocol
	HasSSHCommand bool              // core.sshCommand is set
	HasLowSpeed   bool              // http.lowSpeedLimit or http.lowSpeedTime is set
}

// protocolFor returns "ssh", "https", or "" (use the URL as given).
func (c Config) protocolFor(host string) string {
	if p, ok := c.HostProtocol[host]; ok {
		return p
	}
	return c.Protocol
}

func loadConfig() (Config, error) {
	// Running from / keeps the current repository's own config out of it.
	cmd := exec.Command("git", "config", "--null", "--type=path", "--get-regexp",
		`^(gco|ghq)\.|^core\.sshcommand$|^http\.(.*\.)?lowspeed`)
	cmd.Dir = "/"
	cmd.Env = gitEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil // nothing matched
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading git config: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
	home, _ := os.UserHomeDir()
	return parseConfig(string(out), os.Getenv, home)
}

// parseConfig reads the NUL-separated output of git config --null.
func parseConfig(out string, getenv func(string) string, home string) (Config, error) {
	c := Config{HostProtocol: map[string]string{}}
	var gcoRoots, ghqRoots []string
	for _, entry := range strings.Split(out, "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		switch {
		case key == "":
		case key == "gco.root":
			gcoRoots = append(gcoRoots, value)
		case key == "ghq.root":
			ghqRoots = append(ghqRoots, value)
		case key == "core.sshcommand":
			c.HasSSHCommand = true
		case strings.HasPrefix(key, "http."):
			c.HasLowSpeed = true
		case strings.HasPrefix(key, "gco.") && strings.HasSuffix(key, "protocol"):
			value = strings.ToLower(value)
			if value != "ssh" && value != "https" {
				return c, fmt.Errorf("%s must be ssh or https, not %q", key, value)
			}
			if key == "gco.protocol" {
				c.Protocol = value
			} else if host, ok := strings.CutSuffix(strings.TrimPrefix(key, "gco."), ".protocol"); ok {
				c.HostProtocol[strings.ToLower(host)] = value
			}
		}
	}

	// Like ghq: the last configured root is the primary one, while the
	// environment variables are path lists with the primary first.
	switch {
	case getenv("GCO_ROOT") != "":
		c.Roots = filepath.SplitList(getenv("GCO_ROOT"))
	case len(gcoRoots) > 0:
		c.Roots = reversed(gcoRoots)
	case getenv("GHQ_ROOT") != "":
		c.Roots = filepath.SplitList(getenv("GHQ_ROOT"))
	case len(ghqRoots) > 0:
		c.Roots = reversed(ghqRoots)
	default:
		c.Roots = []string{filepath.Join(home, "src")}
	}
	for i, r := range c.Roots {
		if !filepath.IsAbs(r) {
			return c, fmt.Errorf("root must be an absolute path, not %q", r)
		}
		c.Roots[i] = filepath.Clean(r)
	}
	return c, nil
}

func reversed(in []string) []string {
	out := make([]string, 0, len(in))
	for i := len(in) - 1; i >= 0; i-- {
		out = append(out, in[i])
	}
	return out
}

// gitEnv is the environment without variables that would tie git to a
// particular repository, such as when gco is run from a hook.
func gitEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY", "GIT_COMMON_DIR":
		default:
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}
