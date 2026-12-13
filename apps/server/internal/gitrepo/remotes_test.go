package gitrepo

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidRemoteURL(t *testing.T) {
	ok := []string{
		"git@github.com:mnr73/dock-duck.git",
		"github.com:me/x.git",
		"ssh://git@git.shivadev.ir:2424/it/pay.git",
		"https://github.com/mnr73/dock-duck.git",
		"http://localhost:3000/x.git",
		"git://example.com/x.git",
		"/srv/git/x.git",
		"file:///srv/git/x.git",
	}
	for _, u := range ok {
		if !validRemoteURL(u) {
			t.Errorf("refused %q", u)
		}
	}
	bad := []string{
		"", "-uhttps://x", "--upload-pack=touch /tmp/x",
		"ext::sh -c touch% /tmp/pwned", "fd::17", "foo::bar",
		"https://user:TOKEN@github.com/x.git", "https://TOKEN@github.com/x.git",
		"ssh://u:pw@host/x.git", "gopher://x/y", "file://evil.example/x",
		"https://github.com/x\n.git", "relative/path", "https:///x",
	}
	for _, u := range bad {
		if validRemoteURL(u) {
			t.Errorf("accepted %q", u)
		}
	}
}

func TestAddEditRenameRemoveRemote(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	g := svc.Git
	cfg := func(k string) string {
		out, _ := g.read(c, dir, nil, []string{"config", "--local", "--get-all", k}, 1)
		return strings.TrimSpace(string(out))
	}

	// a separate push URL
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: bare, Push: []string{"git@github.com:me/mirror.git"}}); err != nil {
		t.Fatal(err)
	}
	if cfg("remote.origin.url") != bare || cfg("remote.origin.pushurl") != "git@github.com:me/mirror.git" {
		t.Fatalf("urls: %q %q", cfg("remote.origin.url"), cfg("remote.origin.pushurl"))
	}
	rs, _ := g.Remotes(c, dir)
	if len(rs) != 1 || rs[0].URL != bare || len(rs[0].Push) != 1 || rs[0].Push[0].URL != "git@github.com:me/mirror.git" {
		t.Fatalf("listed: %+v", rs)
	}
	// edit again: still one pushurl; same as URL → removed
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: bare, Push: []string{"git@github.com:me/other.git"}}); err != nil {
		t.Fatal(err)
	}
	if cfg("remote.origin.pushurl") != "git@github.com:me/other.git" {
		t.Fatalf("pushurl after edit: %q", cfg("remote.origin.pushurl"))
	}
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: bare, Push: []string{bare}}); err != nil {
		t.Fatal(err)
	}
	if cfg("remote.origin.pushurl") != "" {
		t.Fatalf("pushurl must go: %q", cfg("remote.origin.pushurl"))
	}

	// add, duplicates and bad values
	if err := svc.AddRemote(c, f, RemoteEdit{Name: "github", URL: "git@github.com:me/x.git"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddRemote(c, f, RemoteEdit{Name: "github", URL: "git@github.com:me/y.git"}); !errors.Is(err, ErrRemoteExists) {
		t.Errorf("dup: %v", err)
	}
	for _, e := range []RemoteEdit{
		{Name: "-x", URL: bare}, {Name: "a/b", URL: bare}, {Name: "a b", URL: bare}, {Name: "", URL: bare},
	} {
		if err := svc.AddRemote(c, f, e); !errors.Is(err, ErrBadName) {
			t.Errorf("%+v: %v", e, err)
		}
	}
	for _, e := range []RemoteEdit{
		{Name: "evil", URL: "ext::sh -c id"}, {Name: "evil", URL: bare, Push: []string{bare + "2", "--receive-pack=x"}},
		{Name: "evil", URL: "https://tok@github.com/x.git"},
	} {
		if err := svc.AddRemote(c, f, e); !errors.Is(err, ErrBadURL) {
			t.Errorf("%+v: %v", e, err)
		}
	}
	if strings.Contains(gitT(t, dir, "remote"), "evil") {
		t.Fatal("a refused remote was added")
	}

	// rename keeps upstreams; remove
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "upstream", URL: bare}); err != nil {
		t.Fatal(err)
	}
	if up := strings.TrimSpace(gitT(t, dir, "rev-parse", "--abbrev-ref", "main@{upstream}")); up != "upstream/main" {
		t.Errorf("upstream after rename: %q", up)
	}
	if err := svc.EditRemote(c, f, "upstream", RemoteEdit{Name: "github", URL: bare}); !errors.Is(err, ErrRemoteExists) {
		t.Errorf("rename onto existing: %v", err)
	}
	if err := svc.RemoveRemote(c, f, "github"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveRemote(c, f, "nope"); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown: %v", err)
	}
	if got := strings.Fields(gitT(t, dir, "remote")); len(got) != 1 || got[0] != "upstream" {
		t.Errorf("remotes: %v", got)
	}
}

