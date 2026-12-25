# Command palette

The palette finds threads, pages and settings, runs actions after `>`, and starts a thread from what was typed.

## Sub-features

- `cmdk-open` opens from the top bar, the sidebar's magnifier, `⌘K` and `⇧⌘P`.
- `cmdk-search` narrows the list while the user types.
- `cmdk-actions` shows only actions after `>`.
- `cmdk-navigate` closes the palette and goes to what was chosen, with the pointer or with the arrows and Enter.
- `cmdk-dismiss` closes with Escape and changes nothing.

## How to get to it (user POV)

- Click `Jump to...` at the top right, or the magnifier beside the app's name.
- Press `⌘K` to search or `⇧⌘P` for actions.

## Driving it with control-nova

Preconditions: a run on Home.

- **Open.** `ui press "button:Command Palette"`. `field:~Search threads, issues` appears with the focus.
- **Filter.** `ui type ">Add Project"`. `button:Add Project` stays, `button:New Captain` goes.
- **Dismiss.** `ui key Escape`. The field goes, Home stays.
- **Proof.** `journeys.py command_palette palette_finds_threads`

## Gotchas

- Without `>`, the first row is always `New thread: …`, so Enter starts a thread with the words typed. The original does the same.
- Pages are in the sidebar under the same names. Take the last `button:Issues`, which is the palette's.
