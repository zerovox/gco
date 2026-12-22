// Command gco clones git repositories into a predictable place and gets you
// back to them quickly.
package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
	"strings"
)

var version = "" // set with -ldflags at release

const usage = `gco clones repositories to <root>/<host>/<owner>/<repo> and takes you to them.

Usage:
  gco get <repo> [-- <git clone args>]   clone a repository and cd into it
  gco cd [query]                         cd to a cloned repository
  gco list [query]                       list cloned repositories
  gco root                               print the directory clones go into
  gco init <zsh|bash|fish>               print the shell integration

<repo> is a URL, host/owner/repo, or owner/repo on GitHub.

Options:
  get --ssh, --https   clone over this protocol, whatever the URL says
  get --no-cd          stay in the current directory
  list -p              print full paths
  root --all           print every root
  -h, --help           show this help
  --version            show the version

Settings (git config --global <name> <value>):
  gco.root             where clones go (default: ghq.root, then ~/src)
  gco.protocol         ssh or https; by default the URL is used as given,
                       falling back to ssh if https needs a login
  gco.<host>.protocol  the same for one host, e.g. gco.github.com.protocol
`

//go:embed shell
var shellFiles embed.FS

// exitCode is an error that has already been reported, or needs no message.
type exitCode int

func (e exitCode) Error() string { return "exit " + strconv.Itoa(int(e)) }

func main() {
	err := run(os.Args[1:])
	var code exitCode
	switch {
	case err == nil:
	case errors.As(err, &code):
		os.Exit(int(code))
	case errors.Is(err, errInterrupted):
		os.Exit(130)
	default:
		logf("%v", err)
		os.Exit(1)
	}
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gco: "+format+"\n", args...)
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	name, args := args[0], args[1:]
	if name == "__complete" {
		return runComplete(args)
	}
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" {
			name = "help"
		}
	}
	switch name {
	case "get":
		return runGet(args)
	case "cd":
		return runCd(args)
	case "list", "ls":
		return runList(args)
	case "root":
		return runRoot(args)
	case "init":
		return runInit(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "version", "--version":
		fmt.Println("gco " + currentVersion())
		return nil
	}
	return fmt.Errorf("unknown command %q (see gco --help)", name)
}

func runGet(args []string) error {
	var target, protocol string
	var gitArgs []string
	cd := true
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			gitArgs = args[i+1:]
			i = len(args)
		case a == "--ssh", a == "--https":
			protocol = a[2:]
		case a == "--no-cd":
			cd = false
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown option %s (pass options for git clone after --)", a)
		case target != "":
			return errors.New("get takes one repository")
		default:
			target = a
		}
	}
	if target == "" {
		return errors.New("which repository? Use a URL or owner/repo")
	}
	remote, err := parseRemote(target)
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if protocol == "" {
		protocol = cfg.protocolFor(remote.Host)
	}
	remote = remote.WithProtocol(protocol)

	// Already cloned, possibly into a root other than the primary one.
	for _, root := range cfg.Roots {
		if repo := (Repo{Root: root, Rel: remote.Rel()}); isRepo(repo.Dir()) {
			logf("already cloned")
			printDir(repo.Dir(), cd)
			return nil
		}
	}

	dir := Repo{Root: cfg.Roots[0], Rel: remote.Rel()}.Dir()
	logf("cloning %s", remote.Redacted())
	err = clone(cfg, remote, dir, protocol != "", gitArgs)
	if err == nil || isRepo(dir) && !errors.Is(err, errInterrupted) {
		printDir(dir, cd)
	}
	return err
}

func runCd(args []string) error {
	if len(args) > 1 {
		return errors.New("cd takes one query")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	matches := findRepos(cfg.Roots)
	best := len(matches)
	query := ""
	if len(args) == 1 {
		query = args[0]
		matches, best = match(matches, query)
	}
	switch {
	case len(matches) == 0 && query == "":
		return fmt.Errorf("no repositories in %s", strings.Join(cfg.Roots, ", "))
	case len(matches) == 0:
		return fmt.Errorf("no repository matches %q", query)
	case best == 1:
		printDir(matches[0].Dir(), true)
		return nil
	}
	chosen, err := pick(matches, len(cfg.Roots) > 1)
	if err != nil {
		return err
	}
	printDir(chosen.Dir(), true)
	return nil
}

// printDir reports the resulting directory. The shell integration reads it
// from stdout and changes directory.
func printDir(dir string, cd bool) {
	if os.Getenv("GCO_SHELL") == "" {
		fmt.Println(dir)
		if cd && isTerminal(os.Stdout) {
			logf(`to cd there automatically, add this to your shell's startup file: eval "$(gco init zsh)"`)
		}
		return
	}
	if cd {
		fmt.Println(dir)
	} else {
		fmt.Fprintln(os.Stderr, dir)
	}
}

// pick asks the user to choose with fzf, or lists the choices without it.
func pick(repos []Repo, fullPath bool) (Repo, error) {
	var lines strings.Builder
	for i, r := range repos {
		label := r.Rel
		if fullPath {
			label = r.Dir()
		}
		fmt.Fprintf(&lines, "%d\t%s\n", i, label)
	}
	fzf, err := exec.LookPath("fzf")
	if err != nil || !isTerminal(os.Stderr) {
		logf("several repositories match:")
		for _, r := range repos {
			fmt.Fprintln(os.Stderr, "  "+r.Rel)
		}
		return Repo{}, exitCode(1)
	}
	cmd := exec.Command(fzf, "--height=40%", "--reverse", "--no-multi", "--no-sort",
		"--delimiter=\t", "--with-nth=2..", "--prompt=repo> ")
	cmd.Stdin = strings.NewReader(lines.String())
	cmd.Stderr = os.Stderr
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && (exit.ExitCode() == 130 || exit.ExitCode() == 1) {
			return Repo{}, exitCode(130) // cancelled
		}
		return Repo{}, fmt.Errorf("running fzf: %w", err)
	}
	index, _, _ := strings.Cut(out.String(), "\t")
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= len(repos) {
		return Repo{}, fmt.Errorf("unexpected output from fzf: %q", out.String())
	}
	return repos[i], nil
}

func runList(args []string) error {
	full, query := false, ""
	for _, a := range args {
		switch {
		case a == "-p", a == "--full-path":
			full = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown option %s", a)
		case query != "":
			return errors.New("list takes one query")
		default:
			query = a
		}
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	repos := findRepos(cfg.Roots)
	if query != "" {
		repos, _ = match(repos, query)
	}
	var out strings.Builder
	for _, r := range repos {
		if full {
			out.WriteString(r.Dir() + "\n")
		} else {
			out.WriteString(r.Rel + "\n")
		}
	}
	fmt.Print(out.String())
	if query != "" && len(repos) == 0 {
		return exitCode(1)
	}
	return nil
}

func runRoot(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "--all" {
		return errors.New("usage: gco root [--all]")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	roots := cfg.Roots
	if len(args) == 0 {
		roots = roots[:1]
	}
	fmt.Println(strings.Join(roots, "\n"))
	return nil
}

func runInit(args []string) error {
	if len(args) == 1 {
		if script, err := shellFiles.ReadFile("shell/init." + args[0]); err == nil {
			_, err = os.Stdout.Write(script)
			return err
		}
	}
	return errors.New("usage: gco init <zsh|bash|fish>")
}

func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}
