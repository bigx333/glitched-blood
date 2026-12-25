# Audit of the UI

What of the original's `internal/ui` (without `mobile`) and `cmd/nova/gui.go` has a counterpart here, what is missing or different, how much a user would notice, and which of its tests have no equivalent. Made on 25 December 2026 from the original at `3615bcc` and the port's files as they lay on disk at `6da4f5c`, other agents' uncommitted work included.

Being written at that moment, and so only listed, not judged: the pages for threads, issues, pull requests and automations, Drive, the panes for diffs, files and code, the terminal, the browser, and the rest of Settings.

## Result

176 Go files, 90,500 lines. Outside the areas being written every file has a counterpart. What is missing:

| | What | A user notices | Original | Whose | Status |
|---|---|---|---|---|---|
| 1 | Tooltips never showed, though 146 controls were given one | often | `theme/button.go` and others | `pkg/ui`, `app/theme`, `app/ui/window`; each area for the list below | done in 249c521, e705ba2, c9a0c54; the list in progress |
| 2 | The mouse pointer never changes its shape: no hand over links and rows, no arrows over the sidebar's edge and the dividers. `Window.set_cursor` exists and nothing calls it. Native text fields have their I-beam | often | `s.Cursor(…)` in 75 places, and MyGo's links and text | `pkg/ui`, then each area | the engine can since e0cdcaa; places in progress, see the list below |
| 3 | Scroll bars: only the chat, plain text areas, diffs and the terminal draw one. The sidebar, the palette, Settings, pages, dialogs and menus have none | often, with a mouse | `theme/palette.go:723`, MyGo's `ui/scrollbar.go` | `pkg/ui` | done in a953b2c and 6943d55; "always show" waits for `app/nova/desktop` |
| 4 | When a run failed the chat doesn't say so: no "Thread error" or "Captain failed", no reason, no Retry, Models & Providers or Delete | whenever a run fails | `thread/timeline.go:2317` | `app/ui/thread` | done in 0a01caf |
| 5 | A window tab has no menu: Pin Tab, Unpin Tab, Duplicate Tab, Close Tab, Close Other Tabs, Reopen Closed Tab. So a tab can't be pinned. `AppState.toggle_pin_tab` and `close_other_tabs` exist and nothing calls them | yes | `shell/tabstrip.go:323` | `app/ui/shell` | done in 41840d4 |
| 6 | An artifact can't be opened: no preview of a screenshot, no way to a recording or a file. Its row has only Delete | in threads with artifacts | `artifacts/section.go:158`, `open.go` | `app/ui/artifacts` | asked `app/ui/panes` |
| 7 | Window tabs that don't fit are cut off. The original's strip scrolls sideways | with many tabs | `shell/tabstrip.go:164` | `app/ui/shell` | done in 41840d4 |
| 8 | Window tabs can't be dragged into another order (`AppState.move_tab` is unused) | yes | `shell/tabstrip.go:303` | `app/ui/shell` | done in 41840d4 |
| 9 | The keyboard's Back and Forward keys don't step through the threads | rarely | `shell/thread_swipe.go:279` | `pkg/ui` for the keys, then `app/ui/shell` | the keys reach the app since e0cdcaa; the shell's part open |
| 10 | Opening a file of another machine in the editor should copy its path and say "Remote path copied" | with remote machines | `gui.go:595` | `app/ui/panes` | open |
| 11 | Without an editor, the message lacks its second line, "Choose one in Settings > General" | rarely | `gui.go:440` | `app/ui/panes` | open |
| 12 | The button that enlarges a diagram isn't called "Expand mermaid diagram" | screen readers only | `mermaid/block.go:252` | `app/richtext` | open |

The original's scroll bar: a thumb 6 wide in the text color at 16%, radius 3, at least 24 long, 2 clear of the track's ends, in a track 12 wide that takes the pointer. It shows while the pointer is over the container or drags the thumb, and for 0.7 s after a scroll, then fades in 0.25 s (at once with reduced motion). While dragged it is 2 wider toward the content. A press beside the thumb goes one page, 90% of the view. It always shows when macOS is set to always show scroll bars, and over the code in the Files pane (`KeepScrollbars`).

## Tooltips on things that aren't theme buttons

A theme button, segment or pill with a `tooltip` shows it once the tooltips are in. These are other views, which need `v.tip(text)`. File and line are the original's. The shell, the chat, the composer and Settings have theirs since; the others' owners have the list.

