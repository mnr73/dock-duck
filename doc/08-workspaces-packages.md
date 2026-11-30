# 08 — Workspaces and the Packages tab

Design: `doc/design/DockDuck-workspaces.html` (3 boards: Docker + search, Packages, Packages with search active; components: workspace tabs, status bar v2, sidebar v2, task runner). Board 01 is the existing Docker UI plus the new top tabs and sidebar search.

## What changes

1. **Top workspace tabs** — `Docker` (first), `Packages`, `Databases` (disabled, dashed "soon" pill), `+`. Each tab shows a count and a status dot (Docker `9/12` amber, Packages `6` green). A workspace is a registry entry, so Databases later is one entry, not a rewrite.
2. **Sidebar search** — Docker: search projects and services (`/` focuses it). Packages: search repositories and scripts; results grouped (`SCRIPTS · 5`), the matched text highlighted, a `project › tool` line, and a Run/Stop button on each script row.
3. **Packages workspace** — scan the existing roots for repositories, detect their tools, read their scripts, and Run/Stop them with output.
4. **Status bar v2** — adds detected toolchain versions (`node 22.11 · pnpm 9.12`, `php · composer`, …), "N tasks running" and "6 repos · scanned 2 min ago".

## Decisions (agreed with the user)

| # | Decision |
|---|---|
| W1 | Packages is **off by default**. A switch in Settings turns it on; until then the tab shows an explanation and the switch, and every `/api/v1/packages*` call answers 403 `packages_disabled`. Reason: scripts run **on the host as the DockDuck user**, which on a server is wider than Docker access. |
| W2 | Scripts run in the **same PTY + persistent session machinery as the container terminal** (`internal/terminal`): colours, interactive keys (`r` in `flutter run`, `artisan tinker`), replay after reload, one viewer at a time, `^C` for Stop. |
| W3 | First version = scripts + Run/Stop, sidebar search, and an **Install** button. **Later:** Dependencies / Outdated / Env tabs, run target `docker › app`, Open in editor, Terminal here. |
| W4 | All the tools in the table are detected from day one (below). A tool that is not installed on the machine is shown as "not installed" with Run disabled, never as an error. |
| W5 | Databases: only the disabled tab. No code behind it. |

## Detection

| Tool | Marker | Scripts come from | Install |
|---|---|---|---|
| Node | `package.json` | `scripts` (run with the manager below) | `<pm> install` |
| — manager | `packageManager` field, else lockfile (`pnpm-lock.yaml`, `yarn.lock`, `bun.lock*`, `package-lock.json`), else npm | | |
| PHP / Composer | `composer.json` | `scripts` | `composer install` |
| Laravel | `artisan` | fixed list: `migrate`, `migrate:status`, `queue:work`, `test`, `tinker`, `optimize:clear`, `serve` | — |
| Python | `pyproject.toml` | `[project.scripts]`, `[tool.poetry.scripts]`, `[tool.uv]`; manager = `uv` (uv.lock) / `poetry` (poetry.lock) / `pip` | `uv sync` / `poetry install` / `pip install -e .` |
| Flutter | `pubspec.yaml` | fixed: `run`, `build apk`, `build ios`, `test`, `analyze`, `pub get` | `flutter pub get` |
| Rust | `Cargo.toml` | fixed: `run`, `build`, `test`, `check`, `clippy` (+ `--bin` for each `[[bin]]`) | `cargo fetch` |
| Go | `go.mod` | fixed: `run ./cmd/*`, `test ./...`, `build ./...`, `vet ./...` | `go mod download` |
| Make | `Makefile` / `makefile` / `GNUmakefile` | targets parsed from the file (no `make -p`: it can execute things) | — |

Facts from this machine (for fixtures and expectations): ~38 `package.json`, 17 `composer.json` + 17 `artisan`, 3 `Cargo.toml`, 1 `pubspec.yaml`, 1 `Makefile`, no `go.mod` or `pyproject.toml`; installed: node, npm, pnpm, php, composer, cargo, make; **not** installed: yarn, bun, uv, poetry, go, flutter, dart.

## Architecture

- **Backend** `internal/packages`: `Scan(roots)` → repositories → detected tools → scripts; `Toolchains()` → versions (`<tool> --version`, cached, 5 s timeout). Reuses the configured roots and `scan_depth` (no second list of roots).
- **Run** = `terminal.Manager.OpenTagged` with a host spawner. The **client sends only ids** (`repo`, `tool`, `script`); the server derives the argv from what it detected and from fixed templates. A command string is never accepted from the browser (same rule as compose file ids).
- **API** (all behind auth + CSRF, and `packages_enabled`):
  `GET /packages` (repos + toolchains + scan time), `POST /packages/rescan`, `GET /packages/{repo}`, `POST /packages/{repo}/scripts/{tool}/{script}/run` → `{terminal_id}`, `POST …/stop`, `POST /packages/{repo}/install`. Output rides the existing `/ws/v1/terminals/{id}`. Running state is `terminals` filtered by `kind=script`.
- **Frontend**: `workspaces` registry + `WorkspaceTabs`, route groups `/` (Docker, unchanged URLs) and `/packages…`, `usePackagesStore`, reuse `TerminalView` for output tabs.

## Risks to prove in the first backend phase

1. **PATH.** Under systemd the service has a minimal PATH, and version managers (nvm, fnm, volta, asdf) live in shell init files. Proposal: run scripts through the user's login shell (`$SHELL -lc '<fixed argv>'`, argv quoted by the server). Must be verified with a real nvm-style install and with the systemd unit.
2. **Stop must stop the tree.** `pnpm dev` starts vite, which starts esbuild; `flutter run` starts adb helpers. Proposal: own process group, `SIGINT` to the group, `SIGTERM` after 5 s, `SIGKILL` after 10 s. Verify no orphan is left (`pgrep` before/after) for pnpm, php artisan and cargo.
3. **Server restart** ends running scripts (they are children). Say it in the UI; do not pretend they survive.
4. **Monorepos.** A "repo" is the nearest `.git` ancestor; every directory with a marker inside it is a *package root* shown under the repo (dock-duck has `apps/web` and `apps/server`). The Docker scanner stops at a compose project; this one must not stop at the first marker, but still skips `node_modules`, `vendor`, `target`, `dist`, `build`, hidden directories.
5. **Secrets in output** are not masked (it is a terminal). Same as the container terminal; document it.
6. **Arbitrary code.** A `package.json` script is code from the repository. Running it is what the user asked for, but the UI shows the exact command next to every Run button (as in the design).

## Open questions (tagged with the phase they block)

- (Phase 12) Which dependency directories to skip beyond the list above (`.venv`, `.dart_tool`, `Pods`, `build`)?
- (Phase 13) Should a script that exits keep its output tab until closed? (design: yes, with the exit state).
- (Phase 14) Per-user ordering/pinning of repos? Not in the design: leave out.
