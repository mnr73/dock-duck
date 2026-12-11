package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"dockduck/internal/gitrepo"
)

// GitLens-style reading (phase 21): file history, blame, files, activity. Reads only,
// always allowed, through the same safe reader as the rest of the Git tab.

func readFail(w http.ResponseWriter, err error) {
	if errors.Is(err, gitrepo.ErrNotInRev) {
		WriteError(w, http.StatusNotFound, "not_in_rev", "this file does not exist in that revision")
		return
	}
	gitFail(w, err)
}

func (h *dockerHandlers) gitFileLog(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	skip, _ := strconv.Atoi(q.Get("skip"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	res, err := h.Git.Git.FileLog(r.Context(), f.Dir, q.Get("path"), q.Get("rev"), skip, limit)
	if err != nil {
		readFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}

func (h *dockerHandlers) gitBlame(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.Git.Git.FileBlame(r.Context(), f.Dir, q.Get("path"), q.Get("rev"))
	if err != nil {
		readFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}

func (h *dockerHandlers) gitFiles(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	res, err := h.Git.Git.Files(r.Context(), f.Dir, r.URL.Query().Get("rev"))
	if err != nil {
		readFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}

func (h *dockerHandlers) gitActivity(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	weeks, _ := strconv.Atoi(q.Get("weeks"))
	res, err := h.Git.Git.Activity(r.Context(), f.Dir, q.Get("rev"), weeks, time.Now())
	if err != nil {
		readFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}

func (h *dockerHandlers) gitMergePreview(w http.ResponseWriter, r *http.Request) {
	f, ok := h.gitRepo(w, r)
	if !ok {
		return
	}
	res, err := h.Git.Git.PreviewMerge(r.Context(), f.Dir, r.URL.Query().Get("from"))
	if err != nil {
		readFail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, res)
}
