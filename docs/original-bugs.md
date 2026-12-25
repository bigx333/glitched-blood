# Bugs of the original

Bugs found in Glitched Nova (Go, commit `3615bcc`) while porting it. The port fixes them; this list is
for fixing them in the original later. Paths are the original's, unless they start with `app/`.

**Status** is about the port: `open` (it still behaves like the original), or the commit that fixed it.
Whoever fixes one here fills in the commit, checks the cause and the suggested fix against what they
learned, and names the test that shows it. New finds go at the end, with the same details.

## Security

### 1. An agent can get full access through an automation
- **Where:** `internal/daemon/server/handlers_features.go:242` (create), `:266` (update), `:343` (trigger); `internal/protocol/methods.go:409` lets agents call all three.
- **What happens:** nothing compares the automation's permission mode with the caller's. An agent that must ask before it acts can create an automation with `full_access` and trigger it.
- **Fix:** for a call with an agent's token, refuse a mode above that of the agent's own thread, when creating, changing and triggering. `tools_multihost.go:613` has the order of the modes. The user's own calls stay as they are.
- **Status:** open

### 2. Looking at a repository's status can run a program from it
- **Where:** `internal/daemon/runtime/git/repo.go:193`, and every other `status` through `runner.go:172` (`worktree.go:313` and `:628`, `snapshot.go:333`, `rift.go:231`, `pr_autopilot.go:849`).
- **What happens:** git runs the command in `core.fsmonitor` of the repository's own config. A folder from elsewhere (an archive, a shared disk; not a plain clone) runs its program as soon as Nova shows it.
- **Fix:** pass `-c core.fsmonitor=false` to every git command Nova runs for itself, in `runner.go`. Look at other settings that name programs too (`core.hooksPath`, `diff.external`, `*.textconv`, `filter.*`, `core.sshCommand`, `gpg.program`) and decide for each.
- **Status:** open

### 3. An agent can read files outside its project
- **Where:** `internal/daemon/server/handlers_workspace.go:600` (`search.content`), `:489` (`fs.read`), `:473` (`fs.list`); `search.files` takes a root in the same way.
- **What happens:** the root folder comes from the caller. With an agent's token any folder the user can read is searched or read, such as `~/.ssh`, also by an agent that has to ask before it runs commands.
- **Fix:** for a call with an agent's token, allow only roots inside the thread's workspace, its Drives and its scratch folder, after resolving links.
- **Status:** open

### 4. A repository's address can be an option for git
- **Where:** `internal/daemon/server/handlers_threads.go:322`; `skills/registry.go:391` does it right.
- **What happens:** `project.clone` puts the address and the branch after `clone` without `--`, so an address such as `--upload-pack=…` is read as an option.
- **Fix:** `"--"` before the address, and refuse an address or a branch that starts with `-`.
- **Status:** open

## Command line and daemon

### 5. A missing token file is ignored
- **Where:** `cmd/nova/cli.go:175`, `cmd/novad/main.go:184`; `ReadRemoteTokenWithEnv` in `internal/daemon/lifecycle/tokens.go:308`.
- **What happens:** `--remote-token-file` with a wrong path starts the daemon without remote access and says nothing, because "file not found" is treated like "nothing configured".
- **Fix:** ignore `ErrNotExist` only when no file was named.
- **Status:** open

### 6. Stopping the daemon can kill another program, or cut its shutdown short
- **Where:** `Stop` at `internal/daemon/lifecycle/manager.go:473`, `resolveTargetPID` at `:750`.
- **What happens:** (a) when nobody holds the lock, the PID comes from an old `daemon.json`. That number may belong to another program by now, which gets SIGTERM and then SIGKILL. (b) A daemon still shutting down in an orderly way is killed after 5 seconds.
- **Fix:** (a) use a PID only while the daemon's lock is held, or after checking that it is a Nova daemon with this data folder. (b) Wait longer while it answers that it is shutting down.
- **Status:** open

## Threads

