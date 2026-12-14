# HTTP API

The web UI uses a JSON API under `/api/v1` and WebSockets under `/ws/v1`. You can script against it.

- **Errors:** `{ "error": { "code": "...", "message": "..." } }`
- **Auth:** once a password exists every route except `/api/v1/health` and `/api/v1/auth/*` needs the session cookie. Mutating requests also need the `X-CSRF-Token` from `GET /api/v1/auth/status` (only returned to a logged-in session) and a same-origin `Origin` (or none, for curl).
- **Context:** `X-Docker-Context: <name>` (or `?context=` for WebSockets) overrides the selected one.

A script example:

```sh
B=http://127.0.0.1:9473
curl -c jar -H 'Content-Type: application/json' -d '{"password":"…"}' $B/api/v1/auth/login
CSRF=$(curl -s -b jar $B/api/v1/auth/status | jq -r .csrf)
curl -b jar -X POST -H "X-CSRF-Token: $CSRF" $B/api/v1/projects/<id>/actions/restart
```

The full list of endpoints, request and response shapes is in the repository:
[doc/05-api.md](https://github.com/mnr73/dock-duck/blob/main/doc/05-api.md).

Without a password and on loopback the API is open (no cookie needed), as before.

`GET /api/v1/health` also says which build answers (`"mode": "server"` or `"desktop"`), `GET /api/v1/about` returns the version, the links and, in the desktop app, the GTK and WebKit it runs on, and `GET`/`PUT /api/v1/desktop` (desktop app only, 404 in the web server) reads and sets *start at login*. In the desktop app the server listens on a random local port, so scripts need that port; use the web server (`dockduck`) for scripting.

## Packages

Everything under `/api/v1/packages` answers `403 packages_disabled` until the feature is turned on (`PUT /api/v1/settings {"packages_enabled": true}`), and needs the session and CSRF token like any other route. A client names a script only by the ids of the last scan; the server builds the command itself, so a request can never carry one.

| Endpoint | Meaning |
|---|---|
| `GET /packages` | repositories with their packages, tools and scripts, the toolchains found, `path_source` (`shell` or `server`) and `path_problem` |
| `POST /packages/rescan` | scan again |
| `POST /packages/{repo}/{pkg}/{tool}/scripts/{script}/run` | start a script; 201 with a session (`kind: "script"`); 409 `already_running`, 422 `not_installed` or `not_runnable`, 429 `too_many` |
| `POST /packages/{repo}/{pkg}/{tool}/install` | the tool's dependency install |
| `GET /packages/running` | script sessions, running and finished |
| `POST /packages/running/{id}/stop` | Ctrl+C for the whole process tree; 202, or 200 when it already ended |
| `WebSocket /ws/v1/terminals/{id}` | the output and keyboard of a session (the same socket as container terminals) |

## Git

Reads are always allowed. Every write answers `403 git_read_only` until `PUT /api/v1/settings {"git_write_enabled": true}`. A write answers with `{changes, repo}`: the fresh change list and overview row.

| Route | |
|---|---|
| `GET /git` | every repository: branch, upstream ↑↓, changes, last commit, state |
| `GET /git-env` | what Settings → Git shows: git version, identity, ssh agent and key names, known hosts |
| `GET /git/{repo}` | one repository: changes, branches, stashes, remotes |
| `GET /git/{repo}/diff?kind=unstaged\|staged\|untracked&path=…` | one file's diff with its `digest` |
| `GET /git/{repo}/log?skip=&limit=&rev=&remotes=0` | a page of history (topological, stashes left out) with parents and refs |
| `GET /git/{repo}/search?q=&rev=&remotes=0` | `{hashes, truncated}`: commits whose message or author contains `q` (literal, case-insensitive) or whose hash starts with it, in graph order |
| `GET /git/{repo}/commits/{sha}` | one commit with body, committer and changed files |
| `GET /git/{repo}/compare?from=&to=&mode=` | commits only in `to` and only in `from`; files since the merge base, or with `mode=direct` the two as they are |
| `GET /git/{repo}/merge-preview?from=` | what merging into HEAD would do: up to date, fast-forward or merge commit, and the files that would conflict (nothing is changed to find out) |
| `GET /git/{repo}/identity` | `user.name` / `user.email` git commits with |
| `GET /git/{repo}/files?rev=` | `{rev, files[]}`: every file of the revision (default `HEAD`), from the object store |
| `GET /git/{repo}/file-log?path=&rev=&skip=&limit=` | `{commits[{…commit, path, old_path?, added, removed}], more}`: the commits that touched a file, following renames |
| `GET /git/{repo}/blame?path=&rev=` | `{path, rev, lines[{hash, orig, text}], commits{hash: {author, email, time, subject, path?, boundary?}}, binary?, truncated?}`; 404 `not_in_rev` |
| `GET /git/{repo}/activity?weeks=&rev=` | `{since, weeks[], total, contributors[], weekdays[7], hours[24]}`: non-merge commits per week (Monday UTC), per author |
| `POST /git/{repo}/stage` / `unstage` | `{paths: [...]}` or `{all: true}` |
| `POST /git/{repo}/discard` | `{paths, confirm: true}`; an untracked file is deleted |
| `POST /git/{repo}/hunk` | `{path, index, digest, action: stage\|unstage\|discard}`; 409 `stale` when the file changed since that diff |
| `POST /git/{repo}/commit` | `{message, amend}`; 201 with a session (`kind: "git"`) whose output shows the hooks; 422 `cannot_commit` (nothing staged, empty message, conflicts, no identity), 409 `already_running` |
| `POST /git/{repo}/checkout` | `{branch, stash?, carry?, detach?}`; 409 `dirty` with uncommitted changes unless `stash` (saved first) or `carry` (git keeps them); a remote branch becomes a tracking local branch |
| `POST /git/{repo}/branches` | `{name, from?, checkout?}`; 409 `exists` |
| `POST /git/{repo}/branches/rename` | `{from, to}` |
| `POST /git/{repo}/branches/delete` | `{name, confirm?}`; 409 `not_merged` unless `confirm` is the branch name |
| `POST /git/{repo}/stash` | `{message, untracked}` |
| `POST /git/{repo}/stash/action` | `{action: apply\|pop\|drop, index, hash, confirm}` (`confirm: true` for drop); 409 `stale` if `stash@{index}` is no longer `hash` |
| `POST /git/{repo}/reset` | `{sha, mode: soft\|mixed\|hard, confirm}`; `sha` is a whole hash; `hard` needs `confirm` = its first 7 characters (409 `confirm`) |
| `POST /git/{repo}/tags` | `{name, at?, message?}`: a tag at a commit or HEAD (annotated with a message) |
| `POST /git/{repo}/tags/delete` | `{name, confirm}`: deletes a local tag, the name typed back |
| `POST /git/{repo}/remotes` | `{name, url, push?: []}`: adds a remote; `push` lists push URLs (git pushes to each) |
| `POST /git/{repo}/remotes/edit` | `{name, new_name?, url, push: []}`: rename, set the URL and the push URLs |
| `POST /git/{repo}/remotes/remove` | `{name, confirm}`: removes a remote, the name typed back |
| `POST /git/{repo}/abort` | ends the merge / rebase / cherry-pick / revert in progress |
| `POST /git/{repo}/run/{op}` | `op` = `fetch`, `pull`, `push`, `push-tag`, `delete-remote-tag`, `merge`, `rebase`, `continue`, `cherry-pick`, `revert`, `shell`; body `{rebase?, force?, follow_tags?, rev?, remote?, tag?, mode?, message?, cols?, rows?}` (merge `mode`: `ff-only`, `no-ff`, `squash`); 201 with a session; 409 `already_running`, `dirty`; 422 `cannot_run` (no upstream, no remote, detached, nothing in progress) |
| `POST /git-fetch-all` | `{results: [{id, ok, error?}]}`; fetches every repository without a terminal; failures show as `fetch_error` in `GET /git` |
| `GET /git/{repo}/sessions` | that repository's git sessions (commit, commands, terminals) |

The full contract is in [doc/05-api.md](https://github.com/mnr73/dock-duck/blob/main/doc/05-api.md).
