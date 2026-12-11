# Security

## What you are protecting

Docker access equals root on the machine. DockDuck can start containers, open shells in them and edit compose files, so anyone who gets in can do what root can do. Everything below follows from that.

## What DockDuck does

| Area | Behaviour |
|---|---|
| **Where it listens** | `127.0.0.1:9473`. Any other address refuses to start without a password |
| **Login** | argon2id password hash (stored `0600`), `HttpOnly` + `SameSite=Strict` session cookie, `Secure` behind HTTPS. Sessions end after 12 h idle or 7 days, and when the password changes |
| **Brute force** | 4 free attempts, then a growing lock (5 s up to 15 min); while locked even the right password is refused; a global cap stops attempts spread over many addresses |
| **CSRF** | Every change needs a per-session token and a same-origin `Origin`. WebSockets check `Origin` and the session |
| **DNS rebinding** | While no password is set, only `localhost` and IP literals are accepted as the host name |
| **Sign out** | Closes the terminals and live streams of that session |
| **Files** | Only the project's own compose files and `.env` can be read or written. Paths come from the server, never from the browser. Writes are atomic with a `.bak` |
| **Secrets** | `.env` secrets are masked on the server until you reveal them. Registry passwords go to `docker login` over stdin and are never stored, logged or returned |
| **Commands** | Always argument lists, never a shell string. Names are validated |
| **Updates** | Only when you ask. The download must match `checksums.txt` of the same release |

## Packages: scripts run on the host

The **Packages** tab runs scripts from your repositories (`package.json`, Makefile, …) **on the machine, as the user DockDuck runs as**. That is wider than Docker access, so:

| Area | Behaviour |
|---|---|
| **Off by default** | Turned on by a person in Settings. While off every `/api/v1/packages` request is `403` and nothing is scanned |
| **No command from the browser** | A request names a script by the ids of the last scan. The server re-reads the repository, finds that script and builds the command from fixed templates. A script name must be plain (starts with a letter or digit, then letters, digits and `: _ . - / @`, at most 100 characters). Anything else (spaces, `;`, `$(`, a leading `--`) is listed but cannot be run, and the name is only ever passed as one argument, never through a shell |
| **Scanning runs no repository code** | Finding scripts only reads files. Outside a Run DockDuck starts only two things: `<tool> --version` from a fixed list, and **once, your own login shell** (`$SHELL -ilc`, 8 s limit) to read its `PATH`. That shell runs *your* start-up files (`.zshrc`, `.bashrc`), exactly as opening a terminal does, and nothing from a repository |
| **Login and CSRF** | The same as every other route: session cookie, CSRF token, same-origin check; the output WebSocket needs the session and a same-origin `Origin` |
| **Programs** | The absolute path comes from the `PATH` of your login shell, never from the repository or the current folder |
| **Environment** | Service-manager variables (`INVOCATION_ID`, `NOTIFY_SOCKET`, …) are removed from a script |
| **Limits** | The same script cannot run twice; 8 scripts at once |
| **Stop** | Ends the whole tree, including children that left the process group (Linux) |
| **Not your repository** | A repository owned by another user is listed as *not owned by you*; every read and write answers 403 `not_owned`. DockDuck never adds a `safe.directory` exception |
| **Tokens in remote URLs** | A remote like `https://user:token@host/…` is shown masked in every answer and never logged |
| **Settings shows names only** | The ssh section lists key FILE names and known-host names; no key, agent socket content or config value beyond `user.name`/`user.email` is read |
| **Off again** | Turning it off ends every running script |

Treat the switch like giving someone a shell: with a password set, anyone who can log in can run whatever the repositories in your roots contain.

## Git

| Area | Behaviour |
|---|---|
| **Reading runs no repository code** | Overview, status, diffs, branches and stashes run `git` (argv, never a shell) with the repository's own fsmonitor, pager, external diff, textconv and filters switched off, so a repository copied from someone else cannot start a program by being looked at. Your global config (for example git-lfs) stays in effect. A test proves this for every read command |
| **Not yours, not opened** | A repository owned by another user is shown as *not owned by you* and not read. DockDuck never adds a `safe.directory` exception |
| **No network on its own** | Nothing contacts a remote until you click Fetch, Pull, Push or Fetch all. Local commands (stage, checkout, stash, merge of a local branch…) run with `protocol.allow=never`, so even a partial clone cannot reach out to fetch missing objects |
| **No program as a remote** | Fetch, pull and push refuse the `ext::` and `fd::` transports whatever the repository's config says, so a remote URL cannot be a command line. A test proves the program does not start |
| **Changes off by default** | Stage, discard, commit, checkout, branches, stashes, fetch / pull / push, merge / rebase / cherry-pick / revert / reset and Terminal here answer `403 git_read_only` until **Settings → Git** allows them. They run as the user DockDuck runs as, with that user's config, **hooks** and ssh keys |
| **Terminal here is a shell** | It is the same as a terminal on the machine for whoever can log in to DockDuck; it sits behind the same switch and ends with it |
| **Names, not commands** | Branch names are checked with `git check-ref-format` and passed after `--end-of-options`; cherry-pick, revert and reset take only a whole commit hash; stash actions carry the stash's hash. Deleting an unmerged branch needs its name typed back, a hard reset the commit's short hash |
| **Hooks run on commit** | That is what you expect from husky or lint-staged, and it is why the switch exists: with a password set, anyone who can log in can run a repository's hooks by committing in it. Hooks get your login-shell PATH, no editor, no pager, no terminal prompt and none of the service manager's variables |
| **No command from the browser** | A request names files that the server finds in the current change list; a path outside the repository or not in the list is refused. A commit message is written to a temporary file (passed with `-F`, deleted afterwards), never placed on the command line |
| **Hunks match what you saw** | A hunk action carries a digest of the diff on screen; if the file changed since, nothing is applied |
| **Discard needs a confirmation** | The API refuses a discard without `confirm: true` |
| **Off again** | Turning changes off ends every git command and terminal that is running, with their hooks |

## What it does not do

- **No TLS of its own.** Use a [reverse proxy](/server/reverse-proxy) or an SSH tunnel.
- **No multiple users or roles.** One password.
- **No protection from someone who can already run Docker or read the config file on the machine.** They own it already.

## Recommendations

1. Keep it on `127.0.0.1` and reach it through an SSH tunnel when you can.
2. Otherwise: HTTPS reverse proxy, a long password (a few random words), and restrict the proxy by IP or VPN if possible.
3. Run it as an ordinary user in the `docker` group, not as root.
4. `dockduck passwd` on the machine resets a lost password and ends every session.
5. Updates replace the binary: install from the official release only, and keep the in-app update to the official repository (it is not configurable from the page).
