# app/ui

The desktop window. One package per area, joined by `window`:

| Package | What it is |
|---|---|
| `backend` | The services jobs use: `Backend` (calls to the hub), `Desk` (the Mac), `Hubs`. `Backend.Memory` scripts them in tests |
| `state` | `AppState`: what more than one area reads, and the rules that keep it right |
| `shell`, `tile`, `composer`, `thread`, `visuals`, `panes`, `pages`, `settings` | The areas |
| `app/nova/live` | One more area without views: reads the hub's data, follows its events |
| `window` | `Root`: every area's state, message and job in one; where each view goes; the loop and its worker threads |
| `fixture`, `demo` | The original gallery's data, and the window over it without a hub, also to measure its speed |
| `usage`, `wind` | Drawing used by areas, without state of its own |

## An area

`<area>/area.blood` has the same names everywhere, which is all `window` knows:

| Name | |
|---|---|
| `Msg` | What the area's controls send and its jobs return |
| `Job` | Work off the UI thread |
| `State` | What only this area reads |
| `on(app, s, msg, cx)` | Handles a message. The only place that changes state. Never blocks |
| `hear(app, s, event, cx)` | Hears an `Event` another area told |
| `sync(app, s, cx)` | Runs after every message: loads what came into view. Keep it cheap: compare `app.rev([...])` with the last one seen |
| `next_frame(app, s, now_ns)` | When the area next moves by itself. `.None` at rest, so the window sleeps |
| `run(job)` | Does a job on a worker thread and returns a message |
| `lay_out(app, s, room, measure)` | In `layout.blood`. Lays out rich text with the real window's widths, before each frame. Must cost nothing while nothing changed. `room` is the page's size, `app.pane_room(…)` a pane's |
| `ime_cursor(app, s, measure)` | In `layout.blood`. The caret of a focused rich text `Editor`; without it, dead keys and input methods don't work there |

Views are plain functions in the area's other files: `draw(app, s, t, …, mut v: ui.View<Msg>)`. They read, and never change anything.

Add a file per screen, with a `Msg`, `State` and `Job` of its own when it's large, and nest them: `Msg.Pulls(pulls.Msg)`.

## Unsaved edits

One question for the whole window, "Save changes to "a.md"?", in `state/unsaved.blood`. An area with a text that isn't saved as it is typed does this:

```blood
// at the end of `sync`, every time: what is unsaved, its name, and the routes at which it stays open
app.note_unsaved("drive", [Unsaved { key: "drive:file:a.md", name: "a.md", places: [Route.of(.Drive)] }])
// in `on`, for what leaves it inside the page
.Open(id) => if app.leave([key], "drive:next") { s.open = id.clone() } else { s.next = id.clone() },
// in `hear`
.SaveUnsaved(key) => …,   // start the job; if it fails: `if !app.save_failed(key, why) { toast }`
.DropUnsaved(key) => …,
.Left(what) => if what == "drive:next" { s.open = s.next.clone() },
```

Going elsewhere, closing tabs and quitting ask by themselves, and go on once nothing the question is about is in the list any more. Without `places` only quitting and another hub ask.

A text that can't be saved as it stands, such as a comment that is half written, has `can_save: false`: the question then has only Discard and Cancel. If it is about several and some can be saved, Save saves those, and the question comes again for the others.

## Add something

The Threads page gets a filter, and a button that archives a thread. In `pages/area.blood`:

```blood
pub enum Msg { …, Filter(str), Archive(str), Archived { id: str, reply: Result<nova.protocol.Thread, nova.ui.backend.CallError> } }
pub enum Job { …, Archive(str) }
pub struct State { …, pub filter: str = "" }

// in `on`
.Filter(text) => s.filter = text.clone(),
.Archive(id) => cx.run(.Archive(id.clone())),
.Archived { reply, .. } => if reply is .Err(e) { let _ = app.toast(.Error, "Could not archive the thread", "$e") },

// in `run`
.Archive(id) => {
    let reply: Result<nova.protocol.Thread, nova.ui.backend.CallError> = try nova.ui.backend.call(nova.protocol.METHOD_THREAD_ARCHIVE, …, nova.ui.backend.default_limit())
    .Archived { id, reply }
}
```

