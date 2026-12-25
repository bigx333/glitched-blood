# Journeys

Each `.md` describes an area in four parts: `Sub-features`, `How to get to it (user POV)`, `Driving it with control-nova`, `Gotchas`. Its journeys are in the `.py` named there. Keep implementation out of the descriptions: name what the user sees, the handles, and what proves it.

| Area | Journeys |
|---|---|
| [Conversation](conversation.md) | `turns.py`: first turn, tools, steering, stopping, queue, errors, drafts, files; approvals and questions |
| [Command palette](command-palette.md) | `palette.py` |
| [Sidebar, tabs and threads](sidebar.md) | `sidebar.py` |
| [Projects and settings](projects-and-settings.md) | `projects.py`, `settings.py` |
| [Panes](panes.md) | `panes.py`: diffs, files, terminal, overview |
| [Drive and memory](drive-memory.md) | `drive.py` |
| [Issues, pull requests, automations](issues.md) | `pages.py` |
| [Daemon, CLI and MCP](daemon-cli-and-mcp.md) | `daemon.py` |
| Long lists | `lists.py`: each page's list scrolls by the keys, with the focus on a row and under the pointer; Drive's file tree keeps its own |
| Menu bar and shortcuts | `keyboard.py`: what the menu's shortcuts do, and where the focus is afterwards |
| The picture | `picture.py`: what the tree names is also drawn, dark and light |

A journey starts on Home of a fresh machine. It checks what is stored as well as what is shown. A step that can't be done is a failure, never a pass by another way.
