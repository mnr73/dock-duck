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

The full contract is in [doc/05-api.md](https://github.com/mnr73/dock-duck/blob/main/doc/05-api.md).
