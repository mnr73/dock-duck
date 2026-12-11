// Package gitrepo reads the git repositories below the configured roots: an
// overview of every repository and, for one, its changes, diffs, history, branches,
// tags, stashes and remotes. Everything goes through the git CLI with an argv,
// never a shell.
//
// A repository's own configuration can make git run programs even for commands
// that only read (core.fsmonitor on status, filters on diff, textconv on log -p and
// blame, hooks on index refresh). A repository copied from somewhere else can carry
// such a configuration, so every command here runs with those turned off (see
// readFlags and filterOverrides) and with no network transport allowed. Repositories
// owned by another user are not opened at all, as git itself refuses them.
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrNoGit means the git program was not found.
var ErrNoGit = errors.New("git is not installed (or not on the PATH)")

// ErrNotOwned means the repository belongs to another user: git refuses it
// ("dubious ownership") and DockDuck does not add a safe.directory exception.
var ErrNotOwned = errors.New("the repository is owned by another user")

// commandTimeout bounds one git command; the slowest seen here is ~100 ms.
const commandTimeout = 15 * time.Second

// maxOutput bounds what one command may print (a huge diff or log is cut, not loaded).
const maxOutput = 32 << 20

// readFlags go before every subcommand. They switch off what a repository's config
// could use to start a program during a read, and every network transport (a
// partial clone would otherwise fetch missing objects on `log` or `diff`).
var readFlags = []string{
	"--no-pager",
	"--no-optional-locks",
	"--literal-pathspecs",
	"-c", "core.fsmonitor=false",
	"-c", "core.pager=cat",
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.quotePath=false",
	"-c", "log.showSignature=false",
	"-c", "protocol.allow=never",
	"-c", "gc.auto=0",
	"-c", "maintenance.auto=false",
	"-c", "color.ui=false",
	"-c", "diff.noprefix=false",
	"-c", "diff.mnemonicPrefix=false",
	"-c", "diff.relative=false",
	"-c", "submodule.recurse=false",
	"-c", "status.submoduleSummary=false",
}

// keepEnv are the GIT_* variables of the server's environment that still apply:
// they choose which config files the user wants. Every other GIT_* is dropped, so a
// stray GIT_DIR, GIT_EXTERNAL_DIFF or GIT_CONFIG_PARAMETERS cannot redirect a command.
var keepEnv = map[string]bool{
	"GIT_CONFIG_GLOBAL":   true,
	"GIT_CONFIG_SYSTEM":   true,
	"GIT_CONFIG_NOSYSTEM": true,
}

// Git runs git. The zero value finds `git` on the server's PATH.
type Git struct {
	// Bin is the git program; "" = look it up on the PATH at each call.
	Bin string
}

func (g Git) bin() (string, error) {
	if g.Bin != "" {
		return g.Bin, nil
	}
	p, err := exec.LookPath("git")
	if err != nil {
		return "", ErrNoGit
	}
	return p, nil
}

// Version is `git --version` without the "git version " prefix.
func (g Git) Version(ctx context.Context) (version, path string, err error) {
	bin, err := g.bin()
	if err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", bin, err
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "git version "), bin, nil
}

// Error is a failed git command: the exit code and the first line of its stderr.
type Error struct {
	Args   []string
	Code   int
	Stderr string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.Code, e.Stderr)
}

// env is the environment of every command: the server's, minus GIT_* overrides,
// plus what keeps git quiet, predictable and offline.
func env() []string {
	out := make([]string, 0, 64)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") && !keepEnv[k] {
			continue
		}
		switch k {
		case "PAGER", "LC_ALL", "LANG", "LANGUAGE":
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_PAGER=cat",
		"PAGER=cat",
	)
}

// read runs a read-only git command in dir. extra are more `-c` flags (the filter
// overrides of that repository). okCodes are exit codes that are not errors
// (`diff --no-index` exits 1 when the files differ).
func (g Git) read(ctx context.Context, dir string, extra []string, args []string, okCodes ...int) ([]byte, error) {
	bin, err := g.bin()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	argv := make([]string, 0, len(readFlags)+len(extra)+len(args)+2)
	argv = append(argv, "-C", dir)
	argv = append(argv, readFlags...)
	argv = append(argv, extra...)
	argv = append(argv, args...)
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Env = env()
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	var stdout limitedBuffer
	stdout.max = maxOutput
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			for _, c := range okCodes {
				if ee.ExitCode() == c {
					return stdout.Bytes(), nil
				}
			}
			line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
			return nil, &Error{Args: args, Code: ee.ExitCode(), Stderr: line}
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: %w", args[0], ctx.Err())
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// limitedBuffer keeps the first max bytes and drops the rest (the command still
// runs to the end, so it is not killed by a closed pipe).
type limitedBuffer struct {
	bytes.Buffer
	max       int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room < len(p) {
		b.truncated = true
		if room > 0 {
			b.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return b.Buffer.Write(p)
}
