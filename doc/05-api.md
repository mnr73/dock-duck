# 05 — API contract (draft)

Base: `/api/v1` (JSON). Auth: session cookie + `X-CSRF-Token` on mutating requests. Errors: `{ "error": { "code": "string", "message": "string" } }`.
Context selection: header `X-Docker-Context: <name>` or query `?context=<name>` (for WebSockets), falling back to the saved selection / default. `GET /health` → `{ok, version, home}`.

## Auth
| | |
|---|---|
| `GET /auth/status` | `{configured, required, authenticated, setup_here, csrf?}` (public; `csrf` only for a logged-in browser) |
| `POST /auth/setup {password}` | first password, loopback clients only; 409 if one exists; 400 `weak_password` |
| `POST /auth/login {password}` | 401 `bad_credentials`, 429 `locked` / `busy` with `Retry-After` |
| `POST /auth/logout` | needs the CSRF token |
| `POST /auth/password {current, next}` | ends all other sessions, returns a fresh session |

Everything under `/api/` and `/ws/` except `/api/v1/health` and `/api/v1/auth/*` needs the session cookie once a password exists (401 `unauthenticated`); state-changing requests also need `X-CSRF-Token` (403 `bad_csrf`). Without a password and on loopback the API stays open.

## Registries
| | |
|---|---|
| `GET /registries` | `{config_path, store, plaintext, entries[{server,name,hub,username?,store}]}`: never a secret |
| `POST /registries/login {server?, username, password}` | `server` empty = Docker Hub; 422 `registry_refused` carries docker's message |
| `POST /registries/logout {server?}` | 204 |

## Contexts
| | |
|---|---|
| `GET /contexts` | `[{name, description, endpoint, current, available, error?}]` |
| `PUT /contexts/selected` | `{name}` — switch (app-level; `sync_cli:true` in settings also runs `docker context use`). No create/delete endpoints by design. |

## Roots & projects
| | |
|---|---|
| `GET /roots`, `POST /roots {path}`, `DELETE /roots/{id}` | |
| `POST /roots/rescan` | returns discovered count |
| `GET /projects` | `[{id,name,dir,files[],env_file?,root?,status,running,total}]` (status: running/partial/stopped/unknown; `root` empty = known only to Docker). `POST /roots` → 201 `{root,projects}`, 409 duplicate, 400 non-absolute/nonexistent path. |
| `GET /projects/{id}` | `{project, services[{name,image,status,health?,buildable,ports[],containers[{id,name,state,status,health?,exit_code,image,ports[]}]}], config_error, active_job?}` |
| `GET /projects/{id}/down-preview` | `{project, containers[], networks[], volumes[]}` removed by `down` / `down -v` |
| `GET /projects/{id}/services/{svc}` | trimmed inspect of the service's containers (no env vars) |
| `GET /projects/{id}/stats` | `{<container id>: {cpu_percent, mem_usage, mem_percent}}`, running containers, cached 3 s |
| `POST /projects/{id}/actions/{up|down|start|stop|restart|build|pull}` | body `{services?[], volumes?, remove_orphans?, build?, no_cache?, pull?}` → 202 `{job_id, job}`; 409 `busy` if the project has a running job; 400 on unknown action/bad names; `down` takes no services; project-wide `pull` adds `--ignore-buildable`; `build` honours `no_cache` / `pull` |
| `GET /projects/{id}/services/{svc}` | inspect |

## Files
| | |
|---|---|
| `GET /projects/{id}/files` | compose files + env |
| `GET /projects/{id}/files/{fid}` | `{content, etag}` |
| `PUT /projects/{id}/files/{fid}` | `{content}` + `If-Match: etag`; 409 on conflict |
| `POST /projects/{id}/files/{fid}/validate` | `{ok, errors[]}` |
| `GET /projects/{id}/env?reveal=0|1` | structured env, secrets masked unless `reveal` |

