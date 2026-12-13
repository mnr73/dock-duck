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

Next to the current branch each row shows, as icons, how many local branches the
repository has and how many of them have commits to push (↑) or to pull (↓); hover
for their names.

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
there) and its files with `+`/`−`. Click a file for its diff. Diffs and blame are coloured by language (JavaScript, TypeScript, Vue, PHP, HTML, CSS, JSON, Python, Go, Rust, Java, C/C++, SQL, Markdown, YAML, XML).

**Compare** shows what one side has that the other does not: the commits, and the
files changed since the two split (each with its diff). Type or pick any branch, tag
or commit; ⇄ swaps the sides. *Compare with HEAD* on a commit fills it in.

The graph, search and compare only read. With changes allowed, the **⋯** menu of a
commit offers: check out (detached), create a branch here, cherry-pick it onto the
current branch, revert it, and reset the current branch to it — soft (changes stay
staged), mixed (changes stay in your files) or hard, which throws changes away and
asks you to type the commit's short hash.

### Files: blame and file history

Every file of `HEAD`, with a finder that matches like an editor's (*invc* finds
`Invoice.php`; press <kbd>t</kbd> to jump to it). Recently opened files come first.

- **Blame** shows, next to each line, the commit that last changed it: subject,
  author and age, once per block of lines. A bar on the left colours lines by age
  within the file (accent = newest, blue = oldest), ranked so one ancient commit does
  not wash out the rest. Click a block to open that commit in History. Whitespace-only
  changes are skipped and moved or copied lines are followed to where they came from.
  Blame reads the committed file; your uncommitted edits are not part of it.
- **History** lists every commit that touched the file, through renames (*renamed
  from …*), with `+`/`−`; click one for its diff, *Open in History*, or *Blame at this
  commit* to read the file as it was then.

**Who changed this line:** in a diff (History, Changes) the line numbers are links.
A number on the *after* side blames the file at that commit, on the *before* side at
its parent; in Changes only the *before* side can be blamed (the new lines are not
committed yet). The Files tab opens at that line, highlighted.

### Activity

Commits per week on the current branch (3 months to 3 years, merges left out), the
people who made them, when in the week and the day they commit (the author's own
clock), and the repository's tags with the commit each points at.

### Branches

Local and remote branches with their upstream, `↑`/`↓` against it, behind/ahead of
the base branch, *not merged* and when they last changed. Filter by name.

- **Checkout.** With uncommitted changes DockDuck asks first: *Stash them* (saved
  in the stash list with a note), *Take them along* (git keeps them if they do not
  clash with the other branch) or cancel. A remote branch checks out as a local
  branch that tracks it.
- **New branch** from `HEAD` or any branch, tag or commit, and check it out or not.
- **Rename**, and **delete**: a merged branch after a confirmation; a branch with
  commits found nowhere else only after you type its name.
- **Merge into** / **Rebase onto** the current branch, from a branch's menu (only
  with a clean working tree).

### Stashes

Save the working tree (optionally with untracked files) with a message; **Apply**,
**Pop** or **Drop** a stash. Drop asks first. Each action names the stash by its
hash too, so a list that changed in a terminal meanwhile is refused, not misread.

### Fetch, pull, push and the terminal

These run as live sessions in a panel under the page, one tab each, with git's real
output. When ssh needs a key passphrase, a host key answer or a password, it asks
right there; DockDuck stores nothing you type.

| Button | Runs |
|---|---|
| Fetch | `git fetch --all --prune` |
| Pull | `git pull --ff-only`; the arrow offers *Pull with rebase* (`--rebase --autostash`) |
| Push | `git push`; the first push of a branch sets its upstream on the remote (`origin`, or the only remote). The arrow offers *Force push*, which uses `--force-with-lease` after a confirmation |
| Terminal | your login shell in the repository folder |

One git command runs at a time per repository; terminals are separate. **Hide**
keeps them running (the tab bar shows *N sessions* to bring the panel back), and they
are still there after a page reload. Closing a running tab asks first.

**Merge, rebase, cherry-pick or revert stops on a conflict:** the banner above the
tabs shows what is in progress and how many files conflict. Fix the files, mark them
resolved in Changes, then **Continue**; **Abort** puts everything back as before.