// url.<base>.insteadOf makes git use another URL than the stored one: the list
// shows both, so "my ssh remote turned into https" is explained.
func TestRemotesShowInsteadOfRewrite(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	_ = svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: "git@github.com:me/x.git"})
	gitT(t, dir, "config", "--local", "url.https://github.com/.insteadOf", "git@github.com:")
	rs, err := svc.Git.Remotes(c, dir)
	if err != nil || len(rs) != 1 {
		t.Fatal(rs, err)
	}
	r := rs[0]
	if r.URL != "https://github.com/me/x.git" || r.StoredURL != "git@github.com:me/x.git" {
		t.Errorf("rewrite not shown: %+v", r)
	}
	// pushInsteadOf: only push is rewritten
	gitT(t, dir, "config", "--local", "--unset", "url.https://github.com/.insteadOf")
	gitT(t, dir, "config", "--local", "url.https://github.com/.pushInsteadOf", "git@github.com:")
	rs, _ = svc.Git.Remotes(c, dir)
	if r := rs[0]; r.URL != "git@github.com:me/x.git" || len(r.Push) != 1 || r.Push[0].URL != "https://github.com/me/x.git" || r.StoredURL != "" || r.Push[0].Stored != "git@github.com:me/x.git" {
		t.Errorf("push rewrite: %+v", r)
	}
	// nothing rewritten: no stored fields
	gitT(t, dir, "config", "--local", "--unset", "url.https://github.com/.pushInsteadOf")
	rs, _ = svc.Git.Remotes(c, dir)
	if r := rs[0]; r.StoredURL != "" || len(r.Push) != 0 {
		t.Errorf("no rewrite: %+v", r)
	}
}

// Two push URLs (push goes to both, like mirroring to GitHub and a company server):
// both are listed and an edit keeps both.
func TestRemoteWithTwoPushURLs(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	gh, work := "git@github.com:me/pay.git", "ssh://git@git.example.com:2424/it/pay.git"
	gitT(t, dir, "remote", "set-url", "origin", gh)
	gitT(t, dir, "config", "--add", "remote.origin.pushurl", gh)
	gitT(t, dir, "config", "--add", "remote.origin.pushurl", work)
	rs, err := svc.Git.Remotes(c, dir)
	if err != nil || len(rs) != 1 {
		t.Fatal(rs, err)
	}
	if r := rs[0]; r.URL != gh || len(r.Push) != 2 || r.Push[0].URL != gh || r.Push[1].URL != work {
		t.Fatalf("both push URLs: %+v", r)
	}
	// rename the second, keep the first: still two, in order
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: gh, Push: []string{gh, bare}}); err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(gitT(t, dir, "config", "--get-all", "remote.origin.pushurl"))
	if len(got) != 2 || got[0] != gh || got[1] != bare {
		t.Fatalf("pushurls: %v", got)
	}
	// a real push through OpSpec reaches every push URL
	second := filepath.Join(t.TempDir(), "second.git")
	gitT(t, dir, "init", "-q", "--bare", "-b", "main", second)
	if err := svc.EditRemote(c, f, "origin", RemoteEdit{Name: "origin", URL: bare, Push: []string{bare, second}}); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "to both")
	cmd, err := svc.OpSpec(c, f, OpPush, OpOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("push: %v %s", err, out)
	}
	head := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	for _, b := range []string{bare, second} {
		if h := strings.TrimSpace(gitT(t, b, "rev-parse", "main")); h != head {
			t.Errorf("%s did not get the push: %s", b, h)
		}
	}
}
