# Install and update

DockDuck comes in two builds. Both need the `docker` command (with the Compose plugin) on the same machine, and a user that may use Docker.

| | Web server | Desktop app |
|---|---|---|
| What it is | one file; you open it in a browser tab | the same program in its own window, with a tray icon and a menu entry |
| For | a server, or a machine where you like a browser | your own Linux computer |
| Systems | Linux, macOS (Intel and Apple/ARM) | Linux, 64-bit Intel/AMD (needs GTK 4 and WebKitGTK 6) |
| Install | `... \| sh` | `... \| sh -s -- --desktop` |

They are separate: installing one never touches the other, and they share one config file (`~/.config/dockduck/config.json`), so your roots and settings are the same in both.

## One command: the desktop app

```sh
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh -s -- --desktop
```

It installs `dockduck-desktop` into `~/.local/bin` (or `/usr/local/bin`), adds **DockDuck** to your applications menu with its icon, and checks the download's SHA-256 first. Open it from the menu, or run `dockduck-desktop`.

It needs GTK 4 and WebKitGTK 6. They are usually already there on a current desktop; if not:

```sh
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4      # Ubuntu 24.04+ / Debian 13+
sudo dnf install gtk4 webkitgtk6.0                  # Fedora
sudo pacman -S gtk4 webkitgtk-6.0                   # Arch
```

If the installer says the app does not start, this is why. On a server (no screen) install the web server instead.

**Update:** run the same command again. It installs only when a newer version exists. *Settings → Updates* and *About* show this command with a copy button, and tell you when a new version is out. The window cannot replace itself, because the file it runs from is the one being replaced.

**Closing the window** only hides it: terminals and running scripts keep going, and the tray icon brings it back (*Quit* in the tray ends everything). Starting it a second time shows the window that is already open. To start with no window, run `dockduck-desktop --hidden`; to make closing quit, `--quit-on-close`.

**Start at login** is off. Turn it on in *Settings → Desktop*: it writes `~/.config/autostart/io.github.mnr73.dockduck.desktop`, and the app then starts in the tray, quietly. Turning it off removes the file. If you switch it off in your desktop's own settings, DockDuck shows it as off.

## One command: the web server

```sh
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh
```

The script:

1. detects your system and CPU,
2. downloads the latest release from GitHub,
3. **checks its SHA-256 against the release's `checksums.txt`** and stops if they differ,
4. installs `dockduck` into `/usr/local/bin` (using `sudo` if needed) or `~/.local/bin`.

Then start it:

```sh
dockduck
```

and open <http://127.0.0.1:9473>.

The same script is also served straight from the repository, which works even if this site is down:

```sh
curl -fsSL https://raw.githubusercontent.com/mnr73/dock-duck/main/install.sh | sh
```

::: tip Read it first
Piping a script into `sh` means trusting it. [install.sh](https://github.com/mnr73/dock-duck/blob/main/install.sh) is short; read it before you run it.
:::

### Options

Pass them after `sh -s --`:

```sh
curl -fsSL https://mnr73.github.io/dock-duck/install.sh | sh -s -- --version v0.1.0
```

| Option | Meaning |
|---|---|
| `--version vX.Y.Z` | Install that release instead of the latest |
| `--dir PATH` | Install into `PATH` |
| `--service` | Also install and start a systemd service (Linux). See [systemd](/server/systemd) |
| `--user NAME` | The user the service runs as (must be in the `docker` group) |
| `--desktop` | Install the desktop app instead of the web server (Linux). Cannot be combined with `--service` |

## Update the web server

Any of these:

- **Run the install command again.** It installs only when a newer version exists.
- **`dockduck update`** (or `dockduck update --check` to only look).
- **Settings → Updates → Check for updates → Update.** DockDuck downloads the release, verifies it, replaces itself and restarts. Terminals and running scripts are ended by the restart.

DockDuck never contacts GitHub on its own. A check happens only when you ask.

If the binary sits in a folder your user cannot write (for example `/usr/local/bin` without root), updating from Settings explains that; run the install command with `sudo`, or `sudo dockduck update`.

## Manual download

Every [release](https://github.com/mnr73/dock-duck/releases) has `dockduck_<version>_<os>_<arch>.tar.gz` and `checksums.txt`.

```sh
sha256sum -c --ignore-missing checksums.txt
tar -xzf dockduck_*_linux_amd64.tar.gz dockduck
sudo install -m 755 dockduck /usr/local/bin/
```

## Uninstall

Desktop app:

```sh
rm -f ~/.local/bin/dockduck-desktop /usr/local/bin/dockduck-desktop
rm -f ~/.local/share/applications/io.github.mnr73.dockduck.desktop ~/.local/share/icons/hicolor/256x256/apps/dockduck.png
rm -f ~/.config/autostart/io.github.mnr73.dockduck.desktop      # start at login, if you turned it on
```

Web server:

```sh
sudo systemctl disable --now dockduck 2>/dev/null; sudo rm -f /etc/systemd/system/dockduck.service
sudo rm -f /usr/local/bin/dockduck ~/.local/bin/dockduck
rm -rf ~/.config/dockduck      # roots, settings and the password hash
```