| Area | Where | Text |
|---|---|---|
| Shell | palette.go:294, 330 | an item's subtitle; the filter's name |
| | shell.go:575, 639, 653 | the page's title; the state of runs; "Projects & setup" |
| | sidebar.go:1245, 1247, 1249 | why a Captain failed and what to do; why it needs you; that its crew does |
| | sidebar.go:1803, 2019, 2610 | why a thread, a subagent, an activity row needs you |
| | sidebar.go:1951, 2929, 3085 | the host's badge; the footer's buttons; "Back to Workspace" |
| | sidebar.go:2762, 2817, 2854 | "Back to inbox", "Snooze", "Mark settled" |
| | sidebar_usage.go:212, tabstrip.go:484 | a provider's usage; the hub's state |
| | needs_you_queue.go:131, 180 | "… — click to jump or press ⇧⌘U"; why a thread needs you |
| | add_project_modal.go:624, 646, 661, 791, 1032, 1337 | a repository's name; "Add …"; "Clone & Add …"; full paths |
| Chat | timeline.go:672, 674 | "Waiting for you", "Run failed" |
| | timeline.go:688, 690, 2095 | "Fork thread into a new conversation (/fork)", "Rollback workspace to latest checkpoint (/rollback)", "Fork thread from this message" |
| | timeline.go:822, 851, 2642 | the title; "Double-click to rename"; the exact time |
| | thread_links.go:153, 205; shell_code_actions.go:47 | the linked thread; "Send to terminal (does not run)" |
| Composer | composer.go:1769, 1817, 1883, 1949 | attaching, and why images can't be; "Stop run (⌘.)"; what Send does, with its key |
| | composer.go:2166, 2200, 3760 | "Press Tab or click to insert suggested prompt", "Dismiss suggestion (Esc)", "Open Diffs pane (⌘D)" |
| | access_fx.go:332, context_meter.go:330 | "How freely the agent acts: …", "Context window usage" |
| | model_picker.go:241, 599, 630 | "Select provider, model, and reasoning effort", "Re-probe installed CLI providers", "Superfast mode" |
| | home_style.go:102, home_suggestions.go:166, 215 | a picker's choice in full; a suggestion's text |
| | composer_images.go:307, takeovers.go:320, boat.go:33 | the file's name; a waiting request; the machine's state in detail |
| Text | markdown/image.go:133, view.go:1237, 1245 | an image's title; where a link leads |
| Artifacts | section.go:162 | the file's name |
| Panes | overview.go:278, 283, 317 | the branch, the folder, "Open Diffs" |
| Pages | issues.go:767, 793, 916, 1001 | a full title; "… linked threads" |
| | threads.go:812, 849; pages.go:488, 509, 514; pulls.go:658 | tags; the model; a row's cut texts; the base branch |
| | drive.go:468, 858, 956 | volume and file names |
| Settings | settings_machines.go:821, 823, 1056 | the machine's state; "Wakes automatically on message"; "Linked to Captain …" |

## Mouse pointers

`v.cursor(shape)` gives a node and what is in it a shape, since e0cdcaa. Fields and scroll bars have theirs by themselves. The original sets one at these places (`Cursor(` in `internal/ui`), a hand unless it says otherwise. None had one here when this list was made, on 25 December 2026 at `97cf4fa`; each owner has their lines.

| Area | Where, in the original | Has one |
|---|---|---|
| Theme | button.go:109, 232; list.go:23; segmented.go:52; surfaces.go:72; action_pill.go:72 | not yet |
| Shell | shell.go:193 the sidebar's edge (left-right arrows), 587; sidebar.go:517, 889, 1222, 1324, 1786, 2012, 2469, 2584, 2636, 2769, 2824, 2861, 2951; sidebar_usage.go:183; tabstrip.go:247, 493; needs_you_queue.go:149 | not yet |
| Tile | surface.go:252 and 267, the dividers (up-down and left-right arrows) | not yet |
| Chat | timeline.go:521, 1737, 2673, 2787, 2963, 3191, 3419; chat_toc.go:372, 489, 544, 564; shell_code_actions.go:56 | not yet |
| Visuals | table_view.go:90; widget_view.go:577, 599; chrome.go:490; image_view.go:271, 333 | not yet |
| Composer | composer.go:1891, 1957, 2179, 2212; composer_code_cards.go:221; effort_slider.go:500; home_style.go:71; takeovers.go:285, 546 | not yet |
| Text | markdown/code.go:281, view.go:1211; mermaid/block.go:251, 261. Selectable text has an I-beam and its links a hand, from MyGo | not yet; `Reader.cursor()` says it, and nobody calls it |
| Panes | overview.go:319 | not yet |
| Terminal | MyGo's `plugins/terminal/view.go`, `pointerShape`: I-beam, arrow or what the program asks for | not yet |
| Browser | floating_browser.go:489 its bar (an open hand), 201 to 208 its edges and corners (arrows in four directions) | not yet |
| Pages | pages.go:314, 394; threads.go:449, 778, 882; issues.go:737; pulls.go:1338; automations.go:366 | not yet |
| Drive | memory.go:213; explore.go:320 | not yet |
| Settings | settings.go:2167; settings_projects.go:346; settings_machines.go:835; settings_account_pool.go:289 | not yet |