## Ports, jobs, registries, settings
| | |
|---|---|
| `GET /projects/{id}/logs/download?services=&since=&tail=` | plain-text attachment of the log history |
| `GET /ports` | `[{host_ips[],host_port,container_port,proto,project?,service?,container,container_id,image}]`, running containers only |
| `GET /jobs`, `GET /jobs/{id}` | `{id,project,action,services,status: running|succeeded|failed,error,started_at,ended_at}` |
| `GET /registries` | `[{url,username?,store}]` (never secrets) |
| `POST /registries/login` | `{url,username,secret}` |
| `DELETE /registries/{url}` | logout |
| `GET /settings` | `{default_context, sync_cli, scan_depth, max_scan_depth, packages_enabled, compose_version, config_path}` |
| `PUT /settings` | any subset of `default_context` ("" = last used; must exist), `sync_cli`, `packages_enabled` (see Packages), `scan_depth` (1–8; a change rescans); 400 `invalid_scan_depth` / `invalid_context`. Theme, accent, density and terminal defaults are per browser and not part of the API |

## WebSocket (`/ws/v1`)
| Path | Direction / frames |
|---|---|
| `/events` | server→client JSON: `{type:"container", action, project, service, ...}` |
| `/projects/{id}/logs?services=a,b&tail=500\|all&since=15m` | server→client JSON arrays `[{s,t,m}]` (batched), then `{"type":"end","error"?}` |
| `/projects/{id}/exec?service=app&user=1000&cmd=...&cols=&rows=` | binary = PTY bytes both ways; text = `{"type":"resize","cols":,"rows":}` |
| `/jobs/{id}` | server→client output lines, then `{type:"done",ok:bool}` |

## Files (Phase 6)

| Method | Path | Notes |
|---|---|---|
| GET | `/projects/{id}/files` | `[{id,kind,name,path,exists}]`: `compose-0..N` in merge order, then `env` |
| GET | `/projects/{id}/files/{fid}` | `{content,etag,mode,...}`; `env` is masked unless `?reveal=1` (`X-Content-Masked: 1`); `Cache-Control: no-store` |
| PUT | `/projects/{id}/files/{fid}` | body `{content}`, header `If-Match: <etag>` (empty = create a missing `.env`). 409 `conflict`, 413, 422 `not_text`, 400 `masked_value` |
| POST | `/projects/{id}/files/{fid}/validate` | body `{content}` -> `{ok,problems:[{severity,line?,message}]}`; Compose files only |
| GET | `/projects/{id}/env` | structured view: `lines` (masked unless `?reveal=1`), `example` (missing keys), `usage` (`env_file` services, interpolated vars) |

## Terminals (Phase 7)

| Method | Path | Notes |
|---|---|---|
| POST | `/projects/{id}/terminals` | body `{service, container?, user?, shell?, command?, workdir?, cols?, rows?}` -> 201 session info. 409 `not_running`, 429 `too_many` |
| GET | `/terminals` | all sessions |
| DELETE | `/terminals/{id}` | kills the shell and sweeps what it left in the container |
| GET | `/terminals/system` | `{available, name?, reason?}` native terminal |
| POST | `/projects/{id}/terminals/system` | same body; opens the system terminal (loopback only) |
| WS | `/ws/v1/terminals/{id}` | server: TEXT `{"type":"attached","replay":N}`, then one BINARY replay frame, then BINARY output; TEXT `{"type":"exit","code"}` / `taken` / `slow` / `gone`. client: BINARY keyboard bytes, TEXT `{"type":"resize","cols","rows"}` |

## Update
| | |
|---|---|
| `GET /update[?refresh=1]` | `{current, latest, available, url, notes, date, can_install, reason?, managed}`; cached 2 min; once an update is installed: `{installed, current}`; 502 `update_check_failed` if GitHub cannot be reached |
| `POST /update/install` | downloads, verifies the checksum and replaces the binary, answers `{installed, restart: "self"|"service"}`, then the process restarts; 422 `update_failed` (dev build, not writable, checksum mismatch, already latest), 409 if one was already installed |

## Packages
Off until `packages_enabled` is true in Settings: every route below answers **403 `packages_disabled`** while it is off (read per request, no restart). Scripts will run on the host as the DockDuck user, which is why it is opt-in. A scan only reads files and runs the fixed `<tool> --version` probes; it never runs repository code.

