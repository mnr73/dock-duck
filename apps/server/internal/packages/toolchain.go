package packages

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Exec runs a program and returns its combined output. It exists so that tests can
// prove that a scan runs nothing except `<tool> --version`.
type Exec func(ctx context.Context, name string, args ...string) ([]byte, error)

// RealExec runs the program found on the PATH of the server process.
func RealExec(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Toolchain is a program the detected tools run with.
type Toolchain struct {
	Bin       string `json:"bin"`
	Installed bool   `json:"installed"`
	// Version is the first version number the program printed ("" when not installed
	// or when it printed none).
	Version string `json:"version,omitempty"`
}

// probes lists every program whose presence is reported, and the arguments that
// print its version. This table is the only thing DockDuck ever executes while
// scanning: a repository can never add an entry to it.
var probes = []struct {
	bin  string
	args []string
}{
	{"node", []string{"--version"}},
	{"npm", []string{"--version"}},
	{"pnpm", []string{"--version"}},
	{"yarn", []string{"--version"}},
	{"bun", []string{"--version"}},
	{"php", []string{"--version"}},
	{"composer", []string{"--version"}},
	{"python3", []string{"--version"}},
	{"uv", []string{"--version"}},
	{"poetry", []string{"--version"}},
	{"pip", []string{"--version"}},
	{"flutter", []string{"--version", "--machine"}},
	{"dart", []string{"--version"}},
	{"cargo", []string{"--version"}},
	{"go", []string{"version"}},
	{"make", []string{"--version"}},
}

const (
	probeTimeout = 5 * time.Second
	// toolchains change when the user installs something: fresh for a minute.
	toolchainTTL = time.Minute
)

var versionRe = regexp.MustCompile(`\d+(?:\.\d+){1,3}`)

// toolchainsLocked probes every program once and caches the answer. The caller holds
// s.mu. The probes run concurrently so one slow program cannot hold the others up.
func (s *Service) toolchainsLocked(ctx context.Context) []Toolchain {
	if s.tc != nil && s.now().Sub(s.tcAt) < toolchainTTL {
		return s.tc
	}
	out := make([]Toolchain, len(probes))
	var wg sync.WaitGroup
	run := s.exec(ctx)
	path, _ := s.pathFor(ctx)
	for i, p := range probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = probe(ctx, run, path, p.bin, p.args)
		}()
	}
	wg.Wait()
	s.tc, s.tcAt = out, s.now()
	return out
}

// probe says whether bin is installed and which version it reports. A program that
// exists but fails or prints nothing useful still counts as installed: the user can
// run it, we just cannot name the version.
func probe(ctx context.Context, run Exec, path, bin string, args []string) Toolchain {
	t := Toolchain{Bin: bin}
	if LookIn(path, bin) == "" {
		return t
	}
	t.Installed = true
	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	b, _ := run(cctx, bin, args...)
	t.Version = firstVersion(string(b))
	return t
}

func firstVersion(s string) string {
	if len(s) > 4096 {
		s = s[:4096]
	}
	// flutter --machine prints JSON: "frameworkVersion":"3.27.1"
	if i := strings.Index(s, `"frameworkVersion"`); i >= 0 {
		s = s[i:]
	}
	return versionRe.FindString(s)
}