## What no picture shows

- **Shortcuts:** the list, the default keys, rebinding and what is refused match. The clarify card's letters and digits, ⌘↵ for a permission, ⌘. to stop, Tab and Escape on a suggestion, the arrow keys on a pane's divider and in the image gallery are there. The Back and Forward keys are missing (9).
- **Focus:** the palette, renaming, the boat.dev sign-in and a question's dialog take the focus as they open, and a composer when its thread asks. `pkg/ui` keeps Tab inside a dialog. The order of Tab follows the order of the views in both. It was read, not walked through in the running app.
- **Hover and pressed:** rows, tabs and buttons have both, from `app/theme`. Missing: pointer shapes (2).
- **Empty and failed states:** all texts are there outside the areas being written, but for the chat's banner (4).
- **Menus:** threads, Captains, projects, text selections, links and pane tabs have theirs. The window's tabs don't (5).
- **Animations:** dialogs, popovers, toasts, the working glow, shimmer, the snooze and settle effects and the backgrounds move, and hold still with reduced motion. `GAPS.md` has what differs.
- **Saved between starts:** the window's place, the sidebar's width and state, its mode, grouping and order, theme and background are saved and read back by `app/nova/desktop` and the hub's preferences, as in the original. Open tabs and drafts aren't saved by either.
- **Quitting** asks when agents run, with the original's three answers. The dialog lacks the title "Active Agent Runs", which macOS doesn't show in an alert.

## How far to trust it

- Of the texts the tool lists as missing, every one outside the areas being written was looked at. The numbered rows were each checked in the port's code. Some first findings were wrong: a text put together from parts, and two things the original itself never uses or shows on a desktop.
- Functions without a namesake, some 1,000, were skimmed by name; `AppState.RemoveThread`, the error banner, the tab strip, dividers and scrolling were read on both sides. A fault in logic whose texts are all in place would only show in the tests or in use.
- Colors, sizes and places are the business of the gallery and its pictures, not of this audit.

## How to repeat it

`tools/audit-ui` makes the raw lists. `ORIGINAL` is a checkout of the original.

```sh
go build -o /tmp/audit-ui ./tools/audit-ui/main.go
/tmp/audit-ui -src ORIGINAL -port . -texts   # texts the port lacks, with the call they are given to
/tmp/audit-ui -src ORIGINAL -port . -funcs   # functions without a namesake
/tmp/audit-ui -src ORIGINAL -port . -acts    # tooltips, menus, keys, hover, drags, timers, animations, toasts, what is saved
/tmp/audit-ui -src ORIGINAL -port . -tests   # each Go test with the test here most like it by its words
```

`-only internal/ui/shell` keeps to a part, `-all` lists what was found too. The tool compares words. A text put together in another way counts as missing, and a word that happens to stand elsewhere counts as found: both `-funcs` and `-tests` need reading.

## File by file

"–" means that nothing was found missing. A number points to the lists above. Names under "Here" are without `.blood`. "In progress" means that its agent was still writing it.

### `cmd/nova`

| Go file | Here | Missing or different |
|---|---|---|
| `gui.go` | app/nova/desktop, app/nova/live, app/ui/window | 10, 11 |

### `internal/ui/shell`

