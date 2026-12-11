# 09 — The Git workspace (plan)

A third top tab, **Git**, next to Docker and Packages: every repository under the roots at one glance, then a repository view with changes, diffs, history graph, branches and the everyday commands. References the user named: VS Code *Git Graph*, *GitLens*, GitKraken.

## Facts measured on this machine (2026-12-11)

| What | Result |
|---|---|
| Repositories under `~/prj` (depth 4) | 43: 7 with changes, 9 with no upstream, 4 ahead/behind |
| `git status --porcelain=v2 --branch` on all 43, one after another | 1.5 s |
| the same, 8 at a time | **62 ms** (slowest single repo 21 ms) |
| `git log --all --topo-order` 2 000 commits with parents (erp-back, 2 374 commits, 42 branches) | 87 ms |
| `git blame --porcelain` of one file | 33 ms |
| `git diff --numstat` over 50 commits | 97 ms |
| Remotes | 15 `git@github.com`, 3 `https://github.com`, 21 `ssh://git@git.shivadev.ir:2424` (Gitea/GitLab) |
| Auth | SSH agent (`SSH_AUTH_SOCK` set in the desktop session), 1 public key, no credential helper, no commit signing |
| Submodules, worktrees, LFS | none found |
| A repo's own config executing programs on **read** commands | yes, proven (see S2) |

Conclusion: the git CLI is fast enough to rescan everything on demand; no index or database of our own is needed. Scale to watch: one repo with 50 k+ commits (Linux-sized) needs paging in the graph, not in the overview.

## Decisions proposed (the user confirms before phase 16)

