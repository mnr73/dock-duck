package packages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBin makes an executable file named name in a new directory and returns the directory.
func fakeBin(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func serviceWithPath(t *testing.T, root, path string) *Service {
	t.Helper()
	s, _ := newService(t, root, &recorder{})
	up := &UserPath{Base: path, Run: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no shell") }, Shell: "/bin/sh"}
	s.Path = up
	return s
}

func repoID(t *testing.T, s *Service, name string) (Repo, Package) {
	t.Helper()
	res, err := s.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Repos {
		if r.Name == name {
			return r, r.Packages[0]
		}
	}
	t.Fatalf("no repo %s", name)
	return Repo{}, Package{}
}

func TestResolveBuildsTheCommandFromDetectionNotFromTheClient(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", `{"scripts":{"dev":"vite","evil":"x"}}`)
	write(t, root, "app/pnpm-lock.yaml", "")
	bin := fakeBin(t, "pnpm")
	s := serviceWithPath(t, root, bin)
	r, p := repoID(t, s, "app")

	cmd, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Argv[0] != filepath.Join(bin, "pnpm") || strings.Join(cmd.Argv[1:], " ") != "run dev" {
		t.Errorf("argv %v", cmd.Argv)
	}
	if cmd.Dir != p.Dir || cmd.Display != "pnpm run dev" || cmd.RepoName != "app" || cmd.Script != "dev" {
		t.Errorf("%+v", cmd)
	}
	if !strings.Contains(strings.Join(cmd.Env, "\n"), "PATH="+bin) {
		t.Error("the script runs with the resolved PATH")
	}

	// the install command comes from the same detection
	inst, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Install: true})
	if err != nil || strings.Join(inst.Argv[1:], " ") != "install" || inst.Script != "install" {
		t.Errorf("%v %+v", err, inst)
	}
}

func TestResolveRefusesAnythingThatWasNotDetected(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", `{"scripts":{"dev":"vite","bad name":"x","--prefix=/etc":"y"}}`)
	write(t, root, "py/pyproject.toml", "[project]\nname='x'\n[project.scripts]\ncli='x:m'\n")
	bin := fakeBin(t, "npm", "python3")
	s := serviceWithPath(t, root, bin)
	r, p := repoID(t, s, "app")
	py, pyp := repoID(t, s, "py")
	ctx := context.Background()

	for name, ref := range map[string]Ref{
		"unknown script":             {Repo: r.ID, Package: p.ID, Tool: "npm", Script: "nope"},
		"shell metacharacters":       {Repo: r.ID, Package: p.ID, Tool: "npm", Script: "dev; rm -rf ~"},
		"an option as a script":      {Repo: r.ID, Package: p.ID, Tool: "npm", Script: "--prefix=/etc"},
		"a script with a space":      {Repo: r.ID, Package: p.ID, Tool: "npm", Script: "bad name"},
		"a tool the package lacks":   {Repo: r.ID, Package: p.ID, Tool: "cargo", Script: "run"},
		"unknown repo":               {Repo: "zzz", Package: p.ID, Tool: "npm", Script: "dev"},
		"unknown package":            {Repo: r.ID, Package: "zzz", Tool: "npm", Script: "dev"},
		"a package of another repo":  {Repo: r.ID, Package: pyp.ID, Tool: "npm", Script: "dev"},
		"empty":                      {},
		"path traversal in a script": {Repo: r.ID, Package: p.ID, Tool: "npm", Script: "../../etc/passwd"},
	} {
		if _, err := s.Resolve(ctx, ref); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	// the unusual names are listed but flagged not runnable
	if _, err := s.Resolve(ctx, Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "bad name"}); !errors.Is(err, ErrNotRunnable) {
		t.Errorf("a listed script with an unusual name: %v", err)
	}
	// a pip console script needs an environment
	if _, err := s.Resolve(ctx, Ref{Repo: py.ID, Package: pyp.ID, Tool: "python", Script: "cli"}); !errors.Is(err, ErrNotRunnable) {
		t.Errorf("pip entry point: %v", err)
	}
}