| Go file | Here | Missing or different |
|---|---|---|
| `add_project_modal.go` | shell/project, project_view | Tooltips |
| `captain_modal.go` | shell/captain | – |
| `cli_update_popup.go` | shell/updates | – |
| `desktop.go` | app/nova/desktop/menu, tray, around | In `GAPS.md`: the status item's colors |
| `gags.go` | shell/thread_actions, activity_rows | – |
| `needs_you_queue.go` | shell/tabs, state/triage | Tooltips |
| `overlays.go` | shell/overlays | – |
| `palette.go` | shell/palette, search, catalog | Tooltips |
| `remove_project.go` | shell/thread_actions | – |
| `shell.go` | shell/area, header, window/draw | – |
| `shortcuts.go` | shell/shortcuts | – |
| `sidebar.go` | shell/sidebar, side_list, rows, groups, activity, side_menus | Tooltips |
| `sidebar_reorder.go` | shell/side_list, state/thread_order | – |
| `sidebar_usage.go` | shell/side_usage | – |
| `tabstrip.go` | shell/tabs | 5, 7, 8 |
| `thread_swipe*.go` | shell/groups | 9 |

### `internal/ui/state`

| Go file | Here | Missing or different |
|---|---|---|
| `backend.go` | ui/backend | – |
| `boat.go`, `sandbox_action.go` | state/sandboxes | – |
| `captain_crew.go` | state/captain_crew | – |
| `chat_quotes.go` | state/chat_quotes | – |
| `hubs.go` | state/hubs, hosts | – |
| `launch.go`, `launchtest` | state/launches | – |
| `pulls.go` | state/pulls | – |
| `ratelimits.go` | state/limits | – |
| `reactive.go` | state/app, domain | Built differently: areas compare revisions |
| `rename.go` | state/rename | – |
| `reply_actions.go` | state/reply_actions | – |
| `routes.go` | state/routes | – |
| `shell_commands.go` | state/shell_commands | – |
| `shortcuts.go` | state/shortcuts | In `GAPS.md`: the Insert key |
| `state.go` | state/app, threads, messages, events, notices, appearance | – |
| `thread_links.go` | state/links | – |
| `thread_order.go` | state/thread_order | – |
| `tile.go` | state/tile | – |
| `triage_queue.go` | state/triage | – |
| `turn_cards.go` | state/turn_cards | – |
| `user_markdown.go` | state/user_markdown | – |
| `visuals.go` | state/visuals | – |

### `internal/ui/thread`

| Go file | Here | Missing or different |
|---|---|---|
| `timeline.go` | thread/entries, messages, cards, header, calls, view | 4 |
| `chat_toc.go` | thread/toc | – |
| `reply_actions.go`, `thread_links.go` | thread/messages, composer/view | Tooltips |
| `shell_code_actions.go` | app/richtext/draw/view, thread/area | – |
| `visual_entries.go` | thread/cards, visuals/area | – |
| `composer.go` | composer/composer, frame, footer, attachments, commands, send | Tooltips. The field for a file's path isn't ported: it shows only where there is no file picker |
| `composer_annotations.go` | composer/annotation | – |
| `composer_code_*.go` | composer/languages, app/richtext/draw/editor | – |
| `composer_editor.go`, `composer_markdown.go` | app/richtext/draft, draw/editor | – |
| `composer_images.go` | composer/attachments, state/pictures | – |
| `context_meter.go`, `ratelimits.go` | composer/context_meter, parts | Tooltips |
| `effort_slider.go`, `haptic_*.go` | composer/slider, window/loop | – |
| `access_fx.go` | composer/access | In `GAPS.md`: the shake |
| `home.go`, `home_style.go`, `launch_pickers.go` | composer/home, launch_bar, pickers | Tooltips |
| `home_suggestions.go` | composer/suggestions | Tooltips |
| `model_picker.go` | composer/model_picker | Tooltips |
| `takeovers.go` | composer/requests, request_cards | Tooltips |
| `boat.go` | composer/parts, state/sandboxes | Tooltips |
| `nova_tokens.go` | app/theme | – |

### `internal/ui/theme`, `wind`, `usage`

