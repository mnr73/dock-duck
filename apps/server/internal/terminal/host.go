package terminal

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// Session kinds (Meta.Kind).
const (
	KindExec   = "exec"   // a shell in a container (docker exec)
	KindScript = "script" // a command on the machine DockDuck runs on
	KindGit    = "git"    // a git command (commit with its hooks) or a shell in a repository
)

// HostSpec is a command to run on this machine, in its own session and process group.
type HostSpec struct {
	Argv []string
	Dir  string
	Env  []string
	// Marker is an id that is also in the child's environment as DOCKDUCK_RUN=<marker>.
	// Everything the command starts inherits it, so the whole tree can be found again
	// even after a child left the process group (setsid, daemonising).
	Marker string
}

// HostSpawner starts a HostSpec under a PTY of the given size.
type HostSpawner func(spec HostSpec, cols, rows uint16) (Process, error)

// Stopper is a process that can be asked to end politely first and by force later.
type Stopper interface {
	// Stop returns at once; the escalation happens in the background.
	Stop()
}

const (
	// drainGrace is how long output still buffered in the PTY is read after the
	// command ended, before the terminal is closed (a detached child may keep it open).
	drainGrace = 500 * time.Millisecond
	// stopGrace is how long each signal gets before the next, harder one.
	stopGrace = 5 * time.Second
	// killGrace is how long children get to finish after SIGHUP before they are killed.
	killGrace = 2 * time.Second
)

type hostProcess struct {
	cmd    *exec.Cmd
	ptmx   *os.File
	marker string

	exited chan struct{}
	code   int

	closeOnce sync.Once
	stopOnce  sync.Once
}

// SpawnHost starts the command attached to a new PTY. pty.StartWithSize makes the
// command a session leader, so its process group id is its pid.
func SpawnHost(spec HostSpec, cols, rows uint16) (Process, error) {
	if len(spec.Argv) == 0 {
		return nil, errors.New("empty command")
	}
	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, err
	}
	p := &hostProcess{cmd: cmd, ptmx: ptmx, marker: spec.Marker, exited: make(chan struct{})}
	go p.reapLeader()
	return p, nil
}

// reapLeader waits for the command. When it ended, whatever it printed last is still
// in the PTY: give the reader a moment to take it, then close the terminal, so the
// session ends even when a detached child still holds the PTY open.
func (p *hostProcess) reapLeader() {
	_ = p.cmd.Wait()
	p.code = exitCode(p.cmd.ProcessState)
	close(p.exited)
	time.AfterFunc(drainGrace, p.closePTY)
}

// exitCode is the shell convention: 128+signal for a command a signal ended.
func exitCode(st *os.ProcessState) int {
	if st == nil {
		return -1
	}
	if ws, ok := st.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return st.ExitCode()
}

func (p *hostProcess) closePTY() { p.closeOnce.Do(func() { _ = p.ptmx.Close() }) }

func (p *hostProcess) Read(b []byte) (int, error)  { return p.ptmx.Read(b) }
func (p *hostProcess) Write(b []byte) (int, error) { return p.ptmx.Write(b) }

func (p *hostProcess) Resize(cols, rows uint16) error {
	return pty.Setsize(p.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}

func (p *hostProcess) Wait() (int, error) {
	<-p.exited
	p.closePTY()
	return p.code, nil
}

// signalAll sends sig to the process group and to every process that carries the
// session marker (children that left the group).
func (p *hostProcess) signalAll(sig syscall.Signal) {
	if p.cmd.Process != nil {
		_ = syscall.Kill(-p.cmd.Process.Pid, sig)
	}
	signalMarked(p.marker, sig)
}

func (p *hostProcess) waitExit(d time.Duration) bool {
	select {
	case <-p.exited:
		return true
	case <-time.After(d):
		return false
	}
}

// Kill ends the command at once, like closing a terminal window: the PTY is closed and
// the group gets SIGHUP; whatever is still alive a moment later is killed.
func (p *hostProcess) Kill() error {
	p.closePTY()
	if p.cmd.Process == nil {
		return nil
	}
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
	go func() {
		if p.waitExit(killGrace) {
			time.Sleep(killGrace / 4) // children of a command that ended get a moment too
		}
		p.signalAll(syscall.SIGKILL)
	}()
	return nil
}

// Stop is Ctrl+C: SIGINT to the group (what a terminal would send), then SIGTERM, then
// SIGKILL, each after stopGrace. Once the command ended, what it left behind is
// terminated too.
func (p *hostProcess) Stop() {
	p.stopOnce.Do(func() { go p.escalate() })
}

func (p *hostProcess) escalate() {
	if p.cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGINT)
	if !p.waitExit(stopGrace) {
		p.signalAll(syscall.SIGTERM)
		if !p.waitExit(stopGrace) {
			p.signalAll(syscall.SIGKILL)
			return
		}
	}
	// the command ended; a detached child that ignored the group signals is still ours
	if len(markedPids(p.marker)) > 0 {
		signalMarked(p.marker, syscall.SIGTERM)
		time.Sleep(time.Second)
		signalMarked(p.marker, syscall.SIGKILL)
	}
}
