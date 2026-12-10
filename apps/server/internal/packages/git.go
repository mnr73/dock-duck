package packages

import (
	"os"
	"path/filepath"
	"strings"
)

// gitBranch reads the branch from `.git/HEAD` without starting git: running git in an
// untrusted directory can run that repository's configuration. A detached HEAD shows
// the short commit. "" when it cannot be read. `.git` may be a file (worktrees and
// submodules): its `gitdir:` line is followed once.
func gitBranch(repoDir string) string {
	gitDir := filepath.Join(repoDir, ".git")
	st, err := os.Lstat(gitDir)
	if err != nil {
		return ""
	}
	if st.Mode().IsRegular() {
		b, err := readSmall(gitDir)
		if err != nil {
			return ""
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
		if !ok {
			return ""
		}
		gitDir = strings.TrimSpace(rest)
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(repoDir, gitDir)
		}
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil || len(head) > 4096 {
		return ""
	}
	s := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(s, "ref:"); ok {
		ref = strings.TrimSpace(ref)
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	if len(s) >= 7 {
		return s[:7]
	}
	return ""
}
