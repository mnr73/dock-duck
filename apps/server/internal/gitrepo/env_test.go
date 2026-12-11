package gitrepo

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvReadsNamesNotSecrets(t *testing.T) {
	g := testGit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USER", "duck")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	write(t, filepath.Join(home, ".gitconfig"), "[user]\n\tname = Duck Test\n\temail = d@example.com\n")
	ssh := filepath.Join(home, ".ssh")
	write(t, filepath.Join(ssh, "id_ed25519"), "-----BEGIN OPENSSH PRIVATE KEY-----\nSECRETBYTES\n")
	write(t, filepath.Join(ssh, "id_ed25519.pub"), "ssh-ed25519 AAAA")
	write(t, filepath.Join(ssh, "config"), "Host x\n")
	write(t, filepath.Join(ssh, "known_hosts"), strings.Join([]string{
		"github.com,140.82.121.3 ssh-ed25519 AAAA",
		"[git.example.com]:2424 ssh-ed25519 AAAA",
		"|1|abc=|def= ssh-ed25519 AAAA",
		"@cert-authority *.corp ssh-rsa AAAA",
		"# comment", "",
		"github.com ssh-rsa BBBB",
	}, "\n"))
	t.Setenv("SSH_AUTH_SOCK", "")

	e := g.Env(ctx(t))
	if e.GitVersion == "" || e.GitPath == "" || e.User != "duck" || e.FetchParallel != 4 {
		t.Errorf("basics: %+v", e)
	}
	if e.Name != "Duck Test" || e.Email != "d@example.com" || !strings.HasSuffix(e.IdentityFrom, ".gitconfig") {
		t.Errorf("identity: %+v", e)
	}
	if strings.Join(e.SSHKeys, ",") != "id_ed25519" {
		t.Errorf("keys: %v", e.SSHKeys)
	}
	if strings.Join(e.KnownHosts, ",") != "github.com,140.82.121.3,[git.example.com]:2424,*.corp" || e.KnownHostsHashed != 1 {
		t.Errorf("hosts: %v hashed %d", e.KnownHosts, e.KnownHostsHashed)
	}
	if e.SSHAgent || e.SSHAgentNote != "SSH_AUTH_SOCK is not set" {
		t.Errorf("agent: %+v", e)
	}

	// a real socket counts as an agent; a missing path does not
	sock := filepath.Join(t.TempDir(), "a.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Skip("no unix sockets:", err)
	}
	defer l.Close()
	t.Setenv("SSH_AUTH_SOCK", sock)
	if e := g.Env(ctx(t)); !e.SSHAgent {
		t.Errorf("agent socket not seen: %+v", e)
	}
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(home, "gone"))
	if e := g.Env(ctx(t)); e.SSHAgent || e.SSHAgentNote == "" {
		t.Errorf("missing socket: %+v", e)
	}
	_ = os.Remove(sock)
}
