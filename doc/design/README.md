# Design exports

The Claude Design exports (`DockDuck.html`, `DockDuck-workspaces.html`, `DockDuck-git.html`) are 2-8 MB each,
so they are **not in git** (`.gitignore`: `doc/design/*.html`). Keep them in this folder locally; the docs refer
to them by these names. What each board is for, and the changes made to it, is written in `doc/07-design.md`,
`doc/08-workspaces-packages.md` and `doc/09-git.md`. The prompt that produced the Git boards is `git-design-prompt.md`.
