# Audit of the UI

What of the original's `internal/ui` (without `mobile`) and `cmd/nova/gui.go` has a counterpart here, what is missing or different, how much a user would notice, and which of its tests have no equivalent. Made on 25 December 2026 from the original at `3615bcc` and the port's files as they lay on disk at `6da4f5c`, other agents' uncommitted work included.

Read a second time, function by function, on the same day at `acbad0f`: Settings, Drive, the pages for threads and issues, the panes, the terminal, the composer and Home. Their findings are rows 13 to 22. The browser with the agents' tools (`app/ui/browser`, `app/browse`, `app/browsermcp`, `app/webviews`, `app/annotate`) and the desktop around the window (`app/nova/desktop`) followed at `157ccec`: rows 23 to 30, then pull requests and automations at `c71badc`, where nothing is missing but what 14 and 15 say of all pages. Everything has been read now. Rows 1 to 30 were done on `main` at `2781bd3`; 31 and 32 came after.

## Result

176 Go files, 90,500 lines. Every file has a counterpart. What is or was missing:

| | What | A user notices | Original | Whose | Status |
|---|---|---|---|---|---|
| 1 | Tooltips never showed, though 146 controls were given one | often | `theme/button.go` and others | `pkg/ui`, `app/theme`, `app/ui/window`; each area for the list below | done in 249c521, e705ba2, c9a0c54, and the list below, the last of it in 2781bd3 |
| 2 | The mouse pointer never changes its shape: no hand over links and rows, no arrows over the sidebar's edge and the dividers. `Window.set_cursor` exists and nothing calls it. Native text fields have their I-beam | often | `s.Cursor(…)` in 75 places, and MyGo's links and text | `pkg/ui`, then each area | done: the engine in e0cdcaa, the places in the list below, the last of them in 2781bd3 |
| 3 | Scroll bars: only the chat, plain text areas, diffs and the terminal draw one. The sidebar, the palette, Settings, pages, dialogs and menus have none | often, with a mouse | `theme/palette.go:723`, MyGo's `ui/scrollbar.go` | `pkg/ui` | done in a953b2c, 6943d55 and, for "always show", 4c4281d |
| 4 | When a run failed the chat doesn't say so: no "Thread error" or "Captain failed", no reason, no Retry, Models & Providers or Delete | whenever a run fails | `thread/timeline.go:2317` | `app/ui/thread` | done in 0a01caf |
| 5 | A window tab has no menu: Pin Tab, Unpin Tab, Duplicate Tab, Close Tab, Close Other Tabs, Reopen Closed Tab. So a tab can't be pinned. `AppState.toggle_pin_tab` and `close_other_tabs` exist and nothing calls them | yes | `shell/tabstrip.go:323` | `app/ui/shell` | done in 41840d4 |
| 6 | An artifact can't be opened: no preview of a screenshot, no way to a recording or a file. Its row has only Delete | in threads with artifacts | `artifacts/section.go:158`, `open.go` | `app/ui/artifacts` | done in 1d6e983: a screenshot shows below its row, the rest opens on the Mac |
| 7 | Window tabs that don't fit are cut off. The original's strip scrolls sideways | with many tabs | `shell/tabstrip.go:164` | `app/ui/shell` | done in 41840d4 |
| 8 | Window tabs can't be dragged into another order (`AppState.move_tab` is unused) | yes | `shell/tabstrip.go:303` | `app/ui/shell` | done in 41840d4 |
| 9 | The keyboard's Back and Forward keys don't step through the threads | rarely | `shell/thread_swipe.go:279` | `pkg/ui` for the keys, then `app/ui/shell` | done in e0cdcaa and 157ccec |
| 10 | Opening a file of another machine in the editor should copy its path and say "Remote path copied" | with remote machines | `gui.go:595` | `app/ui/panes` | done in 1d6e983 |
| 11 | Without an editor, the message lacks its second line, "Choose one in Settings > General" | rarely | `gui.go:440` | `app/ui/panes` | done in 1d6e983 |
| 12 | The button that enlarges a diagram isn't called "Expand mermaid diagram" | screen readers only | `mermaid/block.go:252` | `app/richtext` | done in 914a682 |
| 13 | On Home, threads linked to the draft stay linked after another machine is picked, though they live on the first one and its agent can't reach them. The original drops those that can't be linked there | when linking, then changing the machine | `thread/home.go:364` | `app/ui/composer` | done in 75981a7 |
| 14 | A diagram can be enlarged only in the chat and the panes. In an issue's description and comments, in Drive's files, memory and skills, and in the prompts of Settings its header has no Expand button (`expand: false`) | with diagrams | `pages/pages.go:127` | `app/ui/pages`, `app/ui/drive`, `app/ui/settings` | done; Drive's: 13b4401, with an event for all of them (`EnlargeDiagram`, d6b6792); Settings': 39e907d; the pages': 5d5b401 |
| 15 | What is copied from Markdown outside the chat arrives as plain text: in issues, Drive, the prompts of Settings and the panes. The original puts the text, HTML and Markdown on the clipboard. `Desk.copy_rich` does it (6e90f84) and only the chat calls it | when pasting into a document | `markdown/view.go` | the same, and `app/ui/panes` | done; Drive's: 13b4401; Settings': 39e907d; the pages': 5d5b401; the panes': 118792d |
| 16 | Diffs: Collapse reaches only the files looked at so far. One picked afterwards opens unfolded | with several files | `panes/diffs.go:875` | `app/ui/panes` | done in 118792d |
| 17 | Diffs: a double click on the file list's divider doesn't put it back to 220, and the arrow keys don't move it | rarely | `panes/diffs.go:1052` | `app/ui/panes` | done in 118792d |
| 18 | Issues, board: a dragged card has no copy under the pointer, only the card it left is dimmed | yes | `pages/issues.go`, MyGo's `Drag` | `app/ui/pages` | done in 5d5b401 |
| 19 | Issues, board: a card that Tab reaches out of view isn't scrolled to. The list does it | with the keyboard | MyGo's focus | `app/ui/pages` | done in 5d5b401 |
| 20 | A message to a sleeping machine that failed comes back into the composer, but a browser annotation in it shows as the name of its JSON file, with the screenshot beside it, not as a card | rarely | `thread/boat.go:101` | `app/ui/composer` | done in 75981a7 |
| 21 | Usage & cost asks the hub again every five minutes also while the window isn't the active one. The original waits (`AppState.focused` says it, and the sidebar's usage uses it) | no; it costs calls | `pages/settings.go:3079` | `app/ui/settings` | done in 39e907d |
| 22 | Dropping a folder on the composer says "cannot open" and its path, not that a folder can't be attached | rarely | `thread/composer.go:2318` | `app/ui/composer`, `app/nova/desktop` | done in 75981a7; the desktop answers `.Folder` too |
| 23 | A web page can open a file of this Mac: `window.open("file:///…")` makes a tab that shows it, and the thread's agent can read it there with `browser_snapshot`, though its tools open only http and https. A link to a file doesn't work, WebKit stops it. The original has the same bug (25 in `docs/original-bugs.md`) | no, and that is the trouble | `panes/preview.go:508` | `app/browse` | done in c9661ed: pages open only http, https and `about:blank`, and agents' tools refuse a tab anywhere else, checked as each script starts and answers. Tried with a hostile page in the VM |
| 24 | After a click, typing or choosing, an agent is told of every tab opened meanwhile, with its address, also those of other threads. The original too (26 there) | no | `panes/agent_browser.go:920` | `app/browse` | done in d960566 |
| 25 | A page that wants the camera or microphone may ask the user. In the original a web page is refused without a question, as nothing there sets a permission handler | on such pages | MyGo's `permissions.go:38` | `pkg/ui/webview` | done in f87b597. A page has no `navigator.mediaDevices` there at all, seen in the VM, so it can't even ask |
| 26 | A page's `prompt()` opens with the keyboard on a button, so what is typed doesn't reach the field until it is clicked | on such pages | MyGo's `dialog.go:308` | `pkg/ui/webview` | done in f87b597; tried with a page in the VM |
| 27 | A page that isn't on screen gets "Cancel" for `confirm()`, `prompt()` and choosing a file, and nobody is told. The original asks over the window. So "Delete", clicked by an agent of a thread the user isn't looking at, does nothing where the page asks first | rarely | MyGo's `dialog.go:21` | `pkg/ui/webview`, `app/browse` | done in f0a7314: the tool says what the page asked and that it was cancelled. The user isn't asked, as the original does over the window |
| 28 | "Open in System Browser" does nothing, and says nothing, at a `file://` address. The original opens the file | rarely | `panes/preview.go:657` | `app/ui/browser` | done in 8040bc0: the button is off there and says why, as the system would open the file with any app |
| 29 | The Edit menu lacks Paste and Match Style (⌥⇧⌘V), Delete, and Speech with Start and Stop Speaking. The View menu says "Enter Full Screen", also in full screen, where the original says "Toggle Full Screen" | rarely | MyGo's `menu.go:1001`, `:856` | `pkg/ui` | done in f87b597, tried in the VM. A click on Edit > Copy or Paste, which did nothing in the app's own fields, works with it |
| 30 | The app makes its data folder readable by the user alone only when it creates it. The original sets that at every start | no | `gui.go:685` | `app/nova/desktop` | done in a007e9f |
| 31 | What the keyboard has reached has no ring around it. MyGo rings everything that can have the focus, once a key brought it there. Here only switches and the color picker have a ring, in another color; buttons and rows take their look under the pointer instead, and what has none, such as the close button of the active window tab, shows nothing. (The tab itself is no Tab stop in the original, and no longer here.) Found by the rich text agent with real Tab presses | always, with the keyboard | MyGo's `ui/paint.go:1137` and `ui/focusring.go:180`; `theme/palette.go:582`, `:718` | `pkg/ui`, then `app/theme` | done in 97582e7 and 6097915 |
| 32 | A screen reader finds the text inside a button, a tab, a radio button or a row as an element of its own, after the control that has the same name. In the original the inside of such a control is no stop: it is read as one thing. In a chat that makes 262 named elements instead of 145, in the list of issues 235 instead of 86; without those texts it is 146 and 99 | with VoiceOver, always | MyGo's `ui/access.go:362`, `ui/accessprops.go:226` | `pkg/ui` | done in 1e88c40 and 6765eec. Named elements, before, now and in the original: Home 69, 43, 44; the chat 262, 154, 145; issues 235, 99, 86; a pull request 190, 109, 94; Settings 94, 67, 67. What is left more here: "Thread actions" in the sidebar's rows, which must stay reachable; what is scrolled out of view; and texts of a message one by one, where the original names some boxes by all the text in them |
| 33 | The page of the floating browser covers what opens over it: seen with the command palette and a tooltip in the VM; by the same rule also dialogs, menus and toasts. In the original they lie over the page. A page in a pane isn't concerned | with a floating browser | MyGo's `ui/webview.go:18` | `pkg/ui` | done in 48c0258, d224817; seen in the VM with the page running on underneath: the palette and a dialog over a floating and a docked page, menus, a toast and a tooltip over a floating one. A permission card isn't covered: the page moves clear of it |
| 34 | While a web page has the keyboard, the window's shortcuts don't work, but for those in the menu bar: not ⌘1 to ⌘9, ⌘[, ⌘], ⌘J, ⌘D, ⇧⌘F, ⇧⌘P, ⇧⌘U, nor a key the user chose. In the original a key that the page leaves comes back to the window | after a click into a page | MyGo's `ui/webview.go:36`, `internal/darwin/webview.go:608` | `pkg/ui` | done in e424467; from a page in the VM: ⌘2, ⌘9, ⌘[, ⌘J, ⌘B, ⌘K with what is typed then going into the palette, and a key set in Settings. The others go the same way and weren't tried one by one. Different on purpose: a key that the page leaves only runs shortcuts |
| 35 | A click into a web page leaves the window's focus where it was. So an address field that had it keeps its ring and caret while the page's field shows its own, and only the page gets the letters. In the original the focus goes to the page's element | after a click into a page | MyGo's `ui/webview.go:516` | `pkg/ui` | done; seen in the VM in the app: the click takes the keys, ring and caret from the address field; ⌘J opens the shell, which gets what is typed; after the palette, typed into or not, the page has the keys again; a click on the page beside an open menu reaches the page and closes the menu. A list to pick from still keeps the first click |

