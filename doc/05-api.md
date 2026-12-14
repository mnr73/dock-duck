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

## About and the desktop app
| | |
|---|---|
| `GET /health` | `{ok, version, home, mode}`; `mode` is `server` or `desktop` |
| `GET /about` | `{name, version, mode, author, license, repo, releases, issues, docs, os, arch, go, listen, config_path, update_command, runtime{}}`; `runtime` is empty for the web server and holds `gtk`, `webkit`, `display`, `desktop` in the desktop app |
| `GET /desktop`, `PUT /desktop` | **desktop app only** (404 in the web server). `{autostart}`; the PUT body is `{autostart: bool}` and writes or removes `~/.config/autostart/io.github.mnr73.dockduck.desktop` (the file is the source of truth; an entry the desktop marks `Hidden=true` reads as off). 500 `autostart_failed` |

## Update
| | |
|---|---|
| `GET /update[?refresh=1]` | `{current, latest, available, url, notes, date, can_install, reason?, managed, command}`; `command` is what to run in a terminal (`install.sh | sh`, or `... | sh -s -- --desktop` in the desktop app, which never installs by itself: `can_install` is false with a reason); cached 2 min; once an update is installed: `{installed, current}`; 502 `update_check_failed` if GitHub cannot be reached |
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

## Git (phase 16, read-only)

On without a switch: reading runs no program from a repository (see `doc/09-git.md`, S2). Repositories are every folder with a `.git` below the roots (same depth as projects); the id is the same as the Packages tab gives that folder. A repository owned by another user answers 403 `not_owned`. Errors never carry the git command line or a path.

| Endpoint | Answer |
|---|---|
| `GET /git[?rescan=1]` | `{repos[], git_version, problem?("no_git"), read_at, roots, write_enabled, base}`. Each repo: `id, name, dir, root, branch, detached, head, upstream?, upstream_gone?, ahead, behind, base?, base_ahead, base_behind, staged, modified, untracked, conflicts, stashes, last?{hash, short, subject, author, email, time}, progress?{kind: rebase\|merge\|cherry-pick\|revert\|am\|bisect, step?, total?, branch?, onto?}, fetched_at?, problem?(not_owned\|unreadable\|timeout)`. The folder list is reused for 30 s; the status is always fresh (43 repos ≈ 60 ms) |
| `GET /git/{repo}` | `{repo (as above), changes{staged[], unstaged[], untracked[], conflicts[]} of {path, orig?, status: M A D R C T U ?}, branches[], tags[], stashes[], remotes[], commits, write_enabled}`. Branch: `name, remote, current, upstream?, upstream_gone?, ahead, behind, base_ahead, base_behind, merged, last`. Remote URLs have any password or token replaced by `***` |
| `GET /git/{repo}/log?skip=&limit=(≤1000, default 200)&rev=&path=&remotes=0` | `{commits[{hash, short, subject, author, email, time, parents[], refs[{kind: head\|local\|remote\|tag, name}]}], more}`, topological order, `refs/stash` left out; `path` follows renames |
| `GET /git/{repo}/search?q=&rev=&remotes=0` | `{hashes[] (≤500, graph order), truncated}`. `q` (≤200 chars, one line) matched literally and case-insensitively against the message (`--grep`) **or** the author name/e-mail (`--author`; two runs, merged), plus a commit whose hash starts with `q`. Same branch scope as `log` (phase 19) |
| `GET /git/{repo}/commits/{sha}` | the commit plus `body, committer, commit_time, files[{path, orig?, status, added, removed}]` (−1 = binary) |
| `GET /git/{repo}/diff?kind=unstaged\|staged\|untracked\|commit\|range&path=&from=&to=&context=` | `{path, binary, patch, truncated, digest}` (unified diff text, cut at 2 MB; `digest` = first 16 bytes of sha256 of `patch`, hex) |
| (remotes in `GET /git/{repo}`) | `{name, url, stored_url?, push: [{url, stored?}]}`: `url` and each push URL as git uses them, `stored*` the config values when a `url.*.insteadOf`/`pushInsteadOf` rule rewrites them; `push` empty = push to `url` |
| `GET /git/{repo}/compare?from=&to=&mode=` | `{from, to, ahead, behind, commits[], behind_commits[] (≤500 each), files[], merge_base, direct}`: commits only in `to` and only in `from`; files against the merge base (three dots), or `mode=direct` from → to as they are (two dots) |
| `GET /git/{repo}/merge-preview?from=` | `{into, from, commits, up_to_date, fast_forward, conflicts[], checked}`: what merging `from` into HEAD would do; conflicts from `git merge-tree --write-tree` (object store only, no ref/index/file touched; `checked=false` on git < 2.38). Works with changes off |
| `PUT /git/{repo}/base` `{"branch": "develop"}` | the base branch of one repository (`""` = back to Settings); 400 if the branch does not exist; answers the overview row |

