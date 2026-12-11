# 04 — Phases

Each phase ends with something runnable. Tick boxes as you go.

## Phase 0 — Scaffold (½ day)
- [x] Install Go ≥ 1.23 (installed to ~/.local/go from the aliyun mirror: go.dev/dl and dl.google.com are blocked here; GOPROXY=goproxy.cn), pnpm present (12.x)
- [x] `apps/server`: `go mod init`, `cmd/dockduck/main.go`, `/api/v1/health`, flags (`--addr`, `--config`, `--dev`)
- [x] `apps/web`: Vite + Vue 3 + TS + Tailwind v4 + Pinia + Router + **@vueuse/core** + unplugin-icons with `@iconify-json/lucide`; ESLint/Prettier/sort-imports config taken from shiva-connect (not erp-front)
- [x] `src/icons.ts`: single module re-exporting every icon with a semantic name + icons tree-shaking vite plugin
- [x] `go:embed` of `dist`, SPA fallback, dev proxy (Vite → :8080)
- [x] Makefile works: `make build` yields one binary serving the SPA
- [x] CI: lint + test + build

Notes: TypeScript pinned to ^6 (typescript-eslint/vue-tsc do not support TS 7 yet). Go module name is `dockduck` (local, not published). Pinia 4, vue-router 5, VueUse 15, Vite 8, Tailwind 4.

## Phase 1 — Docker core: contexts + discovery (1–2 d)
- [x] `dockercli` wrapper (timeouts, `--context`, JSON output, fake for tests)
- [x] Contexts: list, inspect, ping/availability, switch (app-level selection), default from settings; optional opt-in sync via `docker context use`; no create/remove
- [x] Config file + roots CRUD (`GET/POST/DELETE /roots`), rescan
- [x] Discovery walk + merge with `compose ls -a`; project model (name, dir, files, env file)
- [x] Tests with fake docker + temp dirs
- **Done when:** `curl /api/v1/projects` lists real projects from `~/prj`.

Notes (as built):
- `dockercli.Client.Output` refuses `docker context create/rm/update/import/use`; only `UseContext` can run `use` (opt-in `sync_cli`). Names/IDs validated by `dockercli.ValidName`.
- Selected context resolution: saved selection → `default_context` setting → Docker CLI current → first.
- Project state in this phase is the coarse `compose ls -a` status (running/partial/stopped + counts); per-service state comes in Phase 2. Projects known only to Docker (outside roots) are listed with `root` empty.
- Discovery skips hidden dirs, `node_modules`, `vendor`, `dist`, `build`, `target`, venvs; stops descending at a project; roots must be absolute existing dirs (symlinks resolved).
- Verified on the real machine: 27 projects found under ~/prj, erp-back 4/4 running.
- Endpoints live now: `GET /contexts`, `PUT /contexts/selected`, `GET|POST /roots`, `DELETE /roots/{id}`, `POST /roots/rescan`, `GET /projects`.

## Phase 2 — Project state + actions (2 d)
- [x] Project/service state from `ps -a` (status, health, image, ports, container names)
- [x] Actions: up, down (opt. `-v`, `--remove-orphans`), start, stop, restart, build, pull — project and per service
- [x] Jobs with streamed output; `events` watcher pushing updates
- [x] Resource usage (`docker stats --no-stream`, throttled)
- **Done when:** can up/down a real project from curl + watch events.

Notes (as built):
- Service status folds container states: restarting > unhealthy > starting > running > paused > error (exited non-zero) > exited > stopped. Declared-but-never-created services show `stopped`; containers of removed services still appear.
- State = `compose config --format json` (declared) merged with `compose ps -a --format json` (existing). If `config` fails (e.g. missing env var), `config_error` is returned and services come from containers only.
- Commands pass `--project-directory`, every `-f` file, and `-p <name>` only when Docker already knows the project (so `name:`/COMPOSE_PROJECT_NAME keep working otherwise).
- One running job per project (409 `busy`); other projects are independent. Job output is kept in memory (5000 lines, last 50 jobs).
- `down -v` is only built when `volumes:true` is sent explicitly; the UI must confirm it (Phase 4). `down` rejects a service list; service names are validated.
- Events: one `docker events` process per context while ≥1 WebSocket listens; killed with the last listener; auto-restart with backoff.
- Stats: `docker stats --no-stream`, cached 3 s per project, running containers only.
- WebSockets (coder/websocket) accept only same-origin (plus the Vite dev origin from loopback); a foreign Origin gets 403 (tested).
- E2E on real Docker with a throwaway project (`dockduck-test-a`): up/stop one service/start/down all succeeded, healthcheck state, exit-code-3 service shown as `error`, published port detected, IPv6 duplicate port collapsed, events stream saw create/start/die/health_status/stop/destroy, job WS streamed output then `done`.

## Phase 3 — UI shell + design system (2 d)
- [x] Tokens (dark/light) from mockup; fonts (Geist / mono); theme via VueUse `useColorMode`; generic components (ideas from shiva-connect): Btn, IconBtn, Menu, Dialog, Toast (vue-sonner), Tabs, Tooltip, Badge/StatusDot, Alert, EmptyState, SegmentedControl, Popover
- [x] Layout: collapsible sidebar, status bar, project header (boards 11, 12, 13)
- [x] Context selector page (board 06) + status-bar chip, project list with status + expandable services (project → service → container)
- [x] Roots page (board 07) with add/remove(confirm)/rescan, empty/loading/disconnected states
- **Done when:** UI lists contexts and projects live.

