# Packages: scripts of your repositories

The **Packages** tab at the top lists the repositories below your root directories, shows what can be run in each (npm scripts, Composer scripts, Artisan commands, Make targets, cargo, go, flutter, Python) and lets you **Run** and **Stop** them with live output. It is for the things you type in a terminal every day: `pnpm dev`, `php artisan queue:work`, `make test`.

::: warning It is off until you turn it on
A script runs **on the machine DockDuck runs on, as the user DockDuck runs as**. A `package.json` script is code from the repository, and it can do anything that user can do. That is more than Docker access gives, so the feature is off by default.

Turn it on from the Packages tab (*Turn on Packages*) or **Settings → Packages**. While it is off, every `/api/v1/packages` request answers `403 packages_disabled` and nothing reads your folders for this feature.
:::

## What is detected

| Tool | Found by | What you can run |
|---|---|---|
| npm, pnpm, yarn, bun | `package.json`. The manager is the `packageManager` field, else the lock file (`pnpm-lock.yaml`, `yarn.lock`, `bun.lock`), else what the workspace it belongs to uses (a monorepo keeps one lock file at its top), else npm | every entry of `scripts` |
| Composer | `composer.json` | every entry of `scripts` |
| Artisan (Laravel) | `artisan` | `migrate`, `migrate:status`, `queue:work`, `test`, `tinker`, `optimize:clear`, … |
| Make | `Makefile` | every target |
| Cargo | `Cargo.toml` | `run`, `build`, `test`, `check`, `clippy`, and each `[[bin]]` |
| Go | `go.mod` | `run ./cmd/<name>` for each command, `test ./...`, `build ./...`, `vet ./...` |
| Flutter / Dart | `pubspec.yaml` | `run`, `build apk`, `build ios`, `test`, `analyze`, `pub get` |
| Python | `pyproject.toml` | with **uv** or **poetry**: the project's scripts and the `.py` files next to it that look like entry points. With plain pip the entry points are listed but cannot be run (they need an activated environment) |

A repository is the nearest `.git` folder. A monorepo shows every package inside it under its own heading (`apps/web`, `apps/server`). `node_modules`, `vendor`, `target`, `dist`, `build`, `venv`, `__pycache__`, `Pods` and hidden folders are skipped. Scanning only **reads files**: no code from a repository is executed to find its scripts.

Each tool has an **Install** button for its dependency command (`pnpm install`, `composer install`, `cargo fetch`, …).

## Running things

- **Run** starts the script in a real terminal on the host, so colours, progress bars and `Ctrl+C` behave as in your own terminal. The exact command is shown next to every Run button.
- The output opens in a tab on the right (below the list in a narrow window). It **keeps running when you leave the page or reload**, and the tab, the row and the running badge come back.
- **Stop** is `Ctrl+C` for the *whole process tree*: `SIGINT` to the group, `SIGTERM` after 5 seconds, `SIGKILL` after 5 more. Children that started their own session (daemons, `setsid`) are found by an environment marker and ended too (Linux). A script that has run for a minute or more asks before stopping.
- The same script cannot run twice at once, and at most 8 scripts run at the same time.
- The last result stays in the row: `✓ done · 3m ago`, `✗ exit 1`, `stopped`.
- **Closing a running tab ends the script.** Restarting DockDuck ends every script, because they are its children; the tabs are then empty.

## Search

The sidebar search (press `/`) finds repositories and scripts together, groups them (`SCRIPTS · 5`), highlights the match and shows `repo › tool` under each result. Every script result has its own Run/Stop button, and the chips under the box filter by tool.

## Which programs it uses

`node`, `php`, `cargo` and friends are looked up on the `PATH` of **your own login shell**, asked once when the feature is first used (a few seconds at most, then cached). That is how a script gets the same `node` as your terminal even when DockDuck was started by systemd or a desktop launcher, where version managers such as nvm are not loaded.

That lookup starts your shell the way a terminal window does, so it runs your own start-up files (`.zshrc`, `.bashrc`) once. If it fails or takes longer than 8 seconds, DockDuck's own `PATH` is used and **Settings → Packages** says why. A tool that is not found is shown as *not installed*, with Run turned off, never as an error.

## Turning it off

**Settings → Packages** (or any `packages_enabled: false`) ends every running script and forgets their output, then the tab shows the *turned off* screen again. Container terminals are not touched.

## Not here yet

Dependencies and Outdated tabs, running PHP tasks inside a container (`docker › app`), *Open in editor* and *Terminal here*. The *Databases* tab is a placeholder.