| Go file | Here | Missing or different |
|---|---|---|
| `button.go`, `segmented.go`, `action_pill.go`, `chip.go`, `field.go`, `inline_edit.go`, `list.go`, `meter.go`, `emptystate.go`, `components.go` | app/theme, one file each | – |
| `palette.go`, `contrast.go`, `tokens.go`, `surfaces.go`, `motion.go` | app/theme/palette, tokens, look | 3 (`Scrollbar`) |
| `aurora.go`, `backgrounds.go`, `contour.go`, `danger.go`, `effort_glow.go`, `electric.go`, `fx.go`, `glitched.go`, `lab_icons.go`, `orbit.go`, `wave.go`, `activity.go`, `app_logo.go` | app/theme, shell/backdrop | In `GAPS.md`: `contour`, `orbit` |
| `sound.go` | app/theme/sound | In `GAPS.md`: macOS only |
| `doc.go`, `kitchen_sink.go` | app/gallery | The gallery has its own scenes |
| `wind/*.go` | ui/wind | – |
| `usage/*.go` | ui/usage | – |

### Text: `markdown`, `mermaid`, `blockedit`

| Go file | Here | Missing or different |
|---|---|---|
| `markdown/*.go` | app/richtext/markdown, view, draw | Tooltips; the rest in `GAPS.md` |
| `mermaid/*.go` | app/richtext/diagram, app/pele | 12; other types of diagram in progress |
| `blockedit/*.go` | app/richtext/draft, draw/editor | In `GAPS.md` |

### `visuals`, `artifacts`, `tile`, `prcontrols`, `boatauth`

| Go file | Here | Missing or different |
|---|---|---|
| `chart_view.go`, `table_view.go`, `widget_view.go`, `widget_state.go` | visuals/chart, widget_view, state | – |
| `chrome.go`, `image_view.go` | visuals/view, images | – |
| `pool.go`, `preview_host.go`, `protocol.go`, `runtime.go`, `theme_bridge.go` | visuals/pages, app/webvisual | – |
| `artifacts/*.go` | artifacts/section | 6 |
| `tile/surface.go` | tile/view, strip | – |
| `prcontrols/autopilot.go` | ui/prcontrols | – |
| `boatauth/challenge.go` | settings/boat | – |

### `pages` and `panes`

| Go file | Here | Missing or different |
|---|---|---|
| `automations.go`, `issues.go`, `pulls.go`, `threads.go` | ui/pages, ui/pagekit | In progress |
| `drive.go`, `explore.go`, `memory.go` | ui/drive | In progress |
| `pages.go`, `nova_tokens.go` | ui/pagekit | In progress |
| `settings.go`, `settings_*.go`, `boat_*.go` | ui/settings | In progress. |
| `overview.go` | panes/overview | Tooltips |
| `diffs.go`, `diff_lines.go`, `files.go`, `attachment.go` | panes/diffs, files, ui/code | In progress |
| `aux_panes.go`, `preview.go` | – | Not begun: setup, subagent and side thread, pull request, issue and Captain issues panes, and the service preview |
| `shell.go` | ui/terminal | In progress |
| `agent_browser.go`, `browser_annotate.go`, `floating_browser.go` | ui/browser, app/browse, app/annotate | In progress |
| `manager.go` | panes/area | In progress |

## Tests

| Go package | Tests there | Here | Without an equivalent, and why |
|---|---|---|---|
| `state` | 151 | 121 | None that matter. A test here often covers several of Go's. Two are about signals and goroutines, which don't exist here |
| `shell` | 113 | 46 | The tab strip's menu and drag, Back and Forward: not ported (5, 7–9). The Captain dialog's cloud cases, the needs-you ring's order and the tray's menu are ported without a test |
| `thread` | 264 | 76 with `composer` | The error banner (`TestChatViewActionableErrorBannerRetryModelsAndDelete`): not ported at that moment (4). Ported without a test: the limit banner's cases, retrying downloads of sent images in the chat (tested in `state`), and the timeline's order of runs and notices |
| `theme` | 42 | 29 | None. Shaders compile when the gallery is built |
| `markdown`, `blockedit`, `mermaid` | 157 | 102 in `app/richtext` | Few by name; parsing is compared with MyGo's by its test data. Links, footnotes and tasks are tested there as part of larger tests |
| `visuals` | 23 | 20 | None. The pool of web views is tested in `app/webvisual` |
| `tile` | 11 | 13 | None |
| `usage`, `wind`, `artifacts`, `prcontrols` | 28 | with their packages | None that matter |
| `panes`, `pages` | 272 | in progress | Not judged. `panes` has 183 tests, most of them for the browser and the overview's pull requests, and is worth going through when they are done |

Nine of the original's test files check "reactive hygiene": that drawing sets no signal, and that an idle window asks for no frames. Drawing can't change the state here. That an idle area asks for no frames is tested for the shell and the browser only, not for the whole window.