Names from the client (`rev`, `from`, `to`, `sha`) must be a commit id or a plain ref name (no leading `-`, no `..`, `@{`, `~`, `^`, `:`, spaces); `path` must be relative without `..`. Anything else is 400 `bad_name`; an unknown commit is 404 `not_found`.

### Settings → Git facts (phase 22)

| Endpoint | Answer |
|---|---|
| `GET /git-env` | `{git_version, git_path, name, email, identity_from, ssh_agent, ssh_agent_note?, ssh_keys[], known_hosts[], known_hosts_hashed, user, home, fetch_parallel}`. Identity is the GLOBAL one (read from `$HOME`, so no repository's config counts). `ssh_keys` = `id_*` file names in `~/.ssh` (never content); `known_hosts` = plain host names (≤50), hashed entries only counted; `ssh_agent` = `SSH_AUTH_SOCK` is a socket. Read only, always allowed (behind the login like everything else) |

### Reading like GitLens (phase 21)

Reads, always allowed, through the same safe reader (no textconv, no external diff, no hooks, no network). The working tree is never read: blame and files read a revision.

| Endpoint | Answer |
|---|---|
| `GET /git/{repo}/files?rev=` | `{rev, files[], truncated?}`: `ls-tree -r` of the revision (default `HEAD`), ≤100 000 paths; an empty repository answers `[]` |
| `GET /git/{repo}/file-log?path=&rev=&skip=&limit=` | `{commits[{hash, short, subject, author, email, time, path, old_path?, added, removed}], more}`; `log --follow -M --numstat`, `path` = the file's name in that commit, `old_path` on the rename commit, `added = -1` for binary; limit ≤500 (default 100). Paging is done on the server (git's `--skip` counts before `--follow` filters) |
| `GET /git/{repo}/blame?path=&rev=` | `{path, rev, lines[{hash, orig, text}], commits{<hash>: {hash, author, email, time, subject, path?, boundary?}}, binary?, truncated?}`; `blame --porcelain --no-textconv --root -w -M -C`; ≤20 000 lines; 404 `not_in_rev` when the file is not in that revision; a binary file answers `binary: true` and no lines |
| `GET /git/{repo}/activity?weeks=&rev=` | `{rev, since, weeks[], total, contributors[{name, email, commits, first, last}], weekdays[7] (0 = Monday), hours[24], truncated?}`; non-merge commits of `rev` (default `HEAD`) whose author date is in the last `weeks` (1–260, default 52) weeks; weeks start Monday 00:00 UTC; authors grouped by e-mail (case-insensitive, mailmap applied); weekday/hour on the author's clock |

### Writes (phase 18)

Every route below answers 403 `git_read_only` while `git_write_enabled` is false. Success answers `{changes, repo}` (fresh change list and overview row) unless noted.

| Endpoint | Answer |
|---|---|
| `GET /git/{repo}/identity` | `{name, email, scope}` (read, always allowed) |
| `POST /git/{repo}/stage` `{paths[], all?}` | every path must be in unstaged/untracked/conflicts (else 409 `not_changed`); a rename also stages its old path; `all` = `git add -A` |
| `POST /git/{repo}/unstage` `{paths[], all?}` | paths from staged; works before the first commit (`rm --cached`) |
| `POST /git/{repo}/discard` `{paths[], confirm: true}` | tracked → `restore --worktree`, untracked → `clean -f`; without `confirm` 400 `confirm_required` |
| `POST /git/{repo}/hunk` `{path, index, digest, action: stage\|unstage\|discard, confirm?}` | 409 `stale` when the current diff's digest differs (nothing applied); 422 `whole_file` for new/deleted/binary/mode-only files; discard needs `confirm` |
| `POST /git/{repo}/commit` `{message, amend, cols?, rows?}` | 201 terminal session `{kind: "git", title: "git commit" …}`; output on `/ws/v1/terminals/{id}`. 422 `cannot_commit` (nothing staged, empty message without amend, conflicts, no user.name/email, no commit to amend), 409 `already_running`, 429 `too_many` |
| `GET /git/{repo}/sessions` | git sessions of that repository |

### Everyday commands (phase 20)

Same switch (403 `git_read_only`). Quick commands answer the fresh repository detail (as `GET /git/{repo}`); long ones answer 201 with a terminal session of kind `git`.

