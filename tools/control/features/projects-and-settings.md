# Projects and settings

A user adds a folder as a project, starts threads in it, and changes settings that the app keeps.

## Sub-features

- `project-add` adds a Git folder through the file panel or by its path.
- `project-thread` starts a thread that works in the project or a worktree of it.
- `settings-pages` opens each page of Settings and searches them.
- `settings-keep` keeps changes over a restart.

## How to get to it (user POV)

- `Add a project` on Home, `Add Project` in the palette, or the project menu below the composer.
- The gear at the bottom of the sidebar, or `⌘,`.

## Driving it with control-nova

Preconditions: a run on Home, and `REPO="$(control-nova seed-repo verify-sample)"`.

- **Add.** `ui pick "$REPO"`, `ui press "button:Add a project"`, `ui press "button:Choose Folder…"`, then the button that confirms (`Close Add Project` is another). `sql "SELECT name, root_path, default_branch FROM projects"` has it with `main`.
- **Change.** `ui press "button:Settings (⌘,)"`, `ui press "switch:Toggle Suggest next prompt"`, `ui press button:Appearance`, `ui press button:Light`.
- **Restart.** `control-nova restart`. The switch is still off and the window light.
- **Proof.** `journeys.py add_a_project settings_survive_a_restart every_settings_page_opens`

## Gotchas

- The file panel is answered by `ui pick`, given before the button is pressed. Without an answer it counts as cancelled.
- `/tmp` is `/private/tmp` in the database.
