package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"dockduck/internal/gitrepo"
	"dockduck/internal/terminal"
)

// opsFail maps the refusals of phase-20 commands; the rest goes to writeFail.
func opsFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, gitrepo.ErrDirty):
		WriteError(w, http.StatusConflict, "dirty", "you have uncommitted changes: stash them, take them along, or commit first")
	case errors.Is(err, gitrepo.ErrNotMerged):
		WriteError(w, http.StatusConflict, "not_merged", err.Error())
	case errors.Is(err, gitrepo.ErrBranchExists), errors.Is(err, gitrepo.ErrTagExists), errors.Is(err, gitrepo.ErrRemoteExists):
		WriteError(w, http.StatusConflict, "exists", err.Error())
	case errors.Is(err, gitrepo.ErrNoUpstream), errors.Is(err, gitrepo.ErrNoRemote),
		errors.Is(err, gitrepo.ErrDetached), errors.Is(err, gitrepo.ErrNothingInProgress):
		WriteError(w, http.StatusUnprocessableEntity, "cannot_run", err.Error())
	case errors.Is(err, gitrepo.ErrConfirm):
		WriteError(w, http.StatusConflict, "confirm", err.Error())
	case errors.Is(err, gitrepo.ErrNotOwned):
		WriteError(w, http.StatusForbidden, "not_owned", "this repository belongs to another user")
	default:
		writeFail(w, err)
	}
}

// afterOp answers a quick command with the repository's fresh detail.
func (h *dockerHandlers) afterOp(w http.ResponseWriter, r *http.Request) {
	h.gitRepoDetail(w, r)
}

