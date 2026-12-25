# nova.rpc

The transport under the daemon and its clients: the NDJSON envelope, the HTTP + WebSocket server, and the reconnecting client. It ports `internal/protocol/rpc.go` and the transport parts of `internal/daemon/server/server.go` and `internal/client/{client,hub,terminal_conn}.go`.

It knows no method names. Payloads are raw JSON text and pass through as they were written.

## Registering methods

A handler package writes one layer over the previous ones. It answers the names it registered and forwards the rest.

```blood
pub layer GitRpc: nova.rpc.Methods needs { nova.rpc.Methods, nova.rpc.Server, Git } {
    fn register(mut r: nova.rpc.Registry) {
        r.unary("git.status")                       // scope from nova.protocol.required_scope
        r.add(nova.rpc.Method { name: "git.commit", detached: true })
        r.stream("subscribe.git")
        nova.rpc.Methods.register(mut r)
    }
    fn call(ctx: nova.rpc.Ctx, params: str) -> str fails { nova.rpc.Error } {
        match ctx.method {
            "git.status" => {
                let p = nova.rpc.decode_params<nova.protocol.GitStatusParams>(params)?
                nova.protocol.encode(Git.status(p))
            },
            _ => nova.rpc.Methods.call(ctx, params)?,
        }
    }
    fn open(ctx: nova.rpc.Ctx, params: str) -> nova.rpc.Opened fails { nova.rpc.Error } {
        match ctx.method {
            "subscribe.git" => { Git.watch(ctx.stream); .Live },
            _ => nova.rpc.Methods.open(ctx, params)?,
        }
    }
    fn ready(s: nova.rpc.Stream) { Git.resume(s); nova.rpc.Methods.ready(s) }
    fn closed(s: nova.rpc.Stream) { Git.unwatch(s); nova.rpc.Methods.closed(s) }
}
```

**A stream doesn't hold a thread.** `open` remembers `ctx.stream`, a small copyable value, and returns `.Live`. From then on any thread may call:

- `Server.send(stream, json)`, which never waits. It answers `.Ok`, `.Full` (the client is behind; `ready` runs once there is room) or `.Closed`.
- `Server.finish(stream)` or `Server.fail_stream(stream, err)` to end it.

`closed` runs exactly once for each stream that returned `.Live`, whoever ended it. Return `.Done` instead if everything was sent already.