Different on purpose, or better than the original, and so no gaps:

- Settings forgets a typed API key or sign-in code as it is sent, also when the hub then refuses it.
- What failed on the hub is taken back and said: forgetting, restoring and saving memory, a skill's switch and scope, deleting an MCP server. The original leaves it as if it had worked.
- Drive refuses to upload a file that isn't text. The original spoils it (22 in `docs/original-bugs.md`).
- A side thread's pane has the whole chat with its composer, not a plain list with a field.
- The pull request and issue panes say that nothing is linked. The original shows the first of all (20 there).
- An automation opened by a link can be closed, and what is edited there stays. The original opens it again with every change of data (30 there).
- While a pull request is merged, closed or drafted, its buttons wait.
- Closing the window while agents run asks first, and the window stays when the answer is Cancel. The original asks when the window is gone (27 there).
- A float's page keeps 6 clear of its left, right and bottom edges, where the float is resized, as a page takes every press on it.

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

`v.cursor(shape)` gives a node and what is in it a shape, since e0cdcaa. Fields and scroll bars have theirs by themselves. The original sets one at these places (`Cursor(` in `internal/ui`), a hand unless it says otherwise. "Yes" is on `main` at `c71badc`; "written" is in the shared checkout only.

| Area | Where, in the original | Has one |
|---|---|---|
| Theme | button.go:109, 232; list.go:23; segmented.go:52; surfaces.go:72; action_pill.go:72 | yes; a clickable card sets its own |
| Shell | shell.go:193 the sidebar's edge (left-right arrows), 587; sidebar.go:517, 889, 1222, 1324, 1786, 2012, 2469, 2584, 2636, 2769, 2824, 2861, 2951; sidebar_usage.go:183; tabstrip.go:247, 493; needs_you_queue.go:149 | yes |
| Tile | surface.go:252 and 267, the dividers (up-down and left-right arrows) | yes |
| Chat | timeline.go:521, 1737, 2673, 2787, 2963, 3191, 3419; chat_toc.go:372, 489, 544, 564 | yes, in 1a8a747 |
| Visuals | table_view.go:90; widget_view.go:577, 599; chrome.go:490; image_view.go:271, 333 | yes, in 1a8a747 |
| Composer | composer.go:1891, 1957, 2179, 2212; composer_code_cards.go:221; effort_slider.go:500; home_style.go:71; takeovers.go:285, 546 | yes, in 75981a7 |
| Text | markdown/view.go:1211. Selectable text has an I-beam and its links a hand, from MyGo | yes, everywhere: 1a8a747, 13b4401, 39e907d, 118792d, 5d5b401 |
| Text | markdown/code.go:281, mermaid/block.go:251, 261, shell_code_actions.go:56: the buttons over code and diagrams (Copy, Expand, Send to terminal) | yes, in 2781bd3 |
| Panes | overview.go:319, and the dividers of diffs and tables | yes |
| Terminal | MyGo's `plugins/terminal/view.go`, `pointerShape`: I-beam, arrow or what the program asks for; a hand over a link while Command is held | yes, in 97131c4; shapes the engine lacks are in `GAPS.md` |
| Browser | floating_browser.go:489 its bar (an open hand), 201 to 208 its edges and corners (arrows in four directions) | yes |
| Pages | pages.go:314 the tabs, 394 the filters; threads.go:449 the filters, 778 a thread, 882 the check boxes; issues.go:737 an issue | yes |
| Pages | pulls.go:1338; automations.go:366 | yes |
| Drive | memory.go:213; explore.go:320 | 13b4401 |
| Settings | settings.go:2167; settings_projects.go:346; settings_machines.go:835; settings_account_pool.go:289 | done in 39e907d |

