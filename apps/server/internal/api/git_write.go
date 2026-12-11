package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"dockduck/internal/gitrepo"
	"dockduck/internal/terminal"
)

// requireGitWrite answers 403 `git_read_only` until the user allowed changes in
// Settings → Git. Read per request: turning it off stops new writes at once.
func (h *dockerHandlers) requireGitWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.Store.Get().Settings.GitWriteEnabled {
			WriteError(w, http.StatusForbidden, "git_read_only",
				"changes are off: turn them on in Settings → Git (git runs as the DockDuck user, with its ssh keys)")
			return
		}
		next(w, r)
	}
}

// writeFail is gitFail plus the refusals of writes. git's own explanation (for
// example a hook's "pre-commit failed" or "patch does not apply") is shown: it is
// about the user's repository, not about the server.
func writeFail(w http.ResponseWriter, err error) {
	var ge *gitrepo.Error
	switch {
	case errors.Is(err, gitrepo.ErrStale):
		WriteError(w, http.StatusConflict, "stale", err.Error())
	case errors.Is(err, gitrepo.ErrNotChanged):
		WriteError(w, http.StatusConflict, "not_changed", "this file has no such change any more; reload")
	case errors.Is(err, gitrepo.ErrNoHunk):
		WriteError(w, http.StatusConflict, "stale", "no such hunk; reload the diff")
	case errors.Is(err, gitrepo.ErrWholeFile):
		WriteError(w, http.StatusUnprocessableEntity, "whole_file", err.Error())
	case errors.Is(err, gitrepo.ErrNothingStaged), errors.Is(err, gitrepo.ErrEmptyMessage),
		errors.Is(err, gitrepo.ErrConflicts), errors.Is(err, gitrepo.ErrNoCommitToAmend),
		errors.Is(err, gitrepo.ErrNoIdentity):
		WriteError(w, http.StatusUnprocessableEntity, "cannot_commit", err.Error())
	case errors.As(err, &ge) && ge.Code > 0:
		WriteError(w, http.StatusUnprocessableEntity, "git_refused", ge.Stderr)
	default:
		gitFail(w, err)
	}
}

type pathsBody struct {
	Paths []string `json:"paths"`
	All   bool     `json:"all"`
}

// afterWrite answers a write with the repository's fresh changes and overview row.
func (h *dockerHandlers) afterWrite(w http.ResponseWriter, r *http.Request, f gitrepo.Found) {
	ch, err := h.Git.Changes(r.Context(), f)
	if err != nil {
		gitFail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"changes": ch, "repo": h.Git.One(r.Context(), f)})
}

func (h *dockerHandlers) gitStage(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b pathsBody
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.Stage(r.Context(), f, b.Paths, b.All); err != nil {
		writeFail(w, err)
		return
	}
	h.afterWrite(w, r, f)
}

func (h *dockerHandlers) gitUnstage(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b pathsBody
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.Unstage(r.Context(), f, b.Paths, b.All); err != nil {
		writeFail(w, err)
		return
	}
	h.afterWrite(w, r, f)
}

// gitDiscard needs `confirm: true`: it deletes work that is not saved anywhere.
func (h *dockerHandlers) gitDiscard(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Paths   []string `json:"paths"`
		Confirm bool     `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if !b.Confirm {
		WriteError(w, http.StatusBadRequest, "confirm_required", "discarding cannot be undone; send confirm: true")
		return
	}
	if err := h.Git.Discard(r.Context(), f, b.Paths); err != nil {
		writeFail(w, err)
		return
	}
	slog.Info("git discard", "repo", f.Name, "files", len(b.Paths), "remote", r.RemoteAddr)
	h.afterWrite(w, r, f)
}

func (h *dockerHandlers) gitHunk(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Path    string `json:"path"`
		Index   int    `json:"index"`
		Digest  string `json:"digest"`
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	act := gitrepo.HunkAction(b.Action)
	if act != gitrepo.HunkStage && act != gitrepo.HunkUnstage && act != gitrepo.HunkDiscard {
		WriteError(w, http.StatusBadRequest, "bad_name", "action must be stage, unstage or discard")
		return
	}
	if act == gitrepo.HunkDiscard && !b.Confirm {
		WriteError(w, http.StatusBadRequest, "confirm_required", "discarding cannot be undone; send confirm: true")
		return
	}
	if err := h.Git.Hunk(r.Context(), f, b.Path, b.Index, b.Digest, act); err != nil {
		writeFail(w, err)
		return
	}
	h.afterWrite(w, r, f)
}

// gitCommit starts `git commit` as a git session: hooks (husky, lint-staged) print
// into it as they run, and a failed hook leaves its output there. 201 with the session.
func (h *dockerHandlers) gitCommitStart(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Message string `json:"message"`
		Amend   bool   `json:"amend"`
		Cols    uint16 `json:"cols"`
		Rows    uint16 `json:"rows"`
	}
	if !decode(w, r, &b) {
		return
	}
	cmd, err := h.Git.CommitSpec(r.Context(), f, b.Message, b.Amend)
	if err != nil {
		writeFail(w, err)
		return
	}
	meta := terminal.Meta{
		Kind: terminal.KindGit, Repo: f.ID, RepoName: f.Name, Tool: "git", Script: "commit",
		Title: cmd.Display, Display: cmd.Display, Dir: f.Dir,
	}
	s, err := h.Terminals.OpenHost(meta, terminal.HostSpec{Argv: cmd.Argv, Dir: cmd.Dir, Env: cmd.Env}, b.Cols, b.Rows)
	if err != nil {
		if cmd.MessageFile != "" {
			_ = os.Remove(cmd.MessageFile)
		}
		switch {
		case errors.Is(err, terminal.ErrAlreadyRunning):
			WriteError(w, http.StatusConflict, "already_running", "a commit is already running in this repository")
		case errors.Is(err, terminal.ErrTooMany), errors.Is(err, terminal.ErrTooManyScripts):
			WriteError(w, http.StatusTooManyRequests, "too_many", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "start_failed", "could not start git")
		}
		return
	}
	if cmd.MessageFile != "" {
		go func() {
			select {
			case <-s.Done():
			case <-time.After(30 * time.Minute):
			}
			_ = os.Remove(cmd.MessageFile)
		}()
	}
	slog.Info("git commit started", "repo", f.Name, "amend", b.Amend, "id", s.ID(), "remote", r.RemoteAddr)
	WriteJSON(w, http.StatusCreated, s.Info())
}

// gitSessions lists the git sessions of one repository (running and finished).
func (h *dockerHandlers) gitSessions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("repo")
	out := []terminal.Info{}
	for _, i := range h.Terminals.List() {
		if i.Kind == terminal.KindGit && i.Repo == id {
			out = append(out, i)
		}
	}
	WriteJSON(w, http.StatusOK, out)
}

// gitIdentity is who commits are made as in this repository.
func (h *dockerHandlers) gitIdentity(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	WriteJSON(w, http.StatusOK, h.Git.Git.Identity(ctx, f.Dir))
}