In the view:

```blood
t.field(mut v, "filter", s.filter, .{ label: "Filter threads", placeholder: "Filter threads..." }) { move text => .Filter(move text) }
t.button(mut v, "archive", .{ label: "Archive" }, .Archive(th.id.clone()))
```

Nothing changes in `window`. `thread/area.blood` is a complete small example with a job.

- **Shared or local?** State that another area reads goes in `AppState`, with a function there that changes it and calls `app.touch(.Domain)`. Everything else stays in the area's `State`.
- **Callbacks.** Where the original kept a function in its state (`OnConfirm`, `OnAction`, `RetryFn`), put an `Event` there: `app.ask(Modal { …, confirm: .DeleteThreads(ids) })`. When the user says yes, every area hears it. `app.tell(event)` tells the other areas something directly.
- **Shared calls** (send, launch, rename, preferences) are `nova.ui.state.Job`s, ordered with `app.order(…)`.
- **Hub switches.** A reply from the hub before is dropped. `cx.run_any_hub` delivers it anyway; use it only for what isn't about the hub.
- **Jobs that never wait.** `cx.run_quick` has one thread do them in the order they came, as for what is typed in a terminal. A job that waits for anything holds up all the others there.
- **The Mac.** Add a function to `Desk` rather than calling an API from a view or `on`.
- **Pictures.** In `sync`, `app.want_picture(source, side)` for each one in view; in a view, `app.picture(key)`. `app/gallery/picture_scenes.blood` shows one whole in a box, one that fills it, and the states without one. Look again when `app.rev([.Pictures])` changes. Never keep an `ImageId`: for `Media.put_picture` of rich text, do it in `lay_out`, each time `.Pictures` changed. A picture from somewhere else is decoded in your own job with `nova.ui.pictures.decode`, and kept with `app.put_picture(key, …)`.
- **Files.** `Backend` downloads visuals, attachments and artifacts, and uploads attachments. `Desk` opens, reveals, reads and picks files, keeps a private copy for another app, and says what was pasted.
- **Dropped files.** `v.drop_files(nova.ui.state.drop_tag("composer:$id"))` on the box that takes them. In `hear`, compare the tag of `.FilesOver` and `.FilesDropped` with your own.
- **Dragged threads.** The sidebar tells `.ThreadDragged` with the pointer; the window answers with `.ThreadOver` and `.ThreadDropped`, naming the chat, or Home as `""`.
- **Trackpad and time zone.** `app.tap(.Level)` or `.Bump`; `app.zone`.
- **Focus.** `cx.cmds.focus(id)`. `nova.ui.state.place(…)` and `app.pane_place(…)` give the ID an area's keys start from. A control not drawn yet gets the focus once it is.
- **Shortcuts** go in `state/shortcuts.blood` and `shell/shortcuts.blood`. A dialog over the window turns off keys declared below it, so `window` declares these above everything.
- **Clock.** `app.now` is the wall clock, for ages. `app.motion_ns` is the one frames are drawn on, the same as `t.now_ns`: stamp with it what a view animates from. Nothing else reads a clock.
- **Look.** `t` carries the colors, reduced motion and, in pictures, a frozen clock. Switching light and dark is only a different `t`.

## Speed

