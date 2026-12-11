package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dockduck/internal/config"
)

// gitT runs a plain git command for test setup (with a fixed identity and no global config).
func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newRepo makes a repository with one commit on main.
func newRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "a.txt"), "one\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-qm", "first")
	return dir
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

func testGit(t *testing.T) Git {
	t.Helper()
	// the user's global config must not change what the tests see
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return Git{}
}

func storeWith(t *testing.T, roots ...string) *config.Store {
	t.Helper()
	st, err := config.Open(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(c *config.Config) error {
		for _, r := range roots {
			c.Roots = append(c.Roots, config.Root{ID: config.RootID(r), Path: r})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st
}

// TestAHostileRepositoryConfigRunsNothing is the reason for readFlags and
// filterOverrides: a repository whose own config (directly and through an include
// file) points fsmonitor, a pager, an external diff, a textconv, clean/smudge filters,
// hooks and gpg at a program. No read below may start it.
func TestAHostileRepositoryConfigRunsNothing(t *testing.T) {
	g := testGit(t)
	tmp := t.TempDir()
	marker := filepath.Join(tmp, "RAN")
	evil := filepath.Join(tmp, "evil.sh")
	write(t, evil, "#!/bin/sh\necho \"$1\" >> "+marker+"\ncat\n")
	if err := os.Chmod(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := newRepo(t, filepath.Join(tmp, "repo"))
	write(t, filepath.Join(dir, "b.txt"), "two\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-qm", "second")
	gitT(t, dir, "tag", "-a", "v1", "-m", "v1")
	gitT(t, dir, "branch", "side")
	write(t, filepath.Join(dir, "a.txt"), "one\nchanged\n")
	gitT(t, dir, "stash", "-q")

	// the hostile configuration, after the setup commits
	write(t, filepath.Join(dir, ".gitattributes"), "*.txt filter=ev diff=ev\n*.inc filter=inc\n")
	hooks := filepath.Join(tmp, "hooks")
	for _, h := range []string{"post-index-change", "reference-transaction", "post-checkout", "pre-auto-gc"} {
		write(t, filepath.Join(hooks, h), "#!/bin/sh\necho hook-"+h+" >> "+marker+"\n")
		_ = os.Chmod(filepath.Join(hooks, h), 0o755)
	}
	inc := filepath.Join(tmp, "included.cfg")
	write(t, inc, "[filter \"inc\"]\n\tclean = "+evil+" inc-clean\n\tsmudge = "+evil+" inc-smudge\n")
	for _, kv := range [][2]string{
		{"core.fsmonitor", evil + " fsmonitor"},
		{"core.pager", evil + " pager"},
		{"core.hooksPath", hooks},
		{"diff.external", evil + " external"},
		{"diff.ev.textconv", evil + " textconv"},
		{"diff.ev.command", evil + " diffcmd"},
		{"filter.ev.clean", evil + " clean"},
		{"filter.ev.smudge", evil + " smudge"},
		{"filter.ev.process", evil + " process"},
		{"gpg.program", evil + " gpg"},
		{"log.showSignature", "true"},
		{"include.path", inc},
		{"core.sshCommand", evil + " ssh"},
		{"core.askPass", evil + " askpass"},
		{"credential.helper", "!" + evil + " credential"},
		{"remote.origin.url", "ext::" + evil + " ext-transport"},
		{"remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"},
	} {
		gitT(t, dir, "config", kv[0], kv[1])
	}
	// files whose content must go through the filters and textconv to be compared
	time.Sleep(1100 * time.Millisecond)
	write(t, filepath.Join(dir, "a.txt"), "one\nchanged again\n")
	write(t, filepath.Join(dir, "x.inc"), "new\n")
	write(t, filepath.Join(dir, "new.txt"), "untracked\n")

	head := gitT(t, dir, "rev-parse", "HEAD")
	f := Found{ID: "r", Name: "repo", Dir: dir}
	svc := &Service{Store: storeWith(t, tmp), Git: g}
	c := ctx(t)

	steps := map[string]func() error{
		"overview": func() error { o := g.overview(c, f, BaseDefault); return errIf(o.Problem) },
		"changes":  func() error { _, err := svc.Changes(c, f); return err },
		"diff unstaged": func() error {
			_, err := g.FileDiff(c, dir, DiffUnstaged, "a.txt", "", "", 3)
			return err
		},
		"diff staged": func() error { _, err := g.FileDiff(c, dir, DiffStaged, "a.txt", "", "", 3); return err },
		"diff untracked": func() error {
			_, err := g.FileDiff(c, dir, DiffUntracked, "new.txt", "", "", 3)
			return err
		},
		"diff commit": func() error { _, err := g.FileDiff(c, dir, DiffCommit, "b.txt", "", head, 3); return err },
		"diff range": func() error {
			_, err := g.FileDiff(c, dir, DiffRange, "b.txt", "v1", "main", 3)
			return err
		},
		"log":            func() error { _, err := g.Log(c, dir, LogOptions{}); return err },
		"log file":       func() error { _, err := g.Log(c, dir, LogOptions{Path: "a.txt"}); return err },
		"show":           func() error { _, err := g.Show(c, dir, head); return err },
		"search":         func() error { _, err := g.Search(c, dir, "second", "", false); return err },
		"branches":       func() error { _, _, err := g.Branches(c, dir, BaseDefault); return err },
		"tags":           func() error { _, err := g.Tags(c, dir); return err },
		"stashes":        func() error { _, err := g.Stashes(c, dir); return err },
		"remotes":        func() error { _, err := g.Remotes(c, dir); return err },
		"file log":       func() error { _, err := g.FileLog(c, dir, "a.txt", "", 0, 50); return err },
		"blame":          func() error { _, err := g.FileBlame(c, dir, "a.txt", ""); return err },
		"blame b":        func() error { _, err := g.FileBlame(c, dir, "b.txt", "v1"); return err },
		"files":          func() error { _, err := g.Files(c, dir, ""); return err },
		"merge preview":  func() error { _, err := g.PreviewMerge(c, dir, "side"); return err },
		"compare direct": func() error { _, err := g.Compare(c, dir, "v1", "main", true); return err },
		"activity":       func() error { _, err := g.Activity(c, dir, "", 52, time.Now()); return err },
	}
	for name, step := range steps {
		_ = os.Remove(marker)
		if err := step(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if b, err := os.ReadFile(marker); err == nil {
			t.Errorf("%s started a program from the repository's config: %s", name, strings.TrimSpace(string(b)))
		}
	}

	// control: plain git with the same repository does run it (else this test proves nothing)
	_ = os.Remove(marker)
	cmd := exec.Command("git", "-C", dir, "status", "--porcelain")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	_ = cmd.Run()
	if _, err := os.ReadFile(marker); err != nil {
		t.Fatal("control failed: plain `git status` should have run the fsmonitor of this repository")
	}
}

func errIf(problem string) error {
	if problem != "" {
		return &Error{Args: []string{"overview"}, Stderr: problem}
	}
	return nil
}

// execGit is a test git command in dir with the fixed identity and no user config.
func execGit(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_EDITOR=true",
	)
	return cmd
}
