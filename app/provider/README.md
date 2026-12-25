# nova.provider

Runs the agent CLIs (Claude Code, Codex, and ACP agents such as Antigravity) as subprocesses and turns what they say into one stream of events. Ports `internal/daemon/provider`.

## Using it

```blood
let env = provider.HostEnv.new(std.sys.Env.vars())       // once, at the start: a forked task can't read it
provide { provider.System, provider.Providers.Live(provider.Options { env, adapters: provider.default_adapters() }) } {
    scope {
        fork { provider.Providers.serve() ?? () }
        let inbox = std.sync.Channel.new<provider.AgentEvent>(256)
        let s = provider.Providers.start_session("claude", request, inbox.sink())?
        provider.Providers.send_turn(s, provider.TurnInput { text: "hi" })?
        // read `inbox` until `.Ended`
        provider.Providers.release(s)
    }
}
```

`main` wires the C calls: its package needs `ffi` and `allow_ffi: true` on this dependency. Everything else `needs { provider.Providers }` only.

## How it's built

- **One task owns every process.** `serve` polls all pipes, runs the timers, and ends process groups. An idle session costs no thread. (Go has four goroutines per session; blocked tasks are limited to 16 per core here.)
- **A session is a slot with a lock.** It holds the `Link` (events, stdin, open requests, the turn's `Control`) and the driver's state. Lines, timers and calls each change it under the lock, so events come out in the order things happened.
- **Calls run on the caller's task**, straight down the page. What waits for the CLI (`call` in `providers.blood`) waits outside the lock.
- `Session` is a plain value naming the slot. After `release` it means nothing any more, and using it is harmless.

| Go | Here |
|---|---|
| `adapter.StartSession(ctx, req, ctrl)` | `start_session(driver_id, req, sink)` |
| `ctx` | the caller's task scope: cancelling it ends the wait with `Cancelled`; use `std.tasks.with_timeout` for a deadline |
| `for ev := range session.Events()` | read the channel whose sink you passed, until `.Ended` |
| `ctrl.StopTurn` / `session.StopTurn` | `stop_turn` / `interrupt` |
| `ctrl.Cancel` / `session.Close` | `cancel` / `close` |
| `ctrl.StopRequested()`, `.PID()`, `.ActiveTurnID()`, `session.ProviderSessionID()` | `status(s)` |
| `ctrl.BeginTurn`, `MarkTurnStarted`, `EndTurn`, `RecordSteer`, `AckSteer`, `PendingSteers`, `DrainSteers` | the same names on `Providers` |
| `errors.Is(err, ErrX)` | `e.kind == .X`; `e.message` is Go's text |

## A session's life

1. `start_session` finds the CLI, starts it in a process group of its own, and does the driver's handshake. If that fails, or the caller is cancelled, the process is ended and nothing is left to release.
2. `send_turn` starts a turn. `TurnStarted` … `TurnCompleted` frame it. The turn is over before `TurnCompleted` is delivered, so the next one may be sent at once.
3. The session ends by `close`, `cancel`, `stop_serving`, or the CLI's exit. Open tool calls are reported as failed, open requests as canceled, a running turn gets its `TurnCompleted`, and `.Ended` comes last.
4. `drain_steers` returns what was never confirmed. Then `release` frees the slot. There are 512.

### Events

They go to the sink given to `start_session`, one channel per session or one for all: each event has its `session`, and `.Ended` marks the end. When the channel is full, events wait, and with 256 waiting the CLI's output isn't read any further. Nothing is dropped until `release`.

`Raw` is the CLI's line for the run journal, on the events the original sets it on. `AgentEvent.json` writes the original's JSON.

### Turn outcomes

| Outcome | When |
|---|---|
| `settled` | it finished |
| `interrupted` | it finished, or the process ended, after `stop_turn` |
| `aborted` | the session was cancelled |
| `error` | the CLI reported a failure, or its process ended badly; the latter comes with an `Error` event `process_exited` that has the end of stderr |

### Usage

`TokenUsage` is one turn's. Claude Code and ACP agents tell the cost as the session's total, and `spending.blood` makes the turn's part of it. After a resume that can be impossible to tell; the cost is then 0 beside tokens, which means unknown everywhere.

### Compacting

`TurnInput.compact` has the CLI compact its conversation instead of answering. `Compacted` comes when the CLI says it has done so, and only for such a turn. One that ends without it has the outcome `error`, also when the CLI calls it a success. Ask `compacting` first: Claude Code takes instructions for it, Codex doesn't, and ACP agents can't confirm a compaction, so they refuse.

### Ending a session for a while

`rest` says whether a session without a turn can be ended and resumed with nothing lost, and which rights "for the session" to give the next one. It looks at what the driver knows and, once the agent has used a tool, at the processes (`running.c`): whatever began after that and is below the CLI, in its group, or has the thread's `NOVA_SECRETS_ENV` in its environment. macOS hides the environment of its own programs, so one of those that has left both the CLI and its group isn't found.

### Steering

`steer` puts the message in the ledger, then sends it. `Steered` confirms that the CLI took it into the conversation. `SteerDropped` says the CLI threw it away: it has left the ledger and must be sent again. `TurnCompleted.queued_steer_ids` are steers the CLI still holds and answers next, in a turn of its own. What's left when the process dies comes from `drain_steers`.

### Stopping

`stop_turn` records that the turn was asked to stop, and interrupts the CLI, which stays alive. A stop between `begin_turn` and the CLI's start of that turn isn't lost: the interrupt goes out as soon as the turn has started.

### Requests

`.RuntimeRequest` is a question or an approval. Answer with `respond(s, request.id, resolution)`, where the resolution has the original's keys. An unknown or answered ID fails `RequestNotFound`. A request that can't be answered any more comes again with the status canceled.

### Heartbeats

Every 15 seconds (`heartbeat_ms`) while the process lives. A silent CLI is never ended for being silent.

### Ending a process

stdin closes, the group gets SIGTERM, and SIGKILL after the grace period (5 s). A group member that outlives the leader is killed at the same deadline, also after the session is over. If output is still open 2 seconds after SIGKILL, held by something outside the group, the session ends without it. `serve` returns only when all of this is done. When a CLI exits by itself, what it left running stays, as in the original.

## The drivers

| Config | CLI | Files |
|---|---|---|
| `.Claude` | `claude`, stream-json on stdio | `claude.blood`, `claude_lines.blood`, `claude_context.blood`, `claude_models.blood`, `claude_settings.blood` |
| `.Codex` | `codex app-server`, JSON-RPC | `codex.blood`, `codex_lines.blood`, `codex_models.blood` |
| `.Acp` | `agy acp --stdio`, or another agent that speaks the Agent Client Protocol: set the first seven fields of `AcpConfig` | `acp.blood`, `acp_lines.blood`, `acp_models.blood` |
| `.Mock` | none | `mock.blood` |

Probes and lists of models start a CLI for a moment (`question.blood`), so they need `serve` too.

## Importing sessions

`discover_sessions` lists what Claude Code and Codex keep in the user's home, and `read_session` reads one as a thread with its messages and tool calls (`importer.blood`). Both only read files and need no `Providers`. Without `home` or roots they look nowhere.

## Writing a driver

Put it in a file of its own: a config, a state struct, and functions for the cases in `driver.blood`. Under the lock you have `emit`, `emit_raw`, `write_value`, `send_request` and `settle` (`link.blood`), and must not block. For a request whose answer the driver handles itself, use `Then.Driver(tag)` with a deadline and get it in `on_reply`. For a timer, set `link.wake_at`. JSON goes out in Go's form: build it with `object`, `text`, `list`.

## Tests

`golden/` has what the Go package did with a fake CLI, and the tests check that this one does the same: see `golden/README.md`.

`HostEnv.sealed` knows no program outside its own `PATH` and `HOME`. Use it in every test, with a temporary `HOME`: the real CLIs are installed on developers' machines.

`AdapterConfig.Mock` plays scripts without a process. `mock_sessions` and `mock_log` tell what it was asked.
