# Git

The **Git** tab shows every Git repository under your root directories at a glance,
and lets you look at changes, stage them (whole files or single hunks) and commit.

Reading is always on and never changes a repository. **Changing** one (stage,
discard, commit) is off until you turn it on in **Settings → Git**.

## Overview

`/git` lists every repository found below your roots, to the same scan depth as
Compose projects. Each row shows the branch, how far it is ahead of or behind its
upstream (↑ / ↓), the number of changed files, the last commit and any state that
needs you: a merge conflict, a rebase in progress, a detached HEAD, a repository you
do not own.

- **Filters:** All, Changed, To push, To pull, No upstream, Problems.
- **Sort:** Needs attention, Recent activity, Name, Most changes.
- The list refreshes every 15 seconds while the page is visible, and when the window
  gets focus. It reads only what is on disk: DockDuck never contacts a remote unless
  you click **Fetch**.
- <kbd>Alt</kbd>+<kbd>K</kbd> lists repositories too (type `git` and a name).

## Repository page

Open a repository to see its header (branch, upstream, **vs base**) and five tabs:
**Changes**, **History**, **Branches**, **Stashes** and **Remotes**. The tab is part of
the address (`?tab=history`), so a reload keeps it.

### Changes

The left column lists files in four groups: **Conflicts**, **Staged**, **Changes**
(modified tracked files) and **Untracked**. Select a file to see its diff on the right.

The diff can be shown **side by side** or **unified** (the choice is remembered).
Changed words inside a line are highlighted, and long runs of unchanged lines are
folded (click to unfold).

With changes allowed:

| Action | Where |
|---|---|
| Stage / unstage a file | the **+** / **−** button on the row (shown on hover) |
| Stage / unstage everything | **Stage all** / **Unstage all** on the group |
| Stage, unstage or discard **one hunk** | the buttons on the hunk header |
| Discard a file | the undo button on the row; an untracked file is **deleted** |
| Mark a conflict resolved | **Mark as resolved** (stages the file) |

Discarding asks first: it cannot be undone.

If the file changed on disk after its diff was shown (you saved it in your editor),
a hunk action does nothing and says so. The diff reloads, and you can try again on what
is really there. This means a hunk is never applied to text you have not seen.

### Commit

Below the file list:

- **Subject:** turns amber past 72 characters.
- **Description:** optional.
- **Amend last commit:** with an empty subject, the last message is kept.
- **Commit** (or <kbd>Ctrl</kbd>+<kbd>Enter</kbd>): commits what is staged.

The draft is kept in your browser per repository until the commit succeeds.

Your **hooks run**, exactly as in your terminal: husky, lint-staged, pint, a
commit-msg check. Their output appears live under the message box. If a hook fails, the
box turns red, its output stays there, and nothing is committed; fix the problem and
press Commit again.

Hooks run with the PATH of your login shell (the same `node`, `php` and `npx` you
use), with no editor and no pager. The line *Commits as …* shows the name and e-mail
git will use. If git does not know who you are, set them first:

```sh
git config --global user.name "Your Name"
git config --global user.email you@example.com
```

### History

A commit graph in the style of Git Graph: one coloured lane per line of work, merges
as hollow dots, and chips for `HEAD`, local branches, remote branches (dashed) and tags.

- **Branches shown:** all branches (with or without remote branches), the current
  one, or one you pick. Stashes are never drawn as commits.
- **Long histories** load 300 commits at a time as you scroll; the list only draws
  what is on screen, so tens of thousands of commits stay smooth.
- **Search** a message, an author (name or e-mail) or a hash. The text is literal
  (`(.*)` finds those characters, it is not a pattern) and case does not matter.
  Matches are highlighted and the rest dims; <kbd>Enter</kbd> /
  <kbd>Shift</kbd>+<kbd>Enter</kbd> walk through them, loading older pages when needed.
- <kbd>↑</kbd> <kbd>↓</kbd> (or <kbd>k</kbd> <kbd>j</kbd>) move the selection,
  <kbd>H</kbd> jumps to `HEAD`.

Select a commit to see its message, author and committer, parents (click one to go
there) and its files with `+`/`−`. Click a file for its diff.

**Compare** shows what one side has that the other does not: the commits, and the
files changed since the two split (each with its diff). Type or pick any branch, tag
or commit; ⇄ swaps the sides. *Compare with HEAD* on a commit fills it in.

The graph, search and compare only read; nothing in History changes a repository.

## Settings → Git

| Setting | Default | Meaning |
|---|---|---|
| Allow changes to repositories | off | Stage, discard and commit from DockDuck |

Git runs as the user DockDuck runs as, with that user's git config, hooks and ssh keys.
Turning the switch off stops a commit that is running (and its hooks) at once.
See [Security](../server/security.md#git).