func (h *dockerHandlers) gitCheckout(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b gitrepo.CheckoutOptions
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.Checkout(r.Context(), f, b); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitBranchCreate(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name     string `json:"name"`
		From     string `json:"from"`
		Checkout bool   `json:"checkout"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.CreateBranch(r.Context(), f, b.Name, b.From, b.Checkout); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitBranchRename(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.RenameBranch(r.Context(), f, b.From, b.To); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

// gitBranchDelete: a branch that is not merged needs `confirm` equal to its name
// (the user typed it).
func (h *dockerHandlers) gitBranchDelete(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name    string `json:"name"`
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	force := b.Confirm != "" && b.Confirm == b.Name
	if err := h.Git.DeleteBranch(r.Context(), f, b.Name, force); err != nil {
		opsFail(w, err)
		return
	}
	slog.Info("git branch deleted", "repo", f.Name, "branch", b.Name, "force", force, "remote", r.RemoteAddr)
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitStashSave(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Message   string `json:"message"`
		Untracked bool   `json:"untracked"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.StashSave(r.Context(), f, b.Message, b.Untracked); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

// gitStashAction: apply, pop or drop; `hash` must still be what stash@{index} is.
// Drop needs `confirm: true`.
func (h *dockerHandlers) gitStashAction(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Action  string `json:"action"`
		Index   int    `json:"index"`
		Hash    string `json:"hash"`
		Confirm bool   `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Action == "drop" && !b.Confirm {
		WriteError(w, http.StatusBadRequest, "confirm_required", "dropping a stash cannot be undone; send confirm: true")
		return
	}
	if err := h.Git.StashAction(r.Context(), f, b.Action, b.Index, b.Hash); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitAbort(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	if err := h.Git.Abort(r.Context(), f); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitReset(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Sha     string `json:"sha"`
		Mode    string `json:"mode"`
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.Reset(r.Context(), f, b.Sha, b.Mode, b.Confirm); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitTagCreate(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name    string `json:"name"`
		At      string `json:"at"`
		Message string `json:"message"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.CreateTag(r.Context(), f, b.Name, b.At, b.Message); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitTagDelete(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name    string `json:"name"`
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Confirm != b.Name {
		WriteError(w, http.StatusConflict, "confirm", "type the tag name to delete it")
		return
	}
	if err := h.Git.DeleteTag(r.Context(), f, b.Name); err != nil {
		opsFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitRemoteAdd(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b gitrepo.RemoteEdit
	if !decode(w, r, &b) {
		return
	}
	if err := h.Git.AddRemote(r.Context(), f, b); err != nil {
		remoteFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitRemoteEdit(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name string `json:"name"`
		gitrepo.RemoteEdit
		NewName string `json:"new_name"`
	}
	if !decode(w, r, &b) {
		return
	}
	e := b.RemoteEdit
	e.Name = b.NewName
	if e.Name == "" {
		e.Name = b.Name
	}
	if err := h.Git.EditRemote(r.Context(), f, b.Name, e); err != nil {
		remoteFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func (h *dockerHandlers) gitRemoteRemove(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	var b struct {
		Name    string `json:"name"`
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &b) {
		return
	}
	if b.Confirm != b.Name {
		WriteError(w, http.StatusConflict, "confirm", "type the remote name to remove it")
		return
	}
	if err := h.Git.RemoveRemote(r.Context(), f, b.Name); err != nil {
		remoteFail(w, err)
		return
	}
	h.afterOp(w, r)
}

func remoteFail(w http.ResponseWriter, err error) {
	if errors.Is(err, gitrepo.ErrBadURL) {
		WriteError(w, http.StatusBadRequest, "bad_url", err.Error())
		return
	}
	opsFail(w, err)
}

// gitRun starts a long command (fetch, pull, push, merge, rebase, continue, shell)
// as a git session. One command at a time per repository; shells are separate.
func (h *dockerHandlers) gitRun(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	op := gitrepo.Op(r.PathValue("op"))
	var b struct {
		gitrepo.OpOptions
		Cols uint16 `json:"cols"`
		Rows uint16 `json:"rows"`
	}
	if !decode(w, r, &b) {
		return
	}
	cmd, err := h.Git.OpSpec(r.Context(), f, op, b.OpOptions)
	if err != nil {
		opsFail(w, err)
		return
	}
	script := "op"
	if op == gitrepo.OpShell {
		// every shell is its own session; a second one is fine
		script = "shell-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	} else {
		for _, i := range h.Terminals.List() {
			if i.Kind == terminal.KindGit && i.Repo == f.ID && i.State == "running" && i.Tool == "git" {
				WriteError(w, http.StatusConflict, "already_running", "another git command is running in this repository: "+i.Title)
				return
			}
		}
	}
	tool := "git"
	if op == gitrepo.OpShell {
		tool = "shell"
	}
	meta := terminal.Meta{
		Kind: terminal.KindGit, Repo: f.ID, RepoName: f.Name, Tool: tool, Script: script,
		Title: cmd.Display, Display: cmd.Display, Dir: f.Dir,
	}
	s, err := h.Terminals.OpenHost(meta, terminal.HostSpec{Argv: cmd.Argv, Dir: cmd.Dir, Env: cmd.Env}, b.Cols, b.Rows)
	if err != nil {
		switch {
		case errors.Is(err, terminal.ErrAlreadyRunning):
			WriteError(w, http.StatusConflict, "already_running", "this command is already running in this repository")
		case errors.Is(err, terminal.ErrTooMany), errors.Is(err, terminal.ErrTooManyScripts):
			WriteError(w, http.StatusTooManyRequests, "too_many", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "start_failed", "could not start it")
		}
		return
	}
	slog.Info("git command started", "repo", f.Name, "op", op, "id", s.ID(), "remote", r.RemoteAddr)
	WriteJSON(w, http.StatusCreated, s.Info())
}

// gitFetchAll fetches every repository without a terminal (a key with a passphrase
// fails there and the row shows "fetch failed"), then answers the fresh overview.
func (h *dockerHandlers) gitFetchAll(w http.ResponseWriter, r *http.Request) {
	res, err := h.Git.FetchAll(r.Context())
	if err != nil {
		gitFail(w, err)
		return
	}
	failed := 0
	for _, x := range res {
		if !x.OK {
			failed++
		}
	}
	slog.Info("git fetch all", "repos", len(res), "failed", failed, "remote", r.RemoteAddr)
	WriteJSON(w, http.StatusOK, map[string]any{"results": res})
}
