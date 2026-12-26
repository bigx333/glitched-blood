# nova.orchestrator

Runs the agents' turns: takes messages, starts provider sessions, streams what they say, and settles runs. Ports `internal/daemon/orchestrator`, except `hub.go`, which is `app/server/engine` (`Realtime`). The service others call, `Engine`, is declared there too, so that the server doesn't depend on this package.

## Using it

```blood
provide { /* store, Providers.Live, Vault, Git, Worktrees, Realtime.Live, Hooks, */
    Surroundings.Live(..), Seams.None, Host.Live(Config {}), Engine.Live } {
    recover()?                                  // once, before anything else writes
    scope {
        let providers = fork { nova.provider.Providers.serve() ?? () }
        let engine = fork { serve() }
        // ... Engine.send_message(command_id, params)?
        stop()                                  // ends the sessions, the workers and the providers
        engine.join_ok()
        providers.join_ok()
    }
}
```

`run_case` in `stage_tests.blood` has the full list of layers. Register the server's calls to `Engine` as detached: a cancelled task can't write to the store.

## Tasks

Blocked tasks are limited to 16 per core, so no thread, session, timer or effect has a task of its own.

- `serve` is one task that fires timers, searches the outbox every 200 ms, and hires workers.
- One **reader** takes the reports of every provider session from the shared `inbox` and files them by session. A session's reports are handled by one worker at a time, in order.
- **Workers** take jobs from two queues. Quick ones (24 at most) handle reports, drains and expired timers. Slow ones (32 at most) do what may wait for a process: effects, retried turns, steers. A quick job must never wait for a slow one's process, because the report that ends the wait is itself a quick job. A worker without a job for 5 seconds goes home.
- Calls to `Engine` run on the caller's task.

`stop` ends the sessions and then the providers, which also ends starts in progress. The workers stay until the last reports are handled, so running turns are stored as aborted with the text they had. `serve` returns after that. The engine keeps a sink of the inbox for itself, because a channel closes when its last sink is released.

Never cancel a worker: that cancels the whole scope, and nothing can be stored any more.

## State and locks

`State` (`core.blood`) is behind one mutex, held for moments: never across the store, a file or a provider call. Copy what you need out of it.

**One command at a time per thread.** `hold(c, thread_id)` picks one of 1024 slots, and `c.threads[slot].with` takes it. Functions ending in `_held` expect it held by their caller. Two rules:

1. Don't take a second thread's lock while holding one.
2. Don't wait under the lock for a job that takes the same one.

Handling reports doesn't take the thread lock. It changes `ActiveSession` under the state's mutex, and what it writes to the store is conditional on the run (`..._if_run`).

## A turn

1. `send_message` → `send_held` decides under the lock: start, steer, queue, or interrupt and start.
2. `start_turn_held` writes the user's message, the run, the reply's empty message, the thread's state, the events and a `provider.turn.start` effect in **one transaction** (`commit`), then publishes.
3. The effect runs in the thread's **lane** (`wake_effects`, `run_lane`): one worker per thread, in the order written. A failed effect is due again later, and the outbox search finds it. After a crash `recover` settles what was running, and effects not begun run again.
4. `start_provider_turn` → `ensure_session` reuses the thread's session or starts one, then `dispatch_turn` sends.
5. Reports change the session's copy of the reply and go out as deltas. The store gets them when the turn settles.
6. `settle_turn` finishes messages, items, requests, run and thread, then `after_run` tells the parts and drains the queue.

**Stop epochs.** Each stop of a thread raises its epoch. Work accepted earlier (a drain, a turn on its way to the provider) compares the epoch it began with and gives up when it has changed.

**Follow-ups** (`follow_up.blood`). A provider may still hold a steer when its turn ends, and answers it in a turn of its own. The run is then kept open for up to 15 seconds as a `FollowUp`. If the answer begins, a new run is opened for it (or this one goes on); if not, `finish_run` completes the settling with the data kept in `RunEnd`. A steer the provider confirms late is matched there too, so that nothing is sent twice or lost.

**Drain tickets.** Between a run's end and its queue's next message, `State.draining` has a ticket. A steer that must not overtake the queue waits for it with `wait_for_drain`.

