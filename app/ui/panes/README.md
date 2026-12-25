# nova.ui.panes

What stands beside a chat: Overview, Diffs, Files, one file, Preview, Setup, a subagent's task, a pull request, an issue and a Captain's issues. Ports `internal/ui/panes`. It also holds the shells (`nova.ui.terminal`). The browser is `nova.ui.browser`.

| File | What |
|---|---|
| `area` | `Msg`, `State`, `Job`: one of each per kind of pane, kept by thread and tab |
| `overview`, `diffs`, `files` and their `_view` | The three tabs every thread has |
| `file`, `file_view`, `media` | One file: loading, saving, and what it shows as |
| `sheet`, `sheet_view` | The table of a `.csv` or `.tsv` |
| `prose` | Markdown in a pane, with its menu, links and diagrams |
| `preview`, `preview_view` | Dev servers and visuals, each a live page |
| `nested`, `linked`, `setup` | The smaller panes |
| `live` | A window that goes through previews by itself, for the VM |

To add a pane: a file with its message, state and job, and an arm in `on`, `sync`, `run`, `forget` (`area`), `draw` (`view`) and, for text that has to be measured, `lay_out` (`layout`).

## Rules

- **Shell tabs:** the live side posts what terminals say as `Msg.Terminal(.News(news))`.
- **Previews' pages** belong to the UI thread. Messages note what a tab wants, and `step_pages` does it, in the window's rounds. They get no schemes, scripts or messages of the app's.
- **A file is saved where it was read:** a crew member's worktree, if it came from there.

## Differs on purpose

- What is typed while a file is being saved stays marked as changed. The original counts it as saved.
- Text that was changed stays when the thread's folder or machine becomes another. The original loads the file again over it.
- A file that failed to load can't be saved. The original shows it as empty, and saving stores that.
- A pull request or issue tab whose item isn't there shows the thread's own or says there is none. The original shows the first one it knows, whatever it is.
- A preview that can't load says why. The original stays blank.
