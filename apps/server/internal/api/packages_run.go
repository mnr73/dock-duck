package api

import (
	"errors"
	"log/slog"
	"net/http"

	"dockduck/internal/packages"
	"dockduck/internal/terminal"
)

type runBody struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// runScript starts a script of a repository. The client names it only by ids from the
// last scan; the command line is built on the server from what it detected.
func (h *dockerHandlers) runScript(w http.ResponseWriter, r *http.Request) {
	h.startPackageCommand(w, r, packages.Ref{
		Repo: r.PathValue("repo"), Package: r.PathValue("pkg"),
		Tool: r.PathValue("tool"), Script: r.PathValue("script"),
	})
}

// installPackage runs the dependency install of one tool of a package.
func (h *dockerHandlers) installPackage(w http.ResponseWriter, r *http.Request) {
	h.startPackageCommand(w, r, packages.Ref{
		Repo: r.PathValue("repo"), Package: r.PathValue("pkg"),
		Tool: r.PathValue("tool"), Install: true,
	})
}

func (h *dockerHandlers) startPackageCommand(w http.ResponseWriter, r *http.Request, ref packages.Ref) {
	var body runBody
	if r.ContentLength != 0 && !decode(w, r, &body) {
		return
	}
	cmd, err := h.Packages.Resolve(r.Context(), ref)
	var missing *packages.NotInstalledError
	switch {
	case errors.As(err, &missing):
		WriteError(w, http.StatusUnprocessableEntity, "not_installed", err.Error())
		return
	case errors.Is(err, packages.ErrNotRunnable):
		WriteError(w, http.StatusUnprocessableEntity, "not_runnable", err.Error())
		return
	case errors.Is(err, packages.ErrNotFound):
		WriteError(w, http.StatusNotFound, "script_not_found", err.Error())
		return
	case err != nil:
		WriteError(w, http.StatusInternalServerError, "resolve_failed", "could not prepare the command")
		return
	}
	meta := terminal.Meta{
		Repo: cmd.Repo, RepoName: cmd.RepoName, Package: cmd.Package, Tool: cmd.Tool,
		Script: cmd.Script, Title: cmd.Title, Display: cmd.Display, Dir: cmd.Dir,
	}
	s, err := h.Terminals.OpenHost(meta, terminal.HostSpec{Argv: cmd.Argv, Dir: cmd.Dir, Env: cmd.Env}, body.Cols, body.Rows)
	switch {
	case errors.Is(err, terminal.ErrAlreadyRunning):
		WriteError(w, http.StatusConflict, "already_running", err.Error())
		return
	case errors.Is(err, terminal.ErrTooMany), errors.Is(err, terminal.ErrTooManyScripts):
		WriteError(w, http.StatusTooManyRequests, "too_many", err.Error())
		return
	case err != nil:
		WriteError(w, http.StatusInternalServerError, "start_failed", "could not start the command")
		return
	}
	slog.Info("script started", "id", s.ID(), "repo", cmd.RepoName, "tool", cmd.Tool, "script", cmd.Script, "remote", r.RemoteAddr)
	WriteJSON(w, http.StatusCreated, s.Info())
}

// stopScript is Ctrl+C for a running script: SIGINT, then SIGTERM, then SIGKILL, for
// its whole process tree. The session stays listed (with its output) until closed.
func (h *dockerHandlers) stopScript(w http.ResponseWriter, r *http.Request) {
	s, ok := h.Terminals.Get(r.PathValue("id"))
	if !ok || s.Info().Kind != terminal.KindScript {
		WriteError(w, http.StatusNotFound, "not_found", "no such script session")
		return
	}
	if !s.Stop() {
		// nothing to stop: it has ended already
		WriteJSON(w, http.StatusOK, s.Info())
		return
	}
	slog.Info("script stop requested", "id", s.ID(), "remote", r.RemoteAddr)
	WriteJSON(w, http.StatusAccepted, s.Info())
}

// scriptSessions lists only the script sessions (the Packages page's running list).
func (h *dockerHandlers) scriptSessions(w http.ResponseWriter, _ *http.Request) {
	out := []terminal.Info{}
	for _, i := range h.Terminals.List() {
		if i.Kind == terminal.KindScript {
			out = append(out, i)
		}
	}
	WriteJSON(w, http.StatusOK, out)
}
