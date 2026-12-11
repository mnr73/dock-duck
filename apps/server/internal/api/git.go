package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dockduck/internal/config"
	"dockduck/internal/gitrepo"
)

// The Git routes only read, and reading runs no program from a repository (see
// package gitrepo), so they are on without a switch. Writes come later behind
// settings.git_write_enabled.

// gitOverviewView is the answer of GET /git.
type gitOverviewView struct {
	Repos      []gitrepo.Overview `json:"repos"`
	GitVersion string             `json:"git_version"`
	// Problem: "no_git" when git is not installed.
	Problem string    `json:"problem,omitempty"`
	ReadAt  time.Time `json:"read_at"`
	Roots   int       `json:"roots"`
	// WriteEnabled tells the UI whether write actions are offered.
	WriteEnabled bool   `json:"write_enabled"`
	Base         string `json:"base"` // the base mode from Settings
}

func (h *dockerHandlers) gitOverview(w http.ResponseWriter, r *http.Request) {
	c := h.Store.Get()
	v := gitOverviewView{
		Repos: []gitrepo.Overview{}, Roots: len(c.Roots), WriteEnabled: c.Settings.GitWriteEnabled,
		Base: c.Settings.GitBase,
	}
	if v.Base == "" {
		v.Base = gitrepo.BaseDefault
	}
	ver, _, err := h.Git.Git.Version(r.Context())
	if err != nil {
		v.Problem = "no_git"
		w.Header().Set("Cache-Control", "no-store")
		WriteJSON(w, http.StatusOK, v)
		return
	}
	v.GitVersion = ver
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	repos, err := h.Git.Overview(ctx, r.URL.Query().Get("rescan") == "1")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "scan_failed", "could not read the repositories")
		return
	}
	if repos != nil {
		v.Repos = repos
	}
	v.ReadAt = time.Now()
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, v)
}

// gitRepo finds the repository of the {repo} path value, or answers 404/403.
func (h *dockerHandlers) gitRepo(w http.ResponseWriter, r *http.Request) (gitrepo.Found, bool) {
	f, ok, err := h.Git.Find(r.Context(), r.PathValue("repo"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "scan_failed", "could not read the repositories")
		return f, false
	}
	if !ok {
		WriteError(w, http.StatusNotFound, "repo_not_found", "no such repository under your roots")
		return f, false
	}
	if _, err := h.Git.Dir(f); err != nil {
		WriteError(w, http.StatusForbidden, "not_owned", "this repository belongs to another user; git refuses to open it")
		return f, false
	}
	return f, true
}

// gitFail turns a git error into an answer that never carries the command line.
func gitFail(w http.ResponseWriter, err error) {
	var ge *gitrepo.Error
	switch {
	case errors.Is(err, gitrepo.ErrBadName):
		WriteError(w, http.StatusBadRequest, "bad_name", "not a valid branch, commit or path")
	case errors.Is(err, gitrepo.ErrNoGit):
		WriteError(w, http.StatusServiceUnavailable, "no_git", "git is not installed")
	case errors.Is(err, context.DeadlineExceeded):
		WriteError(w, http.StatusGatewayTimeout, "timeout", "git took too long")
	case errors.As(err, &ge) && (strings.Contains(ge.Stderr, "unknown revision") || strings.Contains(ge.Stderr, "bad revision") ||
		strings.Contains(ge.Stderr, "ambiguous argument") || strings.Contains(ge.Stderr, "bad object")):
		WriteError(w, http.StatusNotFound, "not_found", "no such commit or branch")
	default:
		WriteError(w, http.StatusInternalServerError, "git_failed", "git could not read this")
	}
}

// gitRepoDetail is GET /git/{repo}: the overview row plus changes, branches, tags,
// stashes and remotes (all cheap; the history is paged separately).
type gitRepoDetail struct {
	Repo     gitrepo.Overview `json:"repo"`
	Changes  gitrepo.Changes  `json:"changes"`
	Branches []gitrepo.Branch `json:"branches"`
	Tags     []gitrepo.Tag    `json:"tags"`
	Stashes  []gitrepo.Stash  `json:"stashes"`
	Remotes  []gitrepo.Remote `json:"remotes"`
	// Commits is the number of commits reachable from HEAD.
	Commits      int  `json:"commits"`
	WriteEnabled bool `json:"write_enabled"`
}