- Long lists must be virtual (`v.list`), the sidebar and the chat are. Laying out all of a 2,000-message chat took 168 ms a frame.
- `v.col_rev(key, app.rev([.Threads]), box)` keeps a subtree until what it reads changes, also inside an area (since 8d253c9). It pays for large parts that rarely change: memos around whole areas saved only about 0.1 ms per keystroke.
- `nova.ui.wander` goes through the whole window at random without showing it, while the hub's lists get shorter and its answers come late, and draws after every step. An index that is out of its list ends a program in Blood, so whatever a layout, a drag or a job keeps as a number has to be looked up again, checked, or drawn from a copy of what it was made of. Its header says how to take long walks.
- `nova.ui.demo --latency` times the whole window with 500 threads and 2,000 messages, off screen. Build it with `--release`. On 25 December 2026, with a load of 56 to 60 from other work on 850 nodes, our own work took (the middle one and the 95th of 100, in ms, from two runs): typing 2.2 and 7 to 11, scrolling the chat 1.5 and 7 to 10, scrolling the sidebar 1.5 and 5 to 17, a reply streaming in 1.8 and 5 to 8. About half is handling the message, the rest drawing. Nothing happening costs nothing.
- `nova.ui.demo --speed [ROUNDS]` measures a real window with the same data: what the display showed, and when. It takes the user's screen, so the rules in `PORTING.md` hold. On 25 December 2026, six rounds on a 120 Hz display with a load of 38 to 46 (best, middle, worst): scrolling the chat 119, 115 and 97 frames a second, the sidebar 119, 114 and 85; from typing to the display 28, 29 and 33 ms, from a piece of a reply 28, 29 and 31 ms. The slowest twentieth of each round took over 37 to 56 ms for typing and 41 to 74 ms for a reply. The graphics card needs 2 to 6 ms a frame.
- A window in front isn't still: the light along the composer's edge moves, and an agent at work moves dots, spinners and shimmering text. All of it is drawn by shaders that follow the window's clock, so the app draws nothing for it, and the renderer shows the last frame again (`pkg/UPSTREAM.md`, "the last frame again"). Anything that asks for frames of its own while something works, or a stroke with a `Drift`, makes the app draw the whole window for each picture again. In the VM on 27 December 2026 (medians of four runs, per cent of a core, before and after that change): an agent that says nothing yet 18.5 and 7.6, one that runs a tool 18.6 and 8.2, the Threads page with three at work 16.5 and 4.6, an answer that comes in 22.8 and 18.9, a thread at rest and Home 5 to 7. Such per cents depend on how fast the core runs at the moment, by a factor of two; `tools/control/vm/compare.py` lets two bundles take turns.
- What changes a text is laid out before it is drawn: `pump` lets the areas lay out after each message. Drawing makes what is missing on the spot, but all of it and in each frame anew. For an answer that comes in that was the whole answer, twice a frame; the work grew with its length, to 1,217 million instructions a second at 16,000 characters. Now it is 657 million, and was 649 at 4,600.

What each area reads, for a memo or for `sync`:

| Area | Parts of `AppState` (`Domain`) |
|---|---|
| shell: tabs, sidebar | `Nav`, `Sidebar`, `Threads`, `Messages` (requests waiting), `Data` (projects, folders, tags, limits) |
| shell: overlays, banner | `Palette`, `Modal`, `Toasts`, `Connection`, `Threads`, `Data` |
| tile | `Tiles`, `Threads` |
| composer | `Nav`, `Threads`, `Messages`, `Data` (providers, models, preferences, limits) |
| thread | `Messages`, `Threads`, `Data` (preferences) |
| panes | `Tiles`, `Threads`, `Messages`, `Data`, `Artifacts` |
| pages | `Nav`, `Threads`, `Data`, `Artifacts` |
| settings | `Nav`, `Data`, `Theme`, `Connection` |

`Theme` is in all of them. `Wind` is only for the backdrop.

## Tooltips

`v.tip(text)` gives any view a hint; the theme's buttons, segments and pills do it with their `tooltip`. The window shows it: after 0.6 s under the pointer, at once when Tab brings the focus, and not again after a press until the pointer has left (`window/tips.blood`). A tip isn't read out, so a view without words of its own needs `v.name` too.

## Build, test and look

