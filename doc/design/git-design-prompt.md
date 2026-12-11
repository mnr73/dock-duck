Add a new workspace to the existing **DockDuck** design: a **Git** tab. Keep everything that already exists exactly as it is (the top bar with the duck logo, the tabs `Docker | Packages | Databases (soon)`, the left icon rail, the sidebar with its search, the status bar at the bottom, colours, fonts, spacing, radius, icons). Git is the third tab: `Docker | Packages | Git | Databases (soon)`. Use the same dark theme and design tokens as the Packages boards, Geist and Geist Mono, Lucide icons, the amber accent. Desktop width 1440×900, plus one narrow (≈1024) check of the overview.

## What DockDuck is
A web UI, running on the developer's own machine or a server, that manages the folders he already has: Docker Compose projects (Docker tab) and the scripts of his repositories (Packages tab). The Git tab shows **every git repository under his root folders at one glance**, and then lets him look into one repository: changes, diffs, history graph, branches, and the everyday commands. References for the feel: VS Code **Git Graph**, **GitLens**, and **GitKraken**, but calmer and denser, like the rest of DockDuck.

## Realistic data to use (this is what his machine really has)
43 repositories under `~/prj`, grouped by root folder: `~/prj/shiva` (erp-back, erp-front, site-back, site-front, hojre-back, hojre-front, ticketing, wallet, shiva-connect, clock-cm-sim, catalog, payment…), `~/prj/mnr` (dock-duck, megabin-v2, rtl-fixer, turbo-sticker, erd-editor…). Remotes are `git@github.com:…` and `ssh://git@git.shivadev.ir:2424/it/…`. Branches like `main`, `develop`, `feature/packages-ui`, `fix/invoice-rounding`. Repos have 50 to 2 400 commits; erp-back has 42 branches. Today: 7 repos with changes, 4 ahead/behind, 9 without upstream, one in the middle of a rebase, one with a merge conflict, one on a detached HEAD.

## Boards

### 01 — Git overview (the main reason this tab exists)
The whole page answers "which of my repos needs me?" in one look.
- Header: `Git` title, summary chips `43 repos · 7 changed · 3 to push · 2 to pull · 9 no upstream`, buttons **Fetch all** (secondary; it only runs when clicked) and **Refresh**.
- Filter chips: All, Changed, To push, To pull, No upstream, Problems; sort: Recent activity / Name / Most changes; a compact/comfortable toggle.
- A dense list (table-like rows, grouped by root folder with a small path header). Each row:
  - repo name (bold) + short path in mono, muted;
  - **branch chip** with a branch icon (`main`, `feature/packages-ui`), detached shown as a short hash in a warning colour;
  - sync: `↑3 ↓1` in mono (green up, blue down), `no upstream` in muted text, `↑0 ↓0` shown as a quiet check;
  - a small **change bar** (stacked: staged green, modified amber, untracked grey, conflict red) with counts on hover, e.g. `2 staged · 5 modified · 1 untracked`;
  - last commit: subject (truncated), author avatar initials, relative time `3h ago`;
  - stash badge `2 stashes` when there are some;
  - state badges: `REBASING 3/7`, `MERGE CONFLICT`, `DETACHED`, `not owned by you` (git refuses it), `fetch failed`;
  - hover actions on the right: Open, Fetch, Pull, Push, Terminal (icons with tooltips). Write actions look disabled with a lock tooltip when writes are off (see board 05).
- Left sidebar (same component as Packages): search `Search repositories, branches…`, the repos list with a coloured dot per state and a count badge of changes, footer `43 repos · scanned just now`.
- Status bar additions: `7 changed · 3 to push · 2 to pull`.
- Empty states (small inset): no roots yet; no git repos found; git not installed.

