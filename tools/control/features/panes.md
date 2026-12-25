# Panes

Beside a chat the user sees an overview, the changes, the files, a terminal and a browser.

## Sub-features

- `pane-diffs` shows what changed in the workspace.
- `pane-files` lists the workspace, opens a file, and edits and saves it.
- `pane-terminal` runs a shell in the workspace.
- `pane-overview` shows todos, subagents, pull requests and artifacts.

## How to get to it (user POV)

- The tabs over the right side: `Overview`, `Diffs`, `Files`, and `+` for more.
- The icons in the overview's header.
- `View diff` below an agent's change.

## Driving it with control-nova

Preconditions: a project from `seed-repo`, and a thread in it that sent `[tool] Edit`.

- **Diffs.** Press `button:Diffs` in the pane's bar. `notes.txt` is listed with `edited by claude`.
- **Files.** Press `button:Files`, then `~README.md`. Click in the text, type, `ui key Cmd+S`: the file in the thread's worktree has it, the project's own copy doesn't.
- **Terminal.** Press `button:Shell`, wait for `Connected`, click into it, then `ui type "echo 42 > out"` and `ui key Enter`. What it shows isn't in the accessibility tree, so look for the file in the thread's worktree, or at a picture.
- **Todos.** `control-nova mcp todos_set '{"todos": […]}'` shows them without a reload.
- **Proof.** `journeys.py diffs_of_a_project files_of_a_project edit_a_file terminal overview_todos`

## Gotchas

- Web pages need a real window. Off screen the browser has nothing to draw, so it isn't covered here.
