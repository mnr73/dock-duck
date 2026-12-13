package gitrepo

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// ErrRemoteExists: a remote with this name is already there.
var ErrRemoteExists = errors.New("a remote with this name already exists")

// ErrBadURL: not a URL DockDuck sets as a remote.
var ErrBadURL = errors.New("use an ssh (git@host:path, ssh://…) or https:// URL, or a local path")

// scpRe is git's scp-like ssh form: [user@]host:path (no "://").
var scpRe = regexp.MustCompile(`^(?:[A-Za-z0-9._~-]+@)?[A-Za-z0-9.-]+:[^/\\:][^\x00-\x1f\x7f]*$`)

// validRemoteURL accepts what people use for a remote and nothing a transport
// helper could run: ssh:// / git@host:path / https:// / http:// / file:// / an
// absolute path. ext::, fd:: and other "<helper>::" forms are refused (they are
// also disabled for every network command), as are option-looking values and
// URLs with a password or token in them (they would sit in .git/config in the
// clear; use a credential helper or ssh instead).
func validRemoteURL(raw string) bool {
	if raw == "" || len(raw) > 2000 || strings.HasPrefix(raw, "-") || strings.Contains(raw, "::") {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(raw, "/") {
		return true
	}
	if i := strings.Index(raw, "://"); i > 0 {
		u, err := url.Parse(raw)
		if err != nil {
			return false
		}
		if u.Scheme == "file" {
			return (u.Host == "" || u.Host == "localhost") && strings.HasPrefix(u.Path, "/")
		}
		if u.Host == "" {
			return false
		}
		switch u.Scheme {
		case "ssh", "git+ssh", "https", "http", "git":
		default:
			return false
		}
		if _, has := u.User.Password(); has {
			return false
		}
		if (u.Scheme == "https" || u.Scheme == "http") && u.User != nil {
			return false // https://TOKEN@host
		}
		return true
	}
	return scpRe.MatchString(raw)
}

// validRemoteName checks a remote name the way git does (it becomes refs/remotes/<name>).
func (g Git) validRemoteName(ctx context.Context, dir, name string) bool {
	if name == "" || len(name) > 100 || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "/ ") || !validRev(name) {
		return false
	}
	_, err := g.read(ctx, dir, nil, []string{"check-ref-format", "refs/remotes/" + name + "/x"})
	return err == nil
}

// RemoteEdit is a remote as the user sets it: one URL for fetch/pull and the push
// URLs (remote.<name>.pushurl, git pushes to every one in turn). No push URLs, or
// only the URL itself: push goes to the URL.
type RemoteEdit struct {
	Name string   `json:"name"`
	URL  string   `json:"url"`
	Push []string `json:"push"`
}

// maxPushURLs: more is a mistake, not a setup.
const maxPushURLs = 10

func (s *Service) checkEdit(ctx context.Context, f Found, e *RemoteEdit) error {
	e.URL = strings.TrimSpace(e.URL)
	if !s.Git.validRemoteName(ctx, f.Dir, e.Name) {
		return ErrBadName
	}
	if !validRemoteURL(e.URL) || len(e.Push) > maxPushURLs {
		return ErrBadURL
	}
	var push []string
	for _, p := range e.Push {
		p = strings.TrimSpace(p)
		if p == "" || slices.Contains(push, p) {
			continue
		}
		if !validRemoteURL(p) {
			return ErrBadURL
		}
		push = append(push, p)
	}
	if len(push) == 1 && push[0] == e.URL {
		push = nil
	}
	e.Push = push
	return nil
}

// AddRemote adds a remote (no fetch: that stays a click).
func (s *Service) AddRemote(ctx context.Context, f Found, e RemoteEdit) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	if err := s.checkEdit(ctx, f, &e); err != nil {
		return err
	}
	rs, err := s.remotes(ctx, f)
	if err != nil {
		return err
	}
	if slices.Contains(rs, e.Name) {
		return ErrRemoteExists
	}
	if _, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "remote", "add", "--", e.Name, e.URL); err != nil {
		return err
	}
	return s.setPushURLs(ctx, f, e.Name, e.Push)
}

// setPushURLs replaces every remote.<name>.pushurl with list (none: push to the URL).
func (s *Service) setPushURLs(ctx context.Context, f Found, name string, list []string) error {
	if err := s.Git.unsetAll(ctx, f.Dir, s.userPath(ctx), "remote."+name+".pushurl"); err != nil {
		return err
	}
	for _, p := range list {
		if _, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "config", "--local", "--add", "remote."+name+".pushurl", p); err != nil {
			return err
		}
	}
	return nil
}

// EditRemote sets a remote's URLs, and its name when e.Name differs. Push replaces
// every push URL; empty: push goes to the URL again.
func (s *Service) EditRemote(ctx context.Context, f Found, name string, e RemoteEdit) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	if err := s.checkEdit(ctx, f, &e); err != nil {
		return err
	}
	rs, err := s.remotes(ctx, f)
	if err != nil {
		return err
	}
	if !slices.Contains(rs, name) {
		return ErrBadName
	}
	if e.Name != name {
		if slices.Contains(rs, e.Name) {
			return ErrRemoteExists
		}
		// renames refs/remotes/<old>/* and the branches' upstreams with it
		if _, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "remote", "rename", "--", name, e.Name); err != nil {
			return err
		}
	}
	if _, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "remote", "set-url", "--", e.Name, e.URL); err != nil {
		return err
	}
	// git remote set-url --push edits only the first pushurl: replace them all
	return s.setPushURLs(ctx, f, e.Name, e.Push)
}

// RemoveRemote removes a remote and its remote-tracking branches. The caller sends
// the name typed back.
func (s *Service) RemoveRemote(ctx context.Context, f Found, name string) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	rs, err := s.remotes(ctx, f)
	if err != nil {
		return err
	}
	if !slices.Contains(rs, name) {
		return ErrBadName
	}
	_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "remote", "remove", "--", name)
	return err
}

// unsetAll removes every value of a local config key; a key that is not set is fine.
func (g Git) unsetAll(ctx context.Context, dir, path, key string) error {
	_, err := g.write(ctx, dir, path, nil, "config", "--local", "--unset-all", key)
	var ge *Error
	if err != nil && errors.As(err, &ge) && ge.Code == 5 {
		return nil // git: "the section or key is invalid / not set"
	}
	return err
}

// RawRemoteURLs reads a remote's URLs as written in the config (not rewritten by
// url.<base>.insteadOf), so the edit form starts from what is really stored. A
// password or token in them is masked; such a URL is never sent back as is.
func (g Git) RawRemoteURLs(ctx context.Context, dir, name string) (fetch string, push []string, err error) {
	out, err := g.read(ctx, dir, nil, []string{"config", "--local", "--get-all", "remote." + name + ".url"}, 1)
	if err != nil {
		return "", nil, err
	}
	fetch = MaskURL(strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0]))
	out, err = g.read(ctx, dir, nil, []string{"config", "--local", "--get-all", "remote." + name + ".pushurl"}, 1)
	if err != nil {
		return fetch, nil, err
	}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l != "" {
			push = append(push, MaskURL(l))
		}
	}
	return fetch, push, nil
}