## What agents reach through the browser

Read on both sides; the same in both unless a row above says otherwise.

- **Addresses:** `browser_tabs` and `browser_navigate` take http and https only, this Mac and the local network included. The user's address field also takes `file://` and `about:`. Links to other programs (`x-apple.systempreferences:` and such) aren't followed out of the app.
- **Other threads' tabs:** a call that names its thread lists and reaches only that thread's, by id too (24 was the exception). A call that names none reaches none since 80e556f; in the original it reaches all.
- **Who may call:** programs of the same user that can read `browser.token` in the data folder. They choose the thread they name, so this keeps threads apart by agreement, not by force.
- **Signed-in sites:** all tabs, the user's and every agent's, share one store of cookies. An agent uses a site as the user signed in to in Nova's browser.
- **Downloads:** saved in Downloads without a question and without a word, never over another file. The second of a name is "name 2.ext", in the original "name (2).ext".
- **Sign-in by the web server** (Basic and such): no question; the page shows the refusal.
- **Marks for the chat:** the comment, the address and the decision to send are the app's. The page can forge only what it could show anyway.

## What no picture shows

- **Shortcuts:** the list, the default keys, rebinding and what is refused match. The clarify card's letters and digits, ⌘↵ for a permission, ⌘. to stop, Tab and Escape on a suggestion, the arrow keys on a pane's divider and in the image gallery are there. The Back and Forward keys: see 9.
- **Focus:** the palette, renaming, the boat.dev sign-in and a question's dialog take the focus as they open, and a composer when its thread asks. `pkg/ui` keeps Tab inside a dialog. The order of Tab follows the order of the views in both. It was read, not walked through in the running app, and so the reading missed row 31.
- **Hover and pressed:** rows, tabs and buttons have both, from `app/theme`. Pointer shapes: see the list above. Tried with a real pointer in the VM on 25 December: the shapes at 18 places of a chat and over a web page are right; tooltips wait, follow to the next button at once, stay inside the window and go with Escape.
- **Empty and failed states:** all texts are there.
- **Menus:** threads, Captains, projects, text selections, links and pane tabs have theirs. So do the window's tabs since 41840d4.
- **Animations:** dialogs, popovers, toasts, the working glow, shimmer, the snooze and settle effects and the backgrounds move, and hold still with reduced motion. `GAPS.md` has what differs.
- **Saved between starts:** the window's place, the sidebar's width and state, its mode, grouping and order, theme and background are saved and read back by `app/nova/desktop` and the hub's preferences, as in the original. Open tabs and drafts aren't saved by either. A window that filled the screen: see `GAPS.md`.
- **Menu bar, status item, links and notifications:** the items, keys, order, texts, the eight threads and their badges, every `nova://` and `glitched-nova://` place, links that come before the window is there or with a second start, and when and how the Mac is told of a run or a question all match, but for 29. A click on a notification only brings the app to the front, in both.
- **Quitting** asks when agents run, with the original's three answers. The dialog lacks the title "Active Agent Runs", which macOS doesn't show in an alert.