### 7. Answering a question twice starts two turns
- **Where:** `MethodRequestResolve` at `internal/daemon/server/handlers_threads.go:2414`.
- **What happens:** the answer to a clarify card wakes the thread after `RespondRequest`, also when the request had been answered before. Two answers (a double click, two devices) can send the answer twice.
- **Fix:** let `RespondRequest` tell whether this call was the one that answered, and wake the thread only then.
- **Status:** open

### 8. Repeating `message.send` returns the wrong message
- **Where:** `message.send` with a command ID that was used before.
- **What happens:** it returns the assistant's message instead of the user's.
- **Status:** open

### 9. Repeating `message.edit` edits again
- **Where:** `message.edit` with a command ID that was used before.
- **What happens:** the ID isn't recognised, so a request sent again after a broken connection makes another version and starts another turn.
- **Status:** open

### 10. Moving a thread with a worktree fails when the branch is new to the other machine
- **Where:** `thread.moveHost` in worktree mode.
- **What happens:** it fails when the branch doesn't exist on the target.
- **Status:** open

### 11. Moving a thread doesn't stop its turn when asked to
- **Where:** `thread.moveHost` with `forceStop` on a thread of this machine.
- **What happens:** the turn goes on running here while the thread moves.
- **Status:** fixed from the start in the port; commit to be named

## Other calls

### 12. `git.push` fails on a new branch
- **Where:** `git.push` with `setUpstream` but no branch.
- **What happens:** it fails instead of pushing the current branch.
- **Status:** open

### 13. A required credential can be empty
- **Where:** submitting a credential request.
- **What happens:** an empty value is accepted for a field that is required.
- **Status:** open

### 14. A new automation may come back without its next run
- **Where:** `internal/daemon/server/handlers_features.go:253`, `Reload` and then `GetAutomation`.
- **What happens:** just after the daemon's start the answer can lack the time of the next run.
- **Status:** open

## App

### 15. Forgotten memory can't be shown or restored
- **Where:** `cmd/nova/backend.go:1059` and `:1909`; the switch is at `internal/ui/pages/memory.go:159`.
- **What happens:** the app asks for the list without `IncludeForgotten`, so "Show forgotten" has nothing to show, although the message after forgetting promises it.
- **Fix:** ask with `IncludeForgotten: true`; the page already hides them until the switch is on.
- **Status:** open

### 16. The last label can't be removed from an issue
- **Where:** `LabelIDs` in `IssueUpdateParams`, `internal/protocol/methods.go:1485`; `linkedThreadIds` and `linkedPrUrls` beside it are the same.
- **What happens:** `omitempty` leaves an empty list out of the request, so the hub keeps the label.
- **Fix:** a pointer to the list, or a type that tells "not given" from "empty".
- **Status:** open

### 17. A shell that ended always says "Exited (0)"
- **Where:** `internal/ui/panes/shell.go:498`; `TerminalConn.ExitCode` in `internal/client/terminal_conn.go:147` knows the code.
- **What happens:** the chip shows 0 whatever the shell returned.
- **Fix:** take the code from the connection when it ends.
- **Status:** open

### 18. A flood of output hangs a shell
- **Where:** `defaultTerminalAckBatch` at `internal/client/terminal_conn.go:23`; the limit at `internal/daemon/server/server.go:60`.
- **What happens:** the daemon stops at 64 KiB without an acknowledgement, and the client acknowledges only every fourth chunk. A chunk can have over 16 KiB, so both wait for each other for good. Seen by hand: it stalls at 114 KB.
- **Fix:** acknowledge every chunk, or by bytes.
- **Status:** 80dad74

### 19. A shell keeps the size 120 by 32
- **Where:** `cmd/nova/gui.go:293`, `:308` and `:316`; `internal/daemon/server/handlers_workspace.go:890`.
- **What happens:** the client names that size when it attaches, under a viewer name the daemon makes up. The daemon then ignores the sizes sent later under the client's own name.
- **Fix:** attach without a size and send it separately, or use one viewer name for both.
- **Status:** 80dad74
