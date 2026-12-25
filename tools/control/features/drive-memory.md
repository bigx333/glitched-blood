# Drive and memory

Drive keeps files with their versions, what agents remember, skills and MCP servers.

## Sub-features

- `memory-edit` makes a topic, previews its Markdown and saves it as a file.
- `memory-forget` forgets a topic and brings it back.
- `drive-volume` makes a volume and a file in it.

## How to get to it (user POV)

- `Drive` in the sidebar, then the tab `Files`, `Memory`, `Skills` or `MCP Servers`.

## Driving it with control-nova

Preconditions: a run on Home without topics.

- **Make.** `ui press button:Drive`, `ui press "button:~Memory ("`, `ui press "button:New Topic"`, fill `field:Title` and `field:Description`, write the text.
- **Save.** `ui press button:Save`. A file with the title is below `data/memory/`, and `control-nova mcp memory_list` has it.
- **Forget and restore.** `button:Forget`, `~Show forgotten`, `button:Undo / Restore`.
- **Proof.** `journeys.py memory_topic volume_and_versions`

## Gotchas

- A new topic is only a draft until it is saved.
- Forgotten topics stay out of the list, the counts and the search until `Show forgotten` is on. Its switch is named `Toggle selection`. The original never shows them, as it doesn't ask the daemon for them.