func TestResolveReadsTheFilesAgainSoAStaleScanCannotRunARemovedScript(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", `{"scripts":{"dev":"vite","old":"x"}}`)
	bin := fakeBin(t, "npm")
	s := serviceWithPath(t, root, bin)
	r, p := repoID(t, s, "app")
	// the author removes a script and edits another after the scan
	write(t, root, "app/package.json", `{"scripts":{"dev":"vite --port 1"}}`)
	if _, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "old"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a removed script must not run: %v", err)
	}
	if _, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "dev"}); err != nil {
		t.Errorf("a script that still exists runs: %v", err)
	}
	// the folder disappearing
	if err := os.RemoveAll(filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "dev"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted folder: %v", err)
	}
}

func TestAMissingProgramNamesItself(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", `{"scripts":{"dev":"x"}}`)
	write(t, root, "app/yarn.lock", "")
	s := serviceWithPath(t, root, fakeBin(t, "npm")) // yarn is not there
	r, p := repoID(t, s, "app")
	_, err := s.Resolve(context.Background(), Ref{Repo: r.ID, Package: p.ID, Tool: "npm", Script: "dev"})
	var ni *NotInstalledError
	if !errors.As(err, &ni) || ni.Bin != "yarn" {
		t.Fatalf("%v", err)
	}
}

func TestOnlyAbsoluteExecutablesInThePathAreUsed(t *testing.T) {
	bin := fakeBin(t, "tool")
	if got := LookIn(bin, "tool"); got != filepath.Join(bin, "tool") {
		t.Errorf("%q", got)
	}
	if LookIn(".:relative/dir:"+bin, "missing") != "" {
		t.Error("nothing found")
	}
	// a relative PATH entry must never make a repository's own file win
	repo := t.TempDir()
	write(t, repo, "pnpm", "#!/bin/sh\n")
	_ = os.Chmod(filepath.Join(repo, "pnpm"), 0o755)
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	_ = os.Chdir(repo)
	if LookIn(".", "pnpm") != "" || LookIn("", "pnpm") != "" {
		t.Error("the current directory is not on the PATH")
	}
	for _, bad := range []string{"", "a/b", "../x", "/bin/sh"} {
		if LookIn(bin, bad) != "" {
			t.Errorf("%q is not a plain program name", bad)
		}
	}
	// not executable = not found
	dir := t.TempDir()
	write(t, dir, "plain", "data")
	if LookIn(dir, "plain") != "" {
		t.Error("a file without the execute bit")
	}
}

func TestScriptEnvDropsTheServiceManagersVariablesAndSetsThePath(t *testing.T) {
	env := ScriptEnv([]string{
		"HOME=/home/u", "PATH=/old", "INVOCATION_ID=abc", "JOURNAL_STREAM=8:1", "NOTIFY_SOCKET=/run/x",
		"DOCKDUCK_RUN=old", "TERM=dumb", "NO_COLOR=1", "LANG=fa_IR.UTF-8", "LISTEN_FDS=1",
	}, "/new:/bin")
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, k := range []string{"INVOCATION_ID", "JOURNAL_STREAM", "NOTIFY_SOCKET", "DOCKDUCK_RUN", "LISTEN_FDS", "NO_COLOR"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s must not reach a script", k)
		}
	}
	if got["PATH"] != "/new:/bin" || got["TERM"] != "xterm-256color" || got["COLORTERM"] != "truecolor" {
		t.Errorf("%v", got)
	}
	if got["HOME"] != "/home/u" || got["LANG"] != "fa_IR.UTF-8" {
		t.Errorf("the rest is kept: %v", got)
	}
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("exactly one PATH: %d", n)
	}
}

/* --------------------------------- UserPath -------------------------------- */

func shellOut(out string, err error) Exec {
	return func(context.Context, string, ...string) ([]byte, error) { return []byte(out), err }
}

