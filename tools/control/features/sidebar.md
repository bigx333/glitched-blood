# Sidebar, tabs and threads

The sidebar lists threads by what they need. Threads open in tabs, and the Threads page lists them all.

## Sub-features

- `side-menu` pins, settles, snoozes, moves and archives a thread from its context menu.
- `side-filter` narrows the list by title.
- `tabs` opens threads side by side, switches with `⌘1`…, closes and reopens.
- `side-toggle` hides the sidebar with `⌘B`.
- `threads-page` searches and filters every thread.

## How to get to it (user POV)

- Right-click a thread, or press the dots on it.
- Type in `Filter threads...`.
- Click `Threads` in the sidebar.

## Driving it with control-nova

Preconditions: two threads, `Alpha task` and `Beta task`.

- **Pin.** `ui press @REF --right` on the row, `ui press "button:Pin Thread"`. A `Pinned` section appears; `sql "SELECT title, pinned FROM threads"` agrees.
- **Archive.** The same menu, `button:Archive`. The row goes, also after `control-nova restart`.
- **Filter.** `ui fill "field:Filter threads..." alp`.
- **Tabs.** `button:Open in New Tab` in the menu, `ui key CmdOrCtrl+1`.
- **Proof.** `journeys.py pin_settle_and_archive filter_and_switch tabs threads_page`

## Gotchas

- A thread's title is on its row, its tab and in Overview. Take the reference of the row from `ui snapshot`.
