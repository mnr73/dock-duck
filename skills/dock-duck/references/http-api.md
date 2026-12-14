# HTTP API

Base `/api/v1`, JSON. Errors: `{"error":{"code":"...","message":"..."}}`. Once a password exists everything except `/api/v1/health` and `/api/v1/auth/*` needs the session cookie (401 `unauthenticated`); non-GET also needs `X-CSRF-Token` (403 `bad_csrf`) and a same-origin `Origin` or none. Context: header `X-Docker-Context` or `?context=`.

```sh
B=http://127.0.0.1:9473
curl -c jar -H 'Content-Type: application/json' -d '{"password":"..."}' $B/api/v1/auth/login
CSRF=$(curl -s -b jar $B/api/v1/auth/status | jq -r .csrf)
curl -b jar -X POST -H "X-CSRF-Token: $CSRF" $B/api/v1/projects/<id>/actions/restart
```

| Area | Endpoints |
|---|---|
| Health, auth | `GET /health`; `GET /auth/status`, `POST /auth/setup|login|logout|password` |
| Contexts | `GET /contexts`, `PUT /contexts/selected {name}` (no create/delete) |
| Roots | `GET/POST /roots`, `DELETE /roots/{id}`, `POST /roots/rescan` |
| Projects | `GET /projects`, `GET /projects/{id}`, `/stats`, `/down-preview`, `/services/{svc}` |
| Actions | `POST /projects/{id}/actions/{up|down|start|stop|restart|build|pull}` body `{services?, volumes?, remove_orphans?, build?, no_cache?, pull?}`; 202 `{job_id}`; 409 `busy` while one runs; `down` takes no services, `volumes:true` only deliberately |
| Jobs | `GET /jobs`, `GET /jobs/{id}`, WebSocket `/ws/v1/jobs/{id}` |
| Logs | WebSocket `/ws/v1/projects/{id}/logs`, `GET /projects/{id}/logs/download` |
| Files | `GET /projects/{id}/files`, `GET|PUT /files/{fid}` (`If-Match` etag), `POST /files/{fid}/validate`, `GET /projects/{id}/env?reveal=1` |
| Terminal | `POST /projects/{id}/terminals`, `GET /terminals`, `DELETE /terminals/{id}`, WebSocket `/ws/v1/terminals/{id}` |
| Ports | `GET /ports` |
| Registries | `GET /registries`, `POST /registries/login|logout` |
| Settings | `GET|PUT /settings` (partial: `default_context`, `sync_cli`, `scan_depth`) |
| Update | `GET /update[?refresh=1]` (`command` = what to run), `POST /update/install` (422 in the desktop app) |
| About | `GET /about` (version, `mode` server/desktop, links, `update_command`, `runtime`), `GET /health` has `mode` too |
| Desktop app only | `GET /desktop`, `PUT /desktop {autostart}` (404 in the web server) |
| Live events | WebSocket `/ws/v1/events` |

Full contract: https://github.com/mnr73/dock-duck/blob/main/doc/05-api.md

## Packages (scripts of repositories, off by default)

Behind `settings.packages_enabled` (`PUT /settings {"packages_enabled": true}`); otherwise every route below is `403 packages_disabled`. The client sends only ids from the last scan, never a command.

| Endpoint | Meaning |
|---|---|
| `GET /packages`, `POST /packages/rescan` | repos, packages, tools, scripts, `toolchains`, `path_source`, `path_problem` |
| `POST /packages/{repo}/{pkg}/{tool}/scripts/{script}/run` | 201 session `kind:"script"`; 409 `already_running`; 422 `not_installed` / `not_runnable`; 429 `too_many` |
| `POST /packages/{repo}/{pkg}/{tool}/install` | dependency install |
| `GET /packages/running`, `POST /packages/running/{id}/stop` | script sessions; Ctrl+C for the tree |
| WebSocket `/ws/v1/terminals/{id}` | output and keys, as for container terminals |

## Git

Reads always work. Writes answer `403 git_read_only` until `PUT /api/v1/settings {"git_write_enabled": true}`; each write answers `{changes, repo}`.

```sh
B=http://127.0.0.1:9473/api/v1; H=(-H "X-CSRF-Token: $CSRF" -b jar -H 'Content-Type: application/json')
curl -s $B/git | jq '.repos[] | {name, branch, ahead, behind, changed}'
curl -s "$B/git/$REPO/diff?kind=unstaged&path=app/Models/User.php" | jq -r .digest
curl -s "${H[@]}" -X POST $B/git/$REPO/stage   -d '{"paths":["app/Models/User.php"]}'
curl -s "${H[@]}" -X POST $B/git/$REPO/hunk    -d '{"path":"app/Models/User.php","index":0,"digest":"<digest>","action":"stage"}'
curl -s "${H[@]}" -X POST $B/git/$REPO/discard -d '{"paths":["tmp.txt"],"confirm":true}'
curl -s "${H[@]}" -X POST $B/git/$REPO/commit  -d '{"message":"Fix totals","amend":false}'   # 201 + session; output on /ws/v1/terminals/{id}
```

`hunk` answers 409 `stale` when the file changed since that diff (nothing applied). `commit` answers 422 `cannot_commit` for nothing staged / empty message / conflicts / no `user.name`.

Everyday commands (same switch). Quick ones answer the repository detail; long ones are 201 + a `git` session (output on `/ws/v1/terminals/{id}`; ssh prompts appear there).

```sh
curl -s "${H[@]}" -X POST $B/git/$REPO/checkout -d '{"branch":"develop","stash":true}'   # 409 dirty without stash/carry
curl -s "${H[@]}" -X POST $B/git/$REPO/branches -d '{"name":"fix/vat","from":"main","checkout":true}'
curl -s "${H[@]}" -X POST $B/git/$REPO/branches/delete -d '{"name":"old","confirm":"old"}'  # confirm only needed when unmerged
curl -s "${H[@]}" -X POST $B/git/$REPO/stash -d '{"message":"wip","untracked":true}'
curl -s "${H[@]}" -X POST $B/git/$REPO/run/pull -d '{"rebase":false}'      # fetch|pull|push|merge|rebase|continue|cherry-pick|revert|shell
curl -s "${H[@]}" -X POST $B/git/$REPO/run/push -d '{"force":true}'        # --force-with-lease; ask the user first
curl -s "${H[@]}" -X POST $B/git/$REPO/abort
curl -s "${H[@]}" -X POST $B/git-fetch-all | jq '.results[] | select(.ok|not)'
```

`merge`/`rebase` take `rev` (a branch); `cherry-pick`/`revert` and `reset` take a whole commit hash. A hard reset needs `confirm` = the hash's first 7 characters. One command per repository at a time (409 `already_running`).

Reading (always allowed, committed content only):

```sh
curl -s "$B/git/$REPO/files" | jq '.files | length'
curl -s "$B/git/$REPO/blame?path=app/Models/User.php" | jq '.lines[9] as $l | .commits[$l.hash] | {author, subject}'   # who changed line 10
curl -s "$B/git/$REPO/file-log?path=app/Models/User.php" | jq '.commits[] | {short, subject, path, old_path}'
curl -s "$B/git/$REPO/activity?weeks=26" | jq '{total, top: .contributors[0]}'
```
