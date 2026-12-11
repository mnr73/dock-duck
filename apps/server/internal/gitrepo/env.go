package gitrepo

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Environment is what Settings → Git shows about the machine: which git runs, who
// commits, and whether ssh can reach keys without asking. Nothing secret is read:
// key FILE NAMES only, and host names from known_hosts (hashed entries counted).
type Environment struct {
	GitVersion string `json:"git_version"`
	GitPath    string `json:"git_path"`
	// Identity from the user's own config (global, outside any repository).
	Name  string `json:"name"`
	Email string `json:"email"`
	// IdentityFrom: the file git took user.name from ("" = not set).
	IdentityFrom string `json:"identity_from"`
	// SSHAgent: SSH_AUTH_SOCK is set and the socket exists.
	SSHAgent     bool   `json:"ssh_agent"`
	SSHAgentNote string `json:"ssh_agent_note,omitempty"`
	// SSHKeys: private key file names in ~/.ssh (id_*, without .pub).
	SSHKeys []string `json:"ssh_keys"`
	// KnownHosts: plain host names in ~/.ssh/known_hosts; Hashed counts the rest.
	KnownHosts       []string `json:"known_hosts"`
	KnownHostsHashed int      `json:"known_hosts_hashed"`
	// User and Home: the account git runs as.
	User string `json:"user"`
	Home string `json:"home"`
	// FetchParallel: repositories Fetch all fetches at a time.
	FetchParallel int `json:"fetch_parallel"`
}

// maxHosts bounds the host names returned.
const maxHosts = 50

// Env describes the environment git runs in for DockDuck.
func (g Git) Env(ctx context.Context) Environment {
	e := Environment{SSHKeys: []string{}, KnownHosts: []string{}, FetchParallel: fetchParallel}
	e.GitVersion, e.GitPath, _ = g.Version(ctx)
	home, _ := os.UserHomeDir()
	e.Home = home
	e.User = os.Getenv("USER")
	if e.User == "" {
		e.User = filepath.Base(home)
	}
	// identity, read from outside any repository so a repo's own config does not count
	if home != "" {
		if out, err := g.read(ctx, home, nil, []string{"config", "--global", "--show-origin", "--get", "user.name"}, 1); err == nil {
			origin, name, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
			e.Name = name
			e.IdentityFrom = strings.TrimPrefix(origin, "file:")
		}
		if out, err := g.read(ctx, home, nil, []string{"config", "--global", "--get", "user.email"}, 1); err == nil {
			e.Email = strings.TrimSpace(string(out))
		}
	}
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock == "" {
		e.SSHAgentNote = "SSH_AUTH_SOCK is not set"
	} else if fi, err := os.Stat(sock); err != nil || fi.Mode()&os.ModeSocket == 0 {
		e.SSHAgentNote = "SSH_AUTH_SOCK points at nothing"
	} else {
		e.SSHAgent = true
	}
	ssh := filepath.Join(home, ".ssh")
	if entries, err := os.ReadDir(ssh); err == nil {
		for _, de := range entries {
			n := de.Name()
			if strings.HasPrefix(n, "id_") && !strings.HasSuffix(n, ".pub") && de.Type().IsRegular() {
				e.SSHKeys = append(e.SSHKeys, n)
			}
		}
	}
	e.KnownHosts, e.KnownHostsHashed = knownHosts(filepath.Join(ssh, "known_hosts"))
	return e
}

// knownHosts lists the host names of a known_hosts file (first field, comma-split,
// without markers); hashed entries (|1|…) are only counted.
func knownHosts(path string) ([]string, int) {
	hosts := []string{}
	hashed := 0
	f, err := os.Open(path)
	if err != nil {
		return hosts, 0
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if strings.HasPrefix(fields[0], "@") && len(fields) > 1 { // @cert-authority, @revoked
			fields = fields[1:]
		}
		if strings.HasPrefix(fields[0], "|") {
			hashed++
			continue
		}
		for _, h := range strings.Split(fields[0], ",") {
			if h != "" && !seen[h] && len(hosts) < maxHosts {
				seen[h] = true
				hosts = append(hosts, h)
			}
		}
	}
	return hosts, hashed
}
