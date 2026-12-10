# Git worktrees

FoxxyCode can give a session its own feature branch and working copy. The session's
working directory moves into the worktree, so its next `run_command`, file tool,
rule lookup and project-scoped MCP connection use that directory without a
manual `cd`.

In an agent conversation, ask FoxxyCode to work on a feature branch. The
`worktree_create` tool takes `{"branch":"feature/login"}`. It fetches `origin`,
reads the default branch from `origin/HEAD`, and creates a new branch from the
fresh `origin/<base>` commit. A branch that exists only on `origin` is checked
out from `origin/<branch>` with tracking; a branch that already exists locally
is reused at its own tip, and a branch already checked out in a worktree reuses
that worktree. The tool refuses the default branch itself and a local branch
that tracks `origin/<base>`.

Creation requires an `origin` remote and an approval under the current tool
permission mode; reusing a worktree that already exists needs neither the
network nor `origin`. A refusal or a failed fetch leaves the session in its
original directory. Other errors the tool reports: an invalid branch name,
`origin/HEAD` that resolves to nothing, the branch being checked out in the
main checkout, and a worktree path that already exists on disk. Sessions whose
cwd sits inside a git submodule resolve `repo_root` to nothing and group under
their own folder in History.

The main checkout is advanced to the fetched default commit only by a safe
fast-forward: it must already be an ancestor, and a checked-out default branch
must have a clean worktree. A dirty or diverged main checkout is left alone;
the new feature branch still starts at the fetched remote commit. The agent's
turn context names the main checkout path and the default branch. Use
`run_command` with `cwd` when a command must run in the main checkout for one
call; omitting `cwd` uses the session's worktree.

FoxxyCode keeps the worktrees under `<main checkout>/.foxxycode/worktrees/`; for
example, `feature/login` becomes `feature-login`. A `.gitignore` in that parent
folder hides the worktrees from the main checkout's status. Project rules,
skills, hooks and configured MCP servers are reloaded for the new cwd, with
project MCP declarations checked through the workspace trust gate. The session
records its new cwd for later turns.

A branch that exists only on a remote other than `origin` opens the same way once its
remote-tracking ref has been fetched: by its name (`fix/typo`, taken from `origin` when
`origin` has it too, else from the first remote by name that does), or by its
remote-tracking name (`upstream/fix/typo`) to pick the remote. Use the remote-qualified
form when the branch may not have been fetched yet; a bare name is resolved only from
refs already on disk, and otherwise can create a new branch from the default. Either way
the local `fix/typo` is created at the remote branch and tracks it; an existing local
`fix/typo` that already tracks it is reused, and one that tracks something else is refused
rather than silently opened. The tool's answer names the local branch.

In the web composer, select a feature branch with the **Worktree** checkbox
before the first message. The same fetch, branch checks and worktree placement
apply. The branch list fetches every remote before it opens and lists branches
only on a remote among the local ones, marked with a cloud, so a branch pushed
from another machine can be opened without a terminal. The picker remembers
which remote owns the displayed branch and refuses the switch if that ref
is pruned before the session starts. See
[Per-session workspace](../surfaces/web-ui.md#per-session-workspace-folder--branch--worktree--svn).
The folder chip shows the main project's name while the branch chip
shows the feature branch; History groups the main checkout and its worktrees
under that project. The session still runs inside the worktree. The web
workspace picker remains locked once the conversation starts; the agent tool
can move its own session during a turn.

![The worktree branch chip and History grouped under the main project](../assets/git-worktree/worktree-project-group-dark-1280.png)

*The feature session runs in its worktree while the folder chip and History name the main project.*

`GET /foxxycode/workspace/context` reports `repo_root` (the main checkout) and
`base_branch` (from `origin/HEAD`) alongside the current `path` and `branch`.
Session list rows carry `repoRoot` for grouping. See the
[Web UI](../surfaces/web-ui.md#per-session-workspace-folder--branch--worktree--svn)
and [HTTP API](../reference/http-api.md) for those surfaces.

If a managed worktree is later removed with `git worktree remove`, a saved
session that pointed inside `<main>/.foxxycode/worktrees/` opens against the main
checkout instead, including a chat already loaded in the current IDE process.
Reading that chat's workspace context also refreshes its workspace-scoped
instructions and defers its MCP connections for the next activation or turn.
History groups it there immediately; the original recorded
worktree path is retained until you explicitly choose another workspace.