func (h *dockerHandlers) gitRepoDetail(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	d := gitRepoDetail{Repo: h.Git.One(ctx, f), WriteEnabled: h.Store.Get().Settings.GitWriteEnabled}
	var err error
	if d.Changes, err = h.Git.Changes(ctx, f); err != nil {
		gitFail(w, err)
		return
	}
	if d.Branches, _, err = h.Git.Git.Branches(ctx, f.Dir, h.Git.BaseWant(f.ID)); err != nil {
		gitFail(w, err)
		return
	}
	if d.Tags, err = h.Git.Git.Tags(ctx, f.Dir); err != nil {
		gitFail(w, err)
		return
	}
	if d.Stashes, err = h.Git.Git.Stashes(ctx, f.Dir); err != nil {
		gitFail(w, err)
		return
	}
	if d.Remotes, err = h.Git.Git.Remotes(ctx, f.Dir); err != nil {
		gitFail(w, err)
		return
	}
	if d.Repo.Head != "" {
		d.Commits, _ = h.Git.Git.CountCommits(ctx, f.Dir)
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, d)
}

func (h *dockerHandlers) gitLog(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	skip, _ := strconv.Atoi(q.Get("skip"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if skip < 0 {
		skip = 0
	}
	page, err := h.Git.Git.Log(r.Context(), f.Dir, gitrepo.LogOptions{
		Rev: q.Get("rev"), Skip: skip, Limit: limit, Path: q.Get("path"), NoRemotes: q.Get("remotes") == "0",
	})
	if err != nil {
		gitFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, page)
}

func (h *dockerHandlers) gitSearch(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.Git.Git.Search(r.Context(), f.Dir, q.Get("q"), q.Get("rev"), q.Get("remotes") == "0")
	if err != nil {
		gitFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}

func (h *dockerHandlers) gitCommit(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	d, err := h.Git.Git.Show(r.Context(), f.Dir, r.PathValue("sha"))
	if err != nil {
		gitFail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// gitDiff is GET /git/{repo}/diff?kind=unstaged|staged|untracked|commit|range&path=&from=&to=&context=
func (h *dockerHandlers) gitDiff(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ctxLines := 3
	if s := q.Get("context"); s != "" {
		ctxLines, _ = strconv.Atoi(s)
	}
	d, err := h.Git.Git.FileDiff(r.Context(), f.Dir, gitrepo.DiffKind(q.Get("kind")), q.Get("path"), q.Get("from"), q.Get("to"), ctxLines)
	if err != nil {
		gitFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, d)
}

// gitCompare is GET /git/{repo}/compare?from=&to=: the commits and the files that
// differ between two revisions (from...to: what `to` has that `from` does not).
func (h *dockerHandlers) gitCompare(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	c, err := h.Git.Git.Compare(r.Context(), f.Dir, q.Get("from"), q.Get("to"), q.Get("mode") == "direct")
	if err != nil {
		gitFail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

// putGitBase is PUT /git/{repo}/base {"branch": "develop"}: the base branch of one
// repository ("" = back to the Settings choice). The branch must exist there.
func (h *dockerHandlers) putGitBase(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Branch string `json:"branch"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Branch != "" {
		branches, _, err := h.Git.Git.Branches(r.Context(), f.Dir, h.Git.BaseWant(f.ID))
		if err != nil {
			gitFail(w, err)
			return
		}
		found := false
		for _, b := range branches {
			found = found || b.Name == body.Branch
		}
		if !found {
			WriteError(w, http.StatusBadRequest, "bad_name", "this repository has no such branch")
			return
		}
	}
	err := h.Store.Update(func(c *config.Config) error {
		next := map[string]string{}
		for k, v := range c.Settings.GitBaseOverrides {
			next[k] = v
		}
		if body.Branch == "" {
			delete(next, f.ID)
		} else {
			next[f.ID] = body.Branch
		}
		if len(next) == 0 {
			next = nil
		}
		c.Settings.GitBaseOverrides = next
		return nil
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "save_failed", "could not save the settings")
		return
	}
	WriteJSON(w, http.StatusOK, h.Git.One(r.Context(), f))
}

// gitEnv is GET /git-env: what Settings → Git shows about git on this machine.
func (h *dockerHandlers) gitEnv(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, h.Git.Git.Env(ctx))
}