### 02 — Repository: Changes and commit (GitKraken / VS Code feel)
Top: repo name, path, branch switcher chip (`⎇ feature/packages-ui ▾`), sync `↑3 ↓1`, buttons Fetch / Pull / Push, **Terminal**. A second-level nav: **Changes**, **History**, **Branches**, **Stashes**, (later) **Files**.
- Left column: **Staged (2)**, **Changes (5)**, **Untracked (1)**, **Conflicts (1)** lists, each file with status letter (M, A, D, R, U, ?) in a coloured mono pill, the file name bold and the folder muted; hover shows Stage/Unstage, Discard (destructive, red on hover), Open diff. "Stage all" / "Unstage all" on the headers.
- Centre: **diff viewer** with a toggle Side-by-side / Unified, line numbers, added/removed backgrounds, **word-level highlight** inside changed lines, collapsed unchanged regions (`⋯ 42 unchanged lines`), hunk headers with **Stage hunk / Discard hunk** buttons. Show a real-looking PHP or TypeScript diff.
- Bottom-left: the **commit box**: subject input with a 72-character hint counter, description textarea, `Amend last commit` checkbox, primary **Commit 2 files** button, secondary **Commit & Push**. Show the state where a pre-commit hook is running (compact live output panel, `lint-staged…`) and the state where it failed (red, the hook's last lines, "Commit was not made").
- Conflict file view: a simple banner `Merge conflict in app/Models/Invoice.php` with "Open in Terminal", "Mark as resolved", and the merge/rebase banner at the top of the page: `Rebasing feature/x onto main — 3 of 7` with **Continue** and **Abort**.

### 03 — Repository: History graph (Git Graph style)
- A virtualised commit list with a **graph column of coloured lanes** (curves for merges, one colour per branch, the HEAD commit highlighted by a ring), then refs as chips (HEAD in accent, local branches solid, remote `origin/…` outlined, tags with a tag icon), subject, author initials avatar, date, short hash in mono.
- Toolbar: branch filter (All / current / pick), search by message, author or hash, "Show remote branches" toggle, jump to HEAD.
- Clicking a commit opens a detail panel (right side or below): full message, author, committer, date, parents (clickable), the changed files with `+12 −3` bars; clicking a file shows its diff (same viewer as board 02).
- Compare mode: select two commits (or a branch vs HEAD) → "Comparing `main` … `feature/packages-ui` · 14 commits · 23 files".
- Right-click/kebab menu on a commit: Checkout, Create branch here, Copy hash, Revert (destructive items marked).

### 04 — Repository: Branches, Stashes, Terminal here
- **Branches**: Local and Remote groups; each branch with tracking `→ origin/main`, `↑2 ↓0`, last commit time; current branch marked; actions Checkout, Merge into current, Rename, Delete (a not-merged branch asks to type its name). A "New branch" small form (name + from).
- **Stashes**: list with message, branch, date; Apply, Pop, Drop.
- **Pull/Push live panel**: a pull/push runs as a live terminal-like panel (dark terminal surface, same as the script output in Packages) showing git's progress, and the state where SSH asks for a passphrase or a new host key (the user can type into it), plus a failed push (`rejected — fetch first`) with a hint button "Pull".
- **Terminal here**: a terminal tab opened in the repository folder (same terminal look as Docker/Packages, title `~/prj/shiva/erp-back`), with a small warning line the first time: "A shell on this machine, as the DockDuck user."

### 05 — Settings → Git and the read-only state
- Settings section **Git** (same SettingsSection/SettingsRow style as the existing Docker and Packages sections): switch **Allow changes (commit, checkout, push, terminal)**, off by default, with a plain warning that these act as the DockDuck user with its ssh keys; read-only rows: git version, identity `Milad Nazari <…>` that commits will use, SSH agent `found / not found` (explain: without an agent a push asking for a passphrase shows a prompt), "Fetch only when you click" note.
- The Git tab in **read-only mode**: everything visible, write buttons shown disabled with a lock and a single quiet banner "Reading only. Turn on changes in Settings → Git".

## Components to show separately (for reuse)
Branch chip, sync indicator, change bar, file status pill, ref chips (head/local/remote/tag), graph lane rows (straight, branch out, merge in), diff line rows (context/added/removed/word highlight/hunk header), state badges (rebasing, conflict, detached, not owned, fetch failed), the commit box.

## Rules
- Dense and calm, like a developer tool; no big cards with lots of empty space; mono for hashes, paths, counts.
- Colour only carries meaning: green = ahead/added/staged, blue = behind, amber = modified/attention, red = conflict/removed/destructive, grey = untracked/no upstream.
- No clone or "new repository" button, no pull-request features, no GitHub/Gitea accounts (out of scope).
- Show hover, focus and disabled states; keyboard hints where useful (`/` search, `Alt+K`).
- Text in English.
