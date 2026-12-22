package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// Remote is a parsed repository address.
type Remote struct {
	URL    string // what to hand to git
	Scheme string // "https", "http", "ssh" or "git"
	Host   string // lower case, without port
	Path   string // repository path on the host, as given (may end in .git)
}

// Rel is where the repository lives under the root: host/owner/repo.
func (r Remote) Rel() string {
	return filepath.Join(r.Host, filepath.FromSlash(strings.TrimSuffix(r.Path, ".git")))
}

// WithProtocol returns the same repository addressed over ssh or https.
func (r Remote) WithProtocol(protocol string) Remote {
	if protocol == "" || protocol == r.Scheme {
		return r
	}
	r.Scheme = protocol
	if protocol == "ssh" {
		r.URL = "git@" + r.Host + ":" + r.Path
	} else {
		r.URL = "https://" + r.Host + "/" + r.Path
	}
	return r
}

// Redacted is the URL with any password removed, for display.
func (r Remote) Redacted() string {
	if u, err := url.Parse(r.URL); err == nil && u.User != nil {
		return u.Redacted()
	}
	return r.URL
}

var (
	scpLike  = regexp.MustCompile(`^(?:[\w.-]+@)?([\w.-]+):([^/:].*)$`)
	hostName = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_.-]*[a-z0-9_])?$`)
)

// parseRemote accepts full URLs (including ones copied from a page inside the
// repository), scp-style addresses, host/owner/repo, and owner/repo on GitHub.
func parseRemote(arg string) (Remote, error) {
	arg = strings.TrimSpace(arg)
	var r Remote
	switch {
	case strings.Contains(arg, "://"):
		u, err := url.Parse(arg)
		if err != nil {
			return r, fmt.Errorf("can't parse %q as a URL", arg)
		}
		switch u.Scheme {
		case "https", "http", "ssh", "git":
		default:
			return r, fmt.Errorf("unsupported URL scheme %q", u.Scheme)
		}
		path, err := repoPath(strings.ToLower(u.Hostname()), u.Path)
		if err != nil {
			return r, fmt.Errorf("%q: %w", arg, err)
		}
		u.Path, u.RawPath, u.RawQuery, u.Fragment = "/"+path, "", "", ""
		r = Remote{URL: u.String(), Scheme: u.Scheme, Host: strings.ToLower(u.Hostname()), Path: path}
	case scpLike.MatchString(arg):
		m := scpLike.FindStringSubmatch(arg)
		path, err := repoPath(strings.ToLower(m[1]), m[2])
		if err != nil {
			return r, fmt.Errorf("%q: %w", arg, err)
		}
		r = Remote{URL: arg, Scheme: "ssh", Host: strings.ToLower(m[1]), Path: path}
	default:
		first, rest, ok := strings.Cut(arg, "/")
		if !ok || first == "" || first[0] == '.' {
			return r, fmt.Errorf("%q isn't a repository; use a URL or owner/repo", arg)
		}
		// GitHub owners can't contain dots, so a dot means a host name.
		if !strings.Contains(first, ".") {
			first, rest = "github.com", arg
		}
		return parseRemote("https://" + first + "/" + rest)
	}
	if !hostName.MatchString(r.Host) {
		return r, fmt.Errorf("%q has an invalid host name", arg)
	}
	return r, nil
}

// repoPath reduces the path of a URL to the part that names the repository.
func repoPath(host, path string) (string, error) {
	path = strings.Trim(path, "/")
	switch {
	case host == "github.com", strings.HasPrefix(host, "github."), host == "bitbucket.org", host == "codeberg.org":
		// Always owner/repo; anything after that is a page in the web UI.
		parts := strings.SplitN(path, "/", 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("expected owner/repo on %s", host)
		}
		path = parts[0] + "/" + parts[1]
	default:
		// GitLab puts its pages under /-/.
		path, _, _ = strings.Cut(path, "/-/")
	}
	for _, segment := range strings.Split(strings.TrimSuffix(path, ".git"), "/") {
		if segment == "" || segment == "." || segment == ".." || strings.EqualFold(segment, ".git") ||
			strings.ContainsAny(segment, "\x00\n\r\\") {
			return "", fmt.Errorf("invalid repository path %q", path)
		}
	}
	return path, nil
}
