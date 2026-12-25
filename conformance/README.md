# Conformance

Checks, method by method, whether a Nova daemon behaves like the original Go one.
It is a separate Go module that shares no code with the original.

```sh
cd conformance
export GOFLAGS=-mod=mod
go run . check -bin ../build/novad              # everything: under a minute
go run . check -bin ../build/nova -novad ../build/novad
go run . check -bin PATH -group pool            # one group (see `go run . list`)
go run . check -bin PATH -method thread.create -v   # one method, every difference
go run . check -bin PATH -method "mcp:memory_save"
go run . list -uncovered
go run . list -shallow                          # what only errors, empty answers or empty columns show
```

`-bin` takes `nova` or `novad`; `version` tells which it is. Scenarios for the other binary's own commands are skipped.
Build `nova.novad.release.main` and `nova.release.main` for it: they are the port with the original's identity, so global skills and Antigravity's sign-in are where the original keeps them. The development builds keep them in the data folder and differ there.
The last line says how it went, also when no scenario could run, and the exit code is 1 when anything differs. Don't go by whether a line starts with `FAILED`. `-json FILE` writes the results for other tools.

## Reading the table

An entry gets the worst result of all steps that use it.

| Result | Meaning |
|---|---|
| passed | every step answered like the original |
| failed | some step answered differently; the lines below it show path, wanted and received value |
| not implemented | the daemon doesn't know the method, tool or command, or never sent the event |
| blocked | a step needs a value (usually an id) that an earlier, failed step should have returned |
| not covered | no scenario uses it |

*Databases* compares the rows of every table after each scenario, *Data files* the names and modes in the data directory.
*Behaviour* holds observations that belong to no single method, such as `driver`: the arguments, environment and frames a provider CLI received.

When at most 12 scenarios fail they run once more, and the better run counts. A `note:` line says so. `-retry=false` turns that off.

## Where the port differs on purpose

The port fixes bugs of the original, which `docs/original-bugs.md` numbers. The goldens keep the original's answers. `deliberate.json` holds what the port answers instead, one entry for each value:

```json
{"bug": 14, "scenario": "bugs/14-next-run-missing", "step": "automation.create#1", "at": ["ok", "nextRunAt"], "port": "<ahead, on the minute>"}
```

- `step` is a step's key, `database` or `files`. `at` leads to the value, in the database from the table on. Without `at` the entry is the whole answer.
- `original` and `port` are both sides in full. One that is left out has no such key. For a list of another length, give the whole list.
- `wording` with a reason takes the place of `bug` where the port only says the same in other words.
- A tool call has an ID of the hub's own in the port, with the agent's name for it beside it (bug 283). The harness writes that name for the ID, so this needs no entries. That rows, events and journals agree on the ID is tested in `app/orchestrator/call_ids_tests.blood`.
- There are no wildcards. `<loose>` and `<unstable>` are refused unless the original's side has them in the same place.

The original is compared with the goldens alone, anything else with the goldens and all entries. `check` tells them apart by itself and says which it did. An entry whose bug, step or original value no longer exists stops every `check`. Where the port gives the original's answer although an entry expects another, the entry fails and says so.

Each bug that shows in a daemon has its own scenario in `scenarios/bugs.go`, so that a fix changes little else. After a fix:

```sh
go run . check -bin PORT -scenario bugs/12 -suggest /tmp/new.json
```

This writes what differs as entries. They say what the port did, not what is right: compare each with the fix that was meant, add the number, and move it to `deliberate.json`.

## How it works

