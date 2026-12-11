package gitrepo

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"dockduck/internal/config"
)

// skipDirs are never walked into: dependency and build folders hold thousands of
// directories and no repository of the user's.
var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, "target": true, "dist": true, "build": true,
	"__pycache__": true, "venv": true, "Pods": true,
}

// Found is a repository found below a root.
type Found struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Dir  string `json:"dir"`
	Root string `json:"root"`
}

// Discover walks the roots up to depth levels below each and returns every folder
// that has a `.git` (a directory, or a file as in worktrees and submodules). It keeps
// walking below a repository: a folder of projects may itself be a repository. IDs
// are the same as the Packages tab uses for the same folder.
func Discover(ctx context.Context, roots []config.Root, depth int) ([]Found, error) {
	var out []Found
	seen := map[string]bool{}
	for _, r := range roots {
		root := filepath.Clean(r.Path)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if err != nil {
				if path == root {
					return err
				}
				return fs.SkipDir
			}
			if !d.IsDir() {
				return nil
			}
			if path != root {
				name := d.Name()
				if strings.HasPrefix(name, ".") || skipDirs[name] {
					return fs.SkipDir
				}
				rel, _ := filepath.Rel(root, path)
				if strings.Count(rel, string(filepath.Separator))+1 > depth {
					return fs.SkipDir
				}
			}
			if seen[path] {
				return nil
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
				seen[path] = true
				out = append(out, Found{ID: config.RootID(path), Name: filepath.Base(path), Dir: path, Root: root})
			}
			return nil
		})
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// owned reports whether the current user owns the repository folder. Git refuses a
// repository owned by someone else ("dubious ownership") unless safe.directory says
// otherwise; DockDuck never adds that setting, so it does not try either.
func owned(dir string) bool {
	st, err := os.Stat(dir)
	if err != nil {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return true // not a unix stat: let git decide
	}
	return int(sys.Uid) == os.Geteuid()
}

// gitDir is the repository's git directory: `<dir>/.git`, or what a `.git` file
// points at (`gitdir: …`, worktrees and submodules). "" when it cannot be read.
func gitDir(dir string) string {
	p := filepath.Join(dir, ".git")
	st, err := os.Lstat(p)
	if err != nil {
		return ""
	}
	if st.IsDir() {
		return p
	}
	if !st.Mode().IsRegular() || st.Size() > 4096 {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	g := strings.TrimSpace(rest)
	if !filepath.IsAbs(g) {
		g = filepath.Join(dir, g)
	}
	return filepath.Clean(g)
}

// Progress is an operation that git stopped in the middle of.
type Progress struct {
	// Kind is rebase, merge, cherry-pick, revert or bisect.
	Kind string `json:"kind"`
	// Step and Total are set for a rebase ("3 of 7").
	Step  int `json:"step,omitempty"`
	Total int `json:"total,omitempty"`
	// Branch is the branch being rebased; Onto the commit it is rebased onto.
	Branch string `json:"branch,omitempty"`
	Onto   string `json:"onto,omitempty"`
}

// progress reads git's own state files; it starts no git.
func progress(gd string) *Progress {
	if gd == "" {
		return nil
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(gd, rel))
		if err != nil || len(b) > 4096 {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(gd, rel))
		return err == nil
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	short := func(s string) string {
		if len(s) > 7 {
			return s[:7]
		}
		return s
	}
	switch {
	case exists("rebase-merge"):
		return &Progress{
			Kind: "rebase", Step: num(read("rebase-merge/msgnum")), Total: num(read("rebase-merge/end")),
			Branch: strings.TrimPrefix(read("rebase-merge/head-name"), "refs/heads/"), Onto: short(read("rebase-merge/onto")),
		}
	case exists("rebase-apply/rebasing"):
		return &Progress{
			Kind: "rebase", Step: num(read("rebase-apply/next")), Total: num(read("rebase-apply/last")),
			Branch: strings.TrimPrefix(read("rebase-apply/head-name"), "refs/heads/"), Onto: short(read("rebase-apply/onto")),
		}
	case exists("rebase-apply"):
		return &Progress{Kind: "am"}
	case exists("MERGE_HEAD"):
		return &Progress{Kind: "merge"}
	case exists("CHERRY_PICK_HEAD"):
		return &Progress{Kind: "cherry-pick"}
	case exists("REVERT_HEAD"):
		return &Progress{Kind: "revert"}
	case exists("BISECT_LOG"):
		return &Progress{Kind: "bisect"}
	}
	return nil
}

// fetchedAt is when the repository last fetched (the time of FETCH_HEAD), zero if never.
func fetchedAt(gd string) time.Time {
	if gd == "" {
		return time.Time{}
	}
	// a linked worktree keeps FETCH_HEAD in the common dir
	for _, p := range []string{filepath.Join(gd, "FETCH_HEAD"), filepath.Join(commonDir(gd), "FETCH_HEAD")} {
		if st, err := os.Stat(p); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

// commonDir is the shared git dir of a linked worktree (its `commondir` file), else gd.
func commonDir(gd string) string {
	b, err := os.ReadFile(filepath.Join(gd, "commondir"))
	if err != nil || len(b) > 4096 {
		return gd
	}
	c := strings.TrimSpace(string(b))
	if !filepath.IsAbs(c) {
		c = filepath.Join(gd, c)
	}
	return filepath.Clean(c)
}
