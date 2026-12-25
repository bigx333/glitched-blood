# nova.ui.terminal

The shell beside a chat. Each Shell tab has a terminal, kept while the tab is open, in view or not. It shows `pkg/ui/terminal` with Ghostty's ways (`PaneState.like_ghostty`), which are the original's.

| File | What is in it |
|---|---|
| `area` | `Msg`, `State`, `Job` and the usual functions; one `Shell` per tab |
| `shell` | Opening, the connection's news, a command from a chat, find, the end |
| `input` | Keys, text, the pointer, the wheel, links |
| `smooth` | How far the history moves in each frame after a trackpad's moves or a wheel's notch |
| `view`, `layout` | The bar, find and the terminal; colors, the font's cell, the caret of input methods |
| `live` | `run.py` checks it on a real daemon and `/bin/sh`, without a window |
| `pictures` | Draws states off screen; `--bench` times a flood |
| `original` | Draws the same states of the original, and records what it does: `testdata`, which `input_tests` and `recorded_tests` play |

## Showing it

```blood
v.scope("terminal", { (move m: nova.ui.terminal.Msg) -> Msg => .Terminal(move m) }) { mut v => nova.ui.terminal.draw(app, s.terminal, t, thread_id, tab, active, mut v) }
```

Call it right inside the tab's own column (`v.col(tab.id, …)`): moving the focus to a terminal relies on that path. `active` says the pane is the active one, so Command+F is its. Pass on `on`, `hear`, `sync`, `next_frame`, `run`, `lay_out` and `ime_cursor`. The connection's news goes in as `Msg.News`, whatever the hub.

## The connection

`Backend.open_terminal` is an ordinary job whose answer counts on any hub, so that a terminal opened too late is closed. What is typed, sizes and `took` go through `cx.run_quick`, in order. The next output comes only after `took`, which is ordered once the last was handled: one frame at least lies between two, so a flood never holds the window.

- Output that isn't in view is read but not laid out.
- While the clipboard is read, what is typed waits behind the paste.
- A command from a chat is typed, never run. It waits until the shell asks for bracketed pastes, or for 250 ms after its first output, or 1.5 s without any.

- The bar says how a shell ended: `Exited (3)` in red, `Exited (0)` as in the original, `Exited (signal)` when the daemon has no code (-1), and `Disconnected` when the connection broke and the shell may still run.
- A program may write to the clipboard (OSC 52, or Kitty's OSC 5522), by the original's rules: up to 6 MiB in one part, without the focus, but only while its terminal is in view; until then the last copy waits. It can never read it: it gets an empty answer, or `EPERM`.

## Ghostty's ways that surprise

- Shift+Enter sends `\e[27;2;13~` although no program asked.
- Links show, and open, only with Command held.
- Option+click moves the shell's cursor to the place clicked, by arrow keys, if the shell marks its prompt (OSC 133).
- A search starts at the newest match, and "next" goes to older ones.
- A cell counts as selected when the pointer passed 60% of it.
