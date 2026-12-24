# nova.store

The daemon's persistence, ported from `internal/daemon/store`: the SQLite database, the event sink and effect outbox, run journals and artifact files.

```blood
provide { nova.store.sqlite.LibSqlite, std.sys.Host } {
    provide {
        nova.store.sqlite.Open(nova.store.db_path(data_dir), .{}),
        nova.store.Store.Live(data_dir),
        nova.store.RunJournal.Live(std.path.join(data_dir, "journals"), .{}),
    } {
        // Fork RunJournal.flush_loop() once beside the server.
    }
}
```

`Open` creates the directory and sets the original's pragmas. `Store.Live` applies pending migrations. Leaving the scope flushes the journal and closes the database, so there is no `Close` and no `ErrClosed`.

A package that depends on this one needs `allow_ffi: true` on its `Dep`, and `ffi: Ffi {}` if it provides the layers outside `main` or a test.

## Files

| File | Has |
|---|---|
| `sqlite/` | `Sqlite` and `sql.Db` over the system `libsqlite3`: one writer, four readers |
| `db.blood` | `read`, `write`, `write_all`, `with_write`, the artifact lock, health check, incremental vacuum |
| `values.blood` | Reading cells as Go scans them, NULLs, times, JSON, ids, `escape_like` |
| `error.blood` | `Error`: the original's sentinels and texts |
| `schema.blood`, `migrations.blood` | The 15 migrations, and running them |
| `eventsink.blood` | `commit_events`, replay, pruning, the outbox |
| `journal.blood` | `RunJournal`, tool output paging, shutdown markers, recovery |
| `artifact_files.blood`, `artifact_duration.blood` | Drop directories, safe reads, validation, recording lengths |
| `settings.blood` | Raw settings by key |
| `launches.blood` | Launches. The example to copy for a model file |
| `threads.blood`, `captains.blood`, `folders.blood` | Threads and forks, captains and crew, folders and tags |
| `runs.blood`, `messages.blood`, `turn_items.blood`, `requests.blood`, `queue.blood`, `checkpoints.blood`, `reply_actions.blood` | What a thread's turns leave behind |
| `subagents.blood`, `subagent_peers.blood` | Subagent drafts, trees and reports, and those that run on another host |
| `hosts.blood` | Hosts, remote tokens, pairing codes, sandboxes |
| `drive.blood`, `attachments.blood`, `memory.blood` | Versioned volumes, attachment metadata, memory topics |
| `accountpool.blood` | Pool accounts, quotas, affinity and configuration. Never credentials: `app/accountpool` has those |
| `pr_autopilot.blood`, `visuals.blood` | A thread's pull request, and its published visuals |
| `artifacts.blood` | Thread artifacts: saving, scanning, serving, deleting |
| `probe/threads/` | `compare.sh`: random scripts of the calls on threads and subagents here and in the original, comparing results and rows |
| `probe/services/` | `compare.sh`: the same calls on those six areas here and in the original, comparing results, rows and files |
| `probe/` | `store-probe` and `compare.sh`, which checks the store against `reference/nova-go` |

## Why not bsqlite

`pkg/bsqlite` can't open the original's database for writing. That database has `auto_vacuum = INCREMENTAL`, and bsqlite refuses every write to a file with auto-vacuum (`unsupported SQLite feature`), and can't create one either.

It also refuses these statements of the original:

| Statement | Where |
|---|---|
| `WITH RECURSIVE` | migration 15, subagent trees, archiving and deleting a thread |
| `INSERT ... VALUES (..., COALESCE((SELECT MAX(seq) FROM events), 0), ...)` | every commit with a command id |
| `WHERE EXISTS (correlated subquery)` | subagent trees |
| `PRAGMA auto_vacuum`, `incremental_vacuum`, `query_only`, `temp_store`, `checkpoint_fullfsync`, `journal_size_limit` | opening and maintenance |

Upserts, window functions, partial indexes, `json_valid`, `json_extract` and correlated subqueries in `UPDATE` gave the same results as `sqlite3`.

So `sqlite/` links the system library (3.54.0 on macOS 27; the original bundles 3.53.4). It needs SQLite 3.37 or newer.

## Porting a model file

Read `launches.blood` and `settings.blood` first. By rule:

| Go | Blood |
|---|---|
| `s.CreateThread(ctx, p)` | `create_thread(p)`, a free function with `needs { Db } fails { Error }` |
| `s.readQuery(ctx, "... ?", x)` | `read(sql"... $x")`, `read_first`, `read_int` |
| `s.WriteTx(ctx, stmts)` | `write(q)` for one, `write_all([q, ..])` for several; `.rows` is `Changes` |
| `s.WithWriteLock(ctx, func(writer) ...)` | `with_write(\|w: Writer\| -> T { .. })?` with `w.read`, `w.write` |
| a helper on `*sqlite.DB` (`scanXConn`, `hydrateXConn`) | a function taking `w: Writer` |
| the same helper called with a reader | read in one place and pass the rows, or write a second small function over `read` |
| `asString(r[3])`, `asTimePtr(r[4])`, `unmarshalJSONString` | `text_at(r, 3)`, `opt_time_at(r, 4)`, `json_at(r, 5)` |
| `nullString(s)`, `nullTime(t)`, `marshalOptionalJSON(v)` | `null_text(s)`, `null_time(t)`, `null_json(v)` |
| `boolToInt(b)`, `nullInt(p)` | `$b`, `$p` |
| `"thr_" + uuid.NewString()` | `new_id("thr_")?` |
| `fmt.Errorf("%w: x is required", ErrInvalidInput)` | `fail .InvalidInput("x is required")` |
| `s.artifactMu` | `with_artifact_lock(\|\| -> T { .. })?` |

- **Keep the SQL text as it is.** The replay below only proves something about the original's statements.
- **`with_write` is one transaction.** In Go, `WithWriteLock` only holds a mutex, and each `Execute` or `Transaction` inside commits by itself. Where Go writes and then returns an error, the write stays; here it's rolled back. Check this in `transitionReplyAction`, `updatePoolAccount`, `UpdatePoolConfig`, `UpsertVisualArtifact`, `UpdateVisualUIState`, `persistArtifact` and `MarkNotificationsRead`. To keep a write, return the error as a value and `fail` after the block.
- **Never call a writing function inside `with_write`.** It fails with "the calling task already holds the writer". Pass the `Writer` on.
- **`read` doesn't see an open transaction.** Use `w.read` inside one.
- **Private names are shared by the whole namespace.** Start helpers with their subject: `issue_from_row`, not `scan`.
- **Don't use `@derive(sql.Row)`.** It fails on NULL where Go reads a zero value.

## Splitting the model files

Three agents, one part each. Each creates only its own files, plus `<file>_tests.blood` next to them. The files above are shared: ask their owner for changes.

| Part | Go files | Lines | Needs from another part |
|---|---|---|---|
| **A. Threads** | `threads.go`, `subagents.go`, `subagent_peers.go`, `reply_actions.go` | 3,714 | `get_project` (B) |
| **B. Work** | `projects.go`, `issues.go`, `automations.go`, `settings_misc.go` | 2,884 | `list_threads`, `list_runs` (A), only for `SearchGlobal` |
| **C. Services** | `hosts.go`, `drive_memory.go`, `accountpool.go`, `artifacts.go`, `visuals.go`, `pr_autopilot.go` | 2,787 | nothing |

- A stays together because `threads.go`, `subagents.go` and `reply_actions.go` call each other's row and projection helpers. Split `threads.go` into `threads`, `captains`, `folders`, `messages`, `turn_items`, `requests`, `queue` and `checkpoints`.
- B starts with `projects.go`, so A can use `get_project` early. `SearchGlobal` goes in its own `search.blood` and comes last, when A has committed `list_threads` and `list_runs`. Split `settings_misc.go` into `preferences`, `mcp_servers`, `skills`, `usage`, `notifications`.
- C uses `get_setting_raw` and `put_setting` from `settings.blood`, `DriveCondition.check_entry(w, ..)`, and the artifact helpers. `validate_artifact` takes the result of `app/visual`'s image validation as an argument, so `artifacts.go` waits for that package.
- The tests in `store_test.go` go with the code they test. Its cases for opening, the event sink and the journal are already here.

## Checking

```sh
blood test app/store
blood build nova.store.probe.main -o /tmp/store-probe
app/store/probe/compare.sh /tmp/store-probe
```

`store-probe replay DIR TRACE...` runs SQL that a traced build of the original wrote down and compares rows, column names, change counts and errors. The trace format is in `probe/replay.blood`.

## Limits

- Cancelling a task stops it before its next statement. It doesn't interrupt one that's running, or that waits up to 5 seconds for another process's lock.
- Tool output is cut before a character that spans 16 KiB. The original cuts through it and stores `U+FFFD`.