| | |
|---|---|
| `GET /packages` | `{repos[], tool_counts{tool: repos}, toolchains[{bin, installed, version?}], scanned_at, roots}`. Scanned lazily on the first call and again when the roots or the scan depth change. No list is ever `null` |
| `POST /packages/rescan` | scans again and probes the toolchains again; same body |
| `GET /packages/{repo}` | one repository; 404 `repo_not_found` |

A **repo** is `{id, name, dir, root, git, branch?, tools[], script_count, packages[]}`: the nearest `.git` below the root (no `.git`: the directory itself). Each **package** `{id, dir, rel, tools[]}` is a directory with a marker file (`rel` `"."` = the repository top; a monorepo has several). Each **tool** is `{id, label, file, manager?, info?, bin, installed, install?, scripts[], problem?, note?}` with `id` one of `npm` (Node; `label` is the manager: npm/pnpm/yarn/bun), `composer`, `artisan`, `python` (uv/poetry/pip), `flutter`, `dart`, `cargo`, `go`, `make`. A **script** is `{name, label, command, body?, runnable}`: `command` is shown to the user, nothing else about how it runs is sent. A broken manifest gives `problem` and no scripts; a program that is not installed gives `installed:false` (data, not an error).

The Node manager is the package's own `packageManager` field, then its own lockfile, then the same two at its workspace root (inside the repository), then npm. Make targets are read from the file text, Artisan and Flutter/Rust/Go commands are fixed lists.

### Running scripts
All of these are behind `packages_enabled` too (403 `packages_disabled`). The client names a script **only by ids from the last scan**; the server builds the command from what it detected and fixed templates, re-reading the package's files first, so a script that was removed since the scan cannot run. A request body or URL segment can never carry a command: unusual names are listed but not runnable.

| | |
|---|---|
| `POST /packages/{repo}/{pkg}/{tool}/scripts/{script}/run` | body optional `{cols, rows}`. 201 session info (`kind:"script"`, `display`, `repo`, `package`, `tool`, `script`, `title`, `dir`, `state`). 404 `script_not_found`, 422 `not_runnable` (pip entry point, unusual name) or `not_installed` (names the program), 409 `already_running` (the same script), 429 `too_many` (8 scripts at once, 16 sessions) |
| `POST /packages/{repo}/{pkg}/{tool}/install` | the tool's dependency install (`pnpm install`, `composer install`, `cargo fetch`, ...); same answers; the script name is `install` |
| `GET /packages/running` | the script sessions (running and recently finished) |
| `POST /packages/running/{id}/stop` | Ctrl+C for the whole process tree. 202 while it ends, 200 when it already ended, 404 for an unknown or non-script session |
| `GET /ws/v1/terminals/{id}` | the output and keyboard of a script, the same socket as container terminals (replay after reload, one viewer at a time, colours, interactive input) |
| `GET /terminals`, `DELETE /terminals/{id}` | list every session (the `kind` field is `exec` or `script`) and close one (kills what is left) |

Stop sends SIGINT to the process group, SIGTERM after 5 s, SIGKILL after another 5 s, and also ends processes that left the group (`setsid`, daemons) by their `DOCKDUCK_RUN` environment marker (Linux). Exit code is the shell's: 130 after Ctrl+C, 128+n for a signal. A closed session or a stopping server ends the tree too.

Scripts run with the PATH of the user's interactive login shell, asked **once** (`$SHELL -ilc`, 8 s limit, cached), falling back to the server's PATH; the same PATH decides which tools count as installed. The service manager's variables (`INVOCATION_ID`, `NOTIFY_SOCKET`, ...) are removed from the script's environment.

`GET /packages` and `POST /packages/rescan` also return `path_source` (`"shell"`: the PATH of the user's login shell; `"server"`: DockDuck's own) and, for `"server"`, `path_problem` (why the shell could not be used). `PUT /settings {"packages_enabled": false}` ends and forgets every script session (container shells stay) and is logged.

