package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Repo is a repository on disk. Rel is its slash-separated path below Root.
type Repo struct {
	Root string
	Rel  string
}

func (r Repo) Dir() string  { return filepath.Join(r.Root, filepath.FromSlash(r.Rel)) }
func (r Repo) Name() string { return path.Base(r.Rel) }

// Short is Rel without the host: owner/repo.
func (r Repo) Short() string {
	if _, rest, ok := strings.Cut(r.Rel, "/"); ok {
		return rest
	}
	return r.Rel
}

// findRepos lists every repository under the roots, sorted by path within
// each root. Directories that can't be read are skipped silently: a root that
// is a whole volume has several of those.
func findRepos(roots []string) []Repo {
	var all []Repo
	for _, root := range roots {
		s := scanner{root: root, slots: make(chan struct{}, 16)}
		s.wg.Add(1)
		s.scan("", 0)
		s.wg.Wait()
		sort.Slice(s.found, func(i, j int) bool { return s.found[i].Rel < s.found[j].Rel })
		all = append(all, s.found...)
	}
	return all
}

type scanner struct {
	root  string
	slots chan struct{}
	wg    sync.WaitGroup
	mu    sync.Mutex
	found []Repo
}

func (s *scanner) scan(rel string, depth int) {
	defer s.wg.Done()
	dir := filepath.Join(s.root, rel)
	s.slots <- struct{}{}
	// Checking for .git is much cheaper than reading the whole directory.
	if depth > 0 && isRepo(dir) {
		<-s.slots
		s.add(rel)
		return
	}
	entries, _ := os.ReadDir(dir)
	<-s.slots

	var dirs []string
	files := false
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir():
			// Hidden directories in the root are never hosts.
			if name != "node_modules" && (depth > 0 || name[0] != '.') {
				dirs = append(dirs, name)
			}
		case e.Type()&fs.ModeSymlink != 0:
			// A linked repository counts, but links aren't followed any
			// further, so they can't form a loop.
			child := path.Join(rel, name)
			if isRepo(filepath.Join(s.root, child)) {
				s.add(child)
			}
		case name[0] != '.':
			files = true
		}
	}
	// At host/owner/repo depth, a directory with files in it is a project that
	// isn't under git rather than a group of repositories. Don't search it.
	if depth >= 3 && files {
		return
	}
	for _, name := range dirs {
		s.wg.Add(1)
		go s.scan(path.Join(rel, name), depth+1)
	}
}

func (s *scanner) add(rel string) {
	s.mu.Lock()
	s.found = append(s.found, Repo{Root: s.root, Rel: rel})
	s.mu.Unlock()
}

// Ranks for how well a repository matches a query; lower is better.
const (
	rankExact = iota
	rankPrefix
	rankName  // substring of the repository name
	rankPath  // substring of owner/repo
	rankFuzzy // the query's letters in order
	rankNone
)

func rank(query string, r Repo) int {
	q := strings.ToLower(query)
	rel, name, short := strings.ToLower(r.Rel), strings.ToLower(r.Name()), strings.ToLower(r.Short())
	// Only consider the host if the query could be naming one. Otherwise
	// "git" would match everything on github.com.
	hay := short
	if strings.ContainsAny(q, "/.") {
		hay = rel
	}
	switch {
	case rel == q || strings.HasSuffix(rel, "/"+q):
		return rankExact
	case strings.HasPrefix(name, q):
		return rankPrefix
	case strings.Contains(name, q):
		return rankName
	case strings.Contains(hay, q):
		return rankPath
	case subsequence(q, short):
		return rankFuzzy
	}
	return rankNone
}

func subsequence(q, s string) bool {
	for _, c := range q {
		i := strings.IndexRune(s, c)
		if i < 0 {
			return false
		}
		s = s[i+len(string(c)):]
	}
	return true
}

// match returns the repositories matching query, best first, and how many of
// them share the best rank. Fuzzy matches are only included if there is
// nothing better.
func match(repos []Repo, query string) (matches []Repo, best int) {
	var ranks [rankNone][]Repo
	for _, r := range repos {
		if k := rank(query, r); k < rankNone {
			ranks[k] = append(ranks[k], r)
		}
	}
	for k, group := range ranks {
		if k == rankFuzzy && len(matches) > 0 {
			break
		}
		if best == 0 {
			best = len(group)
		}
		matches = append(matches, group...)
	}
	return matches, best
}
