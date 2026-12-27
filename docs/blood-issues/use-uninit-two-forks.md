# `blood build` refuses a function with two `fork` sites that `blood check` accepts

- **Compiler:** Blood 0.0.22, macOS on Apple silicon, seen on 25 December 2026. Still there in 0.0.25, tried on 27 December.
- **Affects:** `nova.rpc.run_server` in `app/rpc/reactor.blood`.
- **Worked around in:** 396313c.

## What happens

`run_server` starts workers in a loop and keeps their linear tasks in a `Vec`. When the loop has ended it closes the reactor and starts a few more, then joins them all:

```blood
scope {
    let workers: Vec<std.tasks.Task<(), std.tasks.NoError>> = Vec.new_linear<…>()
    while !c.stopping.load(.Acquire) {
        for w in hire(c) { workers.push_linear(fork { worker_loop(c, t, w) }) }      // first fork
        if (try turn(c, t, mut r)) is .Err(e) { failure = .Some(e.clone()); break }
    }
    shut_down(c, t, mut r)
    for w in hire(c) { workers.push_linear(fork { worker_loop(c, t, w) }) }          // second fork
    …
}
```

`blood check` says `ok`. `blood build` of the daemon refuses the second `fork`:

```
[lower] unsupported ownership: BIR ownership rule UseUninit: reading from an uninitialized or already-moved slot
(nova.rpc:nova.rpc.run_server) at app/rpc/reactor.blood:175:48 (expr 123)
175 |         for w in hire(c) { workers.push_linear(fork { worker_loop(c, t, w) }) }
```

Nothing in it is moved or uninitialized. The place is always in `nova.rpc`, whatever the program does.

## When

It depends on the program around it. The same function built as long as every layer of `nova.rpc.Methods` was stateless. It was refused once one of them needed a service whose layer holds state.

Those two conditions alone aren't enough: a program of 40 lines with two `fork` sites in one scope, a linear `Vec` of tasks and a service over a layer with a `Mutex` builds and runs, also with a linear value that lives across both. So there is no small reproduction yet.

## To reproduce

On a copy of this repository, undo the workaround and build the daemon. Last done on 25 December 2026, on the commits just before da78aa8:

```sh
git archive HEAD | tar -xf - -C COPY && cd COPY
patch -R -p1 < docs/blood-issues/use-uninit-two-forks.patch
blood check app/rpc app/novad                 # ok
blood build --dev nova.novad.main -o novad    # refused, as above
```

## Workaround

Only one `fork` site per function for the same work: go round the loop once more for the last workers, as `run_server` does now, or put the second `fork` into a function of its own.