Notes (as built):
- Dark tokens are extracted from the mockup (`#0A0A0A` app, `#0D0D0D` sidebar, `#1F1F1F` lines, accent `#F2B94B`, green/amber/red/blue status colours); the mockup is dark-only, so the **light palette is derived** (`styles/tokens.css`). Tailwind names (`bg-app`, `text-muted`, `border-line`, `text-ok-fg`…) map to the tokens in `main.css`; components never hard-code colours. Log/terminal surfaces use `--dd-term-*` (always dark).
- Fonts: Geist + Geist Mono via `@fontsource-variable` (bundled, works offline).
- Deviation from the mockup: the **"+ New context" button is intentionally absent** (contexts are list/switch only). Contexts and Roots are pages reached from the rail, not popovers; the status-bar chip links to Contexts.
- Added beyond the board list: `/ports` and `/registries` rail entries (placeholder pages until Phases 4/8), `Outside your roots` group in the tree for projects Docker knows but no root contains, path hint for duplicate project names (two `megabin`s).
- Backend additions: `/health` returns the user's `home` (UI shortens `~`), and the WS/HTTP context can be chosen with `?context=` (browsers can't set headers on WebSockets).
- Live updates: `useLiveEvents` (VueUse `useWebSocket`, infinite reconnect) refreshes the project list and loaded details on container events, debounced 400 ms; reopened on context switch.
- State: Pinia stores `system`, `contexts`, `projects`, `ui` (sidebar/tree expansion persisted with `useStorage`). Theme: `useColorMode` (System/Light/Dark) in Settings.
- Header actions Up/Start/Stop/Restart already call the Phase 2 API (toast on start); **Down… is disabled** until the confirmation dialog lands in Phase 4. Overview and Services tabs show the same basic table for now; Compose/Env/Logs/Terminal are placeholders.
- Verified in a real browser against the embedded binary: dark + light themes, tree expansion (also restored after reload), context list/selected state, roots add (relative path → server error shown)/remove dialog (Cancel, ✕, Esc, backdrop all close), project page with live data from erp-back.
- Docker-unreachable state verified with `DOCKER_HOST` pointing at a dead socket: red banner ("Can’t reach the Docker daemon…" + Switch context / Retry), status-bar chip turns red, projects still listed; the daemon error text is shortened server-side (`friendlyError`).
- Known polish left for later: services table columns/typography, per-row service actions, Down confirmation lands in Phase 4.

## Phase 4 — Services, ports, actions UI (1–2 d)
- [x] Services table (board 01) with row context menu, status indicators, health, usage
- [x] Project actions with confirmations (down, down -v), toasts, job output drawer
- [x] Global **Ports** view: all published ports, filter, conflict detection, open link
- [x] Inspect drawer for a service/container

Notes (as built):
- Backend: `GET /ports` (all published ports of running containers; IPv4+IPv6 merged into `host_ips`, unpublished entries dropped, sorted by host port), `GET /projects/{id}/services/{service}` (trimmed `docker inspect`; **environment variables are deliberately never returned**), `GET /projects/{id}/down-preview` (containers, project-labelled networks and volumes that `down`/`down -v` would remove), and per-container `mem_bytes` in stats so the UI can sum per service. `docker inspect` ids are validated as hex.
- Services table: state with health badge, image, ports as `host→container` links (open `http://localhost:<port>`, `https` for 443/8443), CPU/memory per service (polled every 5 s with VueUse `useIntervalFn`, only while something runs), spinner on rows with an action in flight, row menu (Start/Stop/Restart/View logs/Execute command/Inspect; entries disable by state). `?service=` highlights a row (sidebar links use it). Overview and Services tabs share the page; Logs/Execute menu entries navigate to the Phase 5/7 routes with `?service=`.
- Down dialog: previews what is removed; "remove volumes" is only enabled when the project has named volumes, lists them, and requires typing the project name; separate orphan toggle. The header Down… button is enabled only when the project has containers and no job is running.
- Jobs: `stores/jobs` posts the action, follows `/ws/v1/jobs/{id}`, shows a bottom drawer with the live output (copy button, always-dark surface), toasts success ("<project> was taken down") or failure (last error-looking line + "Show output"), and reconnects/asks `/jobs/{id}` if the socket drops. A floating pill reopens the last output.
- Ports page: filter box, "reachable from the network only" toggle (persisted with `useStorage`), `duplicate` badge when one host port/protocol appears twice, project links, open-in-browser; refreshes on live container events and on context change.
- Verified end to end in a real browser on a throwaway project (`dockduck-test-a`): up with live CPU/mem, row Stop (only that container stopped, checked with `docker ps`), inspect drawer, Down dialog gates, **real `down -v` removed container+network+volume (checked in Docker)**, and a real failure (`Bind for 0.0.0.0:3306 failed: port is already allocated`) produced the error toast with the daemon message. The user's running erp-back containers were never touched.
- Pitfall hit twice: running `prettier --write` between scripted edits reflows lines so a later `str.replace` silently misses. Re-read the file or use the patch tool, then grep to confirm the change landed.
- Still open: log/exec targets of the row menu (Phases 5/7), `Pull`/`Build` buttons, Services tab is identical to Overview.