| # | Proposal | Why |
|---|---|---|
| G1 | **Use the `git` CLI**, argv only, never a shell; no go-git/libgit2 | Same rule as Compose. go-git lacks parts we need (fast status with untracked files, rebase, hooks, the user's ssh config), and the CLI respects the user's `~/.gitconfig` exactly as their terminal does |
| G2 | **Repositories = the Packages scan** (nearest `.git` under the roots, same depth). One scanner, two views | Packages already finds them; a second list of roots would drift |
| G3 | **A Git switch, separate from Packages** (`git_enabled`), but reading is low-risk, so it could be **on by default for read-only** and the write actions behind the switch | Reading status/log/diff runs no repository code (see S2). Commit/checkout run hooks |
| G4 | **No free command field.** Fixed operations (stage, commit, checkout, fetch, pull, push, stash, …) built by the server from ids + validated names, like scripts | Same as Packages: the browser never sends a command line. A "Terminal here" (host shell in the repo) is a separate, later decision because it is a full shell |
| G5 | **Network operations only when the user clicks** (Fetch, Pull, Push, "Fetch all"). Optional auto-fetch interval, **off by default** | Standing rule: DockDuck connects out only on request |
| G6 | Remote operations run as a **session in the terminal machinery** (the same one as scripts): live progress, and a passphrase/host-key prompt can be answered instead of hanging. `GIT_TERMINAL_PROMPT=0` for every non-interactive command | Under systemd there is no `SSH_AUTH_SOCK`; the user must see why a push waits or fails |
| G7 | Diff viewer = **CodeMirror 6 `@codemirror/merge`** (side-by-side + unified), already on CodeMirror; graph drawn by us (SVG lanes, virtualised list) | No second editor library; graph libraries for Vue are unmaintained or React-only |
| G8 | **Destructive actions need a typed or explicit confirmation**: discard changes, `reset --hard`, force push (`--force-with-lease` only), delete a branch that is not merged | Same rule as `down -v` |

## Security notes (what is new)

- **S1 Git runs as the DockDuck user**, with that user's ssh keys and agent. Whoever can log in can push to the user's remotes. That is why writes sit behind a switch and server use needs the password (already enforced).
- **S2 A repository's own config can execute programs** even on read commands: `core.fsmonitor`, `core.pager`, `diff.external`, `core.sshCommand`, filters/textconv in `.gitattributes`, hooks in `.git/hooks` / `core.hooksPath`. A cloned repo cannot ship `.git/config`, but a repo copied from elsewhere (tarball, another user) can. **Spike on this machine (git 2.53), a repo whose `.git/config` points fsmonitor, pager, `diff.external` and a `textconv` at a logging script:** plain `git status` ran fsmonitor; plain `git diff` ran fsmonitor + `diff.external`; `git log -p` ran textconv. With `-c core.fsmonitor=false -c core.pager=cat --no-pager` plus `--no-ext-diff --no-textconv` on diff/log/show, nothing ran. **`blame` still ran textconv until `--no-textconv` was added to it too.** So every read command gets the flags that apply to it, and a test per command proves it (the hostile-config fixture). The user's global config stays in effect. Writes (commit, checkout, merge) run hooks: that is git's normal behaviour and the user expects his hooks (husky, lint-staged) to run; documented, not disabled.
- **S3 `safe.directory`**: a repo owned by another user is refused by git (`dubious ownership`). Show it as a state, never add `safe.directory` automatically.
- **S4 Names from the browser** (branch, remote, path) are validated (`git check-ref-format`, a path must be a file the server listed for that repo) and passed after `--`.
- **S5 Secrets**: remote URLs can carry a token (`https://user:token@host`): masked in every answer and log.

## What the user gets (by phase)

### Phase 16 — Git backend: overview and reading (1.5 d)
`internal/git`: runner (argv, timeouts, the S2 `-c` flags, `LC_ALL=C`, `GIT_TERMINAL_PROMPT=0`), overview of every repository in parallel (8 at a time): branch, upstream, ahead/behind, staged/unstaged/untracked/conflict counts, stash count, last commit (hash, subject, author, time), detached/rebase/merge in progress, dubious ownership. Repo detail: changed files with status, the file diff (working tree, index, a commit), log page with parents and refs, branches (local/remote, tracking, merged), tags, stashes, remotes (URL masked). API `GET /git`, `GET /git/{repo}`, `…/status`, `…/diff`, `…/log?after=&limit=`, `…/commits/{sha}`, `…/branches`. Tests on throwaway repos built in `t.TempDir()`, including a hostile `.git/config` (fsmonitor/pager/diff.external) that must not execute.

### Phase 17 — Git tab: the one-glance overview (1.5 d)
Top tab **Git** with a count of repos needing attention. Main view = a card/table of all repositories: name, path, branch chip, ↑ahead ↓behind, a change bar (staged/modified/untracked/conflict), last commit time and subject, stash badge, warnings (no upstream, detached, mid-rebase, dubious ownership). Filters (dirty, ahead, behind, no upstream), sort (recent, name, most changes), sidebar search shared with the other tabs, Alt+K entries. Status bar: repos dirty / ahead / behind. Refresh on focus and on an interval while visible (local only, no fetch).

### Phase 18 — Changes and commit (2 d)
Repository page: Changes panel (staged / unstaged / untracked / conflicts), diff viewer side-by-side and unified, word-level highlight, stage/unstage a file **and a hunk**, discard with confirmation, commit message box (subject length hint, amend), commit runs hooks with live output and shows their failure. Open the file in the user's editor is not included (later).

### Phase 19 — History graph (2 d)
Git Graph-style: virtualised commit list with SVG lanes and colours per branch, refs as chips (HEAD, local, remote, tags), paging for long histories, search by message/author/hash, filter by branch. Commit detail: message, author, parents, changed files with +/-; click a file for its diff. Compare two commits or a branch with HEAD.

### Phase 20 — Branches, remotes and everyday commands (2 d)
Branch list with tracking and ahead/behind; checkout (refuses with uncommitted changes unless the user chooses stash), create from a commit, rename, delete (typed confirmation if not merged). Fetch / Pull (ff-only by default, rebase as an option) / Push (set upstream on first push, `--force-with-lease` behind a confirmation) as live sessions; "Fetch all" for the overview. Stash list: save, apply, pop, drop. Merge and rebase start, with a conflict state that lists the files and offers continue/abort (resolving inside DockDuck is later).

### Phase 21 — GitLens-style reading (1.5 d)
File history (commits that touched a file, with renames), blame view with age colouring and the commit on hover, "who changed this line" from the diff viewer, contributors and activity per repo (commits per week), tags/releases list.

### Phase 22 — Settings, docs, audit, release v0.3.0 (1 d)
Settings → Git (the switch, auto-fetch interval off by default, the identity git will use, ssh agent found or not), docs guide + security section (S1–S5), API reference, AI skill, production-binary audit (401/403/CSRF/Origin, hostile repo config, names with `--`/`..`), release `v0.3.0`.

## Out of scope (say so in the UI and docs)

Clone/init new repos, resolving conflicts in a 3-way editor, interactive rebase, cherry-pick UI, submodules/LFS management, pull requests / GitHub-Gitea API, signing setup. Each can be a later phase.

## Open questions for the user

1. **Design**: a Claude Design board for the Git tab (overview + repo view + graph), as for Packages, or build from the existing tokens and the references (Git Graph, GitKraken)?
2. **Switch**: reading on by default and writes behind `git_enabled` (G3), or everything off by default like Packages?
3. **Auto-fetch**: keep it manual only, or offer the off-by-default interval (G5)?
4. **Terminal here**: a host shell in the repository folder (useful for anything we do not cover), now or later? It is a full shell as the DockDuck user.
5. **Order**: is phase 19 (graph) more important to you than phase 18 (changes + commit)? They are independent after phase 17.
