# Settings and shortcuts

Changes save as you make them.

| Group | Setting | Stored |
|---|---|---|
| Appearance | Theme, accent colour (the logo follows it), density | this browser |
| Project discovery | Scan depth (1 to 8; changing it rescans), roots | on the server |
| Docker | Context on launch, *also switch the docker CLI*, Compose version | on the server |
| Packages | The switch that turns scripts on or off (off by default), the programs found, where the PATH came from | on the server |
| Git | *Allow changes to repositories* (off by default; reading is always on), the base branch for *behind · ahead*, and what git sees on this machine: version, the identity commits get, the ssh agent and key names, known hosts | on the server |
| Terminal | Default shell, user, font size | this browser |
| Behavior | Confirm before compose down, toasts for finished operations | this browser |
| Desktop | *Start DockDuck when I log in* (off by default; only in the desktop app) | your desktop session (`~/.config/autostart`) |
| Login | Set or change the password, sign out | on the server |
| Updates | Check for a new version; the web server installs it itself, the desktop app shows the command to run | |

**About** (the *i* icon above the gear) shows the version, whether this is the web server or the desktop app, the author, the license, and links to the source code, the releases, the documentation and the issue tracker. For the desktop app it also shows the GTK and WebKitGTK it runs on, and everywhere it shows the command that updates this installation.

*Also switch the docker CLI* is off by default: DockDuck uses its own selected context and does not change what `docker context show` says in your terminal unless you turn it on.

*Packages* is explained in [Packages and scripts](/guide/packages). Turning it off ends every running script.

## Keyboard

| Keys | Action |
|---|---|
| `Alt + K` | Command palette: pages, projects, the open project's tabs and safe actions |
| `?` | Show the shortcut list |
| `[` | Collapse or expand the sidebar |
| `g` then `p` / `o` / `r` / `s` | Projects / Ports / Registries / Settings |
| `/` | Focus the sidebar search (projects in Docker, repositories and scripts in Packages) |
| `Ctrl/Cmd + F` | Search in the log |
| `Ctrl/Cmd + S` | Save the compose file or .env |
| `Ctrl/Cmd + Enter` | Commit (on a repository's Changes tab) |

Single keys are ignored while you type in a field, the editor or a terminal. `down` is deliberately not in the palette.