**Fetch all** on the overview fetches every repository with a remote, a few at a
time, without a terminal: a key with a passphrase cannot be asked for, so that
repository shows *fetch failed* (hover for git's reason) — fetch it from its own page.

## Settings → Git

| Setting | Default | Meaning |
|---|---|---|
| Allow changes to repositories | off | Stage, commit, checkout, branches, stashes, fetch / pull / push, merge and rebase, and Terminal here |
| Compare branches against | default branch | The base of *behind · ahead*: the default branch, `develop` if it exists, or the upstream. Each repository can choose its own in its header |

The section also shows what git sees on this machine, so you know before a push:
the git version and path, the **identity** commits are made with (and the file it
comes from), whether an **ssh agent** is running and which key files exist (names
only), and the **known hosts** (a host not in it asks once in the live panel).

Git runs as the user DockDuck runs as, with that user's git config, hooks and ssh keys.
Turning the switch off stops every git command and terminal that is running (and
their hooks) at once. DockDuck never fetches in the background.
See [Security](../server/security.md#git).

## Not in DockDuck

Cloning or creating repositories, a three-way editor for conflicts (fix the files in
your editor, then mark them resolved), interactive rebase, submodule and LFS
management, pull requests (GitHub, Gitea…), and setting up commit signing. Use a
terminal (*Terminal here*) for those.

## Tags

The **Tags** tab lists the tags of the repository. **New tag** tags `HEAD`: annotated
(with a message, who and when) or lightweight; to tag another commit use **Create tag
here…** in its menu in History. Each tag's menu pushes that one tag, compares it with
the current branch, or deletes it here (type its name) or on the remote.
**Push with tags** (also in the Push button's menu) is `git push --follow-tags`: the
branch plus the annotated tags of the commits it pushes; lightweight tags are pushed
one by one.

## Merge

**Merge into …** (a branch's menu in Branches, or a commit's menu in History) opens a
dialog that first says what the merge would do — nothing (already merged), a
fast-forward, or a merge commit — and which files would conflict, worked out without
touching your files. Then pick how:

| Mode | git | What happens |
|---|---|---|
| Default | `git merge` | fast-forward when possible, otherwise a merge commit |
| Always a merge commit | `--no-ff` | a merge commit even when a fast-forward is possible |
| Fast-forward only | `--ff-only` | refuses when the branches have diverged |
| Squash | `--squash` | all the changes staged, no commit: you write it in Changes |

A merge commit can get its own message. The merge runs as a live session; on a
conflict, resolve the files in Changes and press **Continue** (or **Abort**).

## Compare

**Compare** in History (or **Compare with …** in a branch's or tag's menu, or a
commit's **Compare with HEAD**) compares any two revisions: branches, tags, commits or
`HEAD`. Type or pick the **Base** and the **Target**; ⇄ swaps them.

- **Commits** lists what only the target has and what only the base has.
- **Files** has two modes: **Since split** (three dots, like a pull request: what the
  target changed since it left the base) and **Direct** (two dots: the two trees as
  they are, changes on both sides). Click a file for its diff.

## Remotes

The **Remotes** tab lists each remote with the URL git fetches from and, when it is
different, the URL it pushes to. **Add remote** and **Edit…** set the name, the URL
and — with **Push somewhere else** — one or more push URLs (`remote.<name>.pushurl`):
pull from one server, push to another, or push to several (git pushes to each in
order, e.g. GitHub and a company server; put the fetch URL in the list too if push
should still go there). Renaming keeps the branches' upstreams;
**Remove…** asks for the name typed back. Accepted are ssh (`git@host:path`,
`ssh://…`), `https://` and local paths; a password or token in a URL is refused (use
ssh or a credential helper).

### "My ssh remote turned into https"

Usually nothing changed the remote: a `url.<base>.insteadOf` rule in a git config
(often `~/.gitconfig`, sometimes added by a tool) rewrites the URL every time git
uses it, so `git remote -v` prints https although ssh is stored. DockDuck shows
**Stored as …** under such a remote, and Edit starts from the stored URL. Find the
rule with `git config --show-origin --get-regexp 'url\..*'` and remove it there.

