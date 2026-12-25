# Issues, pull requests, automations

A user keeps issues in a list or on a board, reviews pull requests, and schedules agents.

## Sub-features

- `issues-create`, `issues-board`, `issues-comment` make an issue, move between list and board, and comment.
- `issues-live` shows an issue an agent made, without a reload.
- `pulls-list` lists pull requests from the fake `gh`.
- `automations-create` makes a schedule.

## How to get to it (user POV)

- `Issues`, `Pull requests` and `Automations` in the sidebar, or the same names in the palette.

## Driving it with control-nova

Preconditions: a run on Home.

- **Make an issue.** `ui press button:Issues`, `ui press "button:New Issue"`, fill the title, `ui press "button:Create Issue"`. `sql "SELECT code, title FROM issues"` has it.
- **By an agent.** `control-nova mcp issue_create '{"title": "Made by an agent"}'`, then `ui wait --text "Made by an agent"`.
- **Proof.** `journeys.py issues issue_made_by_an_agent pull_requests automations`

## Gotchas

- These pages were still being written when the journeys were made. Until they are there the journeys fail and say `unfinished`; their labels may need a correction then.
