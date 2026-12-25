# nova.ui.drive

Drive's page: Files, Memory, Skills and MCP Servers. Ports `internal/ui/pages/drive.go`, `memory.go` and `explore.go`. `app/ui/pages` shows it for the routes `.Drive`, `.Memory` and `.Explore` (`is_drive`).

It is an area like the others (`app/ui/README.md`), nested in `pages`. Call `sync` after every message on every page: it forgets a hub's files when another takes over. The dialogs lie over the whole window: draw `draw_over` in the window's own layer, and let Escape call `close_dialog` while `has_dialog`.

| File | What |
|---|---|
| `area.blood` | Messages, state, jobs, and which part a route shows |
| `files.blood`, `files_view.blood` | Volumes, the open file, versions, the last thread's folder |
| `tree.blood` | A volume's files as a tree, and what the keys do in it |
| `memory.blood`, `skills.blood`, `mcp.blood`, and their `_view` | The other parts |
| `texts.blood` | Text areas, Markdown, and where links lead |
| `parts.blood` | The bar, the entries of a list, a switch |

## Rules

- **An answer never replaces what was typed.** `Doc.take` and `sync_memory` keep a draft that differs from what the hub had. Reads and writes are numbered (`Doc.token`), so an older answer is dropped.
- **What is chosen isn't what is open** while the user is asked: `Files.hold` puts the choice back to the open file and keeps the other in `Files.wanted` until `Event.Left`.
- **A volume is loaded again when its version grows**, by a hint or by a write from here (`Files.follow_versions`).
- The tree, the history and both lists are virtual. `lay_out` measures the history's cards, whose messages wrap.

## Differs on purpose

The original loses data in these places:

- Leaving unsaved text asks first: save, discard or cancel (`app/ui/state/unsaved.blood`). In another tab, which doesn't leave it, it is kept.
- Saving over what somebody else has saved since asks: replace it, or keep both. The hub checks the version as it writes (`baseSha256`, `baseUpdatedAt`).
- An upload doesn't replace a file of the same name.
- A file that failed to load, isn't text, or came cut can't be edited or saved. The original shows it as empty, and saving stores that.
- Uploading a file that isn't UTF-8 fails with a message. The original stores a damaged copy.
- Saving, forgetting and restoring a topic, turning a skill on or off, and deleting an MCP server report a failure and take back what they showed. The original ignores it.
- A topic changed by an agent shows its new text unless there is a draft. The original keeps the old text, and saving stores that.
- A new topic is saved under a file name that no topic has, forgotten ones included. The original counts the topics it lists and writes over the file of one with the same name.
- The history has the newest version first. The original's daemon sends the oldest first, and its page shows them so.
- A skill that the user has changed isn't updated until they press Replace on its page, which says that their changes go. The original replaces it.
- An update that failed stays in the list. The original takes it off.
- Why a skill couldn't be installed stays below the search field until the next try, since it may name a folder to move away.
- A link to a volume of another scope switches to that scope. The original opens the first volume of the scope that shows.
- A new topic under Project has a project, the last thread's, and a menu to choose another until it is saved. The original gives it none, so no agent gets it.
