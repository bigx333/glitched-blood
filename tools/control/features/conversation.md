# Conversation

A user writes to an agent from Home or in a thread, watches it work, steers or stops it, and answers what it asks.

## Sub-features

- `turn-first` starts a thread from Home and shows the answer, the reasoning and the context meter.
- `turn-tools` groups what the agent ran, names what failed, and opens the diff of a changed file.
- `turn-steer` sends a message into a running turn.
- `turn-stop` stops a turn, keeps what was said, and marks it `Stopped`.
- `turn-queue` keeps a message that wasn't taken, to send or cancel.
- `turn-versions` edits a message, which takes the place of what followed, and goes through its versions, though not while a turn runs; Retry on an answer that failed asks its own question.
- `turn-long` loads earlier messages, all of a tool's output, and a chart of a year.
- `turn-away` loses the connection while a reply streams, and has every message once when it is back; a Cancel that doesn't get through says so. `Line` in `long_chats.py` is the line that is cut.
- `turn-crash` kills the daemon while a reply streams: the app starts another by itself, marks the reply `Stopped`, and goes on.
- `turn-fail` shows why a turn failed, and goes on after a crash of the CLI.
- `ask-permission` allows or denies a command; `ask-question` answers with a choice or one's own words.
- `draft` keeps unsent text when the user leaves the thread, and sends attached files along.

## How to get to it (user POV)

- Home: write under `What should we build?`, choose model, permissions and project, press the arrow or Enter.
- A thread: click it in the sidebar, or find it with `⌘K`.
- A request: click the thread under `Needs you`, or `1 Needs you` in the top bar.

## Driving it with control-nova

Preconditions: a fresh run on Home. The fake Claude answers; choose it with `button:~Model: `, `button:Anthropic`, `button:Sonnet 5.6`, Escape.

- **First turn.** `ui press "field:~Ask anything"`, `ui type "Say hello"`, `ui press button:Start`, `ui wait --text "Echo: Say hello"`. `sql "SELECT role, text FROM messages"` has both messages, `sql "SELECT status FROM runs"` says `completed`.
- **Stop.** Send `[hang] Wait`, wait for `Working on it`, `ui press button:Stop`. The run is `interrupted` and the message says `Stopped`.
- **Steer.** Send `[until-steer] Start`, then another message. Both are stored once, and the second is answered.
- **Versions.** Hover the message, `ui press button:Edit`, `ui fill field:Message "…"`, `ui press "button:Save & Branch"`, then `ui press "button:Previous version"`. The hub refuses the last while a turn runs, and a notice says so.
- **Permission.** Send `[ask] x`. `ui press button:Allow`, or `button:Deny`. `sql "SELECT status, resolution_json FROM runtime_requests"` has the decision.
- **Question.** Send `[clarify] x`. `ui press button:Blue`, `ui press button:Confirm`.
- **File.** `ui pick PATH` first, then `ui press "button:Attach files"`.
- **Proof.** `journeys.py home_to_finished_turn stop_a_turn steer_a_running_turn approve_and_deny answer_a_question`

## Gotchas

- The composer is a text field named by its hint, `Ask anything, …`, or `Steer the agent... …` while a turn runs. `key=room/text/editor` is always it.
- Without choosing a model, the first provider that is installed answers, which isn't Claude.
- Enter sends. `ui type` sends a line break as Shift+Enter.
