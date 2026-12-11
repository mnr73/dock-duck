package gitrepo

import (
	"context"
	"strings"
)

// Base modes: what the "behind · ahead" counts compare the current branch with.
const (
	BaseDefault  = "default"  // the repository's default branch (origin/HEAD, else main, else master)
	BaseDevelop  = "develop"  // develop if it exists, else the default branch
	BaseUpstream = "upstream" // the branch's own upstream
)

// refs are the branch names of a repository, read with one for-each-ref.
type refs struct {
	local  map[string]bool // main, feature/x
	remote map[string]bool // origin/main
	// originHead is the remote's default branch (`origin/main`), "" if unknown.
	originHead string
}

func (g Git) refs(ctx context.Context, dir string) (refs, error) {
	out, err := g.read(ctx, dir, nil, []string{"for-each-ref", "--format=%(refname)%00%(symref)", "refs/heads", "refs/remotes"})
	if err != nil {
		return refs{}, err
	}
	r := refs{local: map[string]bool{}, remote: map[string]bool{}}
	for _, line := range strings.Split(string(out), "\n") {
		name, sym, _ := strings.Cut(line, "\x00")
		switch {
		case strings.HasPrefix(name, "refs/heads/"):
			r.local[strings.TrimPrefix(name, "refs/heads/")] = true
		case strings.HasPrefix(name, "refs/remotes/"):
			short := strings.TrimPrefix(name, "refs/remotes/")
			if strings.HasSuffix(short, "/HEAD") {
				if short == "origin/HEAD" && sym != "" {
					r.originHead = strings.TrimPrefix(sym, "refs/remotes/")
				}
				continue
			}
			r.remote[short] = true
		}
	}
	return r, nil
}

// fullRef turns a name from the list into an unambiguous ref ("" if it does not exist).
func (r refs) fullRef(name string) string {
	switch {
	case r.local[name]:
		return "refs/heads/" + name
	case r.remote[name]:
		return "refs/remotes/" + name
	}
	return ""
}

// defaultBranch is the repository's main line: the local branch of origin/HEAD if
// there is one, else origin/HEAD itself, else main or master.
func (r refs) defaultBranch() string {
	if r.originHead != "" {
		if _, local, ok := strings.Cut(r.originHead, "/"); ok && r.local[local] {
			return local
		}
		return r.originHead
	}
	for _, n := range []string{"main", "master", "trunk"} {
		if r.local[n] {
			return n
		}
	}
	for _, n := range []string{"origin/main", "origin/master"} {
		if r.remote[n] {
			return n
		}
	}
	return ""
}

// pickBase chooses the base branch: the repository's own choice (override) if it
// still exists, else by mode. "" = nothing to compare with.
func (r refs) pickBase(mode, override, upstream string) string {
	if override != "" && r.fullRef(override) != "" {
		return override
	}
	switch mode {
	case BaseUpstream:
		if upstream != "" && r.fullRef(upstream) != "" {
			return upstream
		}
	case BaseDevelop:
		for _, n := range []string{"develop", "origin/develop", "dev", "origin/dev"} {
			if r.fullRef(n) != "" {
				return n
			}
		}
	}
	return r.defaultBranch()
}

// resolveBase is the base of one repository: its name as shown and its full ref
// (a short name can also be a tag). want is "mode" or "mode\x00override".
func (g Git) resolveBase(ctx context.Context, dir, want string, st status) (name, ref string) {
	mode, override, _ := strings.Cut(want, "\x00")
	r, err := g.refs(ctx, dir)
	if err != nil {
		return "", ""
	}
	name = r.pickBase(mode, override, st.Upstream)
	return name, r.fullRef(name)
}