func TestUserPathReadsTheShellsPathBetweenMarkers(t *testing.T) {
	banner := "Welcome!\n[ERROR]: something noisy from .zshrc\n"
	u := &UserPath{Shell: "/bin/sh", Base: "/usr/bin",
		Run: shellOut(banner+"\n"+pathBegin+"/home/u/.nvm/bin:/usr/bin"+pathEnd+"\ntrailing prompt $ ", nil)}
	p, src := u.Get(context.Background())
	if p != "/home/u/.nvm/bin:/usr/bin" || src != "shell" || u.Problem() != "" {
		t.Errorf("%q %q %q", p, src, u.Problem())
	}
}

func TestUserPathAsksTheShellOnceAndWithAnInteractiveLoginShell(t *testing.T) {
	var n int
	var gotArgs []string
	u := &UserPath{Shell: "/bin/sh", Base: "/usr/bin", Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		n++
		gotArgs = append([]string{name}, args...)
		return []byte(pathBegin + "/a:/b" + pathEnd), nil
	}}
	for i := 0; i < 5; i++ {
		u.Get(context.Background())
	}
	if n != 1 {
		t.Errorf("the rc files must run once, ran %d times", n)
	}
	if len(gotArgs) < 3 || gotArgs[0] != "/bin/sh" || gotArgs[1] != "-ilc" {
		t.Errorf("an interactive login shell is what finds nvm: %v", gotArgs)
	}
}

func TestUserPathFallsBackToTheServersPath(t *testing.T) {
	for name, run := range map[string]Exec{
		"shell fails":          shellOut("", errors.New("boom")),
		"prints no markers":    shellOut("hello", nil),
		"relative directories": shellOut(pathBegin+"bin:/usr/bin"+pathEnd, nil),
		"empty":                shellOut(pathBegin+pathEnd, nil),
		"newline in the path":  shellOut(pathBegin+"/a\n/b"+pathEnd, nil),
	} {
		u := &UserPath{Shell: "/bin/sh", Base: "/usr/local/bin:/usr/bin", Run: run}
		p, src := u.Get(context.Background())
		if p != "/usr/local/bin:/usr/bin" || src != "server" {
			t.Errorf("%s: %q %q", name, p, src)
		}
		if u.Problem() == "" {
			t.Errorf("%s: the reason is kept for Settings", name)
		}
	}
	// no shell at all
	u := &UserPath{Shell: "", Base: "/usr/bin"}
	t.Setenv("SHELL", "")
	if p, src := u.Get(context.Background()); p != "/usr/bin" || src != "server" {
		t.Errorf("%q %q", p, src)
	}
}

func TestUserPathDoesNotWaitForeverForABrokenShell(t *testing.T) {
	u := &UserPath{Shell: "/bin/sh", Base: "/usr/bin", Timeout: 100 * time.Millisecond,
		Run: func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}}
	start := time.Now()
	p, src := u.Get(context.Background())
	if time.Since(start) > 3*time.Second || p != "/usr/bin" || src != "server" {
		t.Errorf("%s %q %q", time.Since(start), p, src)
	}
	if !strings.Contains(u.Problem(), "too long") {
		t.Errorf("%q", u.Problem())
	}
	// a caller that gives up early gets the fallback at once
	slow := &UserPath{Shell: "/bin/sh", Base: "/usr/bin", Run: func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		time.Sleep(2 * time.Second)
		return nil, nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if p, src := slow.Get(ctx); p != "/usr/bin" || src != "server" {
		t.Errorf("%q %q", p, src)
	}
}

func TestToolchainProbesUseTheScriptPath(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/package.json", `{}`)
	bin := fakeBin(t, "npm", "node")
	st, _ := newService(t, root, &recorder{})
	st.Exec = nil
	st.Path = &UserPath{Base: bin, Run: shellOut("", errors.New("none")), Shell: "/bin/sh"}
	res, err := st.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tc := range res.Toolchains {
		have[tc.Bin] = tc.Installed
	}
	if !have["npm"] || !have["node"] || have["pnpm"] || have["cargo"] {
		t.Errorf("installed must mean 'found in the PATH scripts use': %v", have)
	}
}
