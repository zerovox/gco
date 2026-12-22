package main

import (
	"fmt"
	"strings"
)

// runComplete prints completions for a repository query, one per line. It is
// called by the shell integration on every Tab, and stays quiet on errors.
func runComplete(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return exitCode(1)
	}
	query := ""
	if len(args) > 0 {
		query = args[0]
	}
	var out strings.Builder
	for _, label := range completions(findRepos(cfg.Roots), query) {
		out.WriteString(label + "\n")
	}
	fmt.Print(out.String())
	return nil
}

// completions returns what to insert for the best matches of query: the bare
// repository name where that is unambiguous, otherwise as much of the path as
// it takes. A query with a slash is completed as a path.
func completions(repos []Repo, query string) []string {
	names, shorts := map[string]int{}, map[string]int{}
	for _, r := range repos {
		names[strings.ToLower(r.Name())]++
		shorts[strings.ToLower(r.Short())]++
	}
	var labels []string
	bestRank := rankNone
	for _, r := range repos {
		k := rank(query, r)
		if k == rankExact {
			k = rankPrefix // offer site-admin as well as site
		}
		if k > bestRank || k == rankNone {
			continue
		}
		if k < bestRank {
			bestRank, labels = k, nil
		}
		label := r.Name()
		switch {
		case strings.Contains(query, "/") && hasPrefixFold(r.Rel, query):
			label = r.Rel
		case strings.Contains(query, "/") || names[strings.ToLower(label)] > 1:
			label = r.Short()
			if shorts[strings.ToLower(label)] > 1 {
				label = r.Rel
			}
		}
		labels = append(labels, label)
	}
	return labels
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}
