package api

import (
	"context"
	"net/http"
	"time"

	"dockduck/internal/packages"
)

// requirePackages answers 403 `packages_disabled` until the user turned the feature
// on in Settings. The setting is read per request, so switching it takes effect
// without a restart, and nothing under /packages touches the disk while it is off.
func (h *dockerHandlers) requirePackages(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.Store.Get().Settings.PackagesEnabled {
			WriteError(w, http.StatusForbidden, "packages_disabled",
				"the Packages workspace is off: turn it on in Settings (scripts run on this machine as the DockDuck user)")
			return
		}
		next(w, r)
	}
}

// packagesView is the list answer. Every list is non-nil: a JSON null would blank
// the page (the UI reads .length).
type packagesView struct {
	Repos      []packages.Repo      `json:"repos"`
	ToolCounts map[string]int       `json:"tool_counts"`
	Toolchains []packages.Toolchain `json:"toolchains"`
	ScannedAt  time.Time            `json:"scanned_at"`
	Roots      int                  `json:"roots"`
	// PathSource is where the PATH scripts run with came from: "shell" (the user's
	// login shell) or "server" (DockDuck's own, with PathProblem saying why).
	PathSource  string `json:"path_source"`
	PathProblem string `json:"path_problem,omitempty"`
}

func toView(res packages.Result) packagesView {
	v := packagesView{
		Repos: res.Repos, ToolCounts: res.ToolCounts, Toolchains: res.Toolchains,
		ScannedAt: res.ScannedAt, Roots: res.Roots,
	}
	if v.Repos == nil {
		v.Repos = []packages.Repo{}
	}
	if v.ToolCounts == nil {
		v.ToolCounts = map[string]int{}
	}
	if v.Toolchains == nil {
		v.Toolchains = []packages.Toolchain{}
	}
	return v
}

func (h *dockerHandlers) listPackages(w http.ResponseWriter, r *http.Request) {
	res, err := h.Packages.Get(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "scan_failed", "could not scan the roots")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, h.withPath(r.Context(), toView(res)))
}

// withPath adds where the scripts' PATH came from. Asking can wait for the user's
// shell (a few seconds, once), so it is only done by the list and rescan answers.
func (h *dockerHandlers) withPath(ctx context.Context, v packagesView) packagesView {
	_, v.PathSource, v.PathProblem = h.Packages.PathInfo(ctx)
	return v
}

func (h *dockerHandlers) rescanPackages(w http.ResponseWriter, r *http.Request) {
	res, err := h.Packages.Rescan(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "scan_failed", "could not scan the roots")
		return
	}
	WriteJSON(w, http.StatusOK, h.withPath(r.Context(), toView(res)))
}

func (h *dockerHandlers) getPackageRepo(w http.ResponseWriter, r *http.Request) {
	repo, ok, err := h.Packages.Repo(r.Context(), r.PathValue("repo"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "scan_failed", "could not scan the roots")
		return
	}
	if !ok {
		WriteError(w, http.StatusNotFound, "repo_not_found", "no such repository")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, repo)
}