```sh
cd "$(tools/scratch.sh <area> app/ui/<area>)"
export BLOOD_DB=/tmp/nova-port/<area>/store
<repo>/tools/blood test app/ui/<area>
<repo>/tools/blood build nova.gallery.main --dev -o /tmp/nova-port/<area>/gallery
<repo>/tools/blood build nova.ui.demo.main --dev -o /tmp/nova-port/<area>/demo
cd <repo>
/tmp/nova-port/<area>/gallery --dump --only issues /tmp/nova-port/<area>/out     # then nova.parity, see app/parity/README.md
/tmp/nova-port/<area>/demo th-chat                                              # a real window, so only in the VM (tools/vm.sh); --light, or no thread for Home
```

All 39 app scenes of the original are in `app/gallery/app_scenes.blood`, with its data, clock and input. A scene that can't find a label it clicks fails the run and names it; scenes 7, 11, 28 and 42 do until those controls exist.

**Add a scene:** a line there, numbered from 90 if the original has none:

```blood
app_scene(mut g, d, 95, "threads-filtered") { mut s => go(mut s, .Threads); s.click("Filter threads"); s.type_text("relay") }
```

`change(mut s) { mut app => … }` sets up shared state. A scene draws `next_frame` when it's due, as the window does. `fit(mut s)` runs `lay_out`; `change` does it, and a script that types or clicks can call it again. `fixture/data.json` comes from the original (`fixture/original/dump.sh`); answers to other calls go in `ANSWERS` in `fixture/fixture.blood`. A call without one fails, as in the original's gallery.

**Test an area** by calling `on` and reading the state, or draw it with `ui.Scene`, as `window/window_tests.blood` does for the whole window.

## The rest of the port

Lines are Go without tests. Each task owns its packages, and only those.

| # | Task | Packages | From `internal/ui` | Lines | Scenes |
|---|---|---|---|---|---|
| 1 | Shell | `shell`, `tile` | `shell/*` except `desktop.go`; `tile/*` | 11,000 | 27, 29, 30; the sidebar and tabs in all |
| 2 | Composer and Home | `composer` | `thread/`: `composer*`, `model_picker`, `effort_slider`, `access_fx`, `context_meter`, `launch_pickers`, `home*`, `takeovers`, `ratelimits`, `nova_tokens`, `boat`, `haptic*` | 12,100 | 1, 2, 28, 42 |
| 3 | Timeline and visuals | `thread`, `visuals` | `thread/`: `timeline`, `visual_entries`, `chat_toc`, `thread_links`, `shell_code_actions`, `reply_actions`; `visuals/*` | 12,300 | 3 to 8 |
| 4 | Panes | `panes`, new `artifacts`, `prcontrols` | `panes/*`, `artifacts/*`, `prcontrols/*` | 11,100 | 31 to 33 |
| 5 | Settings | `settings` | `pages/settings*`, `pages/boat*`, `boatauth/*` | 8,800 | 23 to 26 |
| 6 | Pages | `pages` | the rest of `pages/*` | 9,500 | 9 to 22, 34 to 38 |

What they need from each other, to be built first by its owner:

- 2 gives 1 the launch pickers (`launch_pickers.go`), for the New Captain dialog.
- 3 gives 4 the visual views (`visuals.draw…`), for previews and the lightbox. Both change `visuals.State` only through its functions.
- 4 gives 6 `artifacts` and `prcontrols`, for a pull request's page.
- 1 gives 5 the shortcut recorder's texts. Parsing and formatting them is already in `state`.
- 2 and 3 share a chat: `window/draw.blood` puts the composer under the timeline. "Edit this message", quotes and annotations go through `state` (`chat_quotes`) or an `Event`.

Shared files: `state`, `backend`, `window`, `fixture` and `app/gallery/app_scenes.blood`. Adding a field, `Event` or `Desk` function there is fine if it's small: commit it by itself, right away. Ask before changing what exists.

Not in the table: `shell/desktop.go` (822 lines: menu bar, tray, notifications, quitting with runs active) goes with the program in `app/nova`, and `internal/ui/mobile` (12,100 lines) needs a decision. `usage` and `wind` are done.
