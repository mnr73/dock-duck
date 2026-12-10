package packages

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// UserPath finds the PATH of the user's own terminal, once, in the background.
//
// DockDuck started from a desktop session or systemd has a short PATH, and version
// managers (nvm, fnm, volta, asdf) only extend it from the user's shell start-up
// files. A script must see the same node as the user's terminal does, so the first
// time it is needed an interactive login shell is asked what its PATH is. That runs
// the user's rc files exactly once, not once per script, and its answer is cached.
type UserPath struct {
	// Shell is the user's shell ("" = $SHELL, else /bin/sh).
	Shell string
	// Base is the PATH to fall back on (the server's own).
	Base string
	// Timeout bounds the shell (default 8 s): a broken rc file must not hang a start.
	Timeout time.Duration
	// Run executes the shell. nil = the real thing.
	Run Exec

	once sync.Once
	done chan struct{}
	path string
	// Source says where the value came from: "shell", "server" (fallback) or "setting".
	source string
	err    string
}

const (
	pathBegin = "DOCKDUCK_PATH_BEGIN"
	pathEnd   = "DOCKDUCK_PATH_END"
)

func (u *UserPath) start() {
	u.once.Do(func() {
		u.done = make(chan struct{})
		go func() {
			defer close(u.done)
			u.resolve()
		}()
	})
}

// Warm starts the lookup without waiting for it.
func (u *UserPath) Warm() { u.start() }

// Get returns the PATH scripts run with, waiting for the lookup if it is still going
// (a few seconds at most). A failed lookup is the server's own PATH.
func (u *UserPath) Get(ctx context.Context) (path, source string) {
	u.start()
	select {
	case <-u.done:
	case <-ctx.Done():
		return u.fallback(), "server"
	}
	return u.path, u.source
}

// Problem is why the shell's PATH could not be used ("" when it was).
func (u *UserPath) Problem() string {
	u.start()
	<-u.done
	return u.err
}

func (u *UserPath) fallback() string {
	if u.Base != "" {
		return u.Base
	}
	return os.Getenv("PATH")
}

func (u *UserPath) resolve() {
	u.path, u.source = u.fallback(), "server"
	sh := u.Shell
	if sh == "" {
		sh = os.Getenv("SHELL")
	}
	if sh == "" || !filepath.IsAbs(sh) {
		u.err = "no usable login shell"
		return
	}
	if _, err := exec.LookPath(sh); err != nil {
		u.err = "the login shell was not found"
		return
	}
	d := u.Timeout
	if d <= 0 {
		d = 8 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	run := u.Run
	if run == nil {
		run = RealExec
	}
	// markers, because an rc file may print anything (banners, errors) before our line
	script := `printf '\n` + pathBegin + `%s` + pathEnd + `\n' "$PATH"`
	out, err := run(ctx, sh, "-ilc", script)
	if p, ok := between(string(out), pathBegin, pathEnd); ok && validPath(p) {
		u.path, u.source = p, "shell"
		return
	}
	switch {
	case ctx.Err() != nil:
		u.err = "the login shell took too long"
	case err != nil:
		u.err = "the login shell failed"
	default:
		u.err = "the login shell printed no PATH"
	}
}

func between(s, begin, end string) (string, bool) {
	i := strings.LastIndex(s, begin)
	if i < 0 {
		return "", false
	}
	rest := s[i+len(begin):]
	j := strings.Index(rest, end)
	if j < 0 {
		return "", false
	}
	return rest[:j], true
}

// validPath accepts only absolute directories, so a prompt or an error line that
// happened to sit between the markers cannot become the PATH.
func validPath(p string) bool {
	if p == "" || len(p) > 32<<10 || strings.ContainsAny(p, "\n\r\x00") {
		return false
	}
	for _, d := range strings.Split(p, ":") {
		if d != "" && !filepath.IsAbs(d) {
			return false
		}
	}
	return true
}
