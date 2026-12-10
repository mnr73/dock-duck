package packages

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Ref names what to run by ids from the last scan. It is all a client may send.
type Ref struct {
	Repo    string
	Package string
	Tool    string
	Script  string
	// Install runs the tool's dependency install instead of a script.
	Install bool
}

// Command is a resolved, ready to start command.
type Command struct {
	// Argv[0] is an absolute path, found in the PATH scripts run with.
	Argv []string
	Dir  string
	Env  []string

	Repo, RepoName, Package, Tool string
	Script                        string // the script name, or "install"
	Title                         string // "pnpm run dev"
	// Display is the command as the user would type it.
	Display string
}

var (
	ErrNotFound    = errors.New("no such script")
	ErrNotRunnable = errors.New("this script cannot be run by DockDuck")
)

// NotInstalledError says which program is missing, so the UI can name it.
type NotInstalledError struct{ Bin string }

func (e *NotInstalledError) Error() string {
	return e.Bin + " is not installed (or not on the PATH scripts use)"
}

// Resolve turns ids into a command. Everything that runs comes from the server's own
// detection plus fixed templates: nothing in ref is ever put on a command line except
// as a lookup key. The package is read from disk again, so a script that was removed
// since the scan cannot run, and one that changed runs as it is now.
func (s *Service) Resolve(ctx context.Context, ref Ref) (Command, error) {
	repo, ok, err := s.Repo(ctx, ref.Repo)
	if err != nil {
		return Command{}, err
	}
	if !ok {
		return Command{}, ErrNotFound
	}
	var pkg *Package
	for i := range repo.Packages {
		if repo.Packages[i].ID == ref.Package {
			pkg = &repo.Packages[i]
		}
	}
	if pkg == nil {
		return Command{}, ErrNotFound
	}
	if st, err := os.Stat(pkg.Dir); err != nil || !st.IsDir() {
		return Command{}, fmt.Errorf("%w: the folder is gone, rescan", ErrNotFound)
	}
	var tool *Tool
	fresh := detectTools(pkg.Dir, repo.Root)
	for i := range fresh {
		if fresh[i].ID == ref.Tool {
			tool = &fresh[i]
		}
	}
	if tool == nil {
		return Command{}, ErrNotFound
	}

	var argv []string
	var name string
	switch {
	case ref.Install:
		if len(tool.InstallArgv) == 0 {
			return Command{}, ErrNotRunnable
		}
		argv, name = tool.InstallArgv, "install"
	default:
		var sc *Script
		for i := range tool.Scripts {
			if tool.Scripts[i].Name == ref.Script {
				sc = &tool.Scripts[i]
			}
		}
		if sc == nil {
			return Command{}, ErrNotFound
		}
		if !sc.Runnable || len(sc.Argv) == 0 {
			return Command{}, ErrNotRunnable
		}
		argv, name = sc.Argv, sc.Name
	}

	path, _ := s.pathFor(ctx)
	abs := LookIn(path, argv[0])
	if abs == "" {
		return Command{}, &NotInstalledError{Bin: argv[0]}
	}
	display := strings.Join(argv, " ")
	run := append([]string{abs}, argv[1:]...)
	return Command{
		Argv: run, Dir: pkg.Dir, Env: ScriptEnv(os.Environ(), path),
		Repo: repo.ID, RepoName: repo.Name, Package: pkg.ID, Tool: tool.ID, Script: name,
		Title: display, Display: display,
	}, nil
}

// pathFor is the PATH scripts and probes use and where it came from.
func (s *Service) pathFor(ctx context.Context) (string, string) {
	if s.Path != nil {
		return s.Path.Get(ctx)
	}
	return os.Getenv("PATH"), "server"
}

// PathInfo says which PATH scripts run with: where it came from ("shell", "server")
// and, when the user's shell could not be used, why not.
func (s *Service) PathInfo(ctx context.Context) (path, source, problem string) {
	path, source = s.pathFor(ctx)
	if s.Path != nil {
		problem = s.Path.Problem()
	}
	return path, source, problem
}

// LookIn finds an executable in the directories of path (a PATH value). Unlike
// exec.LookPath it does not look at the PATH of this process.
func LookIn(path, bin string) string {
	if bin == "" || strings.ContainsRune(bin, filepath.Separator) {
		return ""
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, bin)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// dropped are variables of the service manager that mean something to DockDuck's own
// process only: a script that inherited them would think it is a managed service
// (INVOCATION_ID makes `dockduck update` exit instead of restarting, for one).
var dropped = map[string]bool{
	"INVOCATION_ID": true, "JOURNAL_STREAM": true, "NOTIFY_SOCKET": true, "MAINPID": true,
	"LISTEN_PID": true, "LISTEN_FDS": true, "LISTEN_FDNAMES": true, "WATCHDOG_PID": true,
	"WATCHDOG_USEC": true, "SYSTEMD_EXEC_PID": true, "MANAGERPID": true,
	"CREDENTIALS_DIRECTORY": true, "DOCKDUCK_RUN": true,
}

// ScriptEnv is the environment of a script: the server's, minus the service
// manager's, with the PATH replaced and a colour terminal announced.
func ScriptEnv(base []string, path string) []string {
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case dropped[k], k == "PATH", k == "TERM", k == "COLORTERM", k == "NO_COLOR":
		default:
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+path, "TERM=xterm-256color", "COLORTERM=truecolor")
}

// ExecWithPath runs programs found in path (and with it in their environment). It
// is what probes use, so a tool is "installed" exactly when scripts can start it.
func ExecWithPath(path string) Exec {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		abs := LookIn(path, name)
		if abs == "" {
			return nil, exec.ErrNotFound
		}
		cmd := exec.CommandContext(ctx, abs, args...)
		cmd.Env = ScriptEnv(os.Environ(), path)
		return cmd.CombinedOutput()
	}
}