## How far to trust it

- Of the texts the tool lists as missing, every one was looked at. The numbered rows were each checked in the port's code. Some first findings were wrong: a text put together from parts, and two things the original itself never uses or shows on a desktop.
- Functions without a namesake, some 1,000, were skimmed by name; `AppState.RemoveThread`, the error banner, the tab strip, dividers and scrolling were read on both sides. A fault in logic whose texts are all in place would only show in the tests or in use. What a page can open (23) and where a prompt has the keyboard (26) were tried with small programs without a window; 24, 25 and 27 to 30 were only read. The areas of the second reading were read whole on both sides, without their styling: conditions, calls, messages, menus, keys and what is saved.
- **Read line by line on both sides, on 25 December, for what they do and not only for what is there:** all of `internal/ui/state` against `app/ui/state`, and `app/ui/window`. Found: seven bugs of the original that were copied (130 to 136 in `docs/original-bugs.md`), and three faults of the port, fixed in b21ac3a: after a change of hub no web page opened, Settings > Usage asked a hub that has no usage limits without a pause, and a visual in the hidden side panel didn't show beside a split chat. Not read: `ParseHTMLVisualTurnItem`, which nothing calls, and what only the mobile app uses.
- **Read line by line on both sides, logic only:** `internal/ui/pages/threads.go`, `issues.go`, `pulls.go`, `automations.go`, `pages.go` (its editor buffers belong to Drive) and `internal/ui/prcontrols`, with the models an automation can run on in `settings.go:1970` to `:2095`; against `app/ui/pages`, `app/ui/pagekit` and `app/ui/prcontrols`. Found: 120 to 129 and 170 to 172 in `docs/original-bugs.md`, and in the port alone that a refused tag took a thread's newer tags along. Not read this way: `pages/bench_tests` and the drawing of rows, the shared state these pages call (`app/ui/state`, but for events, links and pull requests), the artifacts section of a pull request (`app/ui/artifacts`), and how the diff viewer and the text editor work inside.
- **Read line by line on both sides, logic only:** Settings with all its pages (`settings*.go`, `boat_*.go`), `internal/ui/usage` and `boatauth`, against `app/ui/settings` and `app/ui/usage`; with them, in `internal/ui/state`, themes, preferences, hubs and machines, and in the daemon what these pages call for: saving and testing sandbox credentials, `import.run`, usage. Found: 14 bugs of the original that were copied (150 to 159 and 190 to 193 in `docs/original-bugs.md`), two of which the user decides, and one fault of the port: Boat's dialog didn't close with Done while the account was being tested. `usage` and `boatauth` had none. Not read: the drawing code beyond its conditions, `themeMiniature`, the paths for a window without a hub controller (`addDirectMachineViaHost`), which the desktop never has, and what only the mobile app uses.
- **Read line by line on both sides, logic only:** `internal/ui/shell` without its tests (all 16 files, of `shell.go` not the wind) and `internal/ui/tile/surface.go`, against `app/ui/shell`, `app/ui/tile`, `app/ui/menu` and, for `desktop.go`, the menu bar, the status item, quitting and the saved layout in `app/nova/desktop`. Found: 230 to 233 in `docs/original-bugs.md`, and in the port alone: a drag in the sidebar kept the number of a row that had moved or gone; a tab closed while it was dragged left the drag on; a short toast stayed as long as a longer one beside it; an empty sidebar by projects had no "+ Add project"; the menu of a row, a tab or "Needs you" came back by itself with what it belonged to; with a dialog open, shortcuts that aren't in the menu bar still switched tabs under it, and the palette opened below it. In `internal/ui/tile` nothing. Not read: MyGo's menus and dialogs beyond which shortcuts wait under a dialog, and how anything looks. Fixed in 78af72c.
- **Drive, a second time, logic only:** `internal/ui/pages/drive.go`, `memory.go` and `explore.go` against `app/ui/drive`, the original read first and each of its conditions then looked for here. Found: 234 to 242 in `docs/original-bugs.md`, and in the port: after Refresh or a save, files that somebody else had changed meanwhile were not read again; a file saved while it was being read again no longer followed the hub; an older answer about a volume could replace a newer one; and what couldn't be loaded without a connection, with the mount path, stayed away when it was back. Fixed in d46c6a1. Not read: how anything looks, and the pages' tests.
- **The same for the chat and the visuals, on 25 December:** `timeline.go`, `chat_toc.go`, `visual_entries.go`, `reply_actions.go`, `thread_links.go`, `shell_code_actions.go` and `takeovers.go` of `internal/ui/thread`, all of `internal/ui/visuals`, and `turn_cards.go` of the state, against `app/ui/thread`, `app/ui/visuals`, `app/webvisual` and the composer's requests. Found: six bugs of the original that were copied (140 to 145), and faults of the port, fixed in 56a8db9 and 0259b48. A chat one came back to wasn't read again, so after a lost connection it could lack messages, and it stood where it was left instead of at its end; a chart of more than some 60 points lost its tint and one of more than 256 its line; a widget met again, as in a fork, lost what the user had set, and one without a readable description loaded for ever; a failed Cancel said nothing; several annotations could be open; the provider's default model had no name. Then `boat.go` and `ratelimits.go`, with `state/boat.go`, the limits in `state/ratelimits.go` and `internal/protocol/ratelimits.go` and the hub's resuming, against `composer/footer`, `composer/parts`, `context_meter` and `state/limits`, `state/sandboxes`: one bug of the original there (221), nothing in Boat. In use, as journeys (`tools/control/features/long_chats.py`), two more: 200 and 222. Not read here: the tests of the original, and in `internal/ui/thread` the composer, its pickers and Home, which another agent has read.
- **The terminal, line by line on both sides, logic only:** `internal/ui/panes/shell.go`, the terminals in `manager.go`, `internal/client/terminal_conn.go`, `newTerminalOpener` in `cmd/nova/gui.go`, `internal/ui/state/shell_commands.go`, `EnsureShellTab`, and how the daemon's terminal manager opens, keeps and drops shells; of MyGo's `plugins/terminal`: `terminal.go`, `view.go`, `paste.go`, `links.go`, `smooth.go`, `prompt.go`, `search.go`, `viewport.go`, `selection.go`, `keybind.go`, `keys.go` and `shell_integration.go`; against `app/ui/terminal`, `app/nova/hub/terminals.blood` and the parts of `pkg/ui/terminal` and `pkg/vt` they rely on. Found: 300 to 302 in `docs/original-bugs.md`, beside 258 and 264, and in the port alone, fixed in 8499bce: of two shells side by side the second gave its focus to the first's place; a shell still being opened on the hub before could be taken for the new hub's; at another width a marked prompt wasn't cleared, so the shell's redrawing left old rows (now compared with 19 recorded cases); a program that asked to hear of the theme heard of a change only with the next output; Command pressed while a trackpad's scroll ran out changed the font's size. Not read: MyGo's `history.go`, mirrors, local programs and Windows, which Nova doesn't use, and drawing, which was compared by pixels.
- Read line by line on both sides on 25 December, for the order of steps, conditions, errors, two machines and what changes meanwhile: all of the composer and Home, that is `composer.go`, `composer_annotations.go`, `composer_code_cards.go`, `composer_code_languages.go`, `composer_editor.go`, `composer_markdown.go`, `composer_images.go` up to the previews of sent pictures, `home.go`, `home_suggestions.go`, `launch_pickers.go`, `model_picker.go`, `effort_slider.go` without its painting, `access_fx.go`'s picker, `context_meter.go`, `ratelimits.go`, `takeovers.go`, `thread_links.go`, `boat.go`, and in `timeline.go` how the chat uses the composer and `sendThreadMessage`, against `app/ui/composer`. It found what the reading by name had missed: nine faults of the port's own (efef983) and the original's bugs 110 and 160 to 169. Not read this way there: the light and motion in `access_fx.go` and `effort_slider.go`, `home_style.go`, `nova_tokens.go`, `haptic_*.go`, the previews and cards of sent messages, and the editor under the draft (`blockedit`, `app/richtext`).
- Read after that, logic only: the previews and cards of sent messages (the rest of `composer_images.go` and `composer_annotations.go`, and the attachments of a message in `timeline.go`), `haptic_*.go`, `home_style.go` and `nova_tokens.go`; against `app/ui/state/pictures.blood`, `app/ui/thread/attachments.blood`, `app/ui/composer/frame.blood` and the overrides in `app/ui/state/appearance.blood`. No bug of the original, and one fault of the port: with a remote hub, an annotation that came back into the draft was read from a file of the same path on this Mac (83f1ed8).
- Tried in the driven app with our daemon, on 25 December: Allow while another request was settled elsewhere, sending without a connection, a message that the daemon refused, one whose answer was lost, `/rollback`, Home after a restart, both kinds of Captain, and a thread deleted elsewhere. That found what the tests with a scripted hub hadn't: after a restart Home went on without the default model, as the preferences come later than the window (f807b71).
- **Read line by line on both sides, logic only:** `internal/ui/markdown`, `blockedit`, `mermaid` and `wind`, against `app/richtext` (its model, copying, the reader's events, the editor and diagrams) and `app/ui/wind`, with the link handlers of the chat, the panes, Drive, the pages and Settings. Found: 270 to 276 in `docs/original-bugs.md`, and in the port alone: a diagram that ran out of time once, as on a busy machine, stayed failed for the day (1307edd). The wind matches. Not read: the Markdown parser and the highlighter, which are MyGo's and compared with the cases of its tests; `app/pele`, whose diagrams are compared byte for byte; the shaders; and how text is laid out and drawn. Open in both: a mention such as `@octocat` looks like a link and leads nowhere.
- **Read line by line on both sides, logic only:** `internal/ui/panes` (`overview.go`, `diffs.go`, `diff_lines.go`, `files.go`, `attachment.go`, `aux_panes.go`, `manager.go`, `preview.go`, `shell.go`, `agent_browser.go`, `browser_annotate.go`, `floating_browser.go`) and `internal/ui/artifacts`; against `app/ui/panes`, `app/ui/artifacts`, `app/ui/browser`, `tabs`, `serve`, `agent`, `annotate` and `web` of `app/browse`, and `area`, `shell`, `view` of `app/ui/terminal`. Found: 250 to 266 in `docs/original-bugs.md`, all faults of the original that were copied. **Not read:** `input`, `smooth` and `layout` of `app/ui/terminal`, whose other side is MyGo's terminal; `page` and `remote` of `app/browse`; `app/annotate`, `app/browsermcp`, `app/webvisual`; the drawing of the overview's and the table's rows; and `app/ui/code`, which was being rebuilt.
- **The same for the hub's side:** `cmd/nova/hub_manager.go`, `captain_rosters.go`, and what connects, reads and handles events in `backend.go`, against `app/nova/hub`, `app/nova/live` and `app/ui/backend`, read by two agents one after the other. Found: 200 to 205 there, all but 202 copied. Shown in the original by tests: 200, 201, 202 and 204; the other two are from its code. Not read: the Go tests of `cmd/nova`.
- **The app around the window, read line by line on both sides, logic only:** `cmd/nova/gui.go`, `main.go`, `visuals.go`, and the calls of `Backend` in `backend.go`, which only pass on what they are given, against `app/nova/main`, `app/nova/desktop` with `desk_mac.m`, and `app/ui/backend`; the terminals in `gui.go` belong to the terminal's part. Found: 210 to 217 and 219 in `original-bugs.md`, and in the port one more fault, a link that broke while it connected and was never read again (01b1902). Not read: `mobile*.go` and `cli.go`, by agreement, and MyGo's own side of windows, menus and dialogs but for its open panel and alert.
- **Read line by line on both sides, logic only: the text editor and the diff viewer.** Of MyGo's `ui/editor` in full: `edit.go`, `lineends.go`, `input.go`, `commands.go`, `lines.go`, `indent.go`, `markdown.go`, `selection.go`, `multicursor.go`, `find.go`, `fold.go`, `diffmodel.go` and `patch.go`; `buffer.go` but for `EditRemote`; of `brackets.go` the finding, not the cache; of `mount.go` input, focus, blinking and the menu. With them how `internal/ui/panes/files.go` loads and saves one file. Against `app/ui/code` and `app/ui/panes/file.blood`. Found: 290 to 295 in `docs/original-bugs.md`, and in the port alone: undoing after a closing bracket was typed over left the text spoiled (`f(x)y` became `f(y`); a text undone during its save counted as saved; in a file with mixed line ends, what was typed at a line's end went between its "\r" and "\n"; what an input method was composing went with the focus; undoing went by words and not by pauses; Return in Markdown didn't go on with a list; "Go to line" counted bytes; a selection held past the edge scrolled only while the pointer moved; the caret never stopped blinking; after ⌘K, for who gives the palette another key, Z was typed and a letter after an arrow was lost. Not read this way: `replace.go`, `snippet.go`, `lsp.go`, `minimap.go`, `semantic.go`, `gutter_marks.go` and `line_styles.go`, which the original's app doesn't use; `view.go`, `display.go`, `blocks.go`, `paint.go`, `sticky.go`, `syntax.go` and `access.go`; and of the diff viewer `diffview.go`, `diffside.go`, `difflayout.go` and `diffmount.go`, which were compared by behavior and pictures when they were ported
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
| `gui.go` | app/nova/desktop, app/nova/live, app/ui/window | 30. In `GAPS.md`: full screen at the next start |

### `internal/ui/shell`

| Go file | Here | Missing or different |
|---|---|---|
| `add_project_modal.go` | shell/project, project_view | Tooltips |
| `captain_modal.go` | shell/captain | – |
| `cli_update_popup.go` | shell/updates | – |
| `desktop.go` | app/nova/desktop/menu, tray, around | 29. In `GAPS.md`: the status item's colors |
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
| `tabstrip.go` | shell/tabs | – |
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
| `timeline.go` | thread/entries, messages, cards, header, calls, view | – |
| `chat_toc.go` | thread/toc | – |
| `reply_actions.go`, `thread_links.go` | thread/messages, composer/view | Tooltips |
| `shell_code_actions.go` | app/richtext/draw/view, thread/area | – |
| `visual_entries.go` | thread/cards, visuals/area | – |
| `composer.go` | composer/composer, frame, footer, attachments, commands, send | 22. Not ported: the field for a file's path, which shows only where there is no file picker, and the panel for environment variables, which nothing in the original opens |
| `composer_annotations.go` | composer/annotation | – |
| `composer_code_*.go` | composer/languages, app/richtext/draw/editor | – |
| `composer_editor.go`, `composer_markdown.go` | app/richtext/draft, draw/editor | – |
| `composer_images.go` | composer/attachments, state/pictures | – |
| `context_meter.go`, `ratelimits.go` | composer/context_meter, parts | – |
| `effort_slider.go`, `haptic_*.go` | composer/slider, window/loop | – |
| `access_fx.go` | composer/access | In `GAPS.md`: the shake |
| `home.go`, `home_style.go`, `launch_pickers.go` | composer/home, launch_bar, launch, setup | 13 |
| `home_suggestions.go` | composer/suggestions | – |
| `model_picker.go` | composer/model_picker, models | – |
| `takeovers.go` | composer/requests, request_cards | – |
| `boat.go` | composer/footer, state/sandboxes | 20 |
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
| `artifacts/*.go` | artifacts/section | – |
| `tile/surface.go` | tile/view, strip | – |
| `prcontrols/autopilot.go` | ui/prcontrols | – |
| `boatauth/challenge.go` | settings/boat | – |

### `pages` and `panes`

| Go file | Here | Missing or different |
|---|---|---|
| `threads.go` | pages/threads | – |
| `issues.go` | pages/issues, issues_view, issue_detail, issue_new | 14, 15, 18, 19 |
| `pulls.go`, `automations.go` | pages/pulls, pulls_view, pull_detail, automations, automations_view | 14, 15 |
| `pages.go`, `nova_tokens.go` | ui/pagekit, pages/texts | 14, 15 |
| `drive.go` | drive/files, files_view, tree | 14, 15 |
| `memory.go` | drive/memory, memory_view | 14, 15 |
| `explore.go` | drive/skills, mcp and their views | 14, 15 |
| `settings.go` | settings/general, appearance, colors, simple, notifications, shortcuts, models, import, instructions, issue_states, usage, chart | – |
| `settings_projects.go` | settings/projects | – |
| `settings_account_pool.go` | settings/pool | – |
| `settings_machines_card.go`, `settings_machines.go` | settings/machines, sandboxes | – |
| `settings_boat.go`, `boat_signin.go`, `boat_oauth_local.go` | settings/boat, loopback | – |
| `settings_rift.go`, `settings_limits.go`, `settings_style.go` | settings/rift, usage, rows | – |
| `overview.go` | panes/overview, overview_view | – |
| `diffs.go`, `diff_lines.go` | panes/diffs, diffs_view, ui/code | 16, 17 |
| `files.go`, `attachment.go` | panes/files, file, sheet, media | In `GAPS.md`: pictures from the web |
| `aux_panes.go` | panes/setup, nested, linked, say | 15 |
| `preview.go` | panes/preview, app/webvisual | – |
| `shell.go` | ui/terminal | – |
| `manager.go` | panes/area, view | – |
| `agent_browser.go`, `browser_annotate.go`, `floating_browser.go` | ui/browser, app/browse, app/browsermcp, app/webviews, app/annotate | 23 to 28 |

## Tests

| Go package | Tests there | Here | Without an equivalent, and why |
|---|---|---|---|
| `state` | 151 | 121 | None that matter. A test here often covers several of Go's. Two are about signals and goroutines, which don't exist here |
| `shell` | 113 | 62 | The Captain dialog's cloud cases and the needs-you ring's order are ported without a test. The status item and the menus are tested in `app/nova/desktop` |
| `thread` | 264 | 49, and 65 in `composer` | Ported without a test: retrying downloads of sent images in the chat (tested in `state`), and the timeline's order of runs and notices |
| `theme` | 42 | 29 | None. Shaders compile when the gallery is built |
| `markdown`, `blockedit`, `mermaid` | 157 | 102 in `app/richtext` | Few by name; parsing is compared with MyGo's by its test data. Links, footnotes and tasks are tested there as part of larger tests |
| `visuals` | 23 | 20 | None. The pool of web views is tested in `app/webvisual` |
| `tile` | 11 | 13 | None |
| `usage`, `wind`, `artifacts`, `prcontrols` | 28 | with their packages | None that matter |
| `pages` | 89 | 47 in `pages`, 30 in `drive`, 81 in `settings` | By name they have a counterpart or are part of a larger test |
| `panes` | 183 | 44 in `panes`, 24 in `terminal`, 21 in `browser`, more in `app/browse` and `app/annotate` | Not compared one by one for the browser. The rest have a counterpart or are part of a larger test |

Nine of the original's test files check "reactive hygiene": that drawing sets no signal, and that an idle window asks for no frames. Drawing can't change the state here. That an idle area asks for no frames is tested for the whole window, page by page, in `app/ui/window`.