- **World.** Each scenario gets a temporary root with its own `HOME`, `PATH`, data directory and daemon on a free port.
- **Confinement.** On macOS every process runs under `sandbox-exec`: no network but loopback, no writes outside the root, no reads of the real `~/.claude`, `~/.codex`, `~/.glitched-nova*`, `~/.gemini`, `~/.ssh`, `gh` login or Keychain files. `-no-sandbox` turns it off. In the first half minute after a start of the Mac, macOS refuses a confined process a connection or two to 127.0.0.1, so a run waits until the Mac has been up for a minute.
- **Fakes.** `claude`, `codex`, `agy`, `gh`, `tailscale`, `ssh` and an MCP server are this program under another name (`internal/fakes`). Tags in a prompt choose what a provider does: `[tool]`, `[ask]`, `[hang]`, … The Docker engine, Boat and the pool's upstreams are HTTP servers inside the scenarios. `git@github.com:` remotes are served from disk through the fake `ssh`.
- **Normalising** (`internal/harness/normalize.go`). A random id becomes the place it was first seen, such as `<thread.create#1.ok.id>`, so a wrong reference shows up. Paths, ports, tokens and the build become fixed names. Durations are dropped. A stored token hash must be the hash of that token.
- **Dates** (`internal/harness/dates.go`). A time is named by its distance from the moment of the step: `<time>`, `<time +5m>`, `<midnight UTC, day +0>`. The day of the run is `<today UTC>` or `<today local>`, any other day stays as it is and fails. Programs run in a zone where it is another day than in UTC, so taking the wrong one shows. Scenarios that hold the day wait when midnight is less than 25 s away.
- **Not compared:** the order of hints and of events from concurrent work, how text is cut into deltas, journal offsets, and values marked `<loose>` (mostly operating system error texts), where only presence counts. `<unstable>` marks values that differed between recordings.

## Another date or time zone

```sh
go run . check -bin PATH -clock 2027-12-31T23:59:57Z     # every scenario starts then, and crosses midnight
go run . check -bin PATH -tz America/New_York
```

`-clock` loads a small library into the programs with `DYLD_INSERT_LIBRARIES`. A script in front of the program, such as `reference/nova-go`, loses it, and the run says so: give the program itself, one that you built.

## Under load

`python3 stress/stress.py NOVAD 30 3` starts three daemons on new temp directories and calls each in a loop for 30 s. It prints the number of calls, or where a call got no answer, with a sample of that daemon's stacks. It found the lost wake-up fixed in 5e154e3. Run it alone: it uses whole cores.

## Changing it

Scenarios are in `scenarios/`. They only make calls; expected answers are in `golden/`. After adding or changing one:

```sh
go run . record -scenario tags/ -novad PATH-TO-ORIGINAL-NOVAD
```

This runs the original (`../reference/nova-go` by default) three times and masks what differs. It also names dates that would make the golden fail on another day. Look at the `masked` lines: a mask is a hole in the test, so prefer to remove the cause.
`record` refuses anything but the original.

The Go binary needs MyGo's SQLite library, which it would otherwise download. The harness copies it from the user's MyGo cache, or from `-natives DIR`. The port doesn't need it.
`cli/novad-*` is recorded from `../reference/novad-go`.

The harness starts no daemon that listens on an open address with a token: it would announce itself on the user's network. It sets `NOVA_DISABLE_TAILSCALE_LISTEN=1` for every process, and the sandbox allows no listening beyond loopback and no windows.

## What it can't reach

These need a real service behind a fixed `https` address, so only their failure is recorded: `pool.login.claudeComplete`, `pool.login.codexStart` and what follows it, `skill.search`, `worktree.installRift`, and the `cli.updates` event. Pool accounts that signed in earlier are covered: `pool/signed-in` puts them in the database.
Setting `novad` up in a sandbox needs a Linux build, and `sandbox.fork` needs that set-up. `tools/linux/sandboxes.py` tries the set-up with a real Docker engine, for the port and the original (a container can't be forked). The forwarding of federation calls is covered by `hosts/calls`, one call per method.

`upgrade/*` start the daemon on databases of the original's first and fourteenth schema. `scenarios/old/migrations.json` holds the original's migrations up to 14 for that.

The inventory (`internal/inventory/inventory.json`) lists every method, route, event, command and tool with its scope:

```sh
go run . inventory -src PATH-TO-ORIGINAL-SOURCE
```
