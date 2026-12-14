---
name: dock-duck
description: Use when installing, running, updating or troubleshooting DockDuck, the web GUI for Docker Compose projects and the scripts of your repositories.
version: 0.4.0
license: MIT
---

# DockDuck

A web GUI for the Docker Compose projects a person already has: up, down, start, stop, restart, pull, build, live logs, a PTY terminal in any container, compose and `.env` editing, registry login, and every published port. **One Go binary with the Vue UI inside**, listening on `127.0.0.1:9473`. It works on the user's own folders and compose files and keeps no copy. Docker contexts are listed and switched, never created or removed.

Docs: https://mnr73.github.io/dock-duck/ . Source: https://github.com/mnr73/dock-duck . Details for each task are in `references/`.

## When to use

- The user wants to install, run, update or remove DockDuck, or put it on a server.
- Something in DockDuck fails (blank page, "cross-origin", terminal stuck, project missing).
- The user asks how to script it (HTTP API) or where its state lives.

Do not use it to run a single `docker compose` command for the user; just run that command.

**Packages tab (v0.2.0):** a second workspace that finds the scripts of the repositories under the roots (npm/pnpm/yarn/bun, Composer, Artisan, Make, cargo, go, flutter, uv/poetry) and runs and stops them with live output. **Off by default**: scripts run on the host as the DockDuck user. Details in `references/packages.md`.

**Git tab (v0.3.0):** every repository under the roots at a glance (branch, ↑↓, changes, state); a repository page with diffs (side-by-side/unified), stage/unstage/discard of files **and single hunks**, and commit with the user's hooks shown live; a History tab with a Git Graph-style commit graph, search, commit details and compare. Branches (checkout with stash/carry, create, rename, delete), stashes, Fetch/Pull/Push and Terminal here run as live sessions in a panel under the page (ssh asks for a passphrase there); merge/rebase stop on conflicts with Continue/Abort in the banner; History's commit menu cherry-picks, reverts and resets. The Files tab finds a file (press `t`) and shows its blame (who last changed each line, coloured by age) or its history through renames; line numbers in any diff open the blame at that line. The Activity tab shows commits per week, contributors and tags. Blame reads committed files only, so uncommitted edits are not in it. "Fetch all" on the overview cannot ask for a passphrase: a repository with such a key shows *fetch failed*; fetch it from its own page. Reading is always on and runs no repository code; **changes are off by default** (Settings → Git, `git_write_enabled`). Settings → Git also shows the git version, the identity commits get, whether an ssh agent runs and which keys exist: check it first when a push asks for a passphrase or a commit says git does not know who you are. A commit that "does nothing" usually failed a hook: its output is under the message box. "git does not know who you are" means `git config --global user.name/user.email` is missing for the DockDuck user. A hunk action that says "the file changed since…" is the safety check after an edit outside: the diff reloads, try again.

## Install and update

```sh
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh        # install, and update by running it again
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh -s -- --service   # + systemd unit
dockduck                  # http://127.0.0.1:9473
dockduck update           # or: Settings -> Updates
```

**Desktop app** (the same program in its own window, tray and menu entry; Linux 64-bit Intel/AMD only, needs GTK 4 and WebKitGTK 6):

```sh
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh -s -- --desktop    # install, and update by running it again
dockduck-desktop            # or the menu entry; --hidden starts in the tray; --quit-on-close
```

It is a separate install from the web server (`dockduck`); both share `~/.config/dockduck/config.json`. It never updates itself: *Settings -> Updates* and *About* show the command above (`can_install` is false on purpose). Closing the window hides it (terminals and scripts keep running; the tray icon or a second launch brings it back, tray *Quit* ends it). Start at login is **off by default** and lives in *Settings -> Desktop* (it writes `~/.config/autostart/io.github.mnr73.dockduck.desktop`; `Hidden=true` there counts as off). Do not offer the desktop build for a server: it needs a display.

Linux and macOS, amd64 and arm64 only (the desktop app: linux/amd64). The installer verifies the download's SHA-256 against the release's `checksums.txt` and refuses on mismatch. Updating never happens on its own: only on `dockduck update`, the installer, or the Settings button.

## Rules that surprise people

- **Default bind is loopback.** Any other `--addr` (`0.0.0.0`, `:9473`, a LAN IP) **refuses to start without a password**: run `dockduck passwd` first (as the user that runs the service).
- **No password + loopback = open.** Anyone on that machine can use it; the UI offers "Set password". First-time setup from a browser is only allowed from the machine itself.
- **No built-in TLS.** Put nginx or Caddy in front (`deploy/` has both). The proxy must forward `Host`, set `X-Forwarded-Proto: https` and pass WebSockets, or login works but the terminal hangs and actions say "cross-origin".
- **With a password any Host name is accepted; without one only `localhost` and IPs** (DNS-rebinding guard).
- Under systemd use `Restart=always`: an in-app update exits cleanly and relies on the manager to start the new binary.
- Docker access is root access: tell the user to use a long password and TLS before exposing it.
- `down -v` needs the project name typed. `down` is deliberately not in the command palette.
- A dev build (`dev` or a `-dirty` version) cannot compare or update itself.

- **Packages is off until a person turns it on** (Settings -> Packages, or the button on the tab). Do not turn it on for the user unasked: it lets whoever can log in run what the repositories contain. Off = every `/api/v1/packages` route is `403 packages_disabled`; turning it off ends every running script.
- **Scripts use the PATH of the user's login shell** (asked once with `$SHELL -ilc`, cached), so nvm's node is found even under systemd. A tool that is missing is "not installed" with Run disabled, not an error. Restarting DockDuck ends running scripts.

## Where things are

| What | Where |
|---|---|
| Settings, roots, password hash | `~/.config/dockduck/config.json` (0600; `--config` overrides) |
| Per-browser prefs (theme, accent, terminal defaults) | the browser's local storage |
| Docker login | `~/.docker/config.json` (DockDuck calls `docker login`) |
| Logs under systemd | `journalctl -u dockduck -f` |

## Commands

`dockduck [--addr HOST:PORT] [--config FILE]`, `dockduck passwd`, `dockduck update [--check]`, `dockduck version`. Env: `DOCKDUCK_TERMINAL` (native terminal command), `DOCKDUCK_UPDATE_API` (mirror, set by whoever starts it). See `references/cli-and-config.md`.

## Troubleshooting

Match the message, then read `references/troubleshooting.md`:

| Message | Cause in one line |
|---|---|
| "No password is set on this server, so it cannot be used from the network yet" | opened remotely with no password: run `dockduck passwd` on the server |
| "refusing to listen on ... without a password" | non-loopback `--addr` before a password exists |
| "this host name is not allowed while no password is set" | open server reached by a domain: set a password, or use localhost/IP |
| "cross-origin request refused" | proxy rewrites `Host` |
| terminal / logs "connecting" forever | proxy does not forward WebSockets |
| "Can't reach the Docker daemon" | selected context is down, or the user is not in the `docker` group |
| Settings -> Updates "not writable" | binary lives where the user cannot write: `sudo dockduck update` |
| "Packages is turned off" / `packages_disabled` | the switch is off: Settings -> Packages |
| "X is not installed (or not on the PATH scripts use)" | the program is not on the login shell's PATH; install it, or check Settings -> Packages ("PATH could not be read") |
| "this script is already running" (409) | stop the running one first |

## Scripting

The UI uses a JSON API under `/api/v1` (WebSockets under `/ws/v1`). With a password: log in, keep the cookie, send `X-CSRF-Token` (from `GET /api/v1/auth/status`) on every non-GET. Without one on loopback it is open. Full contract: `references/http-api.md`.