`Method` also has `lane` (calls of one connection with the same value of that param run in order, as `terminal.write` needs), `detached` (once started, finishes even if the client leaves or cancels), `slow` (may block for long, as anything that runs a program does, so it can't take the last workers), `window` (credits, for `terminal.attach`) and `barrier` (`subscribe.events`: later frames wait until the stream is open).

When a client cancels or leaves, the task scope of a handler that isn't `detached` is cancelled: sleeps, channel waits and polls end at once. A route's handler hears of it just when Go's `net/http` would tell it: also when the client only closes its sending side, and then the answer is still written, but not once another request has arrived behind this one. `Route.detached` keeps a handler going.

## Running a server

```blood
provide { MyAuth, nova.rpc.Server.Live(nova.rpc.ServerConfig {}), MyDaemon,
          nova.rpc.Methods.None, GitRpc, ThreadRpc, nova.rpc.Routes.None, AttachmentRoutes } {
    let l = nova.rpc.listen("127.0.0.1:0")?   // l.addr has the real port
    nova.rpc.serve()?                         // until Server.stop()
}
```

`Auth` validates tokens and `Daemon` supplies `/healthz`, pairing and what `POST /api/shutdown` does. `Routes` adds HTTP routes, with whole, streamed or WebSocket answers. `listen` works while serving too, for the Tailscale companion; `Server.unlisten` closes a listener and its connections. `listen_or_free` falls back to a free port. [demo/main.blood](demo/main.blood) is a complete example.

A package that depends on this one needs `allow_ffi: true` in its `Dep` (libc gives the client's address and sets keep-alive). If one is missing, this package's own tests are refused.

## Calling a daemon

```blood
provide { http.DnsLookup, nova.rpc.Bootstrap.Static(endpoint), nova.rpc.ClientEvents.None } {
    let c = nova.rpc.Client.new(nova.rpc.ClientConfig {})
    scope {
        let run = fork { try c.run() }        // owns the socket, reconnects
        c.wait_connected(5_000)?
        let json = c.call("daemon.info", "", 5_000)?
        let s = c.subscribe("subscribe.events", "{}")?
        while s.next(0)? is .Some(item) { .. }
        s.close()
        c.close()
        run.join_ok()
    }
    c.release()
}
```

`Bootstrap` is asked before every connection, so a layer that reads `daemon.json` and `ipc-token` survives a daemon restart. `Bootstrap.Remote` probes a pinned hub before it shows the token. Calls fail at once while disconnected; streams have to be opened again after `ClientEvents.reconnected`.

## Who gets how much

Clients can't fill the server's memory or keep others out:

- **Bodies.** Up to 64 KiB are read before the token is checked. A larger body stays at the client until then, and is read no more than 1 MiB ahead of its handler. A `Public` route that checks its callers itself sets `late_body` and calls `Reply.body` once it knows them; `Reply.vouch` says that a caller is known.
- **Guests** are connections that haven't shown a valid token: 256 in all and 64 from one address (one /64 for IPv6). For a new one beyond that, the oldest idle guest goes, from the address with the most. A guest's whole request has 60 s, however steadily it arrives. Signed-in clients keep their connections and may take their time. 2,048 connections in all, 1,024 of them agents'.
- **Workers.** Of 96, agents get at most 48 (24 of them for `slow` calls), agents and self-checking routes together 60, one agent 24 and any other client 64. The rest wait their turn, one from each connection. A few are kept for requests at the door, such as `/healthz`.
- **Unread output.** A connection with 8 MiB of it isn't read, and none of its waiting calls start, until its client has read half. The same goes for one with 1,024 calls or 8 MiB of params waiting for a worker.

## Why one reactor

Blood's task pool blocks real threads, 16 per core at most. A spike on 18 cores, with one blocked task per stream as in Go:

| Blocked tasks | A short task still runs |
|---|---|
| 100 | after 11 µs |
| 280 | after 1 ms |
| 300 | never |

50 clients with 5 streams each would hang the daemon. So one reactor thread owns every socket, streams are pushed, and at most 96 workers run handlers (fewer on small machines). Making a call cancellable costs 0.9 µs.

Measured with the original Go client against `demo` (release build, loopback):

| Clients × streams | Items | Rate | Item p50 / p99 | Unary call p50 / p99 meanwhile | Server memory |
|---|---|---|---|---|---|
| 50 × 8 | 1,600,000 | 1.7 M/s | 3.5 / 17 ms | 1.7 / 14 ms | 16 MB |
| 100 × 10 | 1,200,000 | 0.7 M/s | 22 / 128 ms | 5.8 / 126 ms | 67 MB |

None were dropped. The latencies are under full load, client included.

## Differences from the Go server

- A client that takes none of its pending output for 60 s is disconnected. Go waits forever.
- The limits above, and 64 KiB and 256 lines per request head. Go has none on connections or calls, and 1 MiB for a head.
- A signed-in client's body may pause for 120 s. Go waits forever.
- A request body over its route's limit gets 413 before it is read. Go's handlers answered 400 after reading.
- Payloads aren't rewritten. Go escapes `<`, `>` and `&` in them, which decodes to the same JSON.

What the client can't do is in [GAPS.md](../../GAPS.md).

## Checking it

`blood test app/rpc` runs the server and the client against each other. `interop/` checks both directions with the original:

- `interop/drive` is a Go program over a copy of `internal/client`; put it in a module named `glitched-nova` beside `internal/{client,protocol,visual,daemon/lifecycle}`. `drive check URL FULL AGENT` and `drive load URL FULL CLIENTS STREAMS ROUNDS` talk to `demo`.
- `interop/tlsproxy` puts TLS, a path prefix and a header check in front of it.
- `probe/` is a command-line client over this package, for the original daemon.