| Endpoint | Answer |
|---|---|
| `POST /git/{repo}/checkout` `{branch, stash?, carry?, detach?}` | 409 `dirty` with uncommitted changes unless `stash` (saved as "DockDuck: before switching to …") or `carry`; `origin/x` checks out a local `x` tracking it; `detach` with a commit id |
| `POST /git/{repo}/branches` `{name, from?, checkout?}` | name checked with `git check-ref-format --branch`; 409 `exists` |
| `POST /git/{repo}/branches/rename` `{from, to}` | 409 `exists` |
| `POST /git/{repo}/branches/delete` `{name, confirm?}` | the current branch is refused; 409 `not_merged` unless `confirm == name` |
| `POST /git/{repo}/stash` `{message, untracked}` | 422 `not_changed` when there is nothing to stash |
| `POST /git/{repo}/stash/action` `{action, index, hash, confirm}` | `apply`/`pop`/`drop`; `drop` needs `confirm: true`; 409 `stale` when `stash@{index}` is not `hash` |
| `POST /git/{repo}/reset` `{sha, mode, confirm}` | whole hash; `soft`/`mixed`/`hard`; `hard` needs `confirm` = `sha[:7]` (409 `confirm`); refused during a merge/rebase |
| `POST /git/{repo}/tags` `{name, at?, message?}` | a tag at `at` (whole hash) or HEAD; with `message` annotated (needs user.name/email), else lightweight; 409 `exists`, 400 bad name (`check-ref-format`, no `-`/`..`/`refs/`) |
| `POST /git/{repo}/tags/delete` `{name, confirm}` | deletes a local tag; `confirm` must equal `name` (409 `confirm`) |
| `POST /git/{repo}/remotes` `{name, url, push?: []}` | adds a remote (no fetch); `push` = the `remote.<name>.pushurl` list (≤10; git pushes to each). URLs: ssh / `git@host:path` / https / http / git / `file:///` / absolute path; refused (400 `bad_url`): `<helper>::…` (ext::, fd::), option-like, a password or token in the URL. 409 `exists` |
| `POST /git/{repo}/remotes/edit` `{name, new_name?, url, push: []}` | renames (`git remote rename`, upstreams follow), sets the URL, replaces every pushurl with `push` (empty, or only the url → none) |
| `POST /git/{repo}/remotes/remove` `{name, confirm}` | `git remote remove`; `confirm` must equal `name` |
| `POST /git/{repo}/abort` | `merge`/`rebase`/`cherry-pick`/`revert`/`am --abort`; 422 `cannot_run` when nothing is in progress |
| `POST /git/{repo}/run/{op}` `{rebase?, force?, follow_tags?, rev?, remote?, tag?, mode?, message?, cols?, rows?}` | 201 session. `fetch` (`--all --prune`, or `remote`), `pull` (`--ff-only`; `rebase` → `--rebase --autostash`), `push` (`force` → `--force-with-lease`; `follow_tags` → `--follow-tags`; no upstream → `--set-upstream origin\|<only remote> <branch>`), `push-tag` / `delete-remote-tag` (`tag`, an existing tag; to `remote` or origin / the only remote: `git push <remote> refs/tags/T:refs/tags/T` / `:refs/tags/T`), `merge` (`rev`; `mode` = `""`\|`ff-only`\|`no-ff`\|`squash`; `message` → `-m`, not with squash/ff-only), `rebase` (`rev`); merge/rebase on a clean tree only, `cherry-pick`/`revert` (`rev` = whole hash, clean tree only), `continue`, `shell` (login shell in the folder). One command per repository at a time (409 `already_running`, shells excepted); 409 `dirty`; 422 `cannot_run` |
| `POST /git-fetch-all` | `{results: [{id, ok, error?}]}`: `git fetch --all --prune` in every repository with a remote, 4 at a time, 60 s each, no terminal (`GIT_TERMINAL_PROMPT=0`, `SSH_ASKPASS_REQUIRE=never`, own session without a controlling tty, so nothing can wait for a passphrase); a failure is kept and shown as `fetch_error` on the overview row until the next successful fetch |

Network commands (`fetch`, `pull`, `push`, fetch all) run with `protocol.ext.allow=never` and `protocol.fd.allow=never`; every other command with `protocol.allow=never`.

A git refusal (`patch does not apply`, a hook's text) is 422 `git_refused` with git's first stderr lines. Turning `git_write_enabled` off ends every git session.

Settings gain `git_write_enabled` (default false) and `git_base` (`default` \| `develop` \| `upstream`, invalid → 400 `invalid_git_base`).
