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
- **Proof.** `journeys.py issues issue_state_and_priority issue_made_by_an_agent last_label_off read_and_comment_a_pull_request change_and_merge_a_pull_request open_a_pull_request automations`

## Gotchas

- A new issue opens its panel. Close it before reading the list, as the panel names the issue too.
- `Squash & Merge`, `Close PR`, `Submit Review` and `Create PR` act at once, without a question. The run's `gh` is a fake that keeps everything in `gh.json`; the real one can't be reached.
- `Run Now` and `Pause` in a row show only under the pointer or with the focus.
