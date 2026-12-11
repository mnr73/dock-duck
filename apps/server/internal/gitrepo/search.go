package gitrepo

import (
	"context"
	"strings"
	"unicode/utf8"
)

// SearchResult lists the commits that match a search, newest first in the order of
// the history graph's log (topological), so the client can walk through them.
type SearchResult struct {
	Hashes []string `json:"hashes"`
	// Truncated: more commits match than are listed.
	Truncated bool `json:"truncated"`
}

// maxSearchHits bounds a search answer.
const maxSearchHits = 500

// Search finds commits whose message or author (name or e-mail) contains q, case
// insensitive and literal (never a pattern), plus a commit whose hash starts with q.
// rev and noRemotes narrow it like Log. git ANDs --grep with --author, so the two
// are separate runs, merged.
func (g Git) Search(ctx context.Context, dir, q, rev string, noRemotes bool) (SearchResult, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 200 || !utf8.ValidString(q) || strings.ContainsAny(q, "\x00\n") {
		return SearchResult{}, ErrBadName
	}
	var revs []string
	switch {
	case rev != "":
		if !validRev(rev) {
			return SearchResult{}, ErrBadName
		}
		revs = []string{"--end-of-options", rev}
	case noRemotes:
		revs = []string{"--branches", "--tags", "HEAD"}
	default:
		revs = []string{"--exclude=refs/stash", "--all"}
	}
	matched := map[string]bool{}
	for _, by := range []string{"--grep=" + q, "--author=" + q} {
		args := append([]string{"log", "--no-color", "--format=%H", "-i", "--fixed-strings", by,
			"-n", "5000"}, revs...)
		out, err := g.read(ctx, dir, nil, append(args, "--"))
		if err != nil {
			if isEmptyRepo(err) {
				return SearchResult{Hashes: []string{}}, nil
			}
			return SearchResult{}, err
		}
		for _, h := range strings.Fields(string(out)) {
			matched[h] = true
		}
	}
	if hashRe.MatchString(strings.ToLower(q)) {
		if out, err := g.read(ctx, dir, nil, []string{"rev-parse", "--verify", "--quiet",
			"--end-of-options", strings.ToLower(q) + "^{commit}"}, 1); err == nil {
			if h := strings.TrimSpace(string(out)); h != "" {
				matched[h] = true
			}
		}
	}
	res := SearchResult{Hashes: []string{}}
	if len(matched) == 0 {
		return res, nil
	}
	// the graph's order: walk the same log once and keep the matches
	args := append([]string{"log", "--no-color", "--topo-order", "--format=%H"}, revs...)
	out, err := g.read(ctx, dir, nil, append(args, "--"))
	if err != nil {
		return SearchResult{}, err
	}
	for _, h := range strings.Fields(string(out)) {
		if !matched[h] {
			continue
		}
		if len(res.Hashes) == maxSearchHits {
			res.Truncated = true
			break
		}
		res.Hashes = append(res.Hashes, h)
	}
	return res, nil
}

func isEmptyRepo(err error) bool {
	ge, ok := err.(*Error)
	return ok && strings.Contains(ge.Stderr, "does not have any commits")
}
