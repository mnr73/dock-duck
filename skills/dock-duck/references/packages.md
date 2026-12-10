# Packages: scripts of repositories

A second workspace (top tab). **Off by default.** Source of truth for behaviour: https://mnr73.github.io/dock-duck/guide/packages

## Turn it on or off

UI: the button on the Packages tab, or Settings -> Packages. API: `PUT /api/v1/settings {"packages_enabled": true}` (CSRF token needed with a password). Config key: `settings.packages_enabled`. Off ends every running script.

## What is found

Repositories = nearest `.git` below a root, to the same scan depth as Compose projects. Per package directory: `package.json` (manager from `packageManager`, else lock file, else the workspace's, else npm), `composer.json`, `artisan`, `Makefile`, `Cargo.toml`, `go.mod`, `pubspec.yaml`, `pyproject.toml` (uv/poetry only; pip entry points are listed but not runnable). Skipped: `node_modules`, `vendor`, `target`, `dist`, `build`, `venv`, `__pycache__`, `Pods`, hidden folders. Scanning reads files only.

## Running

Click Run (a PTY on the host). Output survives reload. Stop = SIGINT to the group, SIGTERM after 5 s, SIGKILL after 5 s more, plus children that left the group (Linux, via the `DOCKDUCK_RUN` env marker). One run per script, 8 at a time. Closing a running tab ends it. A server restart ends everything.

## Security rules for an agent

- Never turn it on for the user unasked.
- The client never sends a command: it sends ids from `GET /packages`. Script names must match `^[A-Za-z0-9][A-Za-z0-9:_.\-/@]{0,99}$` to be runnable.
- Scripts inherit the user's login-shell PATH (`$SHELL -ilc` once, 8 s); on failure the server's PATH is used and `path_problem` says why.

## Common errors

| Answer | Meaning |
|---|---|
| 403 `packages_disabled` | switch is off |
| 422 `not_installed` | the program (named in the message) is not on the PATH scripts use |
| 422 `not_runnable` | unusual name, or a pip entry point |
| 404 `script_not_found` | removed or renamed since the scan: rescan |
| 409 `already_running` | stop it first |
| 429 `too_many` | 8 scripts or 16 sessions already |
