# nova.accountpool

Sends Claude and Codex traffic through a pool of subscription and API-key accounts. Ports `internal/daemon/accountpool`.

```blood
provide { http.DnsLookup, http.Client.Reactor(nova.accountpool.pool_http_config()), nova.accountpool.PoolTime.Wall, MyPoolHost,
          nova.accountpool.Pool.Live(data_dir, nova.accountpool.PoolOptions { parent: read_parent_pool(url, token) }) } {
    Pool.start()?
    // Fork Pool.run() beside the server: it checks usage every five minutes.
    // Add the PoolRoutes layer to the server's routes.
    Pool.stop()
}
```

- **`PoolHost`** is the daemon's part: the enrolled hosts' names, and being told that something changed.
- **Give the pool its own `http.Client.Reactor`.** `Pool.stop()` ends every request on it.
- **`Pool.stop()` is final.** To start again, provide a new `Pool.Live`.
- `Pool.*` has one function for each `pool.*` method, plus `session_routing` for starting providers.
- **Relays:** accept the socket at `RELAY_PATH` and run `Pool.attach_relay()` under `RelayPipe.Socket(reply)`. On the owner's side, write a `RelayPipe` layer over the connection to the other daemon and run `Pool.serve_relay(host_id)`. Its `attached` is called when the other side starts to use it.

A package that depends on this one needs `allow_ffi: true` in its `Dep`.

## Files

| File | Has |
|---|---|
| `core.blood` | `Pool`, its options and shared state, `PoolTime`, `PoolHost` |
| `service.blood` | The operations, session routing, start and stop |
| `routes.blood` | The routes on `nova.rpc`'s server |
| `forward.blood` | One request's way through the accounts; usage checks |
| `routing.blood` | Which account comes next, and which conversation belongs to which account |
| `refresh.blood` | Token refreshes, shared and shielded from clients that leave; quota updates |
| `adapter.blood`, `upstream.blood` | What differs between the providers; requests to them |
| `quota.blood`, `request_body.blood`, `credentials.blood` | Pure: usage windows, conversations and models in a request, tokens |
| `secrets.blood` | The files in `account-pool/secrets` |
| `login.blood` | Signing in to Claude and ChatGPT |
| `parent.blood`, `relay.blood`, `link.blood` | Parent pools, direct or over HTTP/2 on a relay |

## Credentials

They are only in `<data>/account-pool/secrets` (directory 0700, files 0600), as plain JSON like the original's. The database, RPC results and logs never have them. A client's own credentials are dropped before a request goes on, and a relay carries none.

A refresh token works once. So a refresh runs inside a `defer`, which nothing cancels, and its result is stored even if the client has left.

## Differences from Go

- The body limit of 256 MiB answers 413 before the body is read. Go answers 400 after it.
- Provider requests ask for no compression, where Go asks for gzip and unpacks it. They send `Accept: */*` when the client sent no `Accept`.
- An answer that streams holds one of the server's slow workers, and a relay's owner serves at most 64 requests at a time. More wait. All requests of one relay hold at most 512 MiB.
- A relay ends when its peer has 32 MiB of answers unread, sends a million frames in a row that do nothing, or has given up 10,000 requests more than it finished. A sandbox may be hostile.
- What an error says about a failed connection is worded differently.

## Checking it

`blood test app/accountpool` uses a provider in memory, and real sockets for streaming.

`probe/compare.py POOL_BLOOD POOL_GO` runs the port and the original against one fake provider. Clients' answers, the provider's requests, database rows and secret files have to be the same. Then each lends its pool to the other over a relay. `probe/package.blood` and `probe/main.go.txt` are the two programs; put the Go one in `cmd/poolprobe` of a copy of the original.