## Phase 5 — Logs (1–2 d)
- [x] WS streaming, service filter, timestamps, search/highlight, pause/resume, clear, autoscroll, copy, download
- [x] Virtualised rendering, ANSI colours, bounded buffer
- [x] Always-dark surface (board 04)

Notes (as built):
- Backend: `GET /ws/v1/projects/{id}/logs?services=a,b&tail=500|all&since=15m|<RFC3339>` runs `docker compose logs -f --timestamps --no-color` and sends **batched JSON arrays** `[{s,t,m}]` every 60 ms (max 500 per frame); a final `{"type":"end","error"?}` frame follows when docker's process exits. `GET /api/v1/projects/{id}/logs/download` returns a plain-text attachment (`<service> | <time> <message>`). `tail` is capped at 20 000, `services`/`since` are validated (argv only), foreign Origins get 403. Compose's line prefix (container name, or `proj-svc-N`) is mapped back to the service name using the project detail.
- Frontend: `useLogStream` (VueUse `useWebSocket`) keeps at most 20 000 lines; **pause** keeps collecting into a side buffer ("Paused · N new lines buffered") and resume flushes; any option change (services/since/context) restarts the stream with an empty buffer; an `end` frame shows `ended` + a Reconnect button. `LogView` uses VueUse `useVirtualList` (fixed 20 px rows, ~64 DOM rows for thousands of lines) on an always-dark surface (`--dd-term-*`, also in light theme).
- Toolbar: live/paused/ended/not-running pill, service multi-select (per-service colours), level (all / warn+ / error), since, search (debounced, escaped plain text or regex, match counter, invalid regex shown inline, Ctrl+F focuses it), timestamps, wrap, follow, pause/resume, clear, download. Click selects a line, shift-click a range, Copy puts `service | time message` lines on the clipboard, Esc clears the selection.
- Follow: pinned to the newest line; scrolling up (wheel or scrollbar) turns it off and a "Jump to latest" button appears; scrolling back to the bottom turns it on again. Filtering/clearing clamps the scroll offset (otherwise the virtual window rendered nothing until the next scroll event).
- Severity is heuristic (`utils/logs.ts`): `error`/`fatal`/`panic`/`Traceback`, JSON/logfmt `level=`, Apache `[mod:error]`, PHP; warn also covers `deprecated`, `failed`, `refused`, `timeout` and Apache `AH00558`. 28 vitest cases cover levels, search/highlight, formatting and the stream composable (mocked socket).
- Verified in a real browser on a throwaway project and on real (read-only) erp-back history: live streaming with follow, 64 DOM rows, scroll-up/jump, pause/resume buffering, level filter, plain+regex search, invalid regex, service filter (+URL `?service=`), selection + copy (clipboard contents checked), clear (stream continues), download endpoint, `end` after `down`, stream opened on a stopped project picks up lines once a container starts, light-theme empty state.
- Known limits: log timestamps are shown in local time without the date (the date is in the downloaded file and the copy); search is client-side over the buffered lines only (not the whole history on the server); one WebSocket + one `compose logs` process per open viewer.

