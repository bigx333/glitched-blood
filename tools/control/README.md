# tools/control

Uses the real app as a person would, off screen, on a machine of its own, and checks what it shows and what it stores. Ports the original's `.agents/skills/verify-nova`.

```sh
tools/control/control-nova build                 # the app, its driven twin and the fake CLIs, into build/control
tools/control/journeys.py                        # every journey, about a minute; exit code 1 if one fails
tools/control/journeys.py --daemon original      # our app with the original's daemon
tools/control/journeys.py steer_a_running_turn   # one of them
```

Before a release, a long working day in one app and one daemon, about 25 minutes:

```sh
tools/control/day.py                             # six rounds of work, then ten laps through the same screens
tools/control/day.py --rounds 1 --laps 3         # a short one, about five minutes
```

It measures memory, CPU at rest and what a key, a scroll and a change of thread cost after each round, and fails when the laps, which add nothing, leave the app or the daemon larger. Build with `--symbols` instead of `--dev` first, or the costs aren't those of a release. For a heap profile go to the VM: `sample`, `heap` and `vmmap` ask the user for a password on this Mac.

By hand:

```sh
export NOVA_CONTROL_RUN=try1
tools/control/control-nova launch --run-id try1
tools/control/control-nova ui snapshot           # what can be read and pressed, with references and keys
tools/control/control-nova ui press "button:Settings (⌘,)"
tools/control/control-nova ui screenshot         # into /tmp/nova-evidence/try1
tools/control/control-nova sql "SELECT id, title FROM threads"
tools/control/control-nova cleanup
```

`control-nova --help` lists the commands. `features/*.md` says what each area does and how to get there; `features/*.py` are its journeys.

## Nothing reaches the user

- **No window.** `nova.driven` draws into memory (`Runner.open_headless`), so the system has no window to show. It has no Dock icon and never comes to the front. If a window ever became visible, it ends with code 71.
- **Stand-ins** (`app/nova/driven/drive_mac.m`) answer whatever the app asks of the Mac: file panels, alerts, notifications, the status item, links and files to open, sounds, shortcuts, the clipboard. `ui asked` lists what was asked, `ui pick PATH` and `ui reply BUTTON` say what the next panel and alert answer.
- **A machine of its own**: `/tmp/<run>` holds HOME, the data folder and the socket (0600, in a 0700 folder; the program refuses anything else). `sandbox-exec` keeps every process off the network and the user's Nova, Claude, Codex, SSH and Keychain files, lets it write only there, and stops it from opening apps.
- **Fake CLIs** are those of `conformance/internal/fakes`. Tags in a prompt choose what they do: `[tool]`, `[ask]`, `[clarify]`, `[hang]`, `[until-steer]`, `[error]`, `[crash]`.
- `cleanup` stops only the processes it started, by PID, after checking that the PID is still theirs.

**Never in a release:** the socket is only in `nova.driven`, a program of its own. The app has `nova.ui.window.Driver.None`, and `tools/build-macos.sh` refuses a bundle that contains the socket's code.

## Elements

| | |
|---|---|
| `button:Start` | role and label. Roles: button, field, switch, text, heading, group, item, dialog, list, scroll |
| `button:~Model: ` | part of a label |
| `key=side/filter/options` | the keys the views give their boxes, outermost first; some may be left out |
| `box=body/room` | the same, for a box without an accessible element |
| `@11f3569` | a reference from `ui snapshot`. It stays the same as long as the element's key does |

`press` waits until the window is still, turns the wheel if the element is below the edge, and fails if it is disabled or something lies over it. Pointer and keys go through the window's own queue, as if the system had sent them.

## A journey

```python
@journey("Conversation")
def stop_a_turn(j):
    t = j.thread("[hang] Wait")                 # from Home, with the fake Claude
    j.shows("Working on it")
    j.ui.press("button:Stop")
    j.turn(t["id"], "interrupted")              # what the database says
```

`j.check(what, ok, seen)` records and goes on. `j.until(what, ask)` waits for the database. `j.drawn(...)` looks at the picture itself: the tree can be right while the text isn't drawn. Failures leave a picture, the tree and the logs in `/tmp/nova-evidence`. A journey also fails when the app says in its log that the window's loop doesn't rest (`app/ui/window/restless.blood`): something is due that nobody hears of, and the app takes a whole core.

## What this can't show

A window on a real screen: other windows over it, moving between displays, full screen, real drags from Finder, input methods, VoiceOver, and web pages, which live in a real window's view. Notifications, sound and the status item are only checked up to the call. Those need somebody at the Mac.
