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

// RemoteEdit is a remote as the user sets it: one URL for fetch/pull and, when
// Push is not empty and differs, another one for push (remote.<name>.pushurl).
type RemoteEdit struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Push string `json:"push"`
}

func (s *Service) checkEdit(ctx context.Context, f Found, e *RemoteEdit) error {
	e.URL, e.Push = strings.TrimSpace(e.URL), strings.TrimSpace(e.Push)
	if !s.Git.validRemoteName(ctx, f.Dir, e.Name) {
		return ErrBadName
	}
	if !validRemoteURL(e.URL) || (e.Push != "" && !validRemoteURL(e.Push)) {
		return ErrBadURL
	}
	if e.Push == e.URL {
		e.Push = ""
	}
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
	if e.Push != "" {
		_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "remote", "set-url", "--push", "--", e.Name, e.Push)
	}
	return err
}

// EditRemote sets a remote's URLs, and its name when NewName differs. An empty
// Push removes a separate push URL (push goes to URL again).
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
	w := func(args ...string) error {
		_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, args...)
		return err
	}
	// every pushurl first: git remote set-url --push only edits the first one
	if err := s.Git.unsetAll(ctx, f.Dir, s.userPath(ctx), "remote."+e.Name+".pushurl"); err != nil {
		return err
	}
	if err := w("remote", "set-url", "--", e.Name, e.URL); err != nil {
		return err
	}
	if e.Push != "" {
		return w("config", "--local", "--add", "remote."+e.Name+".pushurl", e.Push)
	}
	return nil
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
