package terminal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests run real processes under a real PTY, the same layer scripts use.

func hostSpec(dir, script string) HostSpec {
	return HostSpec{
		Argv: []string{"sh", "-c", script}, Dir: dir,
		Env: append(os.Environ(), "TERM=xterm-256color"),
	}
}

// waitOutput waits until the session's output contains want. Output printed before the
// viewer attached is in the replay and never arrives on the channel, so both are read
// (on a busy machine the script is often faster than the test).
func waitOutput(t *testing.T, s *Session, want string, d time.Duration) string {
	t.Helper()
	replay, a := s.Attach()
	defer s.Detach(a)
	out := string(replay)
	if strings.Contains(out, want) {
		return out
	}
	return out + collect(t, a, want, d)
}

// openScript starts a script session through the manager, as the API does.
func openScript(t *testing.T, m *Manager, dir, script string) *Session {
	t.Helper()
	s, err := m.OpenHost(Meta{Repo: "r", Package: "p", Tool: "t", Script: script}, hostSpec(dir, script), 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// alive lists the processes that still carry the session's marker (a zombie that was
// not reaped yet does not count).
func alive(marker string) []int {
	var out []int
	for _, pid := range markedPids(marker) {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		if i := strings.LastIndex(string(b), ")"); i >= 0 && len(b) > i+2 && b[i+2] == 'Z' {
			continue
		}
		out = append(out, pid)
	}
	return out
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitExited(t *testing.T, s *Session, d time.Duration) {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(d):
		t.Fatalf("the script did not end within %s", d)
	}
}

func TestScriptOutputKeepsColoursAndReachesTheViewer(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	s := openScript(t, m, t.TempDir(), `printf '\033[32mgreen\033[0m\n'; [ -t 1 ] && echo is-a-tty`)
	out := waitOutput(t, s, "is-a-tty", 5*time.Second)
	if !strings.Contains(out, "\x1b[32mgreen\x1b[0m") {
		t.Errorf("colours must arrive untouched: %q", out)
	}
	waitExited(t, s, 5*time.Second)
	if info := s.Info(); info.Kind != KindScript || info.State != "exited" || info.ExitCode == nil || *info.ExitCode != 0 {
		t.Errorf("%+v", info)
	}
}

func TestExitCodesAndSignalsAreReported(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	for script, want := range map[string]int{"exit 0": 0, "exit 3": 3, "kill -TERM $$": 128 + 15} {
		s := openScript(t, m, t.TempDir(), script)
		waitExited(t, s, 5*time.Second)
		if c := s.Exit(); c != want {
			t.Errorf("%q: exit %d, want %d", script, c, want)
		}
	}
}

func TestScriptsRunInTheirDirectoryAndSeeTheMarker(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	dir := t.TempDir()
	s := openScript(t, m, dir, `pwd; echo run=$DOCKDUCK_RUN`)
	out := waitOutput(t, s, "run="+s.ID(), 5*time.Second)
	waitExited(t, s, 5*time.Second)
	real, _ := filepath.EvalSymlinks(dir)
	if !strings.Contains(out, real) && !strings.Contains(out, dir) {
		t.Errorf("working directory: %q", out)
	}
	if !strings.Contains(out, "run="+s.ID()) {
		t.Errorf("the marker is the session id: %q", out)
	}
}

func TestStopIsCtrlCAndTheWholeTreeGoes(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	// like `pnpm dev`: a leader that starts children, two of them in the same group
	s := openScript(t, m, t.TempDir(), `(sleep 300) & sleep 300 & echo up; wait`)
	waitOutput(t, s, "up", 5*time.Second)
	if n := len(alive(s.ID())); n < 3 {
		t.Fatalf("expected a tree of at least 3 processes, found %d", n)
	}
	if !s.Stop() {
		t.Fatal("Stop must be accepted for a running script")
	}
	waitExited(t, s, 8*time.Second)
	waitFor(t, "no process of the script left", 8*time.Second, func() bool { return len(alive(s.ID())) == 0 })
	if code := s.Exit(); code != 128+int(syscall.SIGINT) && code != 130 {
		t.Logf("exit code after Ctrl+C: %d", code)
	}
}

func TestAChildThatLeftTheProcessGroupIsStillFoundAndEnded(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	// `setsid` is what daemons, adb and gradle do: signals sent to the group miss them
	s := openScript(t, m, t.TempDir(), `setsid sleep 301 & sleep 300 & echo up; wait`)
	waitOutput(t, s, "up", 5*time.Second)
	// "up" can come before `setsid` has called setsid(): wait for the child to leave
	// the group instead of looking once (that lost the race on CI)
	leader := s.p.(*hostProcess).cmd.Process.Pid
	escaped := func() bool {
		for _, pid := range alive(s.ID()) {
			if pg, err := syscall.Getpgid(pid); err == nil && pg != leader {
				return true
			}
		}
		return false
	}
	waitFor(t, "a child outside the group (the experiment needs one)", 5*time.Second, escaped)
	s.Stop()
	waitExited(t, s, 8*time.Second)
	waitFor(t, "the escaped child to be ended too", 12*time.Second, func() bool { return len(alive(s.ID())) == 0 })
}

func TestAStubbornTreeEndsAfterTheEscalation(t *testing.T) {
	if testing.Short() {
		t.Skip("takes about 11 s: SIGINT and SIGTERM are ignored, SIGKILL is not")
	}
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	s := openScript(t, m, t.TempDir(), `trap '' INT TERM; (trap '' INT TERM; sleep 300) & echo up; sleep 300`)
	waitOutput(t, s, "up", 5*time.Second)
	start := time.Now()
	s.Stop()
	waitExited(t, s, 20*time.Second)
	waitFor(t, "nothing left", 5*time.Second, func() bool { return len(alive(s.ID())) == 0 })
	if d := time.Since(start); d < stopGrace {
		t.Errorf("a script that ignores SIGINT and SIGTERM must get its grace time before SIGKILL: %s", d)
	}
}

func TestCloseSessionKillsTheTreeToo(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	s := openScript(t, m, t.TempDir(), `setsid sleep 302 & sleep 300 & echo up; wait`)
	waitOutput(t, s, "up", 5*time.Second)
	id := s.ID()
	if !m.Close(id) {
		t.Fatal("close")
	}
	waitFor(t, "nothing of a closed script left", 10*time.Second, func() bool { return len(alive(id)) == 0 })
}

func TestShutdownEndsRunningScripts(t *testing.T) {
	m := NewManager(SpawnPTY)
	s := openScript(t, m, t.TempDir(), `setsid sleep 303 & sleep 300 & echo up; wait`)
	waitOutput(t, s, "up", 5*time.Second)
	id := s.ID()
	m.Shutdown()
	waitFor(t, "nothing left after the server stops", 10*time.Second, func() bool { return len(alive(id)) == 0 })
}

func TestAScriptThatDaemonisesDoesNotKeepTheSessionOpen(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	// the leader exits at once; the background child keeps the PTY open
	s := openScript(t, m, t.TempDir(), `(sleep 300 &); echo done`)
	waitOutput(t, s, "done", 5*time.Second)
	waitExited(t, s, 5*time.Second)
	if s.Info().State != "exited" {
		t.Errorf("%+v", s.Info())
	}
	for _, pid := range alive(s.ID()) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func TestTheSameScriptCannotRunTwiceAndTheLimitHolds(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	dir := t.TempDir()
	meta := Meta{Repo: "r", Package: "p", Tool: "t", Script: "dev"}
	s1, err := m.OpenHost(meta, hostSpec(dir, "sleep 300"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.OpenHost(meta, hostSpec(dir, "sleep 300"), 80, 24); err != ErrAlreadyRunning {
		t.Errorf("a second start of a running script: %v", err)
	}
	// once it ended it can run again
	s1.Stop()
	waitExited(t, s1, 8*time.Second)
	s2, err := m.OpenHost(meta, hostSpec(dir, "sleep 300"), 80, 24)
	if err != nil {
		t.Fatalf("after it ended: %v", err)
	}
	_ = s2
	// the limit of scripts at the same time
	for i := 1; i < MaxScripts; i++ {
		meta := Meta{Repo: "r", Package: "p", Tool: "t", Script: fmt.Sprintf("s%d", i)}
		if _, err := m.OpenHost(meta, hostSpec(dir, "sleep 300"), 80, 24); err != nil {
			t.Fatalf("script %d: %v", i, err)
		}
	}
	over := Meta{Repo: "r", Package: "p", Tool: "t", Script: "one-too-many"}
	if _, err := m.OpenHost(over, hostSpec(dir, "sleep 300"), 80, 24); err != ErrTooManyScripts {
		t.Errorf("the %dth script: %v", MaxScripts+1, err)
	}
}

func TestTwoClicksOnRunStartItOnce(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	dir := t.TempDir()
	meta := Meta{Repo: "r", Package: "p", Tool: "t", Script: "dev"}
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			_, err := m.OpenHost(meta, hostSpec(dir, "sleep 300"), 80, 24)
			results <- err
		}()
	}
	started := 0
	for i := 0; i < 8; i++ {
		if err := <-results; err == nil {
			started++
		}
	}
	if started != 1 {
		t.Errorf("exactly one of eight simultaneous starts may win, %d did", started)
	}
}

func TestStopOfAnExecSessionIsNotOffered(t *testing.T) {
	m := NewManager(SpawnPTY)
	defer m.Shutdown()
	s := openSh(t, m, "sleep 5")
	if s.Stop() {
		t.Error("a container shell has no polite stop; closing it is the way")
	}
}
