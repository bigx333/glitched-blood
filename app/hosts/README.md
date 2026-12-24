# nova.hosts

The other machines and sandboxes this daemon works with, a port of `internal/daemon/hosts`.

```blood
provide {
    Tunnels.Live(TunnelOptions { env, dir: data_dir }), MySecrets, MyHooks,
    Hosts.Live(HostsConfig { local_id: host_id, hostname, version, build_id, env }),
} {
    scope {
        let peers = fork { Hosts.serve() }     // runs the connections; once, before anything connects
        let h = Hosts.connect("box")?          // wakes a sandbox, opens a tunnel, checks who answers
        let json = Hosts.relay("box", "thread.list", "{}")?
        Hosts.stop()
        peers.join_ok()
    }
}
```

- `Hosts`: `list`, `get`, `add`, `update`, `remove`, `try_host` (`host.test`), `probe`, `redeem`, `discover_tailscale`, `connect`, `disconnect`, `peer`, `connected_peer`, `relay`, `relay_stream`. `is_local(id)` says whether a call is this daemon's own; `relay` fails `LocalHost` then.
- `with_host_lock(id) { .. }` and `disconnect_and_run(id) { .. }` keep others from connecting meanwhile. Inside them use only `Hosts.disconnect_held`; anything else that connects would wait for itself.
- `HostHooks` is what the daemon does on events, for a stopped sandbox, on relayed calls and beside each connection; `HostSecrets` keeps the tokens. Both have defaults that do nothing.
- `move_thread(params)` is `thread.moveHost`. `Error.to_rpc()` is the answer a client gets.
- `peer` and `connected_peer` give a handle to release.

The function that provides `Hosts.Live` has to hold `std.os.Libc`, as the daemon's does through `nova.ptyhost.System`.

## How it works

Each connected host has one task that runs its `nova.rpc.Client`, one that passes its events on and one for `HostHooks.peer_session`. Workers of `Hosts.serve` run them, since a task has to end before the scope that started it. A connect is published only once the session is ready, so whoever asks for a peer meanwhile waits for the host's lock and gets one that works. The token comes after the check: `/healthz` has to name the saved host before any credentials are sent.

## Differences from the original

- A cancelled connect is recorded as `context canceled`, without what was being done.
- `daemon.info` may take 15 s at most while connecting. The original waits as long as the caller does.
- Finding hosts on Tailscale takes 2.2 s for the probes; the original takes less if its caller has less time.
- `ssh` runs in a process group of its own, so Ctrl-C in the daemon's terminal reaches it through the daemon.
- What an unreachable host's error says after `GET /healthz` or `dial` is worded differently.

## Checks

`*_tests.blood` ports the original's tests, with a peer in the same process, a stand-in for `ssh` that really forwards, and one for `tailscale`. `parity/compare.py` runs the port and the original through the same steps, each against an original daemon, and compares answers, moved files and stored rows.
