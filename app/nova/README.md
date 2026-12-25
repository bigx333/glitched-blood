# app/nova

`nova`: the command line, and the desktop app when no command is given. Ports `cmd/nova` without its mobile files, and `internal/ui/shell/desktop.go`.

| Package | What it is |
|---|---|
| `.` | `main`, the commands and `nova hub`. The commands shared with `novad` are in `app/novad/cli` |
| `hub` | `Manager`: saved hubs, connecting, switching, pairing, joining. It provides the window's `Link` and `Hubs` |
| `live` | The window's area that reads a hub's data and follows its events. See `app/ui/README.md` |
| `desktop` | The app around the window: start and end, links, menu bar, status item, saved settings, `Desk` |
| `headless` | The window's state on a real hub without a window, for `drive.py` |
| `release` | The same program for a build that takes the original's place. Only `tools/build-macos.sh --release-identity` builds it |

## Threads

The window's thread runs `nova.ui.window.pump`. Beside it: the window's workers, `keep_connected` (the connection), `keep_house` (the question before quitting, the Mac's look, old copies). Others reach the window only through `Post`.

`Manager` tells the window what happens to the connection as `nova.ui.live.News`, in order. Each hub switch raises the window's `hub_epoch`; calls ordered under an earlier one fail instead of reaching the wrong hub.

## Trying it

Never start a build on your own data. Without `HOME`, `--data-dir` and `--port 0` it opens the real app's data and replaces its daemon. `NOVA_APP_NAME` makes a build another app: its own single instance, and its own settings in `~/Library/Application Support/<name>`.

```sh
HOME=$TMP/home NOVA_DISABLE_KEYCHAIN=1 NOVA_APP_NAME="Nova under test" nova --data-dir $TMP/data --port 0
```

`headless/drive.py HEADLESS NOVA [OTHER]` checks the connection, events, switching, pairing, joining and quitting in about half a minute, against daemons it starts in a temporary directory. `NOVA` may be the original's program.