Follow-up (after Phase 5):
- **Pull / Build buttons**, for the whole project and per service. Header: `Pull` (project-wide `compose pull --ignore-buildable`, so locally built images don't fail with "denied") and `Build…` (dialog: no-cache, pull newer base images). Row menu: `Pull image` (disabled with a hint for buildable services) and `Build image` (disabled with a hint for registry-only services), with a separator above the image entries. `compose config` tells which services have a `build:` section (`ComposeService.buildable`). Both run as normal jobs (output drawer, toast, one job per project). Verified in a real browser on a throwaway project with one built and one registry service: project build with `--no-cache` (no `CACHED` layers), per-service build (cache used), project pull (skipped the buildable image, pulled the other), per-service pull.
- **Log viewer stuck on "connecting"** (reported in dev mode): an older backend binary that lacks `/ws/v1/.../logs` answered the WebSocket handshake with the SPA's `index.html` (200), which never upgrades, so the socket hung. Fixes: unknown `/ws/*` is now a real JSON 404 (tested), and the toolbar shows `disconnected` with an error alert and a Reconnect button once the socket gives up. In dev, a backend started before a code change keeps running the old code: restart `go run` after pulling backend changes.


## Phase 6 — Editors: compose + env (2–3 d) — done
- [x] CodeMirror 6 (YAML, line numbers, search, history, indent), colours from the app tokens so light/dark follow the theme; dirty badge ("N lines changed"), Save (Ctrl+S) / Discard / Validate
- [x] Multi-file: one tab per Compose file (`?file=N`); validation with `docker compose config -q` where the edited file goes through **stdin** (nothing is written before Save; other files, `.env` interpolation and relative paths still resolve). Errors show a line (squiggle + gutter + list), warnings (an unset `${VAR}`) do not block. Save runs validation first; "Save anyway" for the rare case
- [x] Safe writes: file ids are server-derived (`compose-N`, `env`), never paths; ETag (content hash) via `If-Match`, 409 on a change on disk (UI offers "Reload from disk"); atomic temp+rename, mode preserved (a new `.env` is 0600), symlinks written through, one `.bak` next to the file (same mode), 2 MiB / UTF-8 text only
- [x] Env editor: Table / Raw toggle, add/remove rows, key validation (empty, malformed, duplicate), quotes/comments/`export`/multi-line values preserved, missing-file state ("not created yet"), `.env.example` banner ("Add them"; secret-looking example values are not copied), which services load it via `env_file`, which `${VARS}` Compose uses that are not defined
- [x] Secrets: values of secret-looking keys (PASSWORD, TOKEN, KEY, SECRET, DSN, ...) are masked **on the server**, so they are not in the browser until "Reveal secrets" (`?reveal=1`, logged). A masked secret serializes as the mask, and the server and the UI both refuse to save text that contains it, so a hidden value can never overwrite the real one
- [x] "Apply" hint after a save while containers are running (`up -d` recreates only what changed), verified: old value stays until Apply, then the container shows the new one
- Unsaved-changes guard on route change and tab close.

## Phase 7 — Exec terminal (1–2 d) — done
- [x] Real PTY (`creack/pty`) per session, TERM=xterm-256color, binary WebSocket (raw bytes both ways, JSON text frames only for control: resize / attached / exit / taken / gone). xterm.js in the browser with fit, unicode 11, links; arrow keys, history, Home/End, Ctrl+keys, application-cursor mode (vim/less), bracketed paste, resize (SIGWINCH) verified in a real browser
- [x] Sessions live on the server: reload, page change or a closed tab do not kill the shell; re-attach replays the last 256 KiB (terminal *queries* inside the replay are not answered again). A second viewer takes the session over ("taken"). Limits: 16 sessions, finished ones kept 10 min, unviewed ones closed after 6 h
- [x] Target service/replica, user (container default / root / UID 1000 / custom `name[:group]`), shell (auto bash -> sh, or custom), working directory, optional command instead of a shell. Everything user-supplied is validated and passed as separate argv entries (never through a local shell); the container comes from the project's own state
- [x] No leaked processes: docker does not forward the hangup, so every session tags its processes with `DOCKDUCK_TERM=<id>` and a cleanup (`/proc` scan, HUP then KILL, run as the session's own user because `/proc/PID/environ` of another user needs CAP_SYS_PTRACE) runs once on exit, close, reaper and graceful shutdown. Limit: a hard crash (SIGKILL) of DockDuck cannot sweep
- [x] Tabs per project (persist across pages), new-terminal dialog with a live `docker exec` preview, font size, copy, Ctrl+Shift+C/V, banners for ended (red on a non-zero exit) / taken / lost / gone; reconnect with backoff, and "gone" when the server restarted
- [x] Native terminal: "Open in <terminal>" runs the same `docker exec` in the system terminal (x-terminal-emulator, konsole, gnome-terminal, kitty, ...; override with `DOCKDUCK_TERMINAL`), loopback clients only, display env discovered from the session's sockets when started by a service; errors from a terminal that dies at once are reported, docker errors stay visible in the window
- [x] Browser guard (needed once an exec endpoint exists, before real auth): state-changing requests with a foreign `Origin` / `Sec-Fetch-Site` are refused (CSRF via `text/plain`), and the `Host` must be localhost / an IP literal (DNS rebinding)
- Defaults for the dialog (user, shell) are kept in the browser for now; Phase 9 moves them into Settings.

## Phase 8 — Auth + registries (2 d) — done
- [x] App login: argon2id (m=64 MiB, t=3, p=2; verify reads the parameters from the stored PHC hash and bounds them, so a crafted config cannot exhaust memory), min 10 characters. Sessions are in memory only (a restart logs everyone out), tokens stored hashed, HttpOnly + SameSite=Strict cookie (`Secure` behind TLS / `X-Forwarded-Proto: https`), idle 12 h + absolute 7 d, bound to the password: changing it ends every session
- [x] CSRF: every state-changing request needs `X-CSRF-Token` (per session) on top of the Origin/Host guard; logout and password change too. WebSocket upgrades need the cookie and a same-origin `Origin`, and **are closed when the session ends** (logout, password change, `dockduck passwd`), so an open terminal does not outlive the login
- [x] Throttling: 4 free attempts per client, then 5 s doubling to 15 min (IPv6 grouped by /64); a global cap of 100 failures / 10 min stops address rotation; while locked even the right password is refused; at most 4 argon2 checks at once. UI shows the lock countdown from `Retry-After`
- [x] Modes: loopback without a password stays open (as before) with a warning and a "Set password" button; **a non-loopback bind (`0.0.0.0`, `:port`, a LAN IP) refuses to start without a password**, and a networked server never runs open even if the password vanishes from the config. First-run setup is local-only (a remote browser cannot claim a fresh server). `dockduck passwd` (prompt or piped stdin) sets/resets the password and is the recovery path; a running server notices the config change within a second
- [x] Login screen with first-run setup, no flash of the app before the server says who you are, auto switch to the login screen when the session ends (events socket closes), Settings: set / change password, sign out
- [x] Registries: list from `~/.docker/config.json` (+ credential helpers' `list`), **names and usernames only: the stored secret is never read into the response**; sign in via `docker login --username U --password-stdin` (secret on stdin only: not in argv, not in logs, scrubbed from error text when a registry echoes it back); Docker Hub preset, re-authenticate, sign out; warns when docker keeps credentials unencrypted; docker's own error (401 ...) is shown. Verified against a real throwaway `registry:2` with basic auth and an isolated `DOCKER_CONFIG` (the real login file was untouched)
- Not done on purpose: TLS in the binary (use a reverse proxy; `Secure` cookies are handled), multi-user accounts.

## Phase 9 — Settings + polish (1–2 d) — done
- [x] Brand: the supplied duck (`assets/logo.svg`, favicon, `BrandMark` in the rail and on the login screen); the Lucide bird is gone
- [x] Settings page = board 09 in five cards, saved as you go. **Server-side** (shared by every browser, `GET/PUT /api/v1/settings`, partial updates, validated: scan depth 1–8, default context must exist in Docker, `sync_cli`; a changed depth rescans at once; the response carries the detected Compose version and never auth data). **Per browser** (localStorage): theme, accent colour (5 swatches; the readable text variant adapts to light/dark), density, terminal defaults (shell, user, font size; the new-terminal dialog reads the same store), "confirm before compose down" (volume removal always asks and still needs the typed name), "toasts for finished operations" (failures always show)
- [x] Command palette (now **Alt+K**, see phase 11: Ctrl/Cmd+K clashed with the browser's own search shortcut): pages, every project, the open project's tabs and safe actions (up/restart/stop/pull), rescan, theme; fuzzy search (exact > prefix > word initials > substring > subsequence). `down` is deliberately not in it. Shortcuts: `?` help, `[` sidebar, `g` then `p/o/r/s` to navigate; single keys never fire while typing in a field, the code editor or a terminal
- [x] a11y: no unnamed buttons/inputs/links on any of the 11 routes, one `h1` per page, landmarks, contrast checked (muted/dim/status colours ≥ 4.5:1 in both themes); dialogs now trap Tab/Shift+Tab and return focus to the opener; the palette is a combobox/listbox with `aria-activedescendant`
- [x] Error and disconnected states: the server going away raises the banner within a second (no Docker-context button then), and a reconnect clears it and reloads contexts/projects, since events were missed meanwhile
- Not done on purpose: "Watch roots for changes" and "Keep running in the menu bar" from the mockup (a server has no menu bar; a filesystem watcher is a separate feature); i18n is string-ready only (all UI text is English literals in templates, no catalogue yet)

## Phase 10 — Packaging & release (1 d) — done
- [x] Default port **9473** (loopback), MIT licence
- [x] `scripts/build-release.sh vX.Y.Z`: static (CGO off) Linux/macOS x amd64/arm64 archives that hold `dockduck` at their root, plus `checksums.txt`; the `release` workflow runs it on a `vX.Y.Z` tag and publishes the GitHub release (tags with `-` are prereleases, which the updater ignores)
- [x] `install.sh` (also served at `https://mnr73.github.io/dock-duck/install.sh`): detects OS/CPU, takes the latest or `--version`, **verifies SHA-256**, refuses on mismatch, installs atomically (rename over the old file); re-running updates; `--service` writes and starts a systemd unit (`Restart=always`). Tested against a fake GitHub: fresh install, no-op re-run, tampered download refused (old binary untouched), update v0.0.1 to v0.0.2
- [x] In-app update: `dockduck update [--check]`, `GET /api/v1/update`, `POST /api/v1/update/install`, Settings > Updates. Only runs when asked; checksum-verified; atomic swap; the process then re-execs itself, or exits for systemd to restart (`INVOCATION_ID`). Verified in a browser: a running v0.0.1 updated itself to v0.0.2 and came back in about 2 s. `DOCKDUCK_UPDATE_API` (environment only) points it at a mirror or a test server
- [x] Reverse proxy: nginx and Caddy examples in `deploy/`, tested with nginx in Docker on a non-localhost host name (login, `Secure` cookie, CSRF/Origin, WebSockets, foreign-origin WebSocket refused). To make that possible the Host-name rule now only applies while no password is set (once there is one, any Host is fine; Origin checks always apply)
- [x] Documentation site (VitePress, `docs/`) published by the `docs` workflow to GitHub Pages: install and update, first run, using it, server setup (systemd, reverse proxy, security), reference (CLI, config, API, troubleshooting)
- Not done: TLS inside the binary (reverse proxy instead), Windows, `.deb`/`.rpm`/Homebrew/Docker image, an automatic "new version available" check (the user chose manual)

## Phase 11 — Workspaces shell + sidebar search (1–2 d) — done
Design: `doc/design/DockDuck-workspaces.html`, plan: `doc/08-workspaces-packages.md`. Frontend only.
- [x] `utils/workspaces.ts` registry (id, label, icon, route, `soon`) + `stores/workspaces.ts`; `WorkspaceTabs` in a new top bar: Docker (`running/total` and a status dot), Packages, Databases (inert, dashed "soon" pill). The `+` button of the mockup is **not built** (nothing to add yet)
- [x] Router: every Docker URL unchanged; `/packages` added (placeholder page). `workspaceFor(path)`: Docker = `/`, `/projects*`, `/contexts`, `/ports`, `/registries`; Packages = `/packages*`; `/roots` and `/settings` are shared and keep the workspace you came from. A tab goes back to the last page visited in that workspace
- [x] AppRail items depend on the workspace (Packages: Repositories + Project roots)
- [x] Docker sidebar search (`SidebarSearch`, `useSidebarSearch`, `utils/search.ts`): projects, services and containers in three groups with counts, matched text highlighted, `project › service` line, rows ranked exact > prefix > word start > anywhere, capped at 30 per group with "N more"; `/` focuses it (also reopens a collapsed sidebar), arrows + Enter open a result, Esc clears and then leaves the box; combobox/listbox ARIA
- [x] Services and containers exist only for projects whose detail was loaded, so typing loads the missing ones 3 at a time (each runs `docker compose`) and shows "still searching" meanwhile; a project that fails to load is marked so it is not retried forever
- [x] Two projects with the same name are told apart in the results by their folder (same hint as the tree)
- [x] Status bar v2: the Docker count lives in the tab; toolchain slots arrive with Packages (phase 14)
- Logo: the mockup's logo is the OLD one, so the app keeps `BrandMark` (the user's duck, recoloured by the accent). It moved from the left rail to the start of the top bar, followed by the wordmark `dock` + `duck` (`duck` in the accent text colour), as in the mockup; both follow the accent choice (checked by switching Amber to Sky)
- **Verified** (production binary, real browser, 28 real projects): `/` focus, typing `que` found 7 services + 7 containers across projects, arrow/Enter/Esc, click-through URL, no-match text, Packages/Databases/roots/back-to-Docker routing, `/` ignored while typing in another input, palette and help still work, 0 horizontal overflow at 1440 and 768 px; vitest 72 passed
- Known: below ~450 px the page still scrolls sideways. That is not new (the 284 px sidebar was already fixed-width: 75 px overflow before, 59 px now); a real mobile layout is not part of this plan

## Phase 12 — Package detection (backend) (2 d) — done
- [x] `packages_enabled` (default false) in config and `GET|PUT /settings`; every `/packages*` route answers 403 `packages_disabled` while it is off, read per request
- [x] `internal/packages`: scan of the roots (depth from settings), repository = nearest `.git` (never above the scanned root), several packages per repository, detectors for Node (npm/pnpm/yarn/bun), Composer, Laravel (`artisan`), Python (uv/poetry/pip), Flutter/Dart, Rust, Go and Make; scripts keep the author's order; Make targets parsed from text (docs from `# comment` / `## comment`)
- [x] Toolchain versions (16 programs, cached 1 min, 5 s timeout, probed concurrently); "not installed" is data
- [x] `GET /packages`, `POST /packages/rescan`, `GET /packages/{repo}`; ids derived on the server; no list is ever `null`
- [x] Tests: a fixture per tool, monorepo, broken/oversized manifests, a 500-target Makefile, unusual script names, workspace manager inheritance, depth/hidden/dependency directories, switching the setting at runtime
- **Verified on this machine** (`~/prj`, real binary, enabled through the real `PUT /settings`): 39 repositories (npm 38, artisan 19, composer 19, cargo 4, go 2, flutter 1, make 1, python 1), 446 scripts, 0.4 s including the 16 probes, nothing leaked as argv; disabled mode 403
- **Proof that a scan runs nothing else:** the probe table in `toolchain.go` is the only thing executed. A test records every program started and fails on anything outside it, and a second test puts `touch /tmp/...` in a `package.json`, `artisan`, `composer.json`, `Makefile` (also `$(shell …)`), `setup.py` and `build.rs`. Checked the tests actually bite: a scan that ran `make -p -n` made both fail
- Bug found by the real run and fixed: `apps/web` of a pnpm monorepo was reported as npm because the lockfile sits at the repository top. A package now inherits its workspace root's `packageManager`/lockfile (inside the repository only)
- Decisions: `git` is never started (the branch is read from `.git/HEAD`: running git in an untrusted directory can run that repository's config); `pip` console scripts and `uv`/`poetry` lookups are listed, but a pip entry point is not runnable (needs an activated environment); Laravel's command list is fixed because `php artisan list` boots the app; `Argv` and `InstallArgv` are never in the JSON, and the client will send only ids in phase 13
- Not done on purpose: running anything (phase 13), the UI (phase 14), the Settings switch UI (phase 15)

## Phase 13 — Script runner (backend) (2–3 d) — done
- [x] Spike first (throwaway, deleted): measured how Stop behaves for the process trees we meet. Findings below drove the design
- [x] Host spawner on the terminal manager (`terminal.HostSpec`, `SpawnHost`, `Manager.OpenHost`): its own session and process group, the same PTY, replay, one viewer and WebSocket as container shells; `Meta.Kind` is `exec` or `script` (+ repo/package/tool/script/title/dir)
- [x] Stop = Ctrl+C for the tree: SIGINT to the group, SIGTERM after 5 s, SIGKILL after 5 s more, and everything carrying the `DOCKDUCK_RUN=<session id>` environment marker is ended too (Linux `/proc`; other systems reach the group only). Close, the 6 h idle reaper and server shutdown do the same
- [x] `internal/packages/resolve.go`: `Service.Resolve(ids)` re-reads the package from disk, finds the detected script and builds the command; the absolute program path comes from the PATH scripts use; unknown/removed/unusual/pip scripts are refused
- [x] `POST /packages/{repo}/{pkg}/{tool}/scripts/{script}/run`, `…/install`, `GET /packages/running`, `POST /packages/running/{id}/stop`; one running instance per script (409), 8 scripts at once (429); two simultaneous clicks start it once
- [x] PATH: the user's interactive login shell is asked once (`$SHELL -ilc`, 8 s, markers around the value, cached, warmed when the switch is turned on or at start); fallback is the server's PATH with the reason kept. Probing and running use the same PATH, so "installed" means "a script can start it"
- [x] Script environment: the service manager's variables (`INVOCATION_ID`, `NOTIFY_SOCKET`, ...) are removed, `TERM`/`COLORTERM` set
- **Spike findings** (real processes, same PTY call): SIGINT to the group ended `pnpm run dev`'s whole tree (pnpm, sh, node) at once and exit 130; a tree that ignores SIGINT and SIGTERM survives both and needs the SIGKILL step (ended 6 s after the first signal in the spike); a child that called `setsid` left the group and survived a group signal as an orphan (fixed with the marker); closing the PTY alone (the old `Kill`) only hangs up the group; `make` recipes with background jobs ended cleanly
- **PATH findings on this machine:** node and npm come only from `~/.nvm` (set in `.zshrc`); a systemd-like PATH finds php, composer, cargo and make but not node/npm/pnpm; `zsh -lc` does not find node, `zsh -ilc` does (about 1 s). pnpm is not on any shell PATH here (the apps/web script correctly answers 422 `not_installed`)
- **Verified with the real binary under a systemd-like environment** (`env -i`, `INVOCATION_ID` set, short PATH): toolchains found through the shell PATH (node 24.21.0, npm, php, composer, cargo, go, flutter, ...); a `npm run env` script printed `INVOCATION_ID=unset` and `TTY=true` and exited 0; a long runner had 3 processes, a second start answered 409, Stop returned 202, 0 processes were left after 0.1 s, exit code 130; the pnpm project answered 422 naming `pnpm`
- **Proof Stop reaches escaped children:** the test fails when the marker step is removed (`setsid` child survives)
- **Flaky tests found and fixed on the way:** under heavy CPU load the existing `TestSlowViewerIsDroppedNotBlocking` failed about 1 in 6 (on the OLD code as well: the PTY reader reads bigger gulps on a busy machine, so fewer chunks than the viewer buffer holds), and any test that attached after the script already printed missed output that was in the replay. Split the first test (end to end: does not stall; direct: a slow viewer is dropped) and made the readers look at the replay first. Terminal suite: 14 of 14 runs pass with all 14 cores saturated, before 1–3 of 4–8 failed
- Not done on purpose: the UI (phase 14), the Settings switch (phase 15). Scripts that read stdin interactively work through the terminal socket; a `Terminal here` and `docker › app` target are later

## Phase 14 — Packages UI (2–3 d) — done
- [x] Sidebar: repositories grouped by root, tool colour marks, script counts, a running dot, branch, tools and scripts expandable; toolchain filter chips; search over repositories and scripts (grouped `REPOSITORIES · n` / `SCRIPTS · n`, highlight, `repo › tool` line, Run/Stop on every script row, arrow keys, `/` shortcut)
- [x] Repository page `/packages/:repo`: name, path, branch, detection chips (`file → tool`), scripts per tool and package (name, exact command, last result "✓ done · 3m ago" / "✗ exit 1" / "stopped", Run/Stop), Install button with its command, output tabs with `TerminalView` (colours, replay after reload, exit state, Stop, close). A search result or a link opens the page scrolled to its script (`?tool=&package=&script=`)
- [x] States: turned off (explanation + warning + switch + Settings link), not scanned, no repositories, repository not found, tool not installed (Run and Install disabled with the reason), broken file (message), no scripts, not runnable
- [x] Status bar for the workspace: toolchain versions found, tasks running, repos. Workspace tab: repo count and a green dot while something runs
- [x] Stop asks first when the script has run for a minute or more; closing a running tab says it ends the script
- [x] Sessions are polled (2.5 s in the workspace, 10 s elsewhere while something runs, never while the feature is off)
- **Found by looking at it, fixed:** the output tab and the `$ command` strip were dark text on the always-dark terminal in the light theme (the Docker terminal page had the same bug in its "Session ended" banner); the output panel was pushed below the fold in a 980 px window (now side by side from the container width, stacked with an equal share below it); the status bar wrapped at 980 px
- **Verified in a real browser against the real binary:** turn on from the disabled screen → scan → run `dev` (green output) → reload (tab, row and badge come back, running 1 m) → Stop (confirmation text seen, 2 processes before, 0 after) → a failing script shows `✗ exit 1` → search `lint` → Run from the result → a yarn project shows "yarn not installed" with Run disabled
- Not in this phase: Settings switch (15), docs (15), Dependencies / Outdated / Env, run target `docker › app`, Open in editor, Terminal here
- **Done when:** met except the comparison "by computed styles" against boards 02/03, which was done for the output panel contrast and the layout, not for every element

## Phase 15 — Settings, docs, release v0.2.0 (1 d) — done, release is the user's tag
- [x] Settings → Packages: the switch with a plain warning, the repository count, the programs found (one chip per program) and the ones not found, and a warning when the login shell's PATH could not be read. Turning it off with scripts running asks first and says how many end
- [x] **Turning it off ends every script** (`Manager.CloseScripts`, logged): a script must not outlive the switch; container shells are untouched. A test fails without it (3 processes survived)
- [x] `GET /packages` returns `path_source` / `path_problem`
- [x] Docs: `guide/packages` (detected tools, running, Stop, PATH, off switch), security section (what runs, what does not, the login shell that runs once), settings, config, API, install, the AI skill (`skills/dock-duck` 0.2.0 + `references/packages.md`), README
- [x] Production-binary audit (real binary, password set, no mocks): no login → 401 on every route; logged in, feature off → 403 `packages_disabled` on every route; turning it on without the CSRF token or from a foreign Origin → 403 and it stays off; run without CSRF or from a foreign Origin → 403; a script named `bad;touch /tmp/pwned15` is listed, answers 422 `not_runnable`, and the file is not created; the output WebSocket: no cookie 401, foreign Origin 403, good 101 with the output and without the service manager's `INVOCATION_ID`; turning it off with `dev` running: 2 processes → 0, `/packages/running` 403, the old session's socket 404, `/terminals` lists no script
- **Found while writing the docs:** my own security text claimed the only thing executed outside a Run is `<tool> --version`; the login shell that reads the PATH also runs once, and runs the user's start-up files. Docs now say so
- **Not done by me, on purpose:** the tag and push (`v0.2.0`) and the check that an install updated from v0.1.x through Settings → Updates shows the new tabs: both need the release to exist
- [x] **Done when:** v0.1.1 from the release, Settings → Updates → "Update to v0.2.0": restarted as v0.2.0 with the Docker | Packages tabs (checked on the published release). CI first failed on a racy test (`setsid` child checked once); fixed in 06d24c7 before tagging

## Phases 16–22 — Git workspace (planned, not started)
Plan, measurements and decisions: `doc/09-git.md`. Waits for the user's answers to its open questions.
- [x] 16 Git backend: overview and reading — **done**. `internal/gitrepo` (runner, discovery, status, base branch, log/graph, show, diff, compare, branches, tags, stashes, remotes) and `internal/api/git.go`. Every read carries `readFlags` (fsmonitor, pager, hooksPath, showSignature off, no network transport, no optional locks) plus per-repository empty `filter.<name>.*` for filters the repo's own config defines (also through `include.path`); diff/log/show/blame use `--no-ext-diff --no-textconv`; GIT_* overrides from the environment are dropped. `TestAHostileRepositoryConfigRunsNothing` covers 14 reads against a repo whose config points fsmonitor, pager, external diff, textconv, diff command, clean/smudge/process filters (direct and included), hooks, gpg, ssh, askpass, credential helper and an `ext::` remote at a program; it fails when either the filter overrides or `core.fsmonitor=false` are removed (both checked). Base branch: Settings `git_base` + per-repo override; compared by full ref (a tag named `main` does not confuse it). Real run of the built binary on ~/prj: 43 repos in 57 ms (98 ms with discovery), erp-back detail 41 ms, log page 10 ms, page at 2000 commits 8 ms; HEAD, index mtime and status of all 43 repos identical before and after, no lock file left. The gitrepo and git API tests also pass with git 2.43 (ubuntu 24.04, what CI runs) and 2.47 (node:lts)
- [x] 17 Git tab: one-glance overview of every repository — **done**. Top tab **Git** (count, amber dot when repos have changes or problems); `/git` overview (filters All/Changed/To push/To pull/No upstream/Problems with counts, sort Needs attention/Recent/Name/Most changes, compact/comfortable, grouped by root, row = name + path below its root, branch chip (detached in amber), sync ↑↓/✓/no upstream, change bar with tooltip (a clean repo shows a dash), author avatar + subject + time, state badges in one case and one colour per state, hover/focus actions column (open; fetch/pull/push/terminal shown locked until the write switch and phase 20)); read-only banner; empty states (no git, no roots, no repos, nothing matches); refresh every 15 s while visible and on window focus (local only); sidebar with its own search (`/`), coloured dot = same tone as the row, counts; status bar (changed / to push / to pull / no upstream, git version, read-only); Alt+K lists repositories. `/git/:repo` page for now: header (breadcrumb, branch, upstream ↑↓, **vs base picker** that saves a per-repo base, rebase/merge banner with progress, locked write buttons as icons below 1536 px) and tabs Changes (list only) / Branches (tracking, sync, vs base, merged) / Stashes / Remotes (masked URLs); phases 18-20 replace these tabs. Tested in the browser on the built binary against ~/prj (43 repos): counts 7/3/2/9/0 match the API, every filter/sort/search/density, the base picker (develop → `vs develop ↓4 ↑2`, saved, reset clears it), light and dark, 1024 px (table scrolls inside, page does not), palette `erp-back git` → repo page, a repo opened directly fills the sidebar. The other 42 repos were byte-for-byte unchanged (HEAD, index mtime, status); dock-duck's own index mtime changes only from `git describe --dirty` in `make build`.
- 18 Changes and commit (diff viewer, stage hunks, commit with hooks)
- 19 History graph (Git Graph style)
- 20 Branches, remotes, fetch/pull/push, stash, merge/rebase start
- 21 GitLens-style reading (file history, blame, activity)
- 22 Settings, docs, audit, release v0.3.0

## Later / ideas
Multi-host agent mode, image/volume/network pages, compose templates, project groups/tags, notifications on unhealthy, Podman support.

Packages follow-ups: Dependencies / Outdated / Env tabs, run target `docker › app`, Open in editor, Terminal here. Databases workspace (the tab exists as "soon").
