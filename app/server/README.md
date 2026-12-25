# nova.server

The daemon: it joins the packages that do the work into one server, with 285 RPC methods and the HTTP routes. A port of `internal/daemon/server`. `app/novad` and `app/nova` start it:

```blood
nova.server.run_daemon(DaemonConfig { data_dir, listen: "127.0.0.1:0", env, hostname })?
```

It takes the data folder's lock, opens the database, listens, writes `daemon.json`, and serves until SIGINT, SIGTERM or `daemon.shutdown`.

With `replaces_original: true` it also listens on this machine's Tailscale address and answers questions for a daemon on the local network (`nearby.blood`). That is for a build that takes the original's place. Any other listens only where `listen` says.

## Layout

| File | Has |
|---|---|
| `run.blood` | Every service and layer in order, the tasks beside the server, starting and stopping |
| `facts.blood`, `access.blood` | The configuration and what changes while it runs; tokens, tickets and pairing |
| `*_rpc.blood` | One group of methods each, as a layer over `nova.rpc.Methods` |
| `hosts_routing.blood` | The top layer: which host a call belongs to, relaying, and lists over all hosts |
| `errors.blood` | `register_calls`, `register_slow`, the calls that wait, and what errors become |
| `events_rpc.blood`, `viewers.blood` | Streams: events; and terminals, folders, checkouts and those of other hosts |
| `jobs.blood` | Work that goes on after a call was answered, and what repeats |
| `launches.blood` | Threads and captains that are being set up |
| `sandboxes.blood`, `sandboxes_rpc.blood` | The life of a sandbox; `sandbox.*` |
| `pool_lending.blood` | Lending the account pool to sandboxes |
| `locks.blood` | `Locks.hold(name)`: one at a time per name. Never hold two |
| `attachments.blood`, `http_files.blood`, `visual_files.blood` | The HTTP routes for files |
| `open_files.c` | Raises the limit of open files when a program starts, and gives the first one back to the programs it starts |
| `engine/` | The interface of the orchestrator. It belongs to `app/orchestrator` |

## Adding a group

1. Write `NAME_rpc.blood` with `pub layer NameRpc: nova.rpc.Methods needs { nova.rpc.Methods, … }`. `register` names the methods and then calls `nova.rpc.Methods.register(mut r)`; `call` answers its own and passes the others on.
2. Register what only reads and what changes something apart: `register_calls(mut r, reads, writes)`. Changes finish even when the client leaves.
3. A method that starts a program or waits for one or for a server goes through `register_slow` or into `WAITING_CALLS`. Those share half of the workers, so that they can't keep every other call waiting.
4. Add the layer to `with_pool` in `run.blood`, below `HostRouting`.
5. If it may belong to another host, give it a line in both `place_of` and `reread` in `hosts_routing.blood`. With the first alone it fails.
6. Say what changed with `hint(table, op, id, scopes)`.

## Rules that keep it safe

- **Check and pass on the same reading.** `HostRouting` decodes a call that may go to another host once and encodes that again; checks, routing and the other daemon all see the result. Never check one text and forward another.
- **`Ctx.local(method)` has full rights.** Only code that names the method itself may use it, never with a name from a client, an agent or another daemon.
- **What an agent may do** depends on its own thread, `ctx.agent_thread`, which `nova mcp` proves. It is "" when that isn't known. A thread id in the parameters is only a claim. `agent_ceiling(ctx)` is the most it may allow, `agent_path(ctx, path)` checks a folder it names, and `hold_agent` does the same for calls to other hosts.
- **Locks have an order:** the host's (`nova.hosts`) before the sandbox's. `HostHooks.wake_sandbox` runs under the first, so it must not connect.
- **A cancelled task can't write to the store.** What has to be recorded or undone after one runs in `nova.lifecycle.undisturbed`, where the task isn't cancelled: above all a machine that costs money. Register calls that change something as `writes`; then only a shutdown or a dismissed launch cancels them once they have started.

## The orchestrator

The handlers use `nova.server.engine.Engine`, mostly `send_message`, `stop_thread`, `fork_thread`, `thread_changed`, `forget_thread`, `has_active_run` and the subagent operations. It calls back through `nova.server.engine.Hooks`, which `DaemonHooks` in `jobs.blood` provides: a run that ended, a session's way to the account pool, and pull requests.

## Stopping

The account pool ends before the server, which waits for its handlers: one may hold a relay to another pool. Then come the threads, the hosts, the launches, the streams and the jobs, and last `daemon.json`.

## Checks

- `blood test app/server`: what no comparison shows, such as what an agent must not get past.
- `conformance/`: the original and the port through the same calls. No scenario installs a daemon in a sandbox.
- `sandbox_compare.py`: the original and the port with real daemons in sandboxes behind a stand-in for Docker and boat.dev: waking, sleeping, launches, captains, deletion and the lent pool. See its head.