**Splits** (`split.blood`). A confirmed steer ends the reply before it, and what follows goes into a new message, so that the timeline reads in order.

**Compactions** (`compact.blood`). `thread.compact` starts a run with a `TurnStart` whose `compact` is set. It has no user's message and no reply; "Context compacted" is stored when the provider reports `Compacted`. `State.compactions` names it while it runs: messages queue instead of steering, and a stop, or a restart, before the provider has it calls it off. It never moves to a new session. Hooks, captains and parents aren't told of its end.

**Resuming** (`Attempt` in `session.blood`, `open_session` and `send_again` in `turns.blood`). An agent that doesn't know the thread's conversation gets a new one. After any other failure before the first output the same is resumed once more, and then a new one begun. That one's `replaces` names the old conversation until it has had output; only then the old one goes into `State.stale`, and the run gets the new name (`keep_replacement`).

**Rest** (`rest.blood`). An agent's process that had nothing to do for an hour (`AGENT_REST_MS`; `NOVA_AGENT_REST_MS` for tests) is ended as at archiving, and the next message resumes its session. One timer looks at all sessions. The engine rules out what it knows of (runs, questions, queue, crew, compactions), and `Providers.rest` the rest: background tasks, timers and programs the agent started, and rights that only the CLI knows. Rights that Nova keeps go to the next session in `SessionRequest.rights`. In doubt the process stays. `ensure_session` waits for the old process to be gone.

**Asking to send** (`ask_to_send.blood`). An agent that wants to write to a thread with more rights asks the user on a card in its own thread. What would be sent waits in `State.asks`, in memory only: a card without an entry sends nothing. Whoever takes the entry out (`take_ask`) is the only one to act on it: the answer, the end of the turn, a stop, the deletion of either thread, or a send that the agent may do by itself by then (`before_agent_send`). After a yes the job `SendAsked` takes the target's lock, looks at everything once more and sends; `outcome` in the card's resolution says what came of it. Unlike other cards, these go with the turn.

## Events

`commit` writes rows, events and effects together and publishes the stored events with their sequence numbers. `hint` stores and publishes one alone, `send_delta` publishes without storing. All go through `Realtime`.

## The parts around the core

Each part has a file with its state, jobs, start and stop; `parts.blood` joins them. Queue work with `push_job(c, .Part(.Crew(x)))`; for later, `set_timer(mut st, at, .Part(...))` under the mutex and then `ring(c)`. Keep the timer's id for `drop_timer`. A job that waits for a process or the network must be slow.

| Part | Files | Original |
|---|---|---|
| `crew.blood` | `reactor`, `scheduler` with `cron`, `subagents`, `subagent_git` with `publisher` | `captain_reactor.go` from `CaptainReactorConfig` on, `scheduler.go`, `subagent_manager.go`, `subagent_git.go` |
| `pulls.blood` | `autopilot`, `publish_fix`, `review`, `errands` (calls of `git` and `gh` that can be called off), `drive_mount`, `drive_mount_fs` | `pr_autopilot.go`, `pr_review_agent.go`, `drive_mount.go`, `drive_mount_fs.go` |
| `upkeep.blood` | `handoff`, `idle_compact`, `keep_awake`, `rest`, `suggestions` | `handoff.go`, `idle_compact.go`, `keepawake.go`, `prompt_suggestions.go`; `rest` is the port's own |

For a provider session the thread doesn't see, use `ask_aside` (`side.blood`) in a slow job.

## Behaviour kept on purpose

- A clarifying question that is answered twice starts two turns.
- `thread.rollback` keeps files created after the checkpoint.

## Tests

`run_case` in `stage_tests.blood` runs a named case against a daemon of its own with the mock provider, or with the driver for Claude Code and a fake CLI (`Rig.claude`). Cases are functions because a test's closure can't use the services provided around it. A test file has its cases, `<file>_rig` and `<file>_case`, and a line for each of these in `engine_tests.blood`. `Stage` records ended runs, events and session requests, and can pause the engine at a seam or make it fail there, as the original's test hooks do.

`golden/prompts.jsonl` has the original's prompts, notes and titles. `golden/prompts_test.go.txt` says how to write it again.
