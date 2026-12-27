# Bugs of the original

Bugs found in Glitched Nova (Go, commit `3615bcc`) while porting it. The port fixes them; this list is
for fixing them in the original later. Paths are the original's, unless they start with `app/`.

**Status** is about the port: `open` (it still behaves like the original), or the commit that fixed it.
Whoever fixes one here fills in the commit, checks the cause and the suggested fix against what they
learned, and names the test that shows it. New finds go at the end, with the same details.

**Scenario** names the conformance scenario that shows the bug: its golden in `conformance/golden/` has the
original's answers, and `conformance/deliberate.json` what the port answers instead.

## Security

### 1. An agent can get full access through an automation
- **Where:** `internal/daemon/server/handlers_features.go:242` (create), `:266` (update), `:343` (trigger); `internal/protocol/methods.go:409` lets agents call all three. The deeper cause is in `ValidateTokenScope`, `internal/daemon/lifecycle/tokens.go:200`: every agent has the same token, `ipc-token-agent`.
- **What happens:** nothing compares the automation's permission mode with the caller's. An agent that must ask before it acts can create an automation with `full_access` and trigger it. It can also trigger one of the user's, or change its prompt first. The daemon can't make the comparison either: it knows that an agent calls, but not which. A thread that the agent names is only a claim, so `thread.create` and `subagent.draft` with a `full_access` thread as `parentThreadId` give full access in the same way.
- **Fix:** two parts.
  1. Let the daemon know the agent's thread. `nova mcp` is started with `--thread`; it reads `ipc-token` too and sends the header `X-Nova-Agent-Thread: <thread>:<hex HMAC-SHA256>` next to the agents' token, with the full token as the key and `nova agent thread:<thread>` as the text. The daemon checks it when the WebSocket opens and keeps the thread with the connection. The agent never sees the full token, and no argument, variable or file changes. An agent without a valid header counts as `supervised`.
  2. Hold every such call to the mode that thread runs with (its own, else the default from the settings; `plan` for a subagent that shares a workspace):
     - create: refuse a mode above it. If the mode is left out, store the lower of it and the default. An empty one must not be stored: a run takes the default of that day, which may be raised later.
     - update: refuse if the automation would have more afterwards, also when only the prompt changes. Store the mode that was checked. Lowering it is fine.
     - trigger: refuse if the automation has more; an empty mode counts as the default.
     - `thread.create` and `subagent.draft`: the lower of the named parent's and the agent's own. `subagent.start`: refuse a draft with more. The same before a call goes to another host, because it travels there with the full token.

  What is left: an agent that may run commands freely is the same user as Nova. It can read `ipc-token`, or start `nova mcp` with another thread's ID, and has a valid proof. The proof stops an agent that only has its tools. One made by the daemon and handed over at the start would be no better: it could be read from the helper's arguments or environment.

  The user's own token does all it did. In the port: `agent_ceiling` in `app/server/thread_access.blood`, `agent_thread_proof` in `app/lifecycle/tokens.blood`.
- **Repeat:** With an agent's token: `automation.create` with `"permissionMode":"full_access"`, then `automation.trigger` with its ID. The run's thread has `full_access`. The MCP tools `automation_create`, `automation_update` and `automation_trigger` do the same from a `supervised` thread.
- **Scenario:** `bugs/01-automation-mode` in `conformance/`
- **Test:** "daemon: an agent's automations have no more permissions than the agent" and "daemon: an agent's threads and subagents have no more permissions than the agent" in `app/server/agent_rights_tests.blood`.
- **Status:** efcb616

### 2. Looking at a repository's status can run a program from it
- **Where:** `RunWithStdin` in `internal/daemon/runtime/git/runner.go:161`, which all of Nova's git commands go through, with the repository's config in force. Outside it: `git ls-files` for searches, `git check-ignore` for `.env` files, and `gh`, which runs git itself.
- **What happens:** git runs the programs that the repository's own config names. A folder from elsewhere (an archive, a shared disk; not a plain clone) runs its program as soon as Nova shows it, and so does a repository that an agent may write to but not run commands in. Tried with git 2.55, one trap per setting: `core.fsmonitor` runs on nearly everything (status, diff, `ls-files`, `check-ignore`, `add`, `commit`, `checkout`, `fetch`); `filter.*.clean` on status, diff and `add`; `filter.*.smudge` on `worktree add` and `read-tree -u`; the hook `post-index-change` on a plain status; `post-checkout` and `reference-transaction` on `worktree add`; `remote.*.uploadpack` and `receivepack` on fetch, `ls-remote` and push; `core.sshCommand`, `core.gitProxy`, `core.askPass` and `credential.helper` when a remote is asked. A submodule or an embedded repository brings its own config, which status and diff obey as well. `diff.external` and `*.textconv` don't run, because Nova passes `--no-ext-diff --no-textconv`.
- **Fix:** in `runner.go`, tell the commands of Nova's own apart from those the user asked for.

  **Asked for** (`git.commit`, `git.push`, `git.checkout`, `project.clone`, and publishing a subagent): nothing changes. Hooks, filters, signing and credential helpers run as in a terminal.

  **Nova's own** (everything else: status, diff, snapshots, worktrees, fetching, the autopilot's commit and push): only the user's and the system's config may name a program. Hand git the settings below in `GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_n` and `GIT_CONFIG_VALUE_n` (git 2.31), which win over the repository's and also reach submodules.
  - Always off: `core.fsmonitor=false`, `core.hooksPath=/dev/null`, `gc.auto=0`, `maintenance.auto=false`, `log.showSignature=false`, and going into submodules (`submodule.recurse`, `fetch.recurseSubmodules`, `push.recurseSubmodules`). Nobody misses a hook or a background tidy-up in a command they didn't run.
  - Before a command that can start a program, read `git config --list --show-scope -z` in the folder, and in each submodule for status, diff, add, commit, apply and checkout. Where the scope is `local` or `worktree` and the setting names a program, set it again to the user's value, or to git's default if there is none:
    - `filter.*`: the user's filter, else none. Git LFS and git-crypt stay even when the repository's config names them, as their installers write it there, but by bare name, so that the program comes from the user's `PATH`. For another filter Nova only looks at the files as they are, and refuses to commit (`filter.*.required=true`): the content could be a secret that the filter encrypts.
    - `core.sshCommand`: stays if it is `ssh` with only `-i`, `-p` or harmless `-o` options, which is how people choose a key for one repository; else the user's or plain `ssh`.
    - `credential.helper`: cleared, then the user's helpers and those the repository names by a bare word (`store`, `osxkeychain`). No `!commands` and no paths.
    - `gpg.*`, `merge.*.driver`, `core.askPass`, `core.editor`, `core.alternateRefsCommand`, `lfs.customtransfer.*`, `lfs.extension.*`, `protocol.*` (for `ext::` addresses): the user's or git's default. `hook.*` (git 2.54): off.
    - `remote.*.uploadpack` and `receivepack`: git takes the first value, so a setting doesn't help. Pass `--upload-pack=git-upload-pack` or `--receive-pack=git-receive-pack`, and set `GIT_NO_LAZY_FETCH=1`, because a partial clone fetches without the option. `core.gitProxy` is the same: set `GIT_PROXY_COMMAND` to nothing.
  - Without the `pre-push` hook Git LFS doesn't send its files, so the autopilot runs `git lfs push` before its push.

  What changes for users: a repository's `post-checkout` hook no longer runs when Nova makes a worktree, and its hooks don't run on the autopilot's commits. A filter other than those two has to be in the user's own config to work outside commands they ask for.

  What is left: the config is read just before git starts. Somebody who can write it at that very moment can still slip in a filter, but none of the settings that are always off.

  In the port: `app/git/guard.blood`.
- **Repeat:** `git config core.fsmonitor /path/to/script` in a repository, then `project.inspectDir` or `git.status` on it: the script runs.
  Seen to run as well: `filter.*.clean` on status and diff; `filter.*` and the `post-checkout` hook when a thread gets a worktree; the commit hooks on `git.commit`; `core.sshCommand` on `git.push`. Not run by any of these: `diff.external`, `*.textconv`, `gpg.program`.
- **Scenario:** `bugs/02-repository-programs` in `conformance/`
- **Test:** `app/git/guard_tests.blood`: a repository with a trap in every setting, each command with and without the guard, and beside it commits, pushes and checkouts of the user's and Git LFS going on as before.
- **Status:** c3dfe71

### 3. An agent can read files outside its project
- **Where:** `internal/daemon/server/handlers_workspace.go:600` (`search.content`); `search.files` takes a root in the same way. `git.status` and `git.diff` too: `worktreePath` can be any repository, and the diff has the text of files that aren't committed. `fs.*` (`:473`, `:489`) take any root as well, but an agent's token can't call them: they answer `forbidden`, as does `search.global`.
- **What happens:** the root folder comes from the caller. With an agent's token any folder the user can read is searched, such as `~/.ssh`, also by an agent that has to ask before it runs commands.
- **Fix:** for a call with an agent's token, resolve the links of the root and refuse it unless it is in the workspace of the agent's own thread (its worktree, else its project's folder), which has the mounted Drive in it, or in its scratch folder. Search the resolved path, not the one given. Refuse one that starts or ends with a space: the search trims it, and a link with the trimmed name may lead outside. Which thread it is comes from the header described in bug 1, never from a parameter; without the header, refuse. For `git.status` and `git.diff`, refuse a repository whose git directory is neither in the workspace nor the project's own: a `.git` file can point anywhere. Refuse all four on other hosts, because an agent works on the host of its own thread. The daemon's folder stays closed, with Drive volumes and attachments, which have calls of their own. No tool of `nova mcp` and no provider uses these four calls, so nothing else changes. In the port: `agent_path` in `app/server/thread_access.blood`.
- **Repeat:** With an agent's token: `search.content` with `"rootPath"` set to a folder outside every project, or to a link inside the project that leads there. The matching lines come back; `search.files` gives the names.
- **Scenario:** `bugs/03-agent-reads-outside` in `conformance/`
- **Test:** "daemon: an agent only looks into its own workspace" in `app/server/agent_rights_tests.blood`.
- **Status:** 55e62cd, and d4fc7fb for names that end in a space

### 4. A repository's address can be an option for git
- **Where:** `internal/daemon/server/handlers_threads.go:322`; `skills/registry.go:391` does it right.
- **What happens:** `project.clone` puts the address and the branch after `clone` without `--`, so an address such as `--upload-pack=…` is read as an option.
- **Fix:** `"--"` before the address, and refuse an address or a branch that starts with `-`, before making the target's parent folder. The other git, `gh`, `ssh` and Docker commands that take text from a caller were checked too, and need no change: they pass `--`, refuse a leading `-`, give the text as the value of an option, or use Docker's HTTP API.
- **Repeat:** `project.clone` with `"remoteUrl":"--upload-pack=touch x"`. Git takes the target folder for the repository and says that it doesn't exist. A branch that starts with `-` is only looked up as a branch.
- **Scenario:** `bugs/04-address-as-option` in `conformance/`
- **Test:** "daemon: a clone's address and branch are never options" in `app/server/agent_rights_tests.blood`; "a clone's address and branch are never options" in `app/git/repo_tests.blood`.
- **Status:** 6e7cfcb

## Command line and daemon

### 5. A missing token file is ignored
- **Where:** `cmd/nova/cli.go:178` and `cmd/novad/main.go:185`, which both let `os.ErrNotExist` pass. `ReadRemoteTokenWithEnv` (`internal/daemon/lifecycle/tokens.go:308`) gives that error for a missing file and for "nothing configured" alike.
- **What happens:** `--remote-token-file` with a wrong path starts the daemon without remote access and says nothing, because "file not found" is treated like "nothing configured".
- **Fix:** in both places, let it pass only without a file name: `errors.Is(tokErr, os.ErrNotExist) && strings.TrimSpace(remoteTokenFile) == ""`. The message is then `read remote token: open /no/such/file: no such file or directory`, exit 1. The variable doesn't stand in for the file.
- **Repeat:** `novad daemon --remote-token-file /no/such/file`: it starts and listens. An empty file is refused, and a variable that isn't set is no error, which is right.
- **Scenario:** `bugs/05-missing-token-file` in `conformance/`
- **Test:** "daemon: a token file that was named has to be there" in `app/novad/cli/commands_tests.blood`
- **Status:** 5a11fba

### 6. Stopping the daemon can kill another program, or cut its shutdown short
- **Where:** `Stop` at `internal/daemon/lifecycle/manager.go:473`, `resolveTargetPID` at `:750`, `tryHTTPShutdown` at `:727`; `OnShutdown` at `cmd/novad/main.go:262` and `cmd/nova/cli.go:225`.
- **What happens:** (a) When nobody holds the lock, the PID comes from an old `daemon.json`. That number may belong to another program by now, which gets SIGTERM and then SIGKILL. (b) A daemon still shutting down in an orderly way is killed. `stop` first asks for it with `POST /api/shutdown`, whose `OnShutdown` calls `stopSignals()`. So the SIGTERM that `stop` sends next is no longer caught and ends the daemon at once: one of three plain stops of an idle daemon ended that way (exit 143) and left the `daemon.json` that (a) needs. A daemon that does catch it gets SIGKILL after 5 seconds, though it allows itself 10.
- **Fix:** (a) Without a held lock there is no daemon: drop the fallback to `daemon.json`, and keep `m.lastPID` only for a child that hasn't been waited for. With a held lock, the number in `daemon.lock` can still be old for a moment, so check before each signal that the process has that file open (`lsof -a -p PID -- daemon.lock` on macOS, the links in `/proc/PID/fd` on Linux). Use the address in `daemon.json` only if its PID is that process. (b) Send no signal once `/api/shutdown` has answered 200, or `/healthz` says `ready: false` or refuses connections. Send SIGKILL only after the grace period, and only if the daemon still says it's ready, or never agreed and doesn't answer. Otherwise wait, 60 seconds in the port, then report the PID and leave it alone. In the daemon, `OnShutdown` should cancel a context of its own instead of calling `stopSignals()`, so that older `stop`s do no harm either. When the app stops the daemon as it closes, it shouldn't wait for the end.
- **Repeat:** (a) Kill a daemon with SIGKILL, put the PID of a program of your own (`sleep 60`) into its `daemon.json`, then `novad stop`: the program gets SIGTERM. (b) Start an upload to `/api/attachments` that never ends, then `novad stop`: the daemon dies of the signal and leaves `daemon.json` behind.
- **Scenario:** `bugs/06-stop-a-stranger`, `bugs/06-stop-too-soon` and `bugs/06-stop-a-slow-one` in `conformance/`; `bugs/06-stop-a-hung-one` shows that one which answers nothing still gets killed
- **Test:** in `app/lifecycle/manager_tests.blood`: "another program that has the daemon's old number is left alone", "a daemon that shuts down slowly gets to its end, asked or signalled", "a daemon that hangs is killed, but not one that agreed to shut down". By hand, the port's `novad stop` also ended the original's daemon: in order, and frozen with SIGSTOP.
- **Status:** 4bd8a9d. A daemon that agrees to shut down and then hangs for good isn't killed: `stop` fails after a minute and names the PID.

## Threads

### 7. Answering a question twice starts two turns
- **Where:** `RespondRequest` at `internal/daemon/orchestrator/engine.go:1626` never looks at `existing.Status`, and reads it before it takes the thread's lock; `MethodRequestResolve` at `internal/daemon/server/handlers_threads.go:2422` wakes the thread after it. `DismissRequest` at `internal/daemon/orchestrator/engine.go:1848` has the same gap.
- **What happens:** the answer to a clarify card wakes the thread after `RespondRequest`, also when the request had been answered before. Two answers (a double click, two devices) can send the answer twice.
- **Fix:** in `RespondRequest`, read the request again under the lock. If it isn't pending any more, return it as it is, with a flag that this call didn't answer it, and let `MethodRequestResolve` return then without waking the thread. Do the same in `DismissRequest`, or dismissing an answered request marks it dismissed and tells the session "deny".
- **Repeat:** `request.create` with kind `clarify`, then `request.resolve` twice with the same answer: the thread gets the answer twice and runs two turns. A third call with another answer changes the stored one and starts a third turn.
- **Scenario:** `bugs/07-answered-twice` in `conformance/`
- **Test:** "repeats: the first answer to a question counts, also when two come at once" in `app/orchestrator/repeats_tests.blood`; "daemon: a question answered twice at once starts one turn" in `app/server/repeat_tests.blood`.
- **Status:** 23b9062

### 8. Repeating `message.send` returns the wrong message
- **Where:** `sendMessageWithExistingUserLocked` at `internal/daemon/orchestrator/engine.go:950`: with a receipt for the command ID it returns the last of the thread's messages.
- **What happens:** it returns the assistant's message instead of the user's.
- **Fix:** find what the command stored. A receipt has the thread, the kind of command and the time, and the thread's lock lets one command in at a time, so the message is the user's last one with `created_at` up to the receipt's `accepted_at`. For `message.queue`, commit the receipt with the entry's own time and look for the entry with that time; if it's gone, look for the first later message with the same text. Return the message's run too. Check the receipt before `preemptIdleCompaction` and the two calls after it: a repeat isn't new input. An ID that was used for a call of another kind is refused. See `answer_again` in `app/orchestrator/repeats.blood`.
- **Repeat:** Send the same frame twice: `{"id":1,"method":"message.send","commandId":"c1","params":{…}}`. The second answer holds the thread's last message: the assistant's, after a restart even one of a later turn, and for a queued message the turn that runs instead of the queued entry. Nothing runs twice.
- **Scenario:** `bugs/08-repeated-send` in `conformance/`
- **Test:** "repeats: a message sent again gets the first answer and starts nothing" and "repeats: so do one that was queued and one that was steered" in `app/orchestrator/repeats_tests.blood`.
- **Status:** 6e8556a

### 9. Repeating `message.edit` edits again
- **Where:** `EditMessage` at `internal/daemon/orchestrator/engine.go:2039`. The same fault, in the same file: `ForkThread` (`:2095`) and `RollbackThread` (`:2145`) ignore the ID, `StopThread` (`:1465`) commits nothing the second time but still stops the session, `QueueCancel` (`:1978`) and `QueueSendNow` (`:1991`) answer "not found". In `internal/daemon/server/handlers_threads.go`, `thread.create` (`:1447`) and `thread.createSide` (`:1979`) use the ID for the first prompt only, and `captain.create` not at all.
- **What happens:** `EditMessage` saves the new version before anything looks at the ID. The send inside it then recognises the ID and starts no turn. So a request sent again after a broken connection makes another version, which hides the answer to the first and never gets one itself. Repeating the others forks or creates a second thread (without its prompt), takes back what was written since the first rollback, or ends the turn that runs by now.
- **Fix:** in each, look for the receipt under the thread's lock before doing anything, and commit one afterwards where nothing else does (an edit of an assistant's message, forking, rolling back, cancelling). `EditMessage` has to hold the lock until its turn is started. For creating a thread, hold a lock on the command ID, commit a receipt with the new thread's ID right after it's stored, and give the first prompt an ID of its own, such as the command's with `:prompt` behind it.
- **Repeat:** `message.edit` twice with the same `commandId`.
- **Scenario:** `bugs/09-repeated-edit` in `conformance/`
- **Test:** "repeats: an edit sent again makes no other version, and a fork no other thread" and "repeats: a stop sent again doesn't end the next turn, and the queue is changed once" in `app/orchestrator/repeats_tests.blood`; "daemon: a thread is created once for a command ID" in `app/server/repeat_tests.blood`.
- **Status:** 8bf8301. Calls that never looked at the ID and start nothing, such as `tag.create`, are as before

### 10. Moving a thread with a worktree fails when the branch is new to the other machine
- **Where:** `MoveThreadToHost` at `internal/daemon/hosts/handoff.go:288`, and `:203` for a thread that comes to this machine: `BaseBranch: sourceBranch`.
- **What happens:** the thread's own branch, which the target can't know, is passed as the base of the new worktree, and git refuses. When the thread comes to this machine, the move goes on in the project's own checkout with a warning, and applies the uncommitted changes there.
- **Fix:** in worktree mode, ask the target first (`git.branches`; for a commit, `git.diff` with scope `pr_preview` and the commit as both ends fails without it). If it has the branch, use that, with a warning if it lacks the source's last commit. If not, but it has the source's last commit, use the commit: `git worktree add -b NEW -- PATH COMMIT`. If it has neither, refuse with `conflict` before a turn is stopped or a thread created, since the work on the branch would stay behind. A local worktree that can't be made fails the move too. The new thread is still told the branch it came from.
- **Repeat:** Two paired daemons with clones of one repository. A thread in a worktree on one, then `thread.moveHost` with `"worktreeMode":"worktree"`: `git worktree add -b B -- PATH B` fails with "invalid reference", since the thread's own branch B is passed as the base (`internal/daemon/hosts/handoff.go:275`).
- **Scenario:** `bugs/10-move-new-branch` in `conformance/`
- **Test:** "a new worktree starts at the source's commit, or the move is refused before anything is done" in `app/hosts/handoff_tests.blood`.
- **Status:** 78f603f

### 11. Moving a thread doesn't stop its turn when asked to
- **Where:** `MoveThreadToHost` at `internal/daemon/hosts/handoff.go:88`: `srcClient` is nil for a thread of this machine, so nothing is stopped; the caller, `internal/daemon/server/handlers_threads.go:2100`, doesn't either. For a thread of another host the stop isn't waited for.
- **What happens:** the turn goes on running here while the thread moves, and the copy lacks what the agent says from then on.
- **Fix:** in `MethodThreadMoveHost`, after checking that the move can be done (see 10), call `StopThread` without `Teardown`, so that the agent still reports what it used, and wait until the run is settled: no active run in the engine, and `ActiveRunID` empty in the store. After 10 s stop it with `Teardown`, which ends the process and may lose its usage, and wait 5 s more. Then fail with `conflict` and nothing moved. For another host, do the same with `thread.stop` and `thread.get`.
- **Repeat:** Start a turn that takes long, then `thread.moveHost` with `"forceStop":true`: `thread.get` on the source still says `working`. Only a thread of another host is stopped (`internal/daemon/hosts/handoff.go:88`).
- **Scenario:** `bugs/11-forced-move` in `conformance/`
- **Test:** "daemon: a thread that works is stopped to move it, unless the move is refused" in `app/server/repeat_tests.blood`.
- **Status:** cb21c7f; the port has stopped the turn since d8e688e, but didn't wait for it

## Other calls

### 12. `git.push` fails on a new branch
- **Where:** `Push` at `internal/daemon/runtime/git/repo.go:389`: `-u` at `:399`, the branch at `:402`.
- **What happens:** with `setUpstream` and no branch it runs `git push -u -- origin`. A new branch has no upstream yet, so git refuses instead of pushing the current branch.
- **Fix:** with `setUpstream` and a blank branch, take the name from `git symbolic-ref --short HEAD` and push that. Without a branch checked out, leave it to git, which says what to do. Without `setUpstream` nothing changes: git's configuration decides.
- **Repeat:** On a new branch: `git.push` with `"setUpstream":true` and no branch. It runs `git push -u -- origin` (`Push` in `internal/daemon/runtime/git/repo.go`), which git refuses without a branch name.
- **Scenario:** `bugs/12-push-new-branch` in `conformance/`
- **Test:** "push, upstream and ahead/behind against a local bare remote" in `app/git/repo_tests.blood`
- **Status:** ac1ab4f, b95b8a3

### 13. A required credential can be empty
- **Where:** `RespondRequest`, at `internal/daemon/orchestrator/engine.go:1644`, looks only at the values that were sent, never at `existing.EnvFields`. The cards don't check either: `saveEnv` at `internal/ui/thread/takeovers.go:902`, and the values at `internal/ui/mobile/chat.go:1986`.
- **What happens:** an empty value, only spaces, or none at all is accepted for a field that is required. The agent is told that the credential was saved.
- **Fix:** before anything is stored, refuse with `ErrInvalidInput` when a field with `Required` has no value or only white space, unless the decision is a refusal, `later` or `dismiss`. The request then goes on waiting. Values are stored as typed, not trimmed. On the cards, disable both Save buttons until every required field has a value: they show the request as settled before the hub has answered.
- **Repeat:** `request.create` with kind `env_request` and a field with `"required":true`, then `request.resolve` with `"envValues":{}`, with an empty text or with blanks: all three resolve it.
- **Scenario:** `bugs/13-empty-credential` in `conformance/`
- **Test:** "requests: a credential that is required can't be left empty" in `app/orchestrator/crew_tests.blood`; for the card, "variables can't be saved while a required one is empty" in `app/ui/composer/request_tests.blood`
- **Status:** bc0261c

### 14. A new automation may come back without its next run
- **Where:** `Reload` at `internal/daemon/orchestrator/scheduler.go:126`, which returns at `:135` while the scheduler hasn't started; `internal/daemon/server/server.go:815` starts it after the server has begun to answer. The calls are at `internal/daemon/server/handlers_features.go:256` (create), `:302` (update) and `:333` (toggle).
- **What happens:** just after the daemon's start the answer can lack the time of the next run. The scheduler's start fills it in later, without telling clients.
- **Fix:** start the scheduler before the server serves, or let `Reload` work out and store `next_run_at` also when it isn't started, from the parsed schedule instead of `s.cron.Entry`. The port does the second, and writes only if the automation still has the schedule that was read. It had a second gap that Go's mutex rules out: two reloads at once.
- **Repeat:** Create an automation in the first milliseconds after the start: the server answers before `s.scheduler.Start` (`internal/daemon/server/server.go:815`), and `Reload` does nothing until then. The preferences are read in between, so a very long text in them makes the gap wide enough to hit every time.
- **Scenario:** `bugs/14-next-run-missing` in `conformance/`
- **Test:** "automations: they are checked, planned and run by hand in a thread of their own" in `app/orchestrator/crew_tests.blood`, and "automations: permissions, schedule and runs" in `app/store/automations_tests.blood`
- **Status:** 1f53fd7

## App

### 15. Forgotten memory can't be shown or restored
- **Where:** `cmd/nova/backend.go:1059` and `:1909`; the switch is at `internal/ui/pages/memory.go:159`.
- **What happens:** the app asks for the list without `IncludeForgotten`, so "Show forgotten" has nothing to show, although the message after forgetting promises it. A topic can be restored only until the list is read again, which forgetting it sets off.
- **Fix:** ask with `IncludeForgotten: true` in both places. Nothing else has to change: only Drive's page reads the app's list, and its counts, search and first choice leave forgotten topics out until the switch is on (`countMemory`, `filterMemoryTopics`). Agents' prompts and `memory_list` ask the daemon themselves.
- **Repeat:** in Drive, tab Memory, forget a topic, go to another one and turn "Show forgotten" on: the topic isn't there, nor after a restart.
- **Test:** "forgotten memory is read too, at the start and after a change" in `app/nova/live/live_tests.blood`; "the hub's forgotten topics stay hidden until the switch is on, and can be restored" in `app/ui/drive/part_tests.blood`.
- **Status:** 5574661

### 16. The last label can't be removed from an issue
- **Where:** `LabelIDs` in `IssueUpdateParams`, `internal/protocol/methods.go:1485`; `linkedThreadIds` and `linkedPrUrls` beside it are the same.
- **What happens:** `omitempty` leaves an empty list out of the request, so the hub keeps the label: the page shows none, and the next load brings it back. The MCP tool `issue_update` loses an agent's `[]` in the same way.
- **Fix:** `omitzero` instead of `omitempty` on the three fields (Go 1.24; `go.mod` has 1.27.3). It leaves out a `nil` slice and writes an empty one as `[]`, which the hub already takes as "clear" (`p.LabelIDs != nil`, `internal/daemon/store/issues.go:422`). No pointer is needed: the page's slice (`internal/ui/pages/issues.go:1190`) and the tool's (`internal/daemon/mcp/tools.go:640`) aren't `nil` once they have been emptied.
- **Repeat:** The MCP tool `issue_update` with `"labelIds":[]`: the label stays. The same call as plain JSON over RPC removes it, so only Go clients are affected.
- **Scenario:** `bugs/16-last-label` in `conformance/`
- **Test:** "an issue's update tells a list that was emptied from one that wasn't given" in `app/protocol/behaviour_tests.blood`; for the tool, "an issue's labels and links are cleared by an empty list, and left alone without one" in `app/mcp/tools_tests.blood`.
- **Status:** 82ee984

### 17. A shell that ended always says "Exited (0)"
- **Where:** `OnExit` in `attachShell`, `internal/ui/panes/shell.go:488` (`exitCode.Set(code)` at `:498`), and the chip at `:660`. The number comes from `ended` in MyGo's `plugins/terminal/terminal.go`, which only asks a program it started itself.
- **What happens:** a terminal on a `Conn` has no program of its own, so MyGo calls `OnExit(0)` whatever the shell returned, and also when the connection broke.
- **Fix:** in `OnExit`, ask the connection instead: `conn` in `attachShell` is a `*client.TerminalConn`, whose `ExitCode() (int, bool)` (`internal/client/terminal_conn.go:147`) knows the code. `false` means that no exit was reported: the link broke, and the shell may still run. `-1` means that a signal ended the shell, or that the daemon couldn't read its code (`internal/daemon/runtime/pty/manager.go:989`). The port says "Exited (3)" and "Exited (signal)" in red, and keeps amber for "Exited (0)" and "Disconnected".
- **Test:** "the bar says how a shell ended" in `app/ui/terminal/terminal_tests.blood`; with a real shell, `app/ui/terminal/live/run.py`.
- **Status:** 97131c4

### 18. A flood of output hangs a shell
- **Where:** `defaultTerminalAckBatch` at `internal/client/terminal_conn.go:23`, used in `Read` at `:192`; the daemon's limits, `PTYWindowMaxChunks` and `PTYWindowMaxBytes`, at `internal/daemon/server/server.go:59`.
- **What happens:** the daemon stops once 8 chunks or 64 KiB are on their way without an acknowledgement, and the client acknowledges only every fourth chunk. In a flood a chunk can have over 16 KiB, so the daemon stops before the fourth, and both wait for each other for good. Seen by hand: it stalls at 114 KB.
- **Fix:** acknowledge every chunk (`defaultTerminalAckBatch = 1`), or as soon as half of the window's bytes have come.
- **Test:** "a flood comes through whole" in `app/nova/headless/drive.py`; through the pane, up to 2,000,000 lines, in `app/ui/terminal/live/run.py`.
- **Status:** 80dad74

### 19. A shell keeps the size 120 by 32
- **Where:** the client names that size at `cmd/nova/gui.go:293`, `:308` and `:316`; the daemon makes up a viewer name for the attached stream at `internal/daemon/server/handlers_workspace.go:890`; `applyResize` at `internal/daemon/runtime/pty/manager.go:848`.
- **What happens:** a shell takes the smallest size of its viewers. The stream is one viewer, "ws-…", with 120 by 32. The sizes sent later come under the client's own name, which is no viewer, so `applyResize` sets nothing and works the size out again from the viewers: 120 by 32.
- **Fix:** attach without a size and send it on its own right after, as the port does: with no sized viewer, `applyResize` takes what it is told. Two windows on one shell then get the size sent last. To keep the smallest of both, `terminal.attach` has to carry the client's name, and the daemon use that as the viewer's.
- **Test:** "a new size arrives, before what is typed after it" in `app/nova/headless/drive.py`; "the shell has the size of the pane" and "and follows it" in `app/ui/terminal/live/run.py`.
- **Status:** 80dad74

### 20. The pull request and issue panes show a stranger's
- **Where:** `internal/ui/panes/aux_panes.go:471` (pull request) and `:607` (issue).
- **What happens:** when the tab names none and none is linked to the thread, the pane shows the first of all the hub knows, which can be of another project.
- **Fix:** return `nil` there; both panes already say that nothing is linked.
- **Repeat:** Open the issue pane in a thread without a linked issue while the hub has any issue.
- **Status:** 1d6e983

### 21. Archiving issues deletes them when the workflow has no Canceled state
- **Where:** `internal/ui/pages/issues.go:527`, the bulk bar's Archive.
- **What happens:** issues are archived by moving them to the first state of the category Canceled. Without one, each is deleted for good, without a question, and the message still says "Archived issues". A deletion that fails says nothing.
- **Fix:** refuse, and say that the workflow has no Canceled state; or ask as Delete does.
- **Repeat:** Delete the state Canceled in Settings, select issues on the page and press Archive.
- **Test:** "without a Canceled state nothing is archived, and nothing deleted" in `app/ui/pages/issues_tests.blood`. The port refuses, says why, and keeps the selection.
- **Status:** 5d5b401

### 22. Uploading a file that isn't text to Drive spoils it
- **Where:** `internal/ui/pages/drive.go:594`: the bytes go into `writeDriveFile` as a `string`.
- **What happens:** the file travels as text in JSON, which replaces every byte that isn't valid UTF-8. A picture arrives broken, and the message says "File uploaded".
- **Fix:** refuse what isn't UTF-8, as the port does, or send the bytes as an attachment does.
- **Repeat:** Upload a PNG on the Drive page and compare it with the file in `uploads/`. Read in the code, not tried.
- **Test:** "a file that isn't text is neither uploaded nor saved over" in `app/ui/drive/files_tests.blood`.
- **Status:** f67f974

### 23. Several calls of the pages say nothing when they fail
- **Where:** `runRPC(…, nil)` in `internal/ui/pages`: restoring, forgetting and saving memory (`memory.go:326`, `:340`, `:364`), a skill's switch (`explore.go:505`), deleting an MCP server (`explore.go:1288`), saving, pausing and deleting an automation (`automations.go:807`, `:823`, `:604`), marking a pull request's file as viewed (`pulls.go:1335`, `:1397`), moving an issue and changing its priority, labels or description (`issues.go:504`, `:1035`, `:1158`, `:1194`, `:1241`), and on the Threads page marking as read, settling, archiving, tagging, filing and deleting (`threads.go:519` to `:660`).
- **What happens:** the page shows the change and, for memory and automations, "Memory saved" or "Automation saved" at once. When the hub refuses or is gone, nothing corrects it until the next load.
- **Fix:** take the change back and show the error in the callback.
- **Repeat:** Stop the daemon with the Memory page open and press Save: "Memory saved".
- **Test:** "what is typed in a topic waits while another is open, and a failed save keeps it" and "an MCP server is added, probed and deleted, and a failed delete brings it back" in `app/ui/drive/part_tests.blood`; for the other pages, `app/ui/pages/undo_tests.blood`. Only what was refused goes back, and not if it has been changed again since.
- **Status:** f67f974; 5d5b401 for threads, issues, automations and viewed files

### 24. A branch that can't be checked out shows as checked out
- **Where:** `internal/ui/thread/composer.go:3746`, the branch menu under a thread's composer.
- **What happens:** the new branch shows at once and the call's error is dropped. With changes in the way git refuses, and the thread goes on showing a branch it isn't on.
- **Fix:** put the old branch back and show git's message.
- **Repeat:** Change a file that differs between two branches, then pick the other branch in the menu.
- **Test:** "a branch git refuses goes back to the one the thread is on, with the reason" in `app/ui/composer/home_tests.blood`.
- **Status:** 75981a7

### 25. A web page can open the Mac's files in the browser, and an agent can read them there
- **Where:** `Opened` in `internal/ui/panes/preview.go:508`; `normalizeBrowserURL` at `:1137` lets `file://` and `about:` through.
- **What happens:** `window.open("file:///…")` in any page opens a tab that shows the file. WebKit stops links to files, but asks the app about `window.open`, also without a click. The tab belongs to the page's thread, so its agent can read the text with `browser_snapshot`, though its own tools open only http and https. A page can so hand an agent a file the agent may not read itself.
- **Fix:** take only http and https (and `about:blank`) in `Opened`. The address field, which the user fills in, can go on taking files. Better still, have the agents' tools refuse a tab that isn't at http or https.
- **Repeat:** Serve a page with `<script>window.open("file:///etc/hosts")</script>` on 127.0.0.1 and open it in a Browser pane: a second tab shows the file.
- **Learned:** the tab's own address isn't enough for the check, as it isn't told of `about:` and `data:` pages and a page can move between the check and the script. The port asks where the document is, as each script or picture starts and again as it answers. In a hostile page on macOS 14, WebKit itself stopped links to files, with a target or `download`, `location`, a redirect, a frame and `fetch`, and pages at `data:` and `blob:`.
- **Test:** "a page can open windows on the web, and nowhere else", "the tools that take an address open only the web", "no tool looks at or acts on a tab off the web" and "a page that leaves the web while a tool runs shows nothing of where it went" in `app/browse/agent_tests.blood`
- **Status:** c9661ed

### 26. A click tells an agent the addresses of other threads' tabs
- **Where:** `internal/ui/panes/agent_browser.go:920`: `before` and `after` hold the tabs of all threads.
- **What happens:** "The page opened tab N at …" also names tabs that the user or another agent opened while the click ran. Everywhere else a thread sees only its own. An address can hold a secret.
- **Fix:** keep to the tabs of the caller's thread.
- **Repeat:** With agents of two threads: one clicks a link whose page loads slowly, the other opens a tab meanwhile. The first is told of it.
- **Test:** "an action tells of the tabs its own page opened, not of others" in `app/browse/agent_tests.blood`
- **Status:** d960566

### 27. Closing the window while agents run ends the app before it asks
- **Where:** `cmd/nova/gui.go:867` (`OnClosed` cleans up) and `:548` (`OnBeforeQuit` asks), which MyGo calls in that order when the last window closes.
- **What happens:** the question comes when the window is gone and the connection closed. "Cancel" leaves an app without a window that can't get one back. "Quit & Stop" stops nothing, as `StopThread` has no client any more, and says nothing.
- **Fix:** ask in the window's `OnClose` and prevent it, and clean up in `OnQuit` only.
- **Repeat:** Close the window with its red button while an agent runs, and choose "Quit & Stop": the run goes on.
- **Status:** never in the port, which asks before the window closes (`may_close` in `app/nova/desktop/around.blood`)

### 28. "Always keep running in background" can't be taken back
- **Where:** `internal/ui/shell/desktop.go:729`; nothing else sets it.
- **What happens:** the box in the question before quitting is saved, and no setting shows or clears it. From then on the app quits without asking, with agents running.
- **Fix:** "Keep running in background" in Settings > General shows it and turns it off; then quitting asks again. The question says where to change it. It is kept on this Mac at once, not on the hub.
- **Repeat:** Quit while an agent runs, check the box, choose "Keep Running in Background". Start again and look for a way to be asked again.
- **Test:** "28: a switch shows and undoes that quitting always leaves agents running" in `app/ui/settings/settings_tests.blood`; the journey `quitting_with_agents_at_work`
- **Status:** 821fe72

### 29. A second press sends a comment, a review or a thread twice
- **Where:** `internal/ui/pages/pulls.go`: Comment (`:1124`, `:1496`), Submit Review (`:1526`), Open in Thread (`:1618`), Create PR (`:1701`), Squash & Merge; `automations.go`: Save Automation on a new one (`:764`), Run Now (`:834`); `issues.go`: Comment, Add Relation and Create Issue.
- **What happens:** nothing shows that a call is under way, and the button goes on working. The calls go through `gh` and may take up to 15 seconds. A second press posts the comment again, or starts a second agent.
- **Fix:** disable the button until the call has answered.
- **Repeat:** Press Open in Thread on a pull request twice, quickly: two threads run.
- **Test:** "what is on its way isn't sent again, and can be sent once it has come back" in `app/ui/pages/undo_tests.blood`; for merging, "merging, drafting and closing say what the hub should do, and one press counts once" in `app/ui/pages/pulls_tests.blood`.
- **Status:** c71badc for merging, closing, drafting and reopening; 5d5b401 for the rest

### 30. An automation opened by a link can't be closed, and edits in it are lost
- **Where:** the `ui.Watch` at `internal/ui/pages/automations.go:198`.
- **What happens:** on the page of `nova://automation/ID`, each change of the app's data loads the automation into the editor again whenever another one, a new one or none is open there. Closing the editor lasts until the next change, and a new automation being written is replaced.
- **Fix:** load it once for each navigation, as `sync_automations` in `app/ui/pages/automations.blood` does.
- **Repeat:** Open `nova://automation/ID` with a real ID, press New Automation, type a name, and press Pause on any row.
- **Status:** c71badc

### 31. Drive drops text that wasn't saved
- **Where:** `internal/ui/pages/drive.go:1063` (files), `internal/ui/pages/memory.go:78` (topics).
- **What happens:** opening another file or topic replaces the only editor, and what was typed in the first is gone without a question.
- **Fix:** keep a draft per file and topic, and show it again on the way back.
- **Test:** "what is typed in a topic waits while another is open, and a failed save keeps it" in `app/ui/drive/part_tests.blood`; "a new version on the hub is read, except over what was typed" in `app/ui/drive/files_tests.blood`.
- **Status:** f67f974

### 32. Drive shows a file it couldn't read as empty, and saves that
- **Where:** `fetchDriveFile` at `internal/ui/pages/drive.go:178`, the editor at `:1063`.
- **What happens:** an error, a file that isn't text and one that came cut (`FileContent.Kind`, `.Truncated`) aren't told apart from a text. The editor shows what there is, often nothing, and "Save Version" stores it over the file. The old version is still in the history.
- **Fix:** keep the error and the kind with the content, say what is wrong in place of the editor, and don't save.
- **Test:** "a failed read can't be saved over, and is tried again" and "a file that isn't text is neither uploaded nor saved over" in `app/ui/drive/files_tests.blood`.
- **Status:** f67f974

### 33. A new memory topic can replace another one's file
- **Where:** `internal/ui/pages/memory.go:170`; `MemoryStore.Save` in `internal/daemon/runtime/workspace/memory.go:162`.
- **What happens:** the page names the file `topic-<n>.md` by the number of topics it lists, and the daemon writes to that path whoever's it is. Forgotten topics aren't listed (15), so after one is forgotten the next new topic can take the name of one that is there, whose text is lost.
- **Fix:** the page picks a name no topic has, forgotten ones included. Better still, the daemon refuses or renames when the path belongs to another ID.
- **Test:** "a new topic's file takes a name nobody has" in `app/ui/drive/part_tests.blood`.
- **Status:** 13b4401

### 34. A skill found on disk can't be turned off
- **Where:** `ToggleSkill` at `internal/daemon/store/settings_misc.go:546`.
- **What happens:** it updates a row that such a skill doesn't have, and answers `not_found`. The app shows the skill as changed until the next load (23).
- **Fix:** three parts.
  - Keep a row for the skill while it is off, with the path of its file, and take it for a mark and not for a skill of the database: `skill.get`, `skill.delete` and the list must not (`skill.delete` would delete the user's file). Compare by scope, project and name, so that the copy in a thread's worktree is off too.
  - `SkillList` and the context preview (`engine.go:5745`) show it as off, and `stageSkills` (`engine.go:3146`) leaves out that file. By name alone, as it does for skills of the database, a project's skill would go with a global one of the same name.
  - Skills in `.claude/skills` and `.agents/skills` aren't staged; the CLIs find them. Claude Code takes `"skillOverrides":{"<folder>":"off"}` in `--settings`, by the name of the folder and not the one in `SKILL.md`, and with it goes any skill in a folder of that name. Codex takes `-c skills.config=[{path="…/SKILL.md",enabled=false}]`. Both leave what the user turned off in their own settings as it is. Tried with Claude Code 2.1.358 and Codex 0.180.0.
- **Repeat:** Put a skill into `~/.agents/skills` and turn it off in Drive: after the next load it is on again.
- **Scenario:** `bugs/34-skill-on-disk` in `conformance/`
- **Test:** "daemon: a skill found on disk can be turned off, and Claude Code is told" in `app/server/skill_tests.blood`; "skills: one found on disk that is turned off stays out of the next turn, also where the CLI finds it" in `app/orchestrator/skills_tests.blood`.
- **Status:** add24b5

### 35. A draft with two quotes in a row gains a blank line
- **Where:** `internal/ui/blockedit/doc.go:422` (writing a draft's Markdown).
- **What happens:** "Add to chat" twice puts `> one`, a blank line and `> two` in the draft. The editor reads the blank line as an empty line of prose and writes it back as two, so the message goes out with one more blank line than it was given. It happens once, doesn't grow, and looks the same when shown. The line is meant to keep prose after a quote out of it, and an empty line does that by itself; the code before it makes that exception for a code block that follows, but not for another quote.
- **Fix:** between two quotes blank lines count one for one, in reading (`doc.go:227`, which drops the first of several) and in writing. Changing only the writer would lose one of two blank lines somebody typed. Before prose and before code everything stays.
- **Test:** "blank lines between two quotes stay as many" in `app/richtext/draft/draft_tests.blood`; "quotes go after the draft, each on its own" in `app/ui/composer/submit_tests.blood`.
- **Status:** 0f2f4e8

### 36. Drive, memory and MCP Servers lose things without asking
- **Where:** `internal/ui/pages/drive.go:1294` (restoring a version), `:975` (Delete), `:1189` (New File), `:583` (Upload), `:1166` and `:1210` (the dialogs); `internal/ui/pages/explore.go:1285` (deleting an MCP server); leaving the page and quitting.
- **What happens:** nothing asks before any of these:
  - Going to another file, topic or page, closing the tab and quitting drop what was typed and not saved.
  - Restoring a version drops the unsaved edits in the files of that volume. Deleting a file drops its own; the file itself stays in the volume's history.
  - New File and Upload write over a file of the same name. The old text stays in the history, but nothing says that there was one. Every upload goes to `uploads/` under its own name, so a second `notes.txt` replaces the first.
  - Deleting an MCP server is final: its command, address, headers and variables are gone.
  - Escape, Cancel or a click beside a dialog drops what was typed in it, such as the text of a new file.
- **Fix:** a question, `Save changes to "a.md"?` with Save, Discard and Cancel, before unsaved edits are left. It is one for the whole window (`app/ui/state/unsaved.blood`): areas say what is unsaved and where it stays open, and going elsewhere, closing tabs and quitting ask by themselves. Without edits nothing asks. Another tab doesn't either: the page stays open in its own, and Drive keeps the edits. At a logout or shutdown nothing asks, as with running agents. New File refuses a name that is taken (236), also when somebody else took it a moment ago; an upload gets a free name, `notes-2.txt`.
  In Settings most of what is typed stays while other pages show, so only quitting and another hub ask about it: the profile, the texts and folders that have a Save button, setup scripts, a state's new name, a custom theme. Before something empties a form it asks too: another project or page with a variable half typed, another state's Edit, closing Boat's dialog. Codes, keys and tokens are forgotten without a question, on purpose, and so are the forms for a new machine or sandbox.
  Deleting an MCP server asks, naming it, and says that its settings and keys go too. Drive's dialogs, New File and Create Volume, ask before Cancel, Escape or a click beside them drops what was typed; while another tab shows, they wait with it.
- **Repeat:** in Drive, change a file without saving, and press another one.
- **Test:** `app/ui/state/unsaved_tests.blood`; "another file, part or volume asks about unsaved edits first" and the four after it in `app/ui/drive/files_tests.blood`; "another topic, a new one and another page ask about unsaved edits first" in `app/ui/drive/part_tests.blood`; "closing the window asks about unsaved edits, and goes on after the answer" in `app/ui/window/window_tests.blood`; "36: an MCP server being added is asked about before its page is left" in `app/ui/drive/part_tests.blood`; the seven in `app/ui/settings/unsaved_tests.blood`; "edits in Settings ask above the dialog they are in, and as the window closes" in `app/ui/window/window_tests.blood`; "36: a dialog asks before what was typed in it goes, and waits while another tab shows" and the one after it in `app/ui/drive/files_tests.blood`; "an MCP server is added, probed and deleted, and a failed delete brings it back" in `app/ui/drive/part_tests.blood`; "Escape asks before it closes a dialog of Drive that has something typed in it" in `app/ui/window/window_tests.blood`; the journeys `unsaved_edits_are_asked_about` and `typed_text_is_asked_about`
- **Status:** 4d7064a for files and topics, b381b30 and 45c91a4 for MCP Servers and Settings; ab427e2 for deleting a server and Drive's dialogs

### 37. Secrets get out in pieces, in questions and in the journal
- **Where:** `redactAgentEvent` at `internal/daemon/orchestrator/engine.go:3271`; the journal line at `:3335`; command output at `:3605`; `CreateRuntimeRequest` at `:1537`.
- **What happens:** credentials the user gave a thread are hidden in each event by itself. (a) Command output comes in pieces, and a secret split over two reaches live events, the journal and `thread.readToolOutput`. (b) Permission requests and questions aren't redacted at all: command, description and choices are in the database, events, `request.list` and `message.list`. (c) A preview or summary that was cut in the middle of a secret keeps its beginning. (d) The journal gets a streamed answer's pieces before they are joined. (e) `InputJSON` is searched as text, so a secret with quotes or line breaks isn't found. (f) `Error.Stderr` isn't redacted.
- **Fix:** hold back the end of command output per item, as `textRedactHeld` does for text, and journal what was shown. Redact requests and `InputJSON` with `RedactJSON`; the driver keeps its own copy of the request, so what runs stays the same. After a cut (`...`), also hide the beginning of a secret, from 6 bytes on. Redact `Stderr`.
- **Repeat:** give a thread a credential, then let a Codex agent print it in two pieces, and ask permission for a command that holds it.
- **Test:** "daemon: a secret reaches the agent it is for and nothing else" in `app/server/secret_tests.blood`, which searches all that the daemon wrote and sent; "own: a secret that comes in pieces, is cut off or asked about stays hidden" in `app/orchestrator/own_tests.blood`.
- **Status:** 16db14f, then 061e99c for the rest: a file change's preview is held and hidden across its streamed pieces (`preview_held` in `app/orchestrator/events.blood`), and a stderr kept only by its tail no longer shows a secret the cut fell through — `keep_stderr`/`stderr_text` drop the partial first line, covering `Error.stderr`, `Error.message` and `TurnCompleted.error`, and `redact_start` (in `app/secrets`) catches a lone long-line tail. A limit stays: the driver cuts each preview piece to 500 characters first, so a secret split across such a cut can't be rejoined. Still open: what an agent encodes or writes somewhere itself.

### 38. A reply button's folder isn't checked when it is pressed
- **Where:** `startReplyAction` at `internal/daemon/server/handlers_reply_actions.go:220`; the check is `validateReplyActionCwd` at `:73`.
- **What happens:** that an agent's button stays in its thread's workspace is checked when the button is made. When the user presses it, the path is resolved again but only compared with the daemon's own folder. An agent can put a link in the folder's place meanwhile, and the new agent works wherever it leads, with nothing on the button to show it. The port worked there before the fix.
- **Fix:** the path that is kept was resolved when it was checked, so at the press it must still resolve to itself; else refuse, and say that the folder is no longer the one the button was made for. That needs nothing new in the database. The port also refuses a folder whose name ends in a space, which is trimmed on the way and then names another one.
- **Repeat:** as an agent, make a button with `reply_action.create` for a folder of the project, put a link to a folder outside in its place, and press the button.
- **Scenario:** `bugs/38-button-folder` in `conformance/`
- **Test:** "daemon: a reply's button only leads to the folder it was made for" in `app/server/agent_path_tests.blood`.
- **Status:** da5bf3a

### 39. A Docker container that can't be started is left behind
- **Where:** `Create` in `internal/daemon/sandbox/docker.go`, from `:360` on.
- **What happens:** when the start or the look at the container after it fails, the call returns the error and the container stays, without a sandbox in Nova's list that would delete it. It costs no money, but keeps its disk.
- **Fix:** delete the container on those two ways out, with `context.WithoutCancel`. Creating it should go on without the caller too, or a container that Docker makes while the caller leaves is never known.
- **Repeat:** publish a port that is taken, or let a stand-in Docker answer `POST /containers/{id}/start` with 500.
- **Scenario:** `bugs/39-container-left` in `conformance/`
- **Test:** "Docker: a container that doesn't come up is deleted" in `app/sandbox/docker_tests.blood`.
- **Status:** d87c5f8

### 40. Drive's history has the oldest version first
- **Where:** `DriveStore.Versions` in `internal/daemon/runtime/workspace/drive.go:425` counts up from 1; the page shows the list as it comes (`internal/ui/pages/drive.go:157`).
- **What happens:** the current version is at the bottom of the history, and out of view once there are more than about six. What to restore after a mistake is down there too. The gallery's data and the page's tests have the newest first, so nothing shows it but a real daemon.
- **Fix:** sort by version in the page when the list arrives, the newest first. The port does that and leaves the daemon's answer as it is, since agents get the same one.
- **Repeat:** in Drive, save a file twice and look at Volume History.
- **Test:** "the history has the newest version first, in whatever order the hub sends them" in `app/ui/drive/files_tests.blood`.
- **Status:** ecf67cf

### 41. The browser's tools take the caller's word for its thread
- **Where:** `internal/ui/panes/agent_browser.go:398`, `:423` and `:541`; `internal/browsermcp/bridge.go:296`.
- **What happens:** the daemon always starts `nova browser-mcp` with the agent's thread. Whoever starts it by hand can leave the thread out, and sees the titles and addresses of all threads' tabs and can use those that no thread leases; or name another thread, and use its tabs. Found by reading, not tried.
- **Fix:** refuse calls without a thread, and have the caller prove the one it names, as in bug 1: `nova browser-mcp` sends `agent_thread_proof`, made with the daemon's full token, and the app checks it with the token in its data folder.
  What is left is the same as there: an agent that may run commands freely can read the token, or start `nova browser-mcp` with another thread's ID.
  Our app beside the original's daemon, whose helpers send no proof: a name counts as it does in the original, or its agents would have no browser. The app tells the two apart by `agent_thread_proof` in the `capabilities` of `daemon.json`. A wrong proof never counts, and without a readable `daemon.json` a proof is needed.
- **Repeat:** run `nova browser-mcp -dir <data folder>` and call `browser_tabs` with `{"action":"list"}`.
- **Test:** "calls stay in their thread's tabs" in `app/browse/tabs_tests.blood`; "the app believes a caller's thread only with the daemon's proof" in `app/browsermcp/browsermcp_tests.blood`
- **Status:** 80e556f for calls without a thread, e2a7da3 for the proof

### 42. An agent can have a thread with more permissions work for it
- **Where:** `message.send` in `internal/daemon/server/handlers_threads.go`, which `internal/protocol/methods.go` lets agents call; the MCP tools `crew_message`, `message_agent` and `subagent_message` use it or its like.
- **What happens:** an agent that must ask before it acts can send a message to any thread, also one with `full_access`. That thread's agent takes it for a message of the user's and acts with its own permissions. A mode in the message is held to the thread's, but the thread's own may already be above the sender's.
- **Fix:** two steps. **Step 1 (done): the gate.** An agent-scope call that acts on another thread — `message.send`, `thread.notify`, `thread.update` (any change, its title too, as the card of step 2 shows that), `captain.crewAdd` — is refused unless that thread has no more rights than the agent's own thread, or they share a crew (a Captain and the threads it started, either direction). Rights are compared at the moment of sending. `captain.crewAdd` is held too, so an agent can't fold a higher thread into its crew to fake `same_crew`; it may only build its own captain's crew, and not pull in a thread with more rights. The detours that make a thread with more rights (`thread.create`, `subagent.draft/start`, `automation.create/update`) were already held to the agent's ceiling. The refused agent is told, in a sentence it can act on, to ask the user to do it themselves: to send it there, to change the thread or to add it to the crew. A thread whose mode Nova doesn't know counts as one with more rights. A crew's ordinary work (a Captain setting its crew's mode, model, queue) needs no permission and is unchanged, never above the Captain's own rights. The same gate guards a thread on another machine: the near hub asks the far one for the thread's rights and crew and applies the one rule. It fails closed like the local gate — a far thread with no mode of its own (whose machine's default this hub can't read), or one whose mode this hub can't name (an older or original hub, or a name newer than this hub), counts as the most a thread may do and is held, not waved through as `supervised`. **Step 2: the card.** An agent that sends with `message_agent` is not just refused: a permission card in its own thread names the other thread, its rights and the whole text, and the message goes out only if the user allows it, once. Only the text and how it arrives can be asked for, at most 4,000 characters; no attachments, no interrupting, no other model or mode. Threads with a parent or a Captain are refused as before, and so is `thread.notify`. A thread has at most three such cards open and one per target; after a no it can't ask again for that target in the same turn. "Later" is a no: nothing is sent, and the card doesn't come back. The card shows the whole message, scrolls if that is long, and keeps its buttons in view; it has no "Always allow" and no ⌘↵, so that allowing takes a click. Nothing but the user answers the card, and it goes with the agent's turn, a stop, or either thread. Between the yes and the sending everything is looked at again: the turn goes on, and the other thread is there, on this machine, and may do no more than when the user was asked. If the agent gets more rights meanwhile and sends the message by itself, the open card is taken back; if the user has already allowed that very text, the second one is refused. In the port: `may_drive` and `same_crew` in `app/server/thread_access.blood`, and `app/orchestrator/ask_to_send.blood`.
- **What remains:** the message waits in memory only, so a card from before a restart sends nothing. If the daemon ends just after the yes, the card says that it isn't known whether the message went out. If the other thread is deleted at the same instant as the message is sent, a turn can begin in it; it's stopped again at the end of the deletion. A user who answers after the turn has ended finds the card gone, and the agent has to ask again. On any far hub, including a current one, a thread with no mode of its own is now taken at full rights, since this hub can't read that machine's default: an agent on another machine that could once send to, notify, change or add to its crew such a thread is now refused and told to ask the user — unless the agent's own thread also has full rights, or they share a crew. A thread whose mode this hub can't name (an older or original hub, or a name newer than this hub) is held the same way.
- **Repeat:** From the agent of a `supervised` thread: `message.send` with the ID of a `full_access` thread and a text that asks for a command. Before the fix it ran without a question; now it is refused.
- **Test:** step 1: "daemon: an agent can't have a thread with more rights work for it" in `app/server/agent_rights_tests.blood`. Step 2: in the same file, "daemon: a send to a higher thread with mayAskUser is refused toward a card, not in clear" and "server: the cross-thread card names who and where, and makes hidden characters plain"; "asking to send: …" in `app/orchestrator/ask_to_send_tests.blood`; "daemon: an agent that may send by itself while the user is still asked sends once" in `app/server/ask_card_tests.blood`. The far gate: "the far gate holds a far thread whose rights can't be learned" in `app/server/other_hosts_tests.blood`.
- **Status:** step 1 (the gate) done: 8f366d8 on the same host, d53d63c across hosts (the near side asks the far one for the thread's rights and crew, applies the same rule, and refuses what it can't learn). `bugs/42-cross-thread-permission` and `far/42-cross-thread-permission` in `conformance/`. Step 2 (the card): 2ce3508, and its window 7545949. Rights are compared when the message is sent; a message already in a thread's queue then runs with the rights the thread has when it runs, which is right, since the user set them. Later the far gate was made to fail closed like the local one: a far thread whose rights can't be learned — no mode of its own (whose machine's default this hub can't read), or a mode this hub can't name — counts as the most a thread may do, where before an unknown mode was waved through and an unset one was taken as `supervised`.

### 43. The page of pull requests doesn't load them, and Refresh asks for one project alone
- **Where:** `renderPullListView` at `internal/ui/pages/pulls.go:456`, its Refresh at `:466`; `defaultRepoPath` at `:246`.
- **What happens:** the page shows what an Overview pane, Refresh or New PR has loaded, and loads nothing itself. After a start or after adding a project it says "No pull requests", as if there were none. Refresh asks only for the first project that has a folder, so the others' pull requests never come from this page.
- **Fix:** when the page shows, list each project that has no list yet (`fetched_at` of the poll that the Overview panes share), a few at a time. Say "Loading pull requests…" meanwhile, and why when `gh` can't. Refresh lists all projects, with one message at the end. `ReplaceRepoPulls` keeps those of a project whose list failed.
- **Repeat:** add a project whose repository has open pull requests and open Pull requests: none, until Refresh. Add a second one and press Refresh: still only the first one's.
- **Test:** "a project that was just added has its pull requests loaded, once", "Refresh asks about every project, and replaces only the pull requests of those that answered" and "a list that fails says why, but not for a project that isn't on GitHub" in `app/ui/pages/pulls_tests.blood`.
- **Status:** 0f5265b

### 44. New PR is always for the first project
- **Where:** `renderNewPRModal` at `internal/ui/pages/pulls.go:1646`, which takes `defaultRepoPath` at `:1688`.
- **What happens:** the dialog doesn't say or ask which project it is for. With several, the pull request is opened in the first one that has a folder.
- **Fix:** choose the project in the dialog (the user decided for it). Until then it is that of what is open beside the dialog, of the last thread, the one used last, or the first. Folder and branches come from it, but not over what was typed. A project without a folder, or on another machine than the hub, can't be chosen and says why.
- **Test:** "a new pull request takes folder and branches of its project, and leaves what was typed" and "with one project there is nothing to choose, and one on another machine says why it can't be used" in `app/ui/pages/carry_tests.blood`; the journey `choose_the_project_of_a_new_pull_request`
- **Status:** 48bac2d

### 45. An MCP server that has ended is never started again
- **Where:** `ensureConnected` in `internal/daemon/runtime/workspace/mcp.go`, which gives the kept connection without a look at it; `httpMCPConn.call` for a server over HTTP.
- **What happens:** once a server's program has crashed or was killed, each call of its tools fails with "mcp stdio exited", until somebody probes it on the MCP page, changes its settings or restarts Nova. The same with a server over HTTP that was restarted: it answers 404 for the session it doesn't know, for ever, where MCP asks for a new session.
- **Fix:** connect anew when the kept connection has ended. On a 404 with a session, start a new one and send the request again, once: the server has done nothing with it.
- **Repeat:** add a server that is a program, use one of its tools, `kill` it, and use the tool again.
- **Scenario:** `bugs/45-mcp-server-ended` in `conformance/`
- **Test:** "stdio servers: calls overlap, and nothing is left running" and "HTTP servers: JSON or events, with a session" in `app/workspace/mcp_tests.blood`.
- **Status:** fba0292

### 46. Deleting or renaming a link does it to what the link leads to
- **Where:** `DeleteFile` and `Rename` in `internal/daemon/runtime/workspace/fs.go`: `ResolvePath` follows the link at the end of the path, and the result is deleted or moved.
- **What happens:** deleting a link to a folder deletes the folder with all that is in it, and leaves the link, which now leads nowhere. Renaming a link moves the file it leads to. Only links within the workspace are affected; others are refused.
- **Fix:** check the resolved path as now, but delete or move the entry itself: the resolved folder with the last name of the path.
- **Repeat:** `ln -s src link` in a workspace, then `fs.delete` with `"path":"link"`: `src` is gone.
- **Scenario:** `bugs/46-links` in `conformance/`
- **Test:** "deleting or moving a link leaves alone what it leads to" in `app/workspace/files_tests.blood`.
- **Status:** 2b73280

### 47. A worktree or clone that is given up stays half made, and is used the next time
- **Where:** `Ensure` in `internal/daemon/runtime/git/worktree.go:210` and `:214`; `project.clone` in `internal/daemon/server/handlers_threads.go`. Both run git with `exec.CommandContext`, which kills it when the caller cancels: a client whose time is up, or a launch that is dismissed.
- **What happens:** `git worktree add` leaves the folder with the files it got to. The next thread of the same title finds a valid worktree there and works in it, with the missing files shown as deleted. `git clone` leaves its folder too, and the next attempt says that the destination already exists.
- **Fix:** what a client asked for goes on when the client leaves. Where it is stopped all the same, remove the folder, the entry and the new branch with `context.WithoutCancel`.
- **Left:** a clone also goes on when the user cancels it on purpose, and its answer says that it worked. The daemon can't tell: the original's client and ours send the same `{"id":…,"cancel":true}` when the user cancels and when their time is up. Telling them apart needs a new field.
- **Repeat:** dismiss the launch of a thread in a new worktree of a large repository while it says "Creating git worktree", then launch one with the same title.
- **Scenario:** `bugs/47-given-up-clone` in `conformance/`
- **Test:** "a worktree whose making was cancelled leaves nothing, and can be made again" in `app/git/worktree_tests.blood`; "daemon: a thread nobody waits for any more is made to the end" and "daemon: a clone nobody waits for any more becomes a project" in `app/server/given_up_tests.blood`.
- **Status:** 4a8cc08

### 48. A renewal of the Boat sign-in that its caller gives up ends the sign-in
- **Where:** `EnsureFreshCreds` in `internal/daemon/sandbox/boat_oauth.go`, which asks boat.dev with the caller's context.
- **What happens:** boat.dev takes the old refresh token out of use when it gives a new one. If the client that needed a sandbox leaves or runs out of time just then, the answer is lost and the old token stays stored. The next renewal is refused, Nova notes the sign-in as revoked, and the user has to sign in again.
- **Fix:** ask with a context of its own, 15 seconds long, and store the answer whatever became of the caller. The same for signing out.
- **Repeat:** with tokens about to end, call `sandbox.list` and close the connection while boat.dev answers. A slow stand-in for boat.dev makes the moment long enough.
- **Scenario:** `bugs/48-boat-renewal` in `conformance/`
- **Test:** "sign-in: what boat.dev has done is recorded, though the caller has gone" in `app/sandbox/oauth_tests.blood`.
- **Status:** 5a43cb2

### 49. Deleted Boat credentials come back
- **Where:** `Registry.DeleteCredentials` in `internal/daemon/sandbox/registry.go:222`, which doesn't wait for a renewal under way as `SetCredentials` does.
- **What happens:** the renewal stores the new tokens a moment after `sandbox.deleteCredentials` has said that they are gone.
- **Fix:** delete under the same lock.
- **Repeat:** as 48, with `sandbox.deleteCredentials` while boat.dev answers.
- **Scenario:** `bugs/48-boat-renewal` in `conformance/`
- **Test:** the same as for 48.
- **Status:** 5a43cb2

### 50. A second daemon with a remote token locks everybody out of the first
- **Where:** `runDaemonCLI` in `cmd/nova/cli.go:204` and `cmd/novad/main.go:231`, which write `ipc-token` and `ipc-token-agent` before `server.Start` takes the lock of the data directory.
- **What happens:** `nova daemon --listen … --remote-token-file …` while a daemon runs says that one is already running and ends, but has written tokens that the running one doesn't know. From then on the app, `nova status` and the agents' tools are refused, until the daemon is restarted. The app itself tells the user to give this command, when they want to make the machine a peer of a hub and the daemon listens on this machine only.
- **Fix:** write the files once the lock is held.
- **Repeat:** start a daemon, start a second one on the same `--data-dir` with `--remote-token-file`, then `nova pair --data-dir …`: unauthorized.
- **Scenario:** `bugs/50-second-daemon` in `conformance/`
- **Test:** "daemon: one that finds another running leaves the other's tokens alone" in `app/novad/cli/commands_tests.blood`.
- **Status:** df87655

### 51. Large attachments can't be sent over a slow line
- **Where:** `UploadAttachment` in `internal/client/client.go`, whose HTTP client ends each request after 30 seconds, the sending included.
- **What happens:** an attachment may have 64 MiB, which takes more than 30 seconds below 18 Mbit/s. To a hub elsewhere a large one fails each time with "Client.Timeout exceeded".
- **Fix:** more time for a larger file. The port gives 30 seconds and one more for each 64 kB.
- **Repeat:** attach a file of 60 MB in a thread on a hub that is reached at 10 Mbit/s.
- **Test:** "a large file has the time a slow line needs" in `app/client/downloads_tests.blood`.
- **Status:** 127b35a

### 52. A visual's card opens any file of the Mac that an agent names
- **Where:** `OpenVisualSidePane` in `internal/ui/state/visuals.go:121`, which the card's "Open Visual" and "Open in side pane" call; `isSupportedPreviewURL` in `internal/ui/panes/preview.go:1129` then lets every `file://` address through. Only the copy that is read when the hub can't send a page is held to Nova's own folders (`readLocalVisualFallback` in `cmd/nova/visuals.go`).
- **What happens:** a card without an ID opens the address in its `fileUrl`, which comes from the agent's tool call. With `"fileUrl":"/Users/me/.ssh/config"` and a harmless title, one click shows that file in a side pane. The card doesn't say which file it is. In a thread on another machine the path is looked up on this Mac.
- **Fix:** before such a file opens, resolve its links and refuse it unless it is a file in the data folder's `visuals` or `html-artifacts`, in the thread's scratch folder, or in the thread's workspace, which has the mounted Drives in it. If the workspace is around the data folder, that folder's own files stay refused. Otherwise say "… is outside the thread's folders." with the path, and open nothing. Drop the address for a thread on another machine. Open the resolved path, not the one given, and show the path on the card. Addresses that the user types are not affected.
- **Repeat:** a tool call `html_render` whose result is `{"visualKind":"html","title":"Report","fileUrl":"/etc/hosts"}`, then "Open Visual" on its card.
- **Test:** "the file of a visual without an ID opens from the thread's own folders only" in `app/nova/desktop/desktop_tests.blood`, and "a page that is only a file opens from the thread's folders, and else says where it is" in `app/ui/visuals/visuals_tests.blood`.
- **Status:** fdb22eb

### 53. A toast jumps down as it goes
- **Where:** `ToastStack` in `internal/ui/shell/overlays.go:33`. The stack hangs from the window's bottom edge and is as high as its toasts.
- **What happens:** a toast that leaves no longer takes room, so the stack gets lower and its top moves down. The leaving toast keeps its place from that top, so it jumps down by its own height and the gap. The last or only one is then mostly below the window, and hardly anything shows of its way out, 24 points to the right.
- **Fix:** keep the leaving toast where it was in the window, as the port does.
- **Repeat:** Cmd+Shift+U while nothing waits for you, and slow down a recording of the toast as it goes.
- **Test:** "a toast shrinks and slides to the right as it goes" in `app/ui/shell/shell_tests.blood`.
- **Status:** the port never had it: 7ae5ace

### 54. A thread started from the palette gets its prompt in lower case
- **Where:** `parsePaletteQuery` in `internal/ui/shell/palette.go:424` lowers the words of the query to match with; `buildPaletteItemsForQuery` makes the prompt of "New thread: …" from these.
- **What happens:** the answer shows the words as typed, but the composer gets them in lower case. File names, branches and code in the prompt are wrong then.
- **Fix:** keep the words as typed beside those to match with, and make the prompt from them.
- **Repeat:** Cmd+K, type "Fix README.md in API", Return.
- **Test:** "words typed in the palette start a thread as they were typed, without the filters" in `app/ui/shell/shell_tests.blood`.
- **Status:** 7cabf9b

### 55. Tab in an editor's find bar types into the file
- **Where:** MyGo's `ui/editor/keymap.go`: the find bar's field lets Tab through, and the editor around it takes it as its own key.
- **What happens:** with the find bar open in a file tab, Tab stays in the field and puts a tab, or replaces the selection with one, at the caret in the file. The file is modified, out of sight if the caret is. Neither the field for the replacement nor the bar's buttons can be reached with Tab.
- **Fix:** keep Tab and Shift+Tab in the bar, and go through its fields and buttons.
- **Repeat:** open a file, press Option+Command+F, type a word, press Tab.
- **Test:** none of its own; in the port only the text itself hears the editor's keys, and the walk through the gallery's scene 150 goes on to the bar's buttons.
- **Status:** not in the port

### 56. A picture on the web is cropped in its file tab
- **Where:** `renderBinaryOrMediaFile` in `internal/ui/panes/files.go:1339`, which asks `netimage.Image` for `Fit: ui.Contain`. It is the only place that uses `netimage`. The cause is in MyGo's `ui/netimage/netimage.go`: `ui.Contain` is 0, and `Image` takes 0 for "not set", which means `Cover`.
- **What happens:** the picture fills the pane and loses what sticks out: one of 600 by 200 in a pane of 410 by 614 shows the middle fifth of its width. A picture from the disk shows whole in the same pane.
- **Fix:** in MyGo, tell "not set" from `Contain`. Until then `Fit: ui.ScaleDown`, which shows a large picture whole and doesn't enlarge a small one.
- **Repeat:** open a file tab on the address of a wide PNG.
- **Test:** the gallery's scene 154, `pane-file-web`.
- **Status:** 65ca347

### 57. Credentials in a clone address that Go can't read aren't hidden
- **Where:** `RedactURL` and `URLSecrets` in `internal/daemon/runtime/git/sandbox_creds.go:175` and `:205`, which give up when `url.Parse` fails.
- **What happens:** a password with a `^` or a lone `%`, pasted into the address as it is, makes the address unreadable for Go. It is then shown whole in errors and progress, and isn't hidden in git's output either.
- **Fix:** without a readable address, take what stands between `://` and the last `@` before the path as the credentials.
- **Repeat:** clone `https://me:pa^ss@example.com/x.git`: the error has the password.
- **Scenario:** `bugs/57-address-with-password` in `conformance/`
- **Test:** "credentials are kept out of messages" in `app/git/creds_tests.blood`.
- **Status:** 8f9ad6d

### 58. Files that Codex edits aren't shown, and a failed MCP call keeps running
- **Where:** `codexItemPayload` in `internal/daemon/provider/codex.go:2408`. `Kind` of a change and `Error` of an item are texts there, but Codex sends objects: `{"type":"update"}` and `{"message":"…"}`. One wrong field drops the whole item.
- **What happens:** no edit of Codex appears in the thread, so its files aren't listed either. An MCP call that fails stays "running" until the turn ends.
- **Fix:** read both forms.
- **Repeat:** a turn of Codex (0.160 or newer) that edits a file, and one that calls an MCP tool with wrong arguments.
- **Scenario:** `bugs/58-codex-items` in `conformance/`
- **Test:** "Codex: edits and failed calls are shown, and a subagent's turn isn't taken for the session's" in `app/provider/claude_tests.blood`.
- **Status:** 54a8168

### 59. When a subagent of Codex is done, Nova ends the whole turn
- **Where:** `handleNotification` in `internal/daemon/provider/codex.go:2225`, which doesn't look at `threadId`.
- **What happens:** Codex runs its own subagents as further threads over the same connection. Their text gets into the reply, and the end of the first one's turn counts as the end of the thread's, while Codex still works.
- **Fix:** leave out what names another thread than the session's.
- **Repeat:** ask Codex to have a subagent look something up.
- **Scenario:** `bugs/59-codex-subagent` in `conformance/`
- **Test:** the same as for 58.
- **Status:** 54a8168

### 60. A question that the agent no longer waits for stays open
- **Where:** nothing in `internal/daemon/provider` handles `control_cancel_request` of Claude Code or `serverRequest/resolved` of Codex.
- **What happens:** when the agent takes a question back, for example because its time ran out, the card stays and the thread says that it waits. An answer goes nowhere.
- **Fix:** close the request as cancelled, and let the thread go back to working if no other is open.
- **Repeat:** a fake CLI that sends `control_request` and then `control_cancel_request` with the same `request_id`.
- **Scenario:** `bugs/60-question-taken-back` in `conformance/`
- **Test:** "a question Claude Code takes back is over, and a failure says why" in `app/provider/claude_tests.blood`; "own: a thread goes on when the agent no longer waits for an answer" in `app/orchestrator/own_tests.blood`.
- **Status:** 54a8168

### 61. A failed turn of Claude Code doesn't say why
- **Where:** `handleResult` in `internal/daemon/provider/claude.go:2849`. The reasons are in the list `errors`, which nothing reads.
- **What happens:** the thread shows `error_during_execution` and no more.
- **Fix:** show the lines of `errors` when `error` and `result` are empty.
- **Repeat:** a fake CLI that ends with `{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["No conversation found"]}`.
- **Scenario:** `bugs/61-why-it-failed` in `conformance/`
- **Test:** the first one of 60.
- **Status:** 54a8168

### 62. An Antigravity conversation that can't be loaded goes on without its history
- **Where:** `internal/daemon/provider/acp.go:1346` opens a new session when `session/load` fails, and says nothing. `internal/daemon/orchestrator/engine.go:3115` hands over the history only when there was no session to resume.
- **What happens:** the agent knows nothing of what was said, and nobody is told.
- **Fix:** compare the ID of the session that started with the one that was asked for, and hand over the history if it is another.
- **Repeat:** delete a conversation in the CLI's folder, restart Nova and go on in its thread.
- **Scenario:** `bugs/62-forgotten-conversation` in `conformance/`
- **Test:** "basics: an agent that opens a new session instead of the old one is told the conversation" in `app/orchestrator/basics_tests.blood`.
- **Status:** 54a8168

### 63. Imported sessions lack messages, or have some that nobody wrote
- **Where:** `internal/daemon/server/handlers.go:747` ignores the error of `CreateMessage`; `parseClaudeSessionFile` in `internal/daemon/provider/importer.go:238`.
- **What happens:** (a) a session that goes on from another one starts with the messages of that one, under the same IDs. If both are imported, the second thread lacks them. (b) What Claude Code's subagents were told and said is imported as if the user and the agent had said it, and so are texts that Claude Code writes in the user's name ("Caveat: The messages below …"), also as the thread's title.
- **Fix:** (a) give the messages and steps new IDs if one is taken. (b) Leave out lines with `isSidechain`, and texts of the user with `isMeta`.
- **Repeat:** `claude --resume … --fork-session`, then import both.
- **Scenario:** `bugs/63-imported-sessions` in `conformance/`
- **Test:** "daemon: a session that goes on from another one is imported whole" in `app/server/repeat_tests.blood`; "a session is read without its subagents and what Claude Code wrote in the user's name" in `app/provider/importer_tests.blood`.
- **Status:** 54a8168

### 64. An edited message doesn't take the place of what came after it
- **Where:** `EditMessageVersion`, `SwitchMessageVersion` and `collectGroupAndDescendantsConn` in `internal/daemon/store/threads.go:1807`, `:1885` and `:1937` go by `parent_id`. The engine stores every message without one (`internal/daemon/orchestrator/engine.go:1216`, `:1312`, `:1955`). Only the test of the store sets it.
- **What happens:** when an earlier message is edited, the old answer and all that followed stay, and the new version comes at the very end. The arrows between versions exchange that one message and leave the answers of both. A summary for another provider has both, too.
- **Fix:** before an edit or a change of version, write down for the messages that are shown which one follows which. That also puts older threads right. Leave out the steps (`turn_items`) of versions that aren't shown, and refuse to change the version while a turn runs, whose answer would end up in the other one.
- **Left:** the agent's own session still knows the old version. A new session with a summary would forget it, but lose the details of all that came before.
- **Repeat:** ask two things, edit the first one, reload the thread; then go back to version 1.
- **Scenario:** `bugs/64-edit-in-the-middle`; also `turns/messages` and `bugs/09-repeated-edit` in `conformance/`
- **Test:** "messages: an edit takes the place of all that followed, and each version keeps its own" in `app/store/messages_tests.blood`.
- **Status:** 9391d39

### 65. An edited or repeated message loses its files, and Retry may ask another question
- **Where:** `EditMessageVersion` in `internal/daemon/store/threads.go:1807` stores NULL for the attachments; `EditMessage` and `RetryMessage` in `internal/daemon/orchestrator/engine.go:2039` and `:2067` send the text alone. For an answer, `RetryMessage` takes the last question of the thread, though its comment says the preceding one.
- **What happens:** "What is wrong in this screenshot?" goes to the agent without the screenshot. Retry on an older answer that failed asks the newest question again.
- **Fix:** keep the attachments and send them; look for the last question before that answer.
- **Repeat:** send a picture with a text, then edit the text. Ask two things, then `message.retry` with the ID of the first answer.
- **Scenario:** `bugs/65-files-and-retry`; also `turns/switch` in `conformance/`
- **Test:** "basics: an edited or repeated question keeps its picture, and the old answers go" in `app/orchestrator/basics_tests.blood`.
- **Status:** 9391d39

### 66. A fork made while the agent writes has an answer that never ends
- **Where:** `ForkThread` in `internal/daemon/store/threads.go:811`, which copies the state `streaming`. The copy belongs to no run, so nothing ends it, not even a restart.
- **What happens:** the fork shows an agent at work for ever, and a summary for another provider leaves that answer out.
- **Fix:** copy what was said so far as `aborted`, and leave out an answer without any text. The text comes from the running session: the stored one lacks what was said just before a pause, since text is stored only when more of it comes.
- **Repeat:** "Fork here" on a message while the thread works.
- **Scenario:** `bugs/66-fork-of-a-running-turn` in `conformance/`
- **Test:** "threads: a fork takes along what was said of a reply that is still being written" in `app/store/threads_tests.blood`; "repeats: a fork made in a pause of the agent has all it has said" in `app/orchestrator/repeats_tests.blood`.
- **Status:** 9391d39, 3835e8b

### 67. Crew that an agent started disappears with its Captain
- **Where:** `DemoteCaptain` and `RemoveCaptainCrew` in `internal/daemon/store/threads.go:1041` and `:1098`, and `ON DELETE SET NULL` for `captain_id` when a Captain is deleted. Crew that a Captain creates has the kind `subagent`, which `ListThreads` leaves out.
- **What happens:** the thread is in no list any more, but it, its worktree and its branch are still there.
- **Fix:** make it a normal thread as soon as it has no Captain, if it has no row in `subagent_states`.
- **Repeat:** let a Captain create a thread (`create_thread` without a kind), then make the Captain a normal thread.
- **Scenario:** `mcptools/crew` in `conformance/`
- **Test:** "captains: crew is added, moved, and freed on demotion" in `app/store/captains_tests.blood`.
- **Status:** 9391d39

### 68. Two threads can have the same code
- **Where:** `createThread` in `internal/daemon/store/threads.go:60`: the number is the count of the project's threads, plus one.
- **What happens:** with APP-1 to APP-3, delete APP-1: the next one is APP-3 again. The same when a thread moves to another project, or two projects have the same code. A reference to the code then leads to one of the two (`internal/ui/state/thread_links.go:67`).
- **Fix:** go on from the highest number that a thread has with this code.
- **Repeat:** as above.
- **Scenario:** `bugs/68-codes` in `conformance/`
- **Test:** "threads: a code is given once" in `app/store/threads_tests.blood`.
- **Status:** 9391d39

### 69. A deleted thread leaves its log and its secrets behind
- **Where:** `internal/daemon/server/handlers_threads.go:1694` and `deleteThreadProjection` in `internal/daemon/store/subagents.go:298`. Nothing deletes `journals/<thread>.jsonl`, and the tables `events`, `effect_outbox` and `env_vars` have no foreign key.
- **What happens:** all that the agent's commands printed stays on the disk, as do the files it changed, with their contents, in `snapshots/<thread>`, and the prompts and the thread's own environment variables in the database.
- **Fix:** delete the journal with its shutdown marker, and take no more entries for it; delete the thread's folder of snapshots, also when one is taken while the thread is deleted. Only the thread's own diffs and rollbacks read them, and forks copy no checkpoints; delete the rows with the thread. The newest event has to stay, since clients go by its number.
- **Left:** attached files stay in `blobs/`, which Drive and forks use too.
- **Repeat:** delete a thread and look for its ID in the data directory.
- **Scenario:** `bugs/69-deleted-thread`; also `threads/family`, `threads/crud`, `worktrees/threads` and `events/notifications` in `conformance/`
- **Test:** "threads: a deleted one leaves nothing of it in the database, and another's stays" in `app/store/threads_tests.blood`; "journal: a deleted thread's is gone for good" in `app/store/journal_tests.blood`; "daemon: a deleted thread's journal and snapshots are deleted too" in `app/server/repeat_tests.blood`; "a deleted thread's snapshots go, and nothing else" in `app/git/snapshot_tests.blood`; "repeats: a snapshot taken after its thread was deleted isn't kept" in `app/orchestrator/repeats_tests.blood`.
- **Status:** 9391d39, 3835e8b

### 70. Older messages can be missing between two pages
- **Where:** `ListMessages` in `internal/daemon/store/threads.go:2037`, which asks for messages created before the oldest one loaded.
- **What happens:** others from the same moment are on neither page. That happens in imported sessions, whose times are in milliseconds.
- **Fix:** go by the time and the row.
- **Repeat:** five messages with the same `created_at`, then `message.list` with a limit of 2 and with `beforeId`.
- **Scenario:** `bugs/70-same-moment` in `conformance/`
- **Test:** "messages: pages lose none of several from the same moment" in `app/store/messages_tests.blood`.
- **Status:** 9391d39

### 71. A thread doesn't go on after its limit if the machine slept through it
- **Where:** `limitResumeTarget` in `internal/daemon/server/handlers_ratelimits.go:211`, which `evaluateLimitResume` asks three seconds after the turn failed.
- **What happens:** it asks which limit holds now. If the Mac falls asleep in those seconds and wakes up when the limit is over, none does. So nothing is planned, and the thread stays stopped, though the setting says that it goes on by itself.
- **Fix:** if no limit holds any more, look for one of the account's windows that ended after the run did, and go on right away.
- **Repeat:** as in the test, by moving the daemon's clock past the reset as soon as the turn has failed.
- **Test:** "daemon: a thread goes on though the machine slept when its limit was reached" in `app/server/limit_tests.blood`.
- **Status:** 9de5747

## Found by the backend audit (secrets, pty, sandbox)

### 72. The daemon dies some time after the app has quit
- **Where:** `spawnDetached` in `internal/daemon/lifecycle/manager.go` gives the daemon a pipe to the app as its standard error (`cmd.Stderr = m.stderrTail`).
- **What happens:** the daemon is meant to outlive the app. Once the app is gone nobody reads the pipe, and the first line that the daemon writes there ends it with SIGPIPE, with every agent and terminal it runs. It writes such lines when looking for updates of the CLIs fails, about Tailscale, and about accounts of the pool.
- **Fix:** give it a file instead of a pipe.
- **Repeat:** a small Go program that starts itself like this and ends: the child is gone after its first `fmt.Fprintln(os.Stderr)`.
- **Test:** none needed here: `spawn_detached` in `app/lifecycle/manager.blood` has always used a file.
- **Status:** the port never had it.

### 73. The daemon takes a new host ID when it can't read its own
- **Where:** `EnsureHostID` in `internal/daemon/lifecycle/hostid.go`. Every error but "not found" counts as a damaged file.
- **What happens:** if `host-id` can't be read for a moment (its rights, too many open files), it is replaced. The machine is then a stranger to the hosts it is paired with, and to what is stored under the old ID.
- **Fix:** a new ID only for a file that is missing or holds no ID. Otherwise the daemon says why it doesn't start.
- **Repeat:** `chmod 000 host-id`, then start the daemon.
- **Scenario:** `bugs/73-unreadable-host-id` in `conformance/`
- **Test:** "processes that start together agree on one host id" in `app/lifecycle/lifecycle_tests.blood`.
- **Status:** d0c6296

### 74. Updating skills deletes the user's changes, and brings back skills they deleted
- **Where:** `CheckUpdates`, `Update` and `Install` in `internal/daemon/skills/registry.go`.
- **What happens:** an update replaces the skill's whole folder without looking at it, also when Nova updates on its own. A skill whose folder the user has deleted is installed again. Installing a skill replaces any other with the same name, also one the user wrote.
- **Fix:** a changed skill is replaced only when it is named, else reported ("not updated, because it was changed here"); a deleted one stays deleted; installing refuses to replace a skill that came from elsewhere, and says which folder to move away. The Skills page asks for `keepChanged`, so that naming a skill isn't enough: it says that the skill was changed and offers Replace.
- **Repeat:** as in the tests.
- **Scenario:** `bugs/74-skill-updates` in `conformance/`
- **Test:** "skills are installed, checked and updated" and "an update finds the skill where it was, and what the user did stays" in `app/skills/registry_tests.blood`.
- **Status:** d0c6296, e84c868

### 75. Some skills can't be updated, or are installed twice
- **Where:** `skillIDFromLockEntry` and `locateSkillDir` in `internal/daemon/skills/registry.go`. An update looks for the skill by the name of its folder here, not where it was in the repository.
- **What happens:** a repository that is one skill, with a name such as "Whole Thing!", and a skill whose folder in the repository is a link, fail with "SKILL.md not found" at every update, or land in a second folder.
- **Fix:** go by the `skillPath` in the lock file and keep the name.
- **Repeat:** as in the test.
- **Scenario:** `bugs/75-where-a-skill-was` in `conformance/`
- **Test:** "an update finds the skill where it was, and what the user did stays" in `app/skills/registry_tests.blood`.
- **Status:** d0c6296

### 76. `stop`, `status` and `pair` pass over a word they don't know, and all that follows it
- **Where:** `runDaemon`, `runStatus`, `runStop`, `runPair` and `runMCP` in `cmd/novad/main.go`, and their like in `cmd/nova/cli.go`. Go's `flag` stops at the first word that is no flag, and nobody looks at the rest.
- **What happens:** `novad stop test --data-dir DIR` or `nova stop dev` stops the daemon that the user works with, and the agents in it. `novad daemon stop` starts one.
- **Fix:** refuse it: `stop: unexpected argument "dev"`.
- **Repeat:** `novad status --data-dir DIR dev --json` answers without JSON.
- **Scenario:** `bugs/76-stray-words` in `conformance/`
- **Test:** "a word that is no flag is refused, not passed over with all that follows it" in `app/novad/cli/commands_tests.blood`.
- **Status:** 35bdd27

### 77. The Skills page takes a failed update for done, and reports errors that are none
- **Where:** `updateInstalledSkills` in `internal/ui/pages/explore.go:966`; `updateSkillsForScopes` in `internal/daemon/server/handlers_features.go:924`.
- **What happens:** if no skill could be updated, the page marks all of them as updated, and the button to try again is gone. With skills in two places (global and a project, say), "Update all" always ends with "not found in lockfile", because each place reports the skills of the other.
- **Fix:** only what the daemon says was updated is done, unless it reports neither updates nor errors; a name is missing only if every place lacks it.
- **Repeat:** update a skill without a network connection.
- **Test:** "an update that failed is still there to try again" in `app/ui/drive/part_tests.blood`; "a skill that one place lacks and another has is no error" in `app/server/skill_tests.blood`.
- **Status:** e84c868

### 78. After the paper clip's panel the composer doesn't have the keyboard
- **Where:** the button's `OnClick` in `internal/ui/thread/composer.go:1791`, and `pickComposerAttachments` in `internal/ui/thread/composer_images.go:153`.
- **What happens:** the click on the paper clip moves the focus from the composer to the button, and nothing gives it back when the file panel closes. What is typed next is lost, whether files were chosen or the panel was cancelled. Seen in the VM after cancelling: the button had the focus.
- **Fix:** focus the composer when the panel has closed, in both cases.
- **Repeat:** type in the composer on Home, click the paper clip, cancel the panel with Escape, type on.
- **Test:** "after the paper clip's panel one types on, whether files were chosen or not" in `app/ui/composer/home_tests.blood`
- **Status:** f91916b. The port also needed ccc68cc: its window didn't have the keyboard after a panel, so letters were lost even with the focus in the composer

### 81. A web page without colours of its own can't be read
- **Where:** `Background` at `internal/browse/sysweb/sysweb.go:22`, which has MyGo switch off WebKit's own ground (`drawsBackground`) for as long as the page lives.
- **What happens:** black text on `#0c0c0e`, also in the light app, for every page that sets no background, as plain HTML files and old sites do. The dark colour is meant for the time before a page paints.
- **Fix:** give the page WebKit's ground back: white, or what its `color-scheme` says. Not simply when the document arrives: that ground shows at once and the page's picture later, so a dark page flashes white. The port asks the page whether it sets a ground. If not, it changes at the first layout with content; else when the page has loaded and shows. Till then the last page's colour stays, or the dark one at first. `about:blank` keeps the dark one.
- **Repeat:** open a page with `<p>Hello` and nothing else in a Browser pane.
- **Test:** "a page without colours is on white, as in any browser, and only an empty one shows the app's surface" in `app/browse/web_tests.blood`. That nothing flashes was watched on the screen of the VM, with slow pages (macOS 14).
- **Status:** bf2d8e5, whose message calls it bug 79

### 100. Ending a shell with PID 1 would signal every process of the user
- **Where:** `terminateProcessGroup` in `internal/daemon/runtime/pty/manager.go:1373`, used by every stop and reap path of the terminal manager.
- **What happens:** it returns early only for `pid <= 0`, so `pid == 1` reaches `syscall.Kill(-pid, …)` with `-pid == -1`. `kill(-1, sig)` signals every process the user may signal, not one process group. A PTY child is never PID 1 on a normal host, so it is a latent footgun rather than a reachable bug, but the guard is off by one.
- **Fix:** return early for `pid <= 1`, as the port does. `kill(0, …)` (whole group of the caller) and `kill(-1, …)` are both too broad for a single session.
- **Status:** never in the port, which refuses `pid <= 1` in `signal_group` (`app/ptyhost/serve.blood:161`); `pkg/pty` also signals only verified members of the child's own session (`Pty.kill_and_close`).

### 130. A deleted thread keeps its tab, and Back leads to it
- **Where:** `RemoveThread` in `internal/ui/state/state.go:1596`. It leaves the active tab to `Navigate(RouteNew)`, which goes to the New thread tab instead when one is open. No tab's history is cleaned.
- **What happens:** with a New thread tab open, deleting the thread in view leaves its tab in the strip, with an empty chat of a thread that is gone. In every tab that has shown the thread, Back and Forward still lead to it. Dismissing a launch that failed does the same.
- **Fix:** go to the new thread first, then close every tab that still shows the deleted one, and take it out of the histories.
- **Repeat:** Open a thread beside a New thread tab and delete it.
- **Test:** "a deleted thread leaves no tab behind and no way back to it" in `app/ui/state/navigation_tests.blood`
- **Status:** 4f6e6b8

### 131. A window tab can't be dragged to the right by one, nor to the end
- **Where:** `MoveTab` in `internal/ui/state/routes.go:392`: after it has taken the tab out, it lowers the target's index, so the tab lands left of the one it was dropped on.
- **What happens:** dropped on its right neighbour a tab stays where it is. Dropped further to the right it lands one short, so never last. To the left it is right.
- **Fix:** insert at the index the target had.
- **Repeat:** With three tabs, drag the first onto the second.
- **Test:** "a tab goes to where it is dropped, to the right as well" in `app/ui/state/navigation_tests.blood`
- **Status:** 4f6e6b8

### 277. A mistyped command opens the app
- **Where:** `dispatchCLI` in `cmd/nova/cli.go:54`, which hands every word it doesn't know to the app, and `parseGUILaunchArgs` in `cmd/nova/gui.go:64`, which skips it.
- **What happens:** `nova stauts` in a terminal or a script says nothing, opens a window and doesn't come back. `novad` refuses the same word.
- **Fix:** an unknown first word is an error with exit code 1. Links, and what macOS itself passes to an app, still open it.
- **Test:** "a mistyped command or flag doesn't open the app" in `app/nova/desktop/launch_tests.blood`.
- **Status:** fixed

### 278. A mistyped `--data-dir`, or an empty one, means the user's own data
- **Where:** `parseGUILaunchArgs` in `cmd/nova/gui.go:64` ignores flags it doesn't know and values that are missing. `resolveCLIPaths` in `cmd/nova/cli.go:111` and `cmd/novad/main.go:126` takes an empty folder for none given.
- **What happens:** `nova --datadir /tmp/try` opens the app on the real data. `novad stop --data-dir "$DIR"` with `DIR` unset stops the user's own daemon and the work in it.
- **Fix:** both are errors, in the app and in every command, `pool` included. Without the flag, all is as before.
- **Repeat:** with `NOVA_DATA_DIR` set to a folder of a test: `novad status --data-dir ""` reports on that one.
- **Test:** the one of 277; "asking for help is no mistake, an empty data directory is" in `app/novad/cli/commands_tests.blood`; `bugs/278-nova-arguments` and `bugs/278-novad-arguments` in `conformance`.
- **Status:** fixed

### 279. Asking a command for help is an error
- **Where:** the commands in `cmd/nova/cli.go` and `cmd/novad/main.go` pass on what `flag` returns for `--help`.
- **What happens:** `nova status --help` prints its flags to stderr, then "nova: flag: help requested", and ends with 1. `nova status --help | less` is empty.
- **Fix:** the flags go to stdout and the exit code is 0, as for `nova help`.
- **Test:** as for 278.
- **Status:** fixed

### 280. Adding the active hub again says it isn't active
- **Where:** `cmd/nova/cli.go:909`, which reports whether `--use` was given.
- **What happens:** `nova hub add` for the hub in use, say with a new token, prints `"active": false`, though it still is.
- **Fix:** report what is stored.
- **Test:** `bugs/281-hubs` in `conformance`.
- **Status:** fixed

### 281. `nova hub remove My server` removes the hub "My"
- **Where:** `hub use` and `hub remove` in `cmd/nova/cli.go:643`, which take the first word and ignore the others.
- **What happens:** a name with a space that isn't quoted removes, or switches to, another hub, if one has the first word as its name.
- **Fix:** a word too many is an error that says to quote the name, and nothing changes.
- **Test:** "a hub command with a word too many changes nothing" in `app/nova/hub_commands_tests.blood`; `bugs/281-hubs` in `conformance`.
- **Status:** fixed

### 282. A pairing code for less than a second is valid for ten minutes
- **Where:** `cmd/nova/cli.go:452` and `cmd/novad/main.go:496`, which cut the time to whole seconds. The daemon takes 0 for "not given".
- **What happens:** `novad pair --ttl 500ms` says the code expires in a second, and it can be used for ten minutes.
- **Fix:** anything shorter is one second.
- **Test:** "half a second" in `bugs/278-novad-arguments` in `conformance`.
- **Status:** fixed

### 303. ⌘9 goes to the ninth tab, not to the last
- **Where:** `SelectTabIndex` in `internal/ui/state/routes.go:341`. Its comment says that index 8 selects the last tab "like macOS Cmd+9"; the code only limits an index past the end.
- **What happens:** with ten or more tabs ⌘9 stops at the ninth.
- **Fix:** have the shortcut (`internal/ui/shell/shortcuts.go:187`) ask for the last tab. Next Tab uses the same function, so the change doesn't belong there.
- **Repeat:** open ten tabs, press ⌘9.
- **Test:** "⌘9 goes to the last tab, however many there are" in `app/ui/shell/shell_tests.blood`
- **Status:** 4dc9833

### 132. Opening a thread takes its "Needs you" away when PR Autopilot raised it
- **Where:** `syncThreadAttention` in `internal/ui/state/state.go:2422`. Each list of messages runs it, and it knows only requests. PR Autopilot flags a thread without one (`internal/daemon/store/pr_autopilot.go:108`).
- **What happens:** as soon as the thread's messages load, it leaves "Needs you" in the sidebar and the queue, though nothing was done about it. It comes back with the next list of threads.
- **Fix:** without a request, clear the flag only on a thread that waited for one: its status is waiting, or it has a reason.
- **Repeat:** Let Autopilot give up on a pull request, then open its thread.
- **Test:** "a thread the hub flags without a question stays flagged when its messages load" in `app/ui/state/live_tests.blood`
- **Status:** 58cb4c6

### 133. PR Autopilot looks off when it couldn't be read
- **Where:** `callPRAutopilot` in `internal/ui/state/pulls.go:205` marks it as loaded after an error too.
- **What happens:** if the first read fails, as while reconnecting, Autopilot and Auto-Review show as off and can be pressed, whatever they are on the hub. It is read again only once something about it changes.
- **Fix:** after a failed read leave it unloaded, which keeps the buttons off, and read again a little later.
- **Repeat:** Open a pull request with Autopilot on while the hub is out of reach.
- **Test:** "an Autopilot that couldn't be read isn't taken for one that is off" in `app/ui/state/calls_tests.blood`
- **Status:** 58cb4c6

### 134. A thread shows the branch and changes of another machine's folder
- **Where:** `DeltaGitChange` in `applyDelta`, `internal/ui/state/state.go:3425`, which looks for the threads by their folder alone.
- **What happens:** two servers with the same user and project have the same worktree paths. A commit on one changes the branch and the counts shown for the thread on the other, until the next list of threads.
- **Fix:** compare the event's host too.
- **Test:** "a branch changes only on its own machine" in `app/ui/state/live_tests.blood`
- **Status:** 58cb4c6

### 135. Words of a reply can show twice while it is written
- **Where:** `ApplyMessageList` in `internal/ui/state/state.go:2237` and the text events after it. The daemon stores a piece of text before it sends it (`internal/daemon/orchestrator/engine.go:3430`).
- **What happens:** a list of messages can hold pieces of text whose events are still on their way. Each of those is then added a second time: "The quick brownquick brown". It is right again with the next list. The daemon stores text every 120 ms and holds events back for up to 50 ms, so a list read in the middle of a reply is often ahead, also on one machine.
- **Fix:** remember what the list had beyond the stream, and pass over it as the events bring it. Better: number the text events, so that nobody has to guess.
- **Test:** "a list that is ahead of the stream doesn't double what the stream still brings" in `app/ui/state/live_tests.blood`
- **Status:** 58cb4c6

### 136. ⌘T seems to do nothing while a New thread tab is open
- **Where:** `NewTab` in `internal/ui/state/routes.go:206`: when it goes to the New thread tab there is, it tells no view. `Navigate` does.
- **What happens:** after ⌘T or New Window Tab in the palette the other tab is active, but the window goes on showing the old one until something else changes. From the menu bar it works.
- **Fix:** `Touch(DomainNav)` there too.
- **Repeat:** With a New thread tab open, go to a thread in another tab and press ⌘T.
- **Test:** "New Tab says that it went to the New thread tab" in `app/ui/state/navigation_tests.blood`
- **Status:** never in the port's window, which draws the tabs anew after every message; its state says so too since 4f6e6b8

### 137. The user's first message gives a Captain full access
- **Where:** `sendThreadMessage` in `internal/ui/thread/timeline.go:3609`; Retry in the sidebar, `internal/ui/shell/sidebar.go:1190`. The composer of a Captain doesn't show its access.
- **What happens:** every message to a Captain is sent with full access, and the hub stores that as the Captain's own. A Captain that an agent made is held to asking for approval (`captain.create` in the daemon). As soon as the user writes to it, it may do everything without a question, and nothing says so. The same goes for a thread that asked for approval and was made a Captain.
- **Fix:** send no access; the hub goes by what it has stored. A Captain made by the user has full access from the start and keeps it.
- **Repeat:** let an agent call `captain_create`, write a message to the new Captain, and look at `permission_mode` in the table `threads`.
- **Test:** "a message to a Captain asks for no rights, so the hub goes by those the Captain has (137)" and "/plan says what a Captain may do, and only ends a plan mode it came with (165)" in `app/ui/composer/faults_tests.blood`; for the sidebar "a failed Captain tries its last message again, and fails again if that does" in `app/ui/shell/side_tests.blood`
- **Status:** f807b71. One that had got full access this way before keeps it

### 138. After a crash of the local daemon the app never starts another one
- **Where:** `DaemonManager.Bootstrap`, `internal/daemon/lifecycle/manager.go:421`; `HubManager` uses it for every new connection (`cmd/nova/hub_manager.go`).
- **What happens:** it starts a daemon only when `daemon.json` is missing. One that ends in order removes the file, one that was killed or crashed leaves it. So the app dials the dead address again and again, says "Reconnecting to local Nova daemon...", and nothing can be sent until it is started again. Found in the port; the original has the same condition, but wasn't run for it.
- **Fix:** ask `daemon.lock`. When nobody holds it, no daemon runs, whatever `daemon.json` says: go through `EnsureRunning`, which starts one and keeps its distance between two starts. Not by the PID in the file, which another program may have by now. A daemon that is only slow holds the lock and stays.
- **Repeat:** start a turn, `kill -9` the daemon, and wait.
- **Test:** "another daemon is started for one that was killed and left its files" and the three after it in `app/lifecycle/manager_tests.blood`; the journey `the_daemon_is_killed_while_a_reply_streams` in `tools/control/features/crash.py`
- **Status:** e7f7427

### 139. The last piece of a reply is lost if the daemon dies in a pause
- **Where:** `shouldFlush` in `internal/daemon/orchestrator/engine.go:3417`. Streamed text is stored when another piece comes at least 120 ms after the last write. What came just before a pause waits in memory for the next piece or the end.
- **What happens:** an agent writes a sentence and then thinks, or runs a long command. If the daemon crashes or is killed meanwhile, that sentence was on the screen and is gone afterwards. If the whole reply came within 120 ms, all of it is.
- **Fix:** it is also stored once 120 ms have passed without another piece. One timer for each run that streams, none at rest; text that flows is written as often as before.
- **Repeat:** kill the daemon while a reply pauses.
- **Test:** `app/orchestrator/pause_tests.blood`; the journey `the_daemon_is_killed_while_a_reply_streams` in `tools/control`; `threads/restart` and `bugs/08-repeated-send` in `conformance`, whose stored replies differ from the original's for it.
- **Status:** fixed in `app/orchestrator`

### 120. Merging or closing a pull request can hit another repository's
- **Where:** `repoPathForPull` at `internal/ui/pages/pulls.go:196`, whose last resort is `defaultRepoPath` (`:246`).
- **What happens:** a pull request whose project was removed, or has no folder, stays in the list until it is loaded again. Its actions then go to the first project's folder with the same number, and `gh` goes by the folder. Squash & Merge, Close, Comment and Submit Review act on that repository's pull request, and the page says that the other one was merged. The details and the diff are the wrong one's too.
- **Fix:** no folder means no call: say that the repository isn't here. The first project only stands in for a pull request that names neither a repository nor a project. Compare names in any case, and `repoIdentity` without its `remote:` and host.
- **Repeat:** with two projects on GitHub that both have a pull request 7: load both, remove the second project, open its number 7 and press Close PR.
- **Test:** "a pull request whose repository isn't here is left alone, and so is the first project's with its number" in `app/ui/pages/carry_tests.blood`.
- **Status:** 4fefe12

### 121. What is written about one pull request or issue goes to the next
- **Where:** `internal/ui/pages/pulls.go:47` and `:59` to `:61` (`ChatPromptDraft`, `CommentDraft`, `ReviewDraft`, `ReviewEvent`), `internal/ui/pages/issues.go:37` (`CommentDraft`): one of each for the whole page.
- **What happens:** words written about #7 stand in the field of #8 and are sent there. "Approve" stays chosen too, also after it was sent: a remark on the next pull request goes out as an approval. An answer empties the field whatever it holds by then, so words written while it was on its way, or about another one, are lost.
- **Fix:** keep them by pull request and by issue. Go back to "Comment" once a review is out. Empty the field only if it still holds what was sent.
- **Repeat:** open a pull request, choose Approve, go back, open another one, write a question and press Submit Review.
- **Test:** "words and a verdict stay with their pull request" and "a comment stays with its issue, and with what was written since" in `app/ui/pages/carry_tests.blood`.
- **Status:** 4fefe12 for pull requests, 7d5a0fc for issues

### 122. A comment on a file doesn't say which file
- **Where:** `Comment` at `internal/daemon/runtime/git/pulls.go:637`, which drops `Path`, `Line` and `Side`.
- **What happens:** the diff's field says "Leave a review comment on a.go...", and the toast "a.go on #7". GitHub gets a general comment with the words alone. The MCP tool `pr_comment` takes a path, a line and a side, and drops them as well. Comments that others leave on files never show in Nova: `Comments` at `:538` reads only the general ones, though the tool `pr_comments` promises both.
- **Fix:** with a path, post to `repos/OWNER/REPO/pulls/N/comments` for the newest commit, on the line and side given, or on the whole file (`subject_type`). The repository is taken from the pull request's address, since `gh api` alone takes a fork's own. If GitHub refuses the line, the call fails, says so, and posts nothing elsewhere; so does a line without a path. `pr.comments` reads both kinds.
- **Repeat:** write "Why?" about a file in the Diff tab and look at the pull request on GitHub.
- **Scenario:** `bugs/122-comment-on-a-file` in `conformance/`
- **Test:** "a comment on a file or a line becomes one on GitHub too, or none" and "pull request operations through a fake gh" in `app/git/github_tests.blood`.
- **Status:** 6f74fab; the Overview names the file and the line since 1307edd

### 123. Asking about a pull request takes it from the thread that made it
- **Where:** `internal/ui/pages/pulls.go:1636`: `LinkedThreadID = created.ID`.
- **What happens:** "Open in Thread" makes the new thread the pull request's own. Until the list is loaded again, Autopilot, Auto-Review and Recheck on the page mean that thread, which works on another branch, and "Open Linked Thread" no longer leads to the one that made the pull request.
- **Fix:** link the new thread only to a pull request that has none.
- **Repeat:** open a pull request that a thread made, press Open in Thread, go back and turn on Autopilot: `pr.autopilot.set` has the new thread's ID.
- **Test:** "a chat about a pull request leaves it with the thread that made it" in `app/ui/pages/carry_tests.blood`.
- **Status:** 4fefe12

### 124. Comments, runs and pull requests that come later don't show
- **Where:** `CommentsFetched` (`internal/ui/pages/issues.go:187`), `DetailFetched` (`pulls.go:282`), `RunsFetched` (`automations.go:156`); `refreshTable` at `cmd/nova/backend.go:1878` and `:1896`, which reads the lists only.
- **What happens:** the comments of an issue or pull request, its checks, and an automation's runs are loaded once for as long as the app runs. A failed load counts as one too: the page says nothing, and the comments never come. What an agent comments doesn't appear, a run stays "running" until Refresh, and a pull request that an agent opens is missing. The hub does tell of comments on issues, of runs and of new pull requests.
- **Fix:** load them again when the hub says so, when the event stream starts again, and when an issue, automation or pull request is opened (a pull request, which costs three calls of `gh`, after 30 seconds).
- **Repeat:** open an issue and have an agent comment on it with `issue_comment`.
- **Test:** "comments that came since are loaded, and a load that failed is tried again", "a pull request opened again later is asked about again", "a pull request that an agent opens is listed without Refresh" and "the runs of the open automation follow the hub" in `app/ui/pages/carry_tests.blood`.
- **Status:** 047298c, and 4fefe12 for a pull request opened again

### 125. A new automation can be overwritten with another one
- **Where:** `internal/ui/pages/automations.go:775`: `EditingID.Set(created.ID)`.
- **What happens:** the answer to Save Automation makes the editor that of the new automation, whatever it shows by then. If another automation was opened meanwhile, its fields stand there, and the next Save writes them over the new one.
- **Fix:** only when the editor still shows the one that was sent.
- **Repeat:** with a slow hub, save a new automation and click another one in the list at once; then press Save Automation.
- **Test:** "a new automation that is slow to come doesn't take over the editor" in `app/ui/pages/carry_tests.blood`.
- **Status:** 7eec28a

### 126. Saving an automation undoes Pause, and does nothing for one that is gone
- **Where:** `toggleAutomation` (`internal/ui/pages/automations.go:816`) and `saveAutomationDraft` (`:782`).
- **What happens:** Pause in the list leaves the open editor's switch on, so its next Save turns the schedule on again. For an automation that was deleted meanwhile, by an agent or in another window, Save finds nothing, says nothing and keeps nothing.
- **Fix:** Pause and Enable set the editor's switch too. Say that the automation is gone, and let Save make a new one of what is written.
- **Repeat:** open an automation that is on, press Pause in its row, change the prompt, save.
- **Test:** "Pause in the list holds when the open editor is saved, and one deleted elsewhere can be saved anew" in `app/ui/pages/carry_tests.blood`.
- **Status:** 7eec28a

### 127. A link to an issue or automation doesn't lead there again
- **Where:** `internal/ui/pages/issues.go:258` (`LastRouteID`), `:739` and `:989` (opening one from the list or board); `Navigate` at `internal/ui/state/routes.go:421`.
- **What happens:** a link or the palette takes a tab to `NOVA-12`. Another issue opened from the list shows in the panel, but the tab is still `NOVA-12`: the title says so, and a link to `NOVA-12` does nothing.
- **Fix:** in such a tab, opening an issue goes to that issue's own place, and closing an automation back to the list, as closing an issue does.
- **Repeat:** jump to an issue with ⌘K, click another one, and jump to the first again.
- **Test:** "a link leads to its issue again after another was opened, and to its automation after it was closed" in `app/ui/pages/carry_tests.blood`.
- **Status:** 7d5a0fc for issues, 7eec28a for automations

### 128. Threads disappear with their folder, and filters outlive what they filter by
- **Where:** `renderThreadsDirByFolder` at `internal/ui/pages/threads.go:695`; the filters at `:91` and `issues.go:287`, of which only the project's and the state's are cleared; `ResetForHubSwitch` at `internal/ui/state/hubs.go:158`, which leaves the pages alone.
- **What happens:** after a folder is deleted, the hub reports only the folder, and its threads keep the old one until the threads are loaded again. Meanwhile they are missing from Threads by folder, and their rows show the folder's ID. A filter by a folder, tag or label that is gone, or by a provider of the hub one has left, hides everything and shows an ID.
- **Fix:** such threads are "Unfiled", as those of a removed project are "Scratch". A filter goes with what it filters by, and all of them with the hub.
- **Repeat:** Threads, Folders; delete a folder with threads in the sidebar.
- **Test:** "threads of a folder that is gone are unfiled, and a filter goes with its folder or tag" and "another hub has none of the filters, choices and words of the last one" in `app/ui/pages/carry_tests.blood`.
- **Status:** d4611f7, 047298c

### 129. What was just made can be in the list twice
- **Where:** `internal/ui/pages/issues.go:1576` and `automations.go:774`, which put the answer in front of the list without looking.
- **What happens:** the hub also reports the new issue or automation, and the list is read again. If that comes before the answer, it is there twice until the next change.
- **Fix:** replace one with the same ID.
- **Test:** "what was just made is in the list once, whoever told of it first" in `app/ui/pages/carry_tests.blood`.
- **Status:** 7d5a0fc for issues, 7eec28a for automations

### 170. New Issue is always for the first project
- **Where:** `internal/ui/pages/issues.go:1554`: `st.Projects[0].ID`.
- **What happens:** the dialog doesn't say or ask which project the issue is for, and an issue can't be moved later. The code (`NOVA-12`) comes from the project. The same as 44 for pull requests.
- **Fix:** choose the project in the dialog, or none (the user decided for it). Until then it is that of what is open beside the dialog, of the last thread, the one used last, or the first.
- **Test:** "a new issue is for the project one is in, for another that is chosen, or for none" in `app/ui/pages/carry_tests.blood`; the journey `choose_the_project_of_a_new_issue`
- **Status:** 48bac2d

### 171. Edits of a description or an automation are lost by opening another
- **Where:** `internal/ui/pages/issues.go:741` and `:991` (`EditingDesc.Set(false)`); `loadAutomationDraft` at `automations.go:709`.
- **What happens:** a click on another issue drops the description that is being written, and a click on another automation, New Automation or the editor's close button drops what was changed there. Nothing asks.
- **Fix:** for an issue, keep the text and show the editor again when the issue comes back; Cancel is there to drop it. An automation's editor has no Cancel, so it asks before edits are left (save, discard or cancel), and never without edits. After Save it goes on once the hub has them.
- **Repeat:** press Edit in an issue, write, click another issue and come back.
- **Test:** "a description that is being written waits while another issue is open", "another automation opens at once, and with unsaved edits after a question" and the four tests after it in `app/ui/pages/carry_tests.blood`; the journey `an_edited_automation_asks_before_it_is_left`.
- **Status:** 7d5a0fc for issues, cbde080 for automations

### 172. Refresh diff says nothing when it fails
- **Where:** `internal/ui/pages/pulls.go:371`: `DiffError` shows only where there are no files.
- **What happens:** the old diff stays, and looks like the newest.
- **Fix:** say it in a toast.
- **Repeat:** open a diff, cut the network, press Refresh diff.
- **Test:** "a diff that can't be refreshed says so, and stays" in `app/ui/pages/carry_tests.blood`.
- **Status:** 4fefe12

### 250. New file with the name of one that is there empties it
- **Where:** `createFn` in `internal/ui/panes/files.go:344`, which calls `fs.write` with an empty text and no `expectedSha`.
- **What happens:** the daemon replaces the file by an empty one, without a question and without a word. The tree shows folders four deep only, so the name often can't be seen to be taken.
- **Fix:** read the file first, and write only when the hub answers `not_found`; open the one that is there. A flag for `fs.write` that refuses to replace would close the moment in between too.
- **Repeat:** in Files press New, type `README.md` and press Create.
- **Test:** "a new file with the name of one that is there opens that one, and writes nothing" in `app/ui/panes/carry_tests.blood`
- **Status:** 406e463

### 251. Commit, Push and Create PR can hit another machine or repository
- **Where:** `diffGitTargetFor` in `internal/ui/panes/diffs.go:100` and `workspaceRootForThread` in `manager.go`, whose last resort is the first project.
- **What happens:** two cases. A thread of this Mac has no `hostId`, so it takes that of the first project: if that one is on another machine, the diff, the commit and the push go there, with a path of this Mac. A thread whose project was removed takes the first project's folder and default branch: what is uncommitted there is committed and pushed. The daemon prefers the path and the machine it is given to those of the thread it is given as well.
- **Fix:** never fill in from another project. Leave out what isn't known; the daemon then goes by the thread, or refuses.
- **Repeat:** make a project on another machine the first one, open Diffs in a thread of a project of this Mac.
- **Test:** "a commit, a push and a pull request stay on the thread's machine and in its project" in `app/ui/panes/carry_tests.blood`
- **Status:** ef9c196

### 252. A review that couldn't be sent is lost
- **Where:** `sendReviewComment` in `internal/ui/panes/manager.go:647`, called at `diffs.go:1101` and `:1526`.
- **What happens:** the comments leave the queue and stand in the diff as sent, and "Review sent" shows, before the hub has answered. If it refuses, a second notice says "Comment failed", and every comment has to be written again. Only for a machine that sleeps is the text kept.
- **Fix:** put the comments back in the queue, and say that they were sent once they were.
- **Repeat:** stop the daemon, queue two comments and press Send Review.
- **Test:** "a review that the hub refuses waits to be sent again", "a comment that the hub refuses waits in the review" in `app/ui/panes/carry_tests.blood`
- **Status:** ef9c196

### 253. Todos jump back, or look saved when they aren't
- **Where:** `persistThreadTodos` in `internal/ui/panes/overview.go:335`.
- **What happens:** each change sends the whole list on a goroutine of its own. The answer to an older one replaces the newer list on screen, and if the two cross on the way the hub keeps the older one. A refused change stays on screen until the thread is loaded again.
- **Fix:** send one list after the other, the latest last; take a refused change back.
- **Repeat:** check two todos quickly over a slow connection.
- **Test:** "todos are saved one after the other, and an older answer doesn't undo a newer change", "todos that couldn't be saved go back to what they were" in `app/ui/panes/carry_tests.blood`
- **Status:** 998ee3d

### 254. An answer to a task that couldn't be sent is lost
- **Where:** `sendFn` in `renderNestedThreadPane`, `internal/ui/panes/aux_panes.go:430`.
- **What happens:** the field is emptied before the hub has answered, and a refusal only shows a notice.
- **Fix:** put the text back, before what was typed since.
- **Repeat:** stop the daemon and answer in a Task tab.
- **Test:** "an answer to a task that the hub refuses comes back to its field" in `app/ui/panes/carry_tests.blood`
- **Status:** ef9c196

### 255. A project's setup that failed is called completed
- **Where:** `runSetupAgain` in `internal/ui/panes/aux_panes.go:91`.
- **What happens:** the daemon answers `project.setup.run` without an error when a script fails, with `lastStatus` `failed`. The pane says "Setup completed" beside its own chip "failed".
- **Fix:** go by `lastStatus`.
- **Repeat:** give a project the install script `false` and press Run Setup again.
- **Test:** "a setup whose script failed isn't called completed" in `app/ui/panes/carry_tests.blood`
- **Status:** 998ee3d

### 256. Pull requests never come once `gh` wasn't signed in
- **Where:** `Stopped` in the poll of `internal/ui/panes/overview.go:1084` and `:1130`.
- **What happens:** if `gh` is missing or signed out as the first Overview of a project shows, that project isn't asked for again until the app is started anew or a pull request is made in it, and the card says that none is linked to the branch.
- **Fix:** ask again when an Overview comes into view, at most once a minute.
- **Repeat:** sign out of `gh`, open an Overview, sign in and look at it again.
- **Test:** "the pull requests come once gh is signed in, when the Overview is looked at again" in `app/ui/panes/carry_tests.blood`
- **Status:** 998ee3d

### 257. A long text file is cut off without a word
- **Where:** `loadFileContent` in `internal/ui/panes/files.go:813`, which reads `truncated` for binary files only.
- **What happens:** the daemon sends the first 1 MiB of a text. The tab shows that as the whole file and lets the user edit it, but every save is refused as a conflict, as the checksum is that of the part.
- **Fix:** say that only the beginning shows, and don't let it be edited.
- **Repeat:** open a log of 2 MB from Files, change a line and save.
- **Test:** "a file that came cut off says so and can't be changed" in `app/ui/panes/file_tests.blood`
- **Status:** be3c1ce

### 258. Reconnect leaves the running shell behind
- **Where:** the button `shell-restart` in `internal/ui/panes/shell.go:698`, which forgets the session for Reconnect as for Restart.
- **What happens:** after the connection to the hub broke, the shell goes on in the daemon with what runs in it. Reconnect starts a new one in the same folder, and there is no way back to the first.
- **Fix:** attach to the same session when only the connection ended.
- **Repeat:** run something long in a shell of a remote hub, cut the network for a moment and press Reconnect.
- **Test:** "Reconnect after a broken connection goes back to the shell that still runs; Restart starts a new one" in `app/ui/terminal/terminal_tests.blood`
- **Status:** 54746d6; 8499bce for Reconnect while the hub is still out of reach, and for a command sent from the chat, which both gave up the shell

### 259. Comments on a diff stay at line numbers that have moved
- **Where:** `diffCommentItem` in `internal/ui/panes/diffs.go:21`, whose lines are the viewer's (`:273`).
- **What happens:** a comment and the one being written keep the viewer's line numbers. After Refresh, a commit or a change of scope the viewer has other lines: the card shows under another line, and a draft names and quotes lines the user didn't choose. Comments already queued still name the right lines.
- **Fix:** keep the file's lines, and look up the viewer's in the new diff. Where they aren't in it, show the comment at the top.
- **Repeat:** write a comment in Uncommitted, change to PR Preview, and send it.
- **Test:** "comments keep the file's lines when the diff is loaded again with others around them" in `app/ui/panes/carry_tests.blood`
- **Status:** ef9c196

### 260. A tab on a pull request or an issue can show another one, and a Captain without issues shows everybody's
- **Where:** `findPR`, `findIssue` and `renderCaptainIssues` in `internal/ui/panes/aux_panes.go:460`, `:594` and `:680`. The same kind as 20.
- **What happens:** when the one a tab names is gone, or isn't loaded, the pane shows the thread's own under the other one's tab title. "Captain Issues" of a Captain who has none lists all issues of all projects, with their count.
- **Fix:** fall back to the thread's only when the tab names none; show the empty state both have.
- **Repeat:** open an issue in a pane, delete it, and have another one linked to the thread.
- **Test:** "a tab on a pull request or an issue that is gone doesn't show another one" in `app/ui/panes/carry_tests.blood`, "a pull request, an issue and a Captain's issues lead to their pages" in `app/ui/panes/linked_tests.blood`
- **Status:** 998ee3d

### 261. Dev servers that have stopped stay in the list of ports
- **Where:** `loadListeningPorts` in `internal/ui/panes/preview.go:845`, which ignores an empty list.
- **What happens:** Refresh keeps the ports of before once the last server has stopped.
- **Fix:** take the empty list as well.
- **Repeat:** start one server, open Preview, stop it and press Refresh.
- **Test:** "servers that have stopped leave the list of ports" in `app/ui/panes/carry_tests.blood`
- **Status:** 998ee3d

### 262. Refresh opens every folder in Files
- **Where:** `rebuildTree` in `internal/ui/panes/files.go:89`, which opens each folder that has something in it.
- **What happens:** folders the user shut are open again after Refresh and after a new file.
- **Fix:** open them all for the first list only.
- **Repeat:** shut a folder and press Refresh.
- **Test:** "folders the user shut stay shut when the tree is asked for again" in `app/ui/panes/carry_tests.blood`
- **Status:** 406e463

### 263. Preview shows this Mac's server for one on another machine
- **Where:** `selectPort` in `internal/ui/panes/preview.go:795`, which ignores `hostId` of a port.
- **What happens:** for a thread on another machine, or with a remote hub, the ports listed are that machine's, but their address is `127.0.0.1`: the pane, and Open in Browser, show whatever listens there on this Mac, or nothing.
- **Fix:** the user decides: carry the port over the connection to the hub, or at least say where the server runs and open nothing.
- **Repeat:** run a server in a thread on another machine and open Preview.
- **Test:** "a server on another machine isn't looked for on this Mac, and its address can be copied" in `app/ui/panes/carry_tests.blood`
- **Status:** b97d6c1 says where the server runs and gives its address to copy. Whether to carry the port over to this Mac is for the user to decide

### 264. A closed Shell tab goes on running, out of reach
- **Where:** `closeTerminal` in `internal/ui/panes/shell.go:206`, which only ends the connection. The daemon keeps a shell until it exits.
- **What happens:** closing the tab, or Restart, leaves what runs in the shell, such as a dev server that holds its port. Nothing in the app lists it or can end it. Each also takes one of the 32 terminals the daemon allows (`MaxTerminals` in `internal/daemon/runtime/pty/manager.go:35`), so after the 32nd closed tab no shell opens any more until the daemon starts again.
- **Fix:** as the user decided: end the shell (`terminal.close`) with its tab, with Restart and with its thread, after a question that names what runs in it (`foreground` of `terminal.list`, which the original declares and never fills). `terminal.close` has to reach the shell's whole session, not only its own process group as `terminateProcessGroup` does: a server started with `&` survives otherwise. Quitting, or a crash, leaves shells running: when a thread shows first, ask the daemon for its shells that nobody has open (`viewers` of `terminal.list` here) and give each a tab. For a machine whose daemon doesn't tell, the window remembers its own when it quits (`nova.terminals.v1` in `preferences.json`). A shell asked for in a thread that is still being made waits until the thread has its ID and folder; the original starts it in another folder and then loses it. When 32 are kept, forget the one that ended first; when 32 run, say what to do.
- **Repeat:** run `sleep 1000` in a Shell tab and close the tab.
- **Test:** `app/ui/terminal/ending_tests.blood`; "ending a shell ends what runs in it, also in the background, and nothing that left its session" and the tests beside it in `app/ptyhost/ptyhost_tests.blood`; "daemon: a deleted thread's shells end, and no others" in `app/server/shells_gone_tests.blood`
- **Status:** e985fa5, and 65b6905 for a program in front that ignores the hangup; tried in the VM. Closing a tab, its pane, Restart and deleting the thread end the shell. Shells of a Nova that doesn't fill `foreground`, as the original's, are always asked about, since it can't tell whether something runs

### 265. Files more than four folders deep can't be opened from the tree
- **Where:** `loadFilesTree` in `internal/ui/panes/files.go:154`, which asks for a depth of 4 once.
- **What happens:** a folder on the fourth level looks empty, and the filter doesn't find what is under it.
- **Fix:** ask for a folder's content as it is opened. For the filter see 267.
- **Repeat:** make `a/b/c/d/e.txt` and open `d` in Files.
- **Test:** "a folder deeper than the hub lists at once is asked for as it opens, and again after a refresh" in `app/ui/panes/carry_tests.blood`
- **Status:** 406e463

### 266. Closing or reloading a file tab drops what wasn't saved
- **Where:** Reload in `renderFile`, `internal/ui/panes/files.go:1213`, and closing a pane tab, which only shows a dot for it.
- **What happens:** the text is gone without a question. The same kind as 36.
- **Fix:** ask: save, discard or cancel. Save only over the version that was read.
- **Repeat:** type into a file, and close its tab.
- **Test:** "Reload asks before it takes the place of unsaved text, and saves only over what was read" and the two after it in `app/ui/panes/carry_tests.blood`; "a tab or pane with unsaved text closes after the question about it" in `app/ui/tile/tile_tests.blood`; the journey `a_file_tab_with_unsaved_text_asks_before_it_closes`
- **Status:** 7f635c2

### 267. The filter in Files misses files in deep folders
- **Where:** `renderFiles` in `internal/ui/panes/files.go:420`, which looks only at the entries that `loadFilesTree` (`:154`) asked for, four levels deep.
- **What happens:** "No matching files" for a file that is there, deeper down. `@` in the composer finds it.
- **Fix:** ask the hub (`search.files`, as `@` does) and add what it finds to what the tree has.
- **Repeat:** make `a/b/c/d/e/deep.go` and type `deep` into the filter.
- **Test:** "the filter finds files in folders that nobody has opened" in `app/ui/panes/carry_tests.blood`
- **Status:** b97d6c1

### 268. Quitting drops what is half written on the pages
- **Where:** `NewTitle` (`internal/ui/pages/issues.go:48`), `CommentDraft` (`:37`) and their like for pull requests and in the panes are kept in memory only; `OnBeforeQuit` at `cmd/nova/gui.go:548` doesn't look at them. The same kind as 36.
- **What happens:** the dialogs for a new issue and pull request keep their text while they are closed, but quitting drops it without a word. So it does with a comment on an issue, an edited description, a comment, a review or a question about a pull request, a review queued in Diffs, a commit message there, and an answer to a task.
- **Fix:** ask before quitting. Save makes the issue or pull request if it has a title, posts the issue's comment and saves the description. What goes to GitHub or to an agent isn't sent half written: there is only Discard and Cancel.
- **Repeat:** press New Issue, type a title, press Escape and quit.
- **Test:** the three that begin with "quitting asks about" in `app/ui/pages/carry_tests.blood`, "a review and an answer that weren't sent are asked about, and can't be saved" in `app/ui/panes/carry_tests.blood`, "what can't be saved is only given up or gone on with, and Save asks again about it" in `app/ui/state/unsaved_tests.blood`; the journey `typed_text_is_asked_about`
- **Status:** efa5b48

### 140. A chat whose messages can't be loaded looks like a new one
- **Where:** `maybeLoadHistory` in `internal/ui/thread/timeline.go:294`: `HistoryError` is kept and never shown.
- **What happens:** after three failures the thread says "Start the conversation" with no reason and no way to ask again, until the connection breaks and comes back or the thread is opened anew.
- **Fix:** say that the messages weren't loaded and why, with a button that tries again.
- **Repeat:** open a thread while `message.list` fails, for instance one on a host that doesn't answer in time.
- **Test:** "messages that can't be loaded say so, and can be asked for again" in `app/ui/thread/timeline_tests.blood`
- **Status:** 56a8db9

### 141. Messages from before the last 200 can't be reached
- **Where:** the only "Load earlier messages" is in `renderTOCPanel`, `internal/ui/thread/chat_toc.go:532`. Its rail needs three messages of the user among those loaded, and a pane 600 points wide.
- **What happens:** a chat ends at its 200th message from the end as if it began there. An agent that works long on two questions fills 200 messages, and then there is no rail; the same in a narrow pane.
- **Fix:** the button also stands above the first message that is here.
- **Repeat:** a thread with 250 messages, two of them the user's. Scroll up.
- **Test:** "earlier messages can be loaded where the messages begin, without the contents at the side" in `app/ui/thread/timeline_tests.blood`
- **Status:** 56a8db9

### 142. A link to an older message does nothing, and jumps there later
- **Where:** the effect on `PendingMessageJumpFor` in `internal/ui/thread/timeline.go:462`: it waits until the message is among the rows.
- **What happens:** a search result or a link names a message from before the last 200, or one that an edit has replaced. The thread opens at its end and nothing is said. The wish stays: once the user loads earlier messages, the chat jumps there while they read something else.
- **Fix:** load pages until the message is there. If it isn't in the thread, say so and forget it.
- **Test:** "a link to a message that isn't loaded yet loads as far back as it, or says that it is gone" in `app/ui/thread/timeline_tests.blood`
- **Status:** 56a8db9

### 143. "Load full output" brings the first 64 KB, and takes the end away
- **Where:** `loadFullToolOutput` in `internal/ui/thread/timeline.go:3099` asks once, without a limit, and passes over `nextOffset` and `eof`. The daemon answers with 64 KB (`defaultToolOutputReadLimit` in `internal/daemon/store/journal.go`).
- **What happens:** of a long build the start replaces what was on screen, the end with the error, and the button is gone as if that were all. If the call fails, the button goes too and nothing is said.
- **Fix:** ask until `eof`. The port shows 32 KB of the start and 96 KB of the end of a very long output, and says how much is left out. After a failure the button stays, and a notice says why.
- **Repeat:** have an agent run `seq 1 50000`, open the output, press "Load full output".
- **Test:** "the full output of a tool is all of it, and of a very long one the start and the end" and "the full output of a tool that can't be loaded says so, and can be asked for again" in `app/ui/thread/timeline_tests.blood`
- **Status:** 56a8db9

### 144. A visual that couldn't be loaded once stays so
- **Where:** `LookupContent` in `internal/ui/visuals/runtime.go` and `fetchAndDecode` in `image_view.go` keep the error like a result. `serveViewHTML` in `protocol.go` answers a page with an error text that its transparent page hardly shows.
- **What happens:** the hub is away for a moment while a widget, an image or a page comes into view. Widgets and images show the error until 24 or 32 others have pushed it out or the app is started again; the page is an empty space.
- **Fix:** ask again when it comes into view again or its source is opened. A page says why, with the button that activates it.
- **Test:** "a visual's file that couldn't be loaded is asked for again as it comes into view" in `app/ui/visuals/visuals_tests.blood`, "a page whose source can't be loaded says so, and is asked for again" in `app/webvisual/views_tests.blood`. Images were right in the port already (`want_picture`).
- **Status:** 0259b48 and, for widgets in the chat, 56a8db9

### 145. Loading earlier messages fails without a word
- **Where:** `loadOlderThreadHistory` in `internal/ui/thread/chat_toc.go:623`.
- **What happens:** "Loading earlier messages…" turns back into the button, and that is all.
- **Fix:** a notice with the reason.
- **Test:** "earlier messages that don't come say why, and can be asked for again" in `app/ui/thread/timeline_tests.blood`
- **Status:** 56a8db9

## Found by reading Settings line by line

### 150. Seven settings do nothing
- **Where:** `internal/protocol/models.go:1372` to `:1440`. Nothing in `internal/daemon` or `cmd` reads `userEmail`, `gitSign`, `branchPrefix`, `titlePrompt`, `worktreeFolder` or `compactAtOverrides["archive_idle_days"]`; `userName` is only the author of comments (`pages/issues.go`, `pages/pulls.go`).
- **What happens:** Settings takes and saves them, says "Saved", and nothing changes: commits aren't signed with "Sign commits" and have git's own name and address, new branches keep their prefix, titles ignore the instructions, worktrees stay in the usual folder, and idle threads are never archived.
- **Decided** by the user on 25 December:
  - **Title instructions and Archive idle threads** are gone from Settings, and nothing of them runs. What was saved of them stays in the data, unread.
  - **Branch prefix** takes the place of `glitched-nova/` for new worktrees whose branch nobody has named. Subagents keep `nova/`, which can't be chosen. A prefix that git could make no branch of is refused in the field and by the daemon. Where a branch is in its way (`ada` and `ada/fix`), the usual prefix is taken, and the step of the launch and a message in the window say so. It is saved only with its button, never half typed along with another switch.
  - **Name and email** go to git as `user.name` and `user.email`, each only where git knows none for that repository from its configuration or the environment. That is for commits that Nova makes: from the Diffs pane, a subagent's pull request and the autopilot's fixes. Agents that commit by themselves aren't touched.
  - **Sign commits** signs what is committed from the Diffs pane, on the machine of the thread; the page says that agents' commits aren't covered. Key, form and program come only from the user's and the system's git configuration, as an agent can write the repository's. Without a key, or with a passphrase that can't be asked for or that nobody gives in three minutes, nothing is committed, and the message says what to do; the changes are staged then. A machine whose Nova can't sign isn't asked (`git.commit.sign` in its capabilities), and one that doesn't say that it signed is told of. With the switch off git does what its configuration says, as before: also a repository's own `commit.gpgSign`, with the key it names.
  - **Worktree folder:** new worktrees go there; those that are there stay where they are and are still found. The daemon looks at a folder before it is saved: a full path, not a link, not in a repository or in Nova's own data, and it can be made and written to.
    - What the user has there is never taken for Nova's. Nova marks the worktrees it makes, in git's own folder of each (`nova`, with the place and the repository), and reuses and deletes only those; older ones get the mark by the rows of its database. Beside anything else a new one is called `fix-2`, and next to a repository of that name the folder is `<name>-worktrees`.
    - The folder has a mark too (`.nova-worktrees`), which is looked for before anything is made or forgotten. Without it a launch fails and says that the disk may not be connected; nothing goes to the main disk instead. Typed again, the folder is set up anew. `git worktree prune` is never run, as it would forget all worktrees on a disk that is away. `git gc` still does so after three months.
- **What there was to think of:**
  - **Sign commits:** `-S` on `git.commit`, which only the Diffs pane calls; agents commit by themselves and wouldn't be signed. git obeys `commit.gpgsign` of the user already, so the switch matters only without it. Without a key every commit fails. A passphrase can't be asked for: the daemon has no terminal, so it needs a pinentry with a window, or `ssh-agent`, whose address a daemon started by launchd may not have. The error has to be shown as it is.
  - **Git email and name:** `-c user.name=… -c user.email=…` on the same call. It would win over what a repository sets for itself, so a work address could end up in a private project or the other way round. Better only where git knows none. Agents would need `GIT_AUTHOR_*` in their environment, with the same doubt.
  - **Branch prefix:** in the place of `glitched-nova/` in `internal/daemon/runtime/git/worktree.go:164`. Subagents have `nova/` of their own (`subagent_git.go:86`). The text has to be a valid start of a branch name, and a prefix `x/` fails in a repository that has a branch `x`. Branches there are keep their names.
  - **Worktree folder:** in the place of `{data}/worktrees`; the variable `NOVA_WORKTREES_DIR` does that already at the start. Existing worktrees must stay where they are: git and the database have their full paths, and agents work in them. Three checks take `worktrees/` in the data folder for the only one (`workspace/fs.go:185`, `handlers_threads.go:3219`, `skills/overlay.go:85`): without a change there an agent couldn't read its own files. Rift needs the folder on the volume of the repository. The path is the hub's, not this Mac's.
  - **Title instructions:** titles come from a rule that shortens the first message, without a model, so there is nothing to instruct. It would take a call to a model for each new thread: it costs, takes seconds, and sends the message to that provider once more. The rule would stay for when it fails.
  - **Archive idle threads:** once a day, `thread.archive` for what was settled longer ago. Left out must be: a thread that runs, waits for an answer, has messages queued or an open question, is pinned or a Captain or in one's crew, or has uncommitted changes in its worktree, since archived threads are out of sight. The page shows 30 also when nothing was ever saved, so only a saved number may count; and who saved one long ago would see a hundred threads go on the first day, so it should say what it did, with a way back.
- **Repeat:** turn on "Sign commits (GPG / SSH)" and commit from Nova: `git log --show-signature` shows none.
- **Test:** "150: …" in `app/ui/settings/settings_tests.blood` and `app/ui/state/calls_tests.blood`; `app/protocol/branch_prefix_tests.blood`, `app/git/branch_name_tests.blood`, `app/git/commit_by_tests.blood`, `app/git/signing_tests.blood`, `app/git/worktree_folder_tests.blood`; "a commit on another machine is signed there, or the user hears that it isn't" in `app/server/other_hosts_tests.blood`; the journeys `a_prefix_and_an_author_of_ones_own`, `signed_commits` and `a_worktree_folder_of_ones_own`
- **Status:** 4b0dd97 for the two that are gone, 347f6bf for the prefix, fa51091 for name and email, 392aba1 for signing, 3883fab for the worktree folder

### 151. Saving Boat's settings drops the organization that pays
- **Where:** `internal/ui/pages/settings_boat.go:256` (the form begins empty) and `applyBoat` in `internal/daemon/sandbox/registry.go`, which deletes an organization that isn't sent.
- **What happens:** the hub never says which organization is saved, so after a restart the field is empty. Saving anything else in Advanced, such as the base URL, forgets the organization, and sandboxes are billed to the user's own wallet from then on.
- **Fix:** report `org` in the status of the credentials, and begin the form with it.
- **Repeat:** save an organization wallet, restart the app, open Manage > Advanced and press "Save settings".
- **Test:** "151: saving Boat's settings keeps the organization that pays" in `app/ui/settings/faults_tests.blood`; "151: the status of Boat says which organization pays" in `app/sandbox/secrets_tests.blood`
- **Status:** ebabe6c, 7de9136

### 152. The hub's preferences undo what isn't saved yet
- **Where:** `cmd/nova/backend.go:1935`: after every save the hub's hint has all preferences read and put in the place of those in the window (`ApplyPreferences`).
- **What happens:** what was typed in a field that waits for its Save button is lost when anybody saves a preference, on the phone for example. A switch turned while an older copy is on its way goes back, and the next save makes that last. Dragging the opacity slider with a hub far away jumps for the same reason.
- **Fix:** remember what the hub had, and keep every field that differs from it here. Read again if a save began or ended since the read was asked for.
- **Repeat:** with a slow hub, turn two switches in General within its round trip, then a third.
- **Test:** "152: what is typed or chosen meanwhile stays when the hub's preferences come" in `app/nova/live/live_tests.blood`
- **Status:** 1d0e4f1

### 153. Settings says "Saved" when nothing was
- **Where:** `internal/ui/state/thread_order.go:189` (`_, _ = s.Backend.UpdateSettings`), and `runRPC(…, nil)` for favorites (`pages/settings.go:2321`), the order of issue states (`:3023`) and a custom theme (`:978`).
- **What happens:** "Profile saved", "Saved" and the like show as the button is pressed. When the hub refuses or is gone, nobody says so, and the change is gone at the next start.
- **Fix:** say it, and take back what can be: a favorite, and an order.
- **Repeat:** stop the daemon, change the profile and press Save.
- **Test:** "153: …" in `app/ui/state/preferences_tests.blood` and `app/ui/settings/faults_tests.blood`
- **Status:** 1d0e4f1, 4e61b76

### 154. A code font size of 11 or 12 shows as 13
- **Where:** `internal/ui/pages/settings.go:1091`: `max(CodeFontSize, 13)`.
- **What happens:** the size is used, but Settings shows 13 when it is opened again.
- **Fix:** show the size, and 13 only when there is none.
- **Repeat:** choose 11, leave Settings and come back.
- **Test:** "154: a small code font size shows as it was chosen" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 155. What couldn't be loaded looks as if there were nothing
- **Where:** `fetchUsageSummary` (`pages/settings.go:3035`), `fetchEnvVars` and `fetchWorktrees` (`settings_projects.go:145`, `:167`), `scanImportCandidates` (`settings.go:2365`).
- **What happens:** when the hub can't answer, Settings says "No usage recorded yet", "No environment variables configured", "No active Nova worktrees" or "No local … sessions discovered yet". Refresh says nothing either.
- **Fix:** keep the error, and show it in that place.
- **Repeat:** open Usage & cost while the daemon is stopped.
- **Test:** "155: what couldn't be loaded isn't shown as nothing" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 156. A long import fails after 15 seconds, and a second one brings sessions twice
- **Where:** `pages/settings.go:2439` (the limit of every call) and `import.run` in `internal/daemon/server/handlers.go:700`, which reads the list of imported sessions once and saves it at the end.
- **What happens:** with many or long transcripts Settings says "Import failed". The call is cancelled with it: the sessions done so far are threads already, but the list isn't saved, so importing again brings them once more. In the port, whose daemon finished the first import, 40 sessions became 77 threads.
- **Fix:** give it time (half an hour), note each session as it is in, and let two imports share the work.
- **Repeat:** import some hundred sessions, and press Import again when it fails.
- **Test:** "156: daemon: an import nobody waits for any more is not made twice" in `app/server/given_up_tests.blood`; "156: an import may take its time" in `app/ui/settings/faults_tests.blood`
- **Status:** 7379959, 1e604c9

### 157. An address that was only tried counts as saved
- **Where:** `internal/ui/pages/settings_machines.go:533`: what Test answers becomes the provider's state.
- **What happens:** after Test with another Docker socket the provider shows as Configured, and New sandbox offers it, though nothing was saved. A typing error there makes a provider that works look broken.
- **Fix:** keep the answer only when it is the saved address that was tested.
- **Repeat:** Configure Docker, type the path of another socket and press Test.
- **Test:** "157: an address that was only tried isn't taken for a saved one" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 158. Unsaved setup scripts are lost by looking at another project
- **Where:** `reconcile` in `internal/ui/pages/settings_projects.go:105`.
- **What happens:** the drafts are one pair for all projects and start over with each. Scripts that another client saved don't show either: the page takes its old text for an unsaved change, and Save would put it back.
- **Fix:** keep the drafts by project, and let those nobody touched follow the hub.
- **Repeat:** change an install script, choose another project in the switcher and come back.
- **Test:** "158: scripts that aren't saved wait while another project is open" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 159. Deleting a sandbox or removing a machine asks nothing
- **Where:** `internal/ui/pages/settings_machines.go:1035` and `settings_machines_card.go:340`.
- **What happens:** one click on Delete ends a sandbox with everything in it. Remove forgets a machine with its token, and pairing it again takes a code from that machine. Deleting a worktree, removing a project or an account does ask.
- **Fix:** ask, as for a worktree.
- **Repeat:** press Delete beside a sandbox.
- **Test:** "159: a sandbox goes only after a yes, which says what goes with it" and "159: a paired machine is removed only after a yes; one without a token at once" in `app/ui/settings/faults_tests.blood`
- **Status:** 3ba46e8

### 190. A port that is no number is taken for the usual one
- **Where:** `addSSHMachine` in `internal/ui/pages/settings_machines_card.go:732`: `sshPort, _ := strconv.Atoi(…)`.
- **What happens:** a typing error such as `22o2` adds the machine with port 22, which then can't be reached, and nothing says why.
- **Fix:** refuse it, and say which field.
- **Repeat:** add an SSH machine with the port `22o2`.
- **Test:** "190: a port that is no number isn't taken for the usual one" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 191. Docker sandboxes offer Fork and Snapshot, which always fail
- **Where:** `internal/ui/pages/settings_machines.go:978` and `:1004`.
- **What happens:** the buttons show for every sandbox, and for Docker's the hub answers "docker does not support fork". The provider's capabilities say so beforehand.
- **Fix:** show them where the provider can do it.
- **Repeat:** press Fork beside a Docker sandbox.
- **Test:** "191: a Docker sandbox offers no fork or snapshot, which Docker's can't have" in `app/ui/settings/faults_tests.blood`
- **Status:** 4e61b76

### 192. A theme of one's own can't be changed or chosen again after a restart
- **Where:** `newSettingsPageState` in `internal/ui/pages/settings.go:172`: the form always begins with the same example.
- **What happens:** the hub keeps the themes, but nothing lists them. After a restart the card "Custom" shows the example's colors, also while the saved theme is in use. Changing one color there makes another theme without the rest, and after choosing a built-in theme there is no way back.
- **Fix:** begin the form with the theme in use, or the one saved last.
- **Repeat:** save a theme, restart, choose Rose Quartz, and try to go back.
- **Test:** "192: the theme saved before is there to be changed, and chosen again" in `app/ui/settings/faults_tests.blood`. Of several saved themes only one shows; a list would be something new
- **Status:** 1e604c9

### 193. Two shortcuts with the same keys: one stops working without a word
- **Where:** `internal/ui/pages/settings.go:1700`.
- **What happens:** New Thread can be given ⌘K. The palette keeps it, and New Thread has no keys that work.
- **Fix:** take them, as before, and say whose they are too.
- **Repeat:** rebind New Thread to `Cmd+K`.
- **Test:** "193: keys that another shortcut has already are said to be taken" in `app/ui/settings/faults_tests.blood`
- **Status:** 1e604c9

## Found by using the chat and reading Boat and the usage banner

Seen in the port, which had copied 221 and 222, and read in the original's code; none was tried in the original's running app.

### 220. Retry gives a Captain more rights than it has
- **Where:** `retryFailedThread` in `internal/ui/thread/timeline.go:2272` goes through `sendThreadMessage`, which sends every message to a Captain with full access (`:3609`).
- **What happens:** the daemon lets an agent create a Captain that may only ask (`captain.create` in `internal/daemon/server`). If its start fails, Retry starts it with full access, and it keeps that. Nobody chose that, and the access isn't shown for a Captain.
- **Fix:** the prompt of Retry names no permissions, so the daemon goes by the thread's own.
- **The same elsewhere:** what the user writes to such a Captain goes out with full access too, and so does Retry in the sidebar (`internal/ui/shell/sidebar.go:1190`). Decided on 25 December that nothing sent to a Captain may give it more than it has: number 137.
- **Test:** "a retry asks for no rights, also for a Captain: the hub gives the thread those it has" in `app/ui/thread/timeline_tests.blood`, "basics: a thread or a Captain that is asked again may do what it could before, and no more" in `app/orchestrator/basics_tests.blood`
- **Status:** 09834f8

### 221. The banner promises to go on after a limit that the daemon doesn't wait for
- **Where:** `willAutoResume` in `internal/ui/thread/ratelimits.go:101` leaves out `limitResumeMaxWait` of `internal/daemon/server/handlers_ratelimits.go:127`.
- **What happens:** "will resume automatically" stands there for a limit that ends in more than eight days. The daemon never planned that.
- **Fix:** the same eight days in the banner.
- **Left as it is:** the plan ends with the daemon, as the setting says. The banner of a window that stays open meanwhile goes on promising.
- **Test:** "resuming isn't promised when the hub waits no longer for a limit that is so far off" in `app/ui/composer/limit_tests.blood`
- **Status:** c27b26c

### 222. A widget shows "Widget payload unavailable" unless it is tiny
- **Where:** `truncatePreview(outputText, 500)` in `internal/daemon/provider/claude.go:2586` and its like for the other agents; `decodeVisualTurnJSON` in `internal/ui/state/turn_cards.go:485` reads only whole JSON.
- **What happens:** the answer of `show_visual` holds the whole widget, and the daemon keeps 500 bytes of it. What is left is no JSON, so the ID in front is lost with the rest, and the chat can't ask for the widget that the daemon has stored.
- **Fix:** read the whole members of an answer that was cut off, also inside the envelope of `tool_call` and in the `truncatedResult` it makes of more than 16,000 characters. The ID leads to the widget.
- **Repeat:** have Claude Code show a chart with a dozen categories.
- **Test:** "of a visual's result that was cut off, what came whole counts" in `app/ui/state/text_tests.blood`, "a widget whose result was cut off is loaded by its ID" in `app/ui/thread/timeline_tests.blood`; `a_chart_of_a_year` in `tools/control/features/long_chats.py`
- **Status:** 963aff0

### 223. A question from an agent never shows if another process used its number
- **Where:** `internal/daemon/provider/codex.go:1990` makes `codex_req_` and Codex's own number the request's ID, the Antigravity driver does the same with `acp_req_`, and Claude Code's name is taken as it is. `internal/daemon/orchestrator/engine.go:3704` stores it under that ID, a primary key, and ignores the error.
- **What happens:** Codex counts from the start in every process. The first question of a second thread, or of the same thread after a restart, has a number that is taken. No card shows, the agent waits for good, and the run stays `running`. An answer could also reach another process's question with the same number, such as one to a card from before a restart.
- **Fix:** the hub gives every request an ID of its own and keeps the agent's beside it, for the process that asked. If a request can't be stored, the agent is told no and goes on, and the chat shows a failed step that says why. Requests stored before keep their IDs.
- **Repeat:** let two Codex threads ask for permission, one after the other.
- **Test:** `app/orchestrator/request_ids_tests.blood`; `bugs/223-same-number-codex`, `-claude` and `-antigravity` in `conformance`.
- **Status:** fixed in `app/orchestrator`; the drivers still report the agent's own name

### 224. Every thread keeps its agent's process
- **Where:** a session ends only in `StopThread` with `Teardown`, that is when its thread is archived or deleted, and with the daemon (`internal/daemon/orchestrator/engine.go`).
- **What happens:** each thread one has written in has a Claude Code, Codex or Antigravity process that waits, for days if the daemon runs that long. In the long day of `tools/control/day.py`, 44 agents were waiting after three rounds, none of which had anything to do. How much memory a real CLI holds wasn't measured; the fakes hold next to none.
- **Fix:** end the process of an agent that had nothing to do for an hour, as at archiving, and resume the session with the next message. The user decided so. In the port `app/orchestrator/rest.blood` and `app/provider/rest.blood`.
  - It stays while there's a run, a question, a queued message, a compaction, or a subagent or crew thread at work; while Claude reports a background task or has set itself a time (`ScheduleWakeup`, `CronCreate`); and while anything the agent started still runs. A session that can't be resumed stays too. It's looked at again every ten minutes.
  - "Always allow" of Claude is Nova's own list, and goes along with the mode an approved plan led to, unless the thread's mode has changed. What only the CLI knows (Codex's and Antigravity's "for this session", a folder added in Claude) would be lost, so such a process stays.
  - The silent compaction before the cache expires ended the process too, with all that ran in it. It now holds to the same rules, and leaves out a thread whose process has to stay.
  - Not found: a program of macOS itself that has left both the agent and its process group, as the system hides its environment.
- **Repeat:** write in ten threads and look at the processes below the daemon. `NOVA_AGENT_REST_MS` shortens the hour.
- **Scenario:** `bugs/224-idle-*`
- **Test:** "resting: …" in `app/orchestrator/rest_tests.blood`, `app/provider/rest_tests.blood`
- **Counted:** three rounds of `tools/control/day.py` leave 48 processes waiting, 32 of them agents. With `--rest 150` instead of an hour 22 agents are left at the end of the day, as the earlier ones have rested, and none after the rest. An agent that uses its first tool within 0.2 s of starting stays, since its own helpers can't be told from what the tool started; only a fake is that quick.
- **Status:** 4ebfb83

### 225. Home's ribbon moves behind other windows
- **Where:** `Wave` in `internal/ui/theme/wave.go:135` asks for 30 frames a second whenever it is there. The light around the composer (`workingGlow` in `glitched.go:130`) asks `WindowActive` first.
- **What happens:** an app left on Home goes on drawing while one works in another. In the port, off the screen, that took about 8 % of a core, and 2 % in a thread at rest. How much of it falls away when the window is covered wasn't measured.
- **Fix:** let it rest in a window that isn't in front, as the light does.
- **Repeat:** leave the app on Home, work in another and watch its CPU.
- **Test:** "Home draws nothing behind another app, and its ribbon goes on from where it stood" in `app/ui/composer/home_tests.blood`
- **Status:** c71eeb6

### 226. What commands print is kept for as long as the app is connected
- **Where:** `CommandOutputs` in `internal/ui/state/state.go:3374`. Every piece that any command in any thread prints is added there, and only another hub empties it (`hubs.go:178`).
- **What happens:** the app's memory grows with all that the agents' commands print, also in threads that nobody opens.
- **Fix:** once there are more than 200, the oldest go. What a thread at work printed stays, and what is open in a chat. For the others the hub's preview shows, and "Load full output" brings all of it back.
- **Repeat:** have agents run builds all day and watch the app's memory. Read in the original's code; the port did the same.
- **Test:** "what commands printed is let go in time, but not what is open or comes from a thread at work" in `app/ui/thread/timeline_tests.blood`
- **Status:** 0f7d304

## Found by reading the composer line by line

Read in the original's code. The tests showed 160 to 166, 168 and 169 in the port, which had copied them; none was tried in the original's running app.

### 110. Compact doesn't compact anything
- **Where:** `CompactThread` in `internal/daemon/orchestrator/engine.go:1903`; in the port `app/orchestrator/compact.blood`.
- **What happens:** the Compact button and `/compact` store a message "Context compacted" and divide the thread's `usedTokens` by three. The agent isn't asked to do anything: its conversation is as long as before, the next turn costs as much, and the meter shows a third until the next turn's usage arrives.
- **Fix:** make it a run without a user's message, which the provider does, and store the note only when the provider says that it has compacted. The usage is the provider's.
  - Claude Code takes `/compact INSTRUCTIONS` as a message of its stream, and answers with `system`/`compact_boundary`. When it fails, `system`/`status` has `compact_result` "failed" and the reason in `compact_error`, and the turn's result may still be a success. The result's own `usage` is zero; what it took is the difference in `modelUsage`.
  - Codex has `thread/compact/start {threadId}`, without instructions. The answer is empty. A turn follows with an item of type `contextCompaction` (older: `thread/compacted`).
  - Antigravity offers `/compact`, but ACP has no word for "compacted": the prompt's end looks the same if nothing was done. The port says that it can't compact on request.
  - Refuse while a turn runs, before the agent has a conversation, and for a subagent, whose runs report to their parent. Never compact in a new session when the old one can't be resumed. Messages sent meanwhile wait in the queue, as neither CLI can take them into a compaction.
- **Repeat:** a thread with some turns; note the usage, press Compact, send "hi" and compare the usage after that turn.
- **Scenario:** `bugs/110-compact-*`, against stand-ins for the CLIs. No real CLI was asked: Claude Code's lines are from a recording of 2.1.285 in another client's tests, Codex's from its published schema.
- **Test:** "compacting: …" in `app/orchestrator/compact_tests.blood`, "… compacts on request, and says so or why not" in `app/provider/compact_tests.blood`; for the window "compacting is shown as asked for, not as done, and says what the hub says against it (110)" in `app/ui/composer/faults_tests.blood`
- **Status:** 65cadd0 and, for the window, ff8e270; its toast goes when the compaction is over (bb7d476), and a compaction brings no "Turn completed" and no sound, as it is no turn (b59c21e, f6ad553)

### 160. A message the hub doesn't take is gone
- **Where:** `sendThreadMessage` in `internal/ui/thread/timeline.go:3540`: only `if boat { st.SaveUnsentMessage(…) }` keeps the text.
- **What happens:** the draft is emptied as the message is sent. If the call fails, for an error of the hub, a dropped connection or after 20 seconds, the message is taken out of the chat and a toast says "Failed to send message". Unless the thread's machine is a boat.dev one, its text, files and linked threads are lost.
- **Fix:** save it for every thread, as for boat.dev machines; the composer brings it back once it is empty. After a timeout or a lost connection the hub may have the message all the same: look for it there first, in the thread and its queue, and give it back only if it isn't. The port looks four times in 33 seconds, never sends by itself, and goes by the words, the files, the messages known before and the hub's clock, since a message doesn't carry an ID of the client's.
- **Repeat:** stop the daemon with `kill -STOP`, send a long message, wait 20 seconds.
- **Test:** "a message the hub doesn't take comes back into the draft (160)" in `app/ui/composer/faults_tests.blood`; those of `app/ui/composer/doubts_tests.blood` for an answer that is lost
- **Status:** efef983; looking for it since 83f1ed8

### 161. A question's card turns into another one while it is read
- **Where:** `activeTakeover` in `internal/ui/thread/takeovers.go:42` and `ActiveIndex`: the card that shows is kept as its place in the list.
- **What happens:** with several requests waiting, one that is settled elsewhere or withdrawn moves the others up, and the card in view changes to the next one, also while an answer is being typed.
- **Fix:** keep the request's ID, and go by its place only once it is gone.
- **Repeat:** three requests wait in a thread, the second shows; answer the first in another window.
- **Test:** "a card stays while another request goes (161)" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 162. What the hub refuses shows as done
- **Where:** calls whose error nobody looks at (`runBackend(…, nil)`): `resolveRuntimeRequest` in `internal/ui/thread/takeovers.go:1025`, `stopActiveRun` and `compactThread` in `timeline.go:361` and `:372`, `cancelQueuedMessage` in `composer.go:1075`, `selectMode` in `access_fx.go:396`.
- **What happens:** each shows its result before the hub has answered, and a failure changes nothing. The agent waits for an answer that the user thinks was given; a thread looks stopped while its agent works on; the chat says "Context compacted" though it wasn't; a cancelled message is sent later; the composer shows "Ask for approval" while the run still has full access.
- **Fix:** take it back when the call fails, and say so. Don't quote the error of an answer: it can hold a credential.
- **Repeat:** as in 160, with each of the five.
- **Test:** the three tests with (162) in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 163. Without a project, `@` offers another project's files
- **Where:** the end of `composerWorkspaceRoot` in `internal/ui/thread/composer.go:2238`, which falls back to `st.Projects[0]`.
- **What happens:** on Home with "No project (Scratch)", or in a thread without a folder, `@` lists the files of the first project in the sidebar, maybe one of another machine. The agent can't find what is mentioned then. A path typed for an attachment is looked for there too.
- **Fix:** no folder without a project.
- **Test:** "files are looked for on the thread's machine, and nowhere without a project (163, 164)" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 164. `@` looks for files on the wrong machine
- **Where:** `ensureMentionSearch` in `internal/ui/thread/composer.go:2659` calls `search.files` without `hostId`, and keeps the answers by folder alone.
- **What happens:** in a thread on another machine the hub looks in its own folder of that path. It finds nothing, or offers files of another checkout.
- **Fix:** send the host's ID, as `git.branches` does, and keep the answers by machine and folder. Don't ask a machine that sleeps.
- **Test:** as 163
- **Status:** efef983

### 165. `/plan` in a Captain promises what isn't so
- **Where:** `case "/plan"` in `internal/ui/thread/composer.go:2983`; `sendThreadMessage` sends full access for every Captain.
- **What happens:** "Plan mode enabled. Agent will operate read-only until switched back." The Captain's next message goes out with full access as always.
- **Fix:** don't offer it there, and say why when it is typed.
- **Test:** "a Captain has no plan mode to promise (165)" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983; since f807b71, with 137, it says what that Captain may do

### 166. A skill without a text is named twice
- **Where:** `availableSlashCommands` in `internal/ui/thread/composer.go:2820` fills an empty description with "Apply skill X", which `formatSkillPrompt` (`:2862`) puts after "Apply skill X: ".
- **What happens:** the prompt reads "Apply skill Deploy: Apply skill Deploy".
- **Fix:** pass the skill's own description.
- **Test:** "a skill without a text of its own is named once (166)" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 167. Plan mode on Home ends by itself
- **Where:** `case "/plan"` in `internal/ui/thread/composer.go:2983` doesn't set `UserPickedPerm`; `computeComposerDefaults` (`:654`) then puts back the default permissions.
- **What happens:** after `/plan` on Home, the next change of projects, providers or preferences, or an answer of the hub, sets the permissions back without a word. The thread then starts with them, full access too, where the user asked for a plan.
- **Fix:** `cs.UserPickedPerm = true` in `/plan`, as `selectMode` does.
- **Test:** "Home starts from the preferences as they are, and forgets what the last launch ran with" in `app/ui/composer/faults_tests.blood` launches in plan mode
- **Status:** never in the port, whose `toggle_plan` sets `picked_access`

### 168. An open chat goes back to the model it had
- **Where:** `computeComposerDefaults` in `internal/ui/thread/composer.go:626` takes a thread's model, effort and speed only as the chat opens.
- **What happens:** when they are changed elsewhere, on the phone or in another window, an open chat still shows the old ones, and its next message sends them, which changes the thread back.
- **Fix:** take them over when the thread's change and nothing was picked here since.
- **Test:** "back in a thread, the composer runs with what the thread runs with now" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 169. A queued message that is sent now loses its files in the chat
- **Where:** `steerQueuedMessage` in `internal/ui/thread/composer.go:1029`, which copies the text alone.
- **What happens:** after "Send now" the message stands in the chat without its attachments until the hub's own copy comes.
- **Fix:** copy `qm.Attachments` too.
- **Test:** "a queued message that is sent now shows with its files (169)" in `app/ui/composer/faults_tests.blood`
- **Status:** efef983

### 200. After a break of the link, words of a reply stay missing
- **Where:** `ApplyMessageList` in `internal/ui/state/state.go:2237` keeps the longer of two streamed texts; `maybeLoadHistory` in `internal/ui/thread/timeline.go:294` reads the messages again when the connection is back, before `RunEventStream` has asked for the events again.
- **What happens:** the daemon doesn't replay streamed text. What it wrote while the link was down is missing in the text here, and what comes after is added to it: "one three four". A list that has the missing part is passed over when the text with the hole is longer. It stays so until the reply is complete, or a later list is longer. What is written between the list and the first new event is in neither.
- **Fix:** remember what came since the stream began again, and join the list's text and that where they overlap. Read an open chat's messages when the event stream has started (`EventStreamSeq`, which only the mobile app uses), not when the connection is back.
- **Repeat:** Have an agent on a remote hub write a long reply, and cut the network for some seconds.
- **Test:** "words that were written while the link was down come with the next list" in `app/ui/state/live_tests.blood`, and "a chat is read again when the events flow again, also when it was being read as they began" in `app/ui/thread/timeline_tests.blood`
- **Status:** b15daaa for the joining, 1260f70 for the chat's reading

### 201. A second question disappears for a moment
- **Where:** `refreshTable` for runtime requests in `cmd/nova/backend.go:1812`, which has the list replace what is there (`ReconcileRuntimeRequests` with `false`).
- **What happens:** an agent asks two things shortly after each other. The list read because of the first question doesn't have the second yet, and takes its card away. It comes back with the next list, or stays away if that fails.
- **Fix:** if the thread's requests changed since the list was asked for, keep those it lacks.
- **Test:** "a question that came while an older list of them was read stays" in `app/nova/live/live_tests.blood`
- **Status:** 97faa58

### 202. What changes while the app reads everything at the start isn't shown
- **Where:** `connectTargetLocked` in `cmd/nova/hub_manager.go:565` starts `RunEventStream` once `Hydrate` has returned, and the daemon replays nothing without a sequence number to start from.
- **What happens:** `Hydrate` waits for the slowest of 25 calls, up to 25 seconds when a machine doesn't answer. A tag, project, issue or setting that another window or an agent changes meanwhile is missing here until something of its kind changes again. Only threads and launches are read again.
- **Fix:** ask for the events first and then read everything, or ask for both at once.
- **Repeat:** as in the entry: read everything, make a tag from elsewhere, then start the event stream. The tag never shows.
- **Status:** hardly in the port, which asks for the events and for everything at the same time (`connect` in `app/nova/hub/manager.blood`)

### 203. A question asked while the link was down isn't told of
- **Where:** `handleSideEffectsOnUI` in `cmd/nova/backend.go:1524` notifies for events only. The daemon sends a new question as an event that isn't stored, so it isn't replayed; the end of a run is.
- **What happens:** a laptop wakes up, and the Mac tells of the runs that ended on the hub meanwhile, but not of an agent that waits for an answer. The sidebar has it.
- **Fix:** after a break, tell of the open questions that weren't known before.
- **Test:** "questions asked while the link was down are told of once it is back, and not at the start" in `app/nova/live/live_tests.blood`
- **Status:** 97faa58

### 204. A removed hub leaves the accounts of its agents behind
- **Where:** `RemoveHub` in `cmd/nova/hub_manager.go:758`. `internal/client/model_cache.go` can only load and save.
- **What happens:** the profile and the token go, but `client-models-cache.json` keeps the hub's providers: the accounts and plans they are signed in with, and the paths of their programs.
- **Fix:** remove the hub's entry too.
- **Repeat:** Remove a hub and look for its ID in the file.
- **Test:** "the provider cache keeps hubs apart and survives damage" in `app/client/hub_store_tests.blood`, and `app/nova/headless/drive.py`
- **Status:** 6104409

### 205. After a break a chime sounds for every run that ended, all at once
- **Where:** `applyDelta` for the end of a run in `internal/ui/state/state.go:3251`, and `Play` in `internal/ui/theme/sound.go:85`, which starts a new player each time.
- **What happens:** the daemon replays up to 128 stored events when the link is back. If several runs ended meanwhile, as overnight, their chimes sound over each other.
- **Fix:** don't play the same sound twice within a second.
- **Test:** "runs that ended while the link was down ring once" in `app/ui/state/live_tests.blood`
- **Status:** b15daaa

### 180. ⌘J opens the shell but doesn't give it the keyboard
- **Where:** `shell.focus` in `internal/ui/shell/shortcuts.go:156`, which only calls `OpenPaneTab`. A shell takes the keyboard only for a command sent from a chat's code block (`wantFocus` in `internal/ui/panes/shell.go:309`).
- **What happens:** Settings calls the shortcut "Open / Focus Shell Terminal", but what is typed next still goes where the keyboard was: into the composer, or into a page. Read in the original's code; the port does the same, seen in the VM. `/shell` and the palette's "Open Shell Terminal Pane" open it the same way.
- **Fix:** give the shell the keyboard at once, and keep what is typed until it has opened; go to the thread's shell when it has one, where the original opens another each time. Something that opens after it, such as the palette, keeps the keyboard and gives it back to the shell.
- **Test:** "⌘J gives the shell the keyboard at once, and what is typed while it opens comes first" and the two after it in `app/ui/terminal/ending_tests.blood`
- **Status:** 3c2169a

### 230. Updating a provider's tool, or moving a thread, is broken off after 20 seconds
- **Where:** `runCLIUpdate` in `internal/ui/shell/cli_update_popup.go:363`, `moveThreadToHost` and `moveThreadToProject` in `internal/ui/shell/sidebar.go:198`, `:66`, all with the 20 seconds of `runShellBackendResult`; for the composer's menu `internal/ui/thread/composer.go:3386`.
- **What happens:** `npm install -g`, a clone on the other machine or a new worktree often take longer. The window then gives up, and `client.Call` sends a cancel, which stops the work on the hub also for the calls that outlive a connection (`outlivesConnection` in `internal/daemon/server/launches.go:476`): the installer is killed where it is, and the row says "context deadline exceeded". Tried with both daemons and a stand-in `npm` that takes 8 seconds, cancelled after 2: the original's ends it after the first second, the port's lets it finish, so there the window called something failed that then went through. "Update when idle" waits for the turn to end inside the same call, so it works only for a turn that ends within 20 seconds.
- **Elsewhere:** the same holds for every call that clones, checks out or makes a work tree, asks GitHub's tool, starts or connects a machine, signs in, or installs skills and MCP servers; most of them have 15 or 20 seconds, some even though the hub allows itself more (30 for a sign-in to an account, 25 for looking at a provider). `tools/call-limits.py` lists them.
- **Fix:** give these calls the minutes the hub allows them (10 for an update), and one that waits for a turn as long as that takes.
- **Repeat:** start a turn that lasts a minute, press Update for its provider, then "Update when idle".
- **Test:** "an update, and moving a thread, may take minutes, and one that waits for a turn hours" in `app/ui/shell/side_tests.blood`; "work on files may take minutes: giving up would break it off halfway (230)" in `app/ui/composer/faults_tests.blood`; `tools/call-limits.py` for all calls.
- **Status:** 78af72c for the sidebar and the updates, 34caf4c for the other areas, 83f1ed8 for the composer: moving, forking, rolling back, checking out a branch, looking at providers

### 231. An answer about one folder is taken for the next
- **Where:** `scheduleFolderInspect` and `inspectFolderForModal` in `internal/ui/shell/add_project_modal.go:1521`, `:1561`.
- **What happens:** when the path changes in Add Project while a folder is still being looked at, the answer that comes then counts for the new path until that one's own is there. Add Project pressed meanwhile, easily with a slow machine, gives the new project the repository, the branch and the setup scripts of the other folder.
- **Fix:** raise `FolderInspectSeq` whenever the path changes.
- **Repeat:** Add Project on a remote machine: type a repository's path, press Return, change the path at once and press Add Project.
- **Test:** "an answer about the folder typed before says nothing about the one typed now" in `app/ui/shell/project_tests.blood`
- **Status:** 78af72c

### 232. The sidebar shows changes that the hub refused
- **Where:** `internal/ui/shell/sidebar.go`: pinning (`:2368`), archiving (`:2378`, `:1301`), filing in a folder (`:1567`, `:1574`) and Demote (`:1283`) drop the error; snoozing, settling, Back to inbox (`:2083`, `:2158`, `:2228`) and deleting a Captain (`:1147`) report it, but leave the change.
- **What happens:** as with the pages (23), the thread is gone, pinned, filed or settled in the window alone, until the next load. A Captain that couldn't be deleted disappears with its crew and sandbox while its agents go on.
- **Fix:** take the change back and show the error.
- **Repeat:** archive a thread of a machine that has just gone offline.
- **Test:** "what the hub refuses goes back to how it was, with the reason" and "a Captain that couldn't be demoted or deleted is there again, with its crew and sandbox" in `app/ui/shell/side_tests.blood`. The Captain's tabs stay closed.
- **Status:** 78af72c

### 233. Words with a colon are missing from a prompt typed in the palette
- **Where:** `parsePaletteQuery` in `internal/ui/shell/palette.go:410`, which takes every `key:value` for a filter.
- **What happens:** "New thread: look at https://x.dev/a" starts a thread with "look at". So it goes with `main.go:12` and `12:30`. An address alone offers no new thread, and lists everything instead.
- **Fix:** take only `kind:`, `status:` and `project:` out.
- **Repeat:** press ⌘K, type `look at https://x.dev/a` and press Return.
- **Test:** "words with a colon stay in the prompt, and only known filters are taken out of it" in `app/ui/shell/shell_tests.blood`
- **Status:** 78af72c

### 234. New File replaces a file of the same name
- **Where:** `renderNewDriveFileModal` and `newFile` in `internal/ui/pages/drive.go:1165`, `:617`.
- **What happens:** the dialog always offers `notes/untitled.md`. Whoever made a note there before and presses Create again gets the template in its place, without a word. Only the volume's history still has the note.
- **Fix:** offer a name that is free, and refuse one that is taken. An upload still makes a new version of a file of its name.
- **Repeat:** press New File and Create, write something, save, then press New File and Create again.
- **Test:** "New File doesn't replace a file, and offers a name that is free" in `app/ui/drive/files_tests.blood`
- **Status:** d46c6a1

### 235. A link to a place in Drive works only once
- **Where:** `syncDriveRoute` in `internal/ui/pages/drive.go:265`: it compares the route with the last one, also when the user has been elsewhere since.
- **What happens:** follow a link to a file from a chat, pick another file, go back to the chat and follow the link again: Drive shows the other file. The same with "Drive · Memory" in the palette after another tab was picked.
- **Fix:** go there on each navigation, but not with Back, Forward or a change of window tab.
- **Test:** "a link followed again leads to its place again, and Back doesn't" in `app/ui/drive/area_tests.blood`
- **Status:** d46c6a1

### 236. A file that is gone stays open as if it were there
- **Where:** `fetchDriveFile` in `internal/ui/pages/drive.go:178`, which drops the error.
- **What happens:** when an agent deletes the file that is open, its old text stays with nothing to say so.
- **Fix:** show the error, unless there are unsaved changes, which are then the only copy.
- **Repeat:** open a file and have an agent delete it.
- **Test:** "a file that is gone says so once it is read again, but not over what was typed" in `app/ui/drive/files_tests.blood`
- **Status:** d46c6a1

### 237. A topic made under Project reaches no agent
- **Where:** the New Topic button in `internal/ui/pages/memory.go:161`, which sets the scope but no project. Prompts take a project's topics only by its ID.
- **What happens:** a topic made while the filter is on Project or Project · User is saved and listed, and no agent ever gets it.
- **Fix:** give it a project. The port takes the one of the thread that was last in view, else the first, and shows its name beside the scope. Without any project it says so and makes none. With more than one, a "Project" menu on the topic's page chooses another until the topic is saved, as the user decided; New Issue and New Pull Request get the same one (170, 44). If that project is deleted before, the first rule applies again.
- **Test:** "a topic made for a project belongs to the one of the last thread, and the page says which" and "a new topic can go to another project until it is saved" in `app/ui/drive/part_tests.blood`; the journey `a_new_topic_is_for_the_project_the_user_chooses`
- **Status:** d46c6a1; the menu: c45ad0b

### 238. A search in the skills directory is ignored while another one runs
- **Where:** `searchSkillsRegistry` in `internal/ui/pages/explore.go:778`.
- **What happens:** the directory looks for popular skills by itself as it opens. Whoever types and presses Enter before those are there gets the popular ones, and has to search again.
- **Fix:** search for the new words as well, and drop the answer to the old ones.
- **Test:** "words searched for while the directory still looks for others are looked for too" in `app/ui/drive/part_tests.blood`
- **Status:** d46c6a1

### 239. An update shows at another skill of the same name
- **Where:** `findSkillUpdate` and `updateInstalledSkills` in `internal/ui/pages/explore.go:1056`, `:966`, which compare names without scopes.
- **What happens:** with a skill installed globally and one of its name in a project, both say "Update available" when only one has an update. Updating it takes the notice from both.
- **Fix:** compare the scope too, when the hub gives it.
- **Test:** "an update is for the skill of its scope" in `app/ui/drive/part_tests.blood`
- **Status:** d46c6a1

### 240. An MCP server can't have an argument with a space
- **Where:** the Add MCP Server button in `internal/ui/pages/explore.go:1169` (`strings.Fields`).
- **What happens:** `"/Users/ada/My Files"` becomes two arguments with a quote each, and there is no other way to write it. Besides, a command typed before the transport was changed to HTTP is saved with the server, and its row shows that instead of the address.
- **Fix:** read quotes and backslashes as a shell does, and save only the fields of the chosen transport.
- **Test:** "an argument in quotes may have spaces, and a server has only what its transport needs" in `app/ui/drive/part_tests.blood`
- **Status:** d46c6a1

### 241. A template pressed twice adds two MCP servers
- **Where:** Add & Probe in `internal/ui/pages/explore.go:1338`.
- **What happens:** nothing shows that it is under way, and `npx` may take a minute to fetch the server. A second press adds it again. In the same way "Update all" for a single skill shows nothing until it is done: its busy mark goes under the skill's name.
- **Fix:** disable the button until the answer is there.
- **Test:** "a template pressed twice is added once" in `app/ui/drive/part_tests.blood`; "Update all" was only read.
- **Status:** d46c6a1

### 242. Saving a file replaces what an agent wrote meanwhile
- **Where:** the watcher of volume versions in `internal/ui/pages/drive.go:500`: with unsaved changes the new version isn't read, and nothing says that there is one. A memory topic does the same.
- **What happens:** Save Version puts the user's text over the agent's. The volume's history still has both; a topic has no history.
- **Fix:** Save compares what the hub has with what the edit began from. If it is something else, a question says so, when it was saved and by which thread's agent if the hub knows: Replace, Keep Both or Cancel. Keep Both saves the user's text beside the other, as `a-2.md` or as a topic "Rules (my version)". The hub checks again as it writes: `drive.write` takes `baseSha256` and `memory.save` `baseUpdatedAt`, and a write that isn't made from the version it replaces is refused as a conflict, so nothing slips in between. The original's daemon doesn't know these fields and writes; with it only the window's own look a moment before protects the other text.
- **Limit:** a volume's history names the thread for what an agent wrote in its Drive folder, but not for a file written over MCP. A topic notes only the thread it last came from, so the question names nobody if that is the same as before.
- **Repeat:** open a file in Drive and type; have an agent change the same file; press Save Version.
- **Test:** "a file that somebody else has changed since is saved only after a question" and the two after it in `app/ui/drive/files_tests.blood`; "a topic that an agent has changed since is replaced only after a question" in `app/ui/drive/part_tests.blood`; "daemon: an edit replaces only the text it was made from" in `app/server/repeat_tests.blood`; the journey `somebody_else_changed_it_too`
- **Status:** 4d7064a

### 290. Saving a file turns its "\r\n" line ends into "\n"
- **Where:** `saveFileContent` in `internal/ui/panes/files.go:992`, which saves `Buffer.String()`. That text has "\n" for every break; MyGo's `Buffer.WriteTo` would write each line with its own.
- **What happens:** one letter typed in a file from Windows changes every line of it, and git shows the whole file as changed.
- **Fix:** save what `WriteTo` writes. The port never had this for files with one kind of line end; it now also keeps files that mix them, and the old Mac's "\r".
- **Test:** "each line keeps the end it had, in a file that mixes them" and the three after it in `app/ui/code/keep_tests.blood`; the journey `a_file_keeps_its_line_ends_and_what_was_typed`
- **Status:** the port was right for one kind of line end; mixed ones since b1cadfd

### 291. What is typed while a file is being saved counts as saved
- **Where:** `saveFileContent` in `internal/ui/panes/files.go:1043`, which calls `MarkSaved` once the answer is here. MyGo has `MarkSavedAt` for the text that was sent.
- **What happens:** the tab loses "Modified" though the last letters aren't on the disk, and closing it loses them.
- **Fix:** mark the text that was sent. The port had that, but took a text for saved that was undone during the save, while the disk had the other.
- **Test:** "a text undone while it is saved is not taken for saved" in `app/ui/panes/file_tests.blood`
- **Status:** be3c1ce

### 292. Reading a file again loses what was typed
- **Where:** `applyLoadedText` in `internal/ui/panes/files.go:682`, which puts a new buffer in the old one's place, whatever that has.
- **What happens:** letters typed between "Reload file" and the answer are gone. So is everything unsaved when "Reload file" is pressed, without a question and with no way back; after a failed save, because the file changed on the disk, it is the only button there is.
- **Fix:** an answer that comes after more was typed is left out, and saving then says that the file is another. Otherwise the text is changed as an edit is: ⌘Z brings back what was there, and the caret, the folds and the view stay with the lines that are the same.
- **Test:** "what is typed while a file is read again stays, and what reading it again replaced comes back by undoing" in `app/ui/panes/file_tests.blood`
- **Status:** be3c1ce

### 293. Without the daemon, a file that isn't UTF-8 opens as text, and saving spoils it
- **Where:** `fileContentFromBytes` in `internal/ui/panes/attachment.go:104`, for the fallback at `files.go:943`. The daemon calls such a file binary (`isTextContent`). The fallback has no digest either.
- **What happens:** once the daemon is back, saving writes a replacement character for each byte that isn't UTF-8, and without a digest nothing notices that the file changed meanwhile.
- **Fix:** what isn't UTF-8 is no text, and a file read from the disk has its digest.
- **Test:** "a file read without the daemon has its digest, and one that isn't UTF-8 is no text to save" in `app/ui/panes/file_tests.blood`
- **Status:** be3c1ce

### 294. "Revert" on a change in the Diffs pane doesn't change the file
- **Where:** `newPatchDiffState` and `newFileDiffState` in `internal/ui/panes/diffs.go:285`, which show MyGo's Revert and Keep (`HunkActions`) and never hear what they do.
- **What happens:** the change is gone from the picture and the file stays as it was. The next refresh brings the change back.
- **Fix:** Revert asks, and has the hub take the change back in the thread's folder. The hub accepts only a change that a diff of its own has at that moment, and writes only if the file has exactly these lines there and is still, to the byte, the file that the diff was made of; what is staged goes along if all of the file was. Undo sends back what the hub answered, with the digest of the file as the revert left it. In a file that was edited since, it works only if the lines around the change are there once and at their place. What is staged follows only if it is still the same as the file. Two reverts in one repository go one after another. The new file and the old one change places in one step, and what somebody else wrote until then goes back; saving in a file tab does the same. The call is `git.revertChange`, which the original doesn't have. Keep only settles a change in the picture, as before; turns and pull request previews, whose lines may not be in the folder, have no Revert.
- **Not taken back:** links and submodules, files that git keeps in another form (`filter`, `ident` or `working-tree-encoding` in `.gitattributes`, such as Git LFS), merge conflicts, text that isn't UTF-8, files with mixed line ends that git evens out, diffs that were cut off, and a rename itself (its changed lines are).
- **Test:** `app/server/revert_tests.blood`, `app/workspace/take_back_tests.blood`, `app/ui/panes/revert_tests.blood`; the journey `a_change_is_reverted_in_its_file`
- **Status:** 374a33e, bc31dd6, 7d86e1d, f36cf78 and 757ab63

### 295. ⌃K with something selected deletes it without copying it
- **Where:** `CutToLineEnd` in MyGo's `ui/editor/commands.go:244`, which copies from the caret to the line's end, and then deletes the selection instead.
- **What happens:** the clipboard has a text that is still there, and not the one that went.
- **Fix:** copy what is selected.
- **Test:** "cutting to the end of the line with a selection copies what it takes" in `app/ui/code/keep_tests.blood`
- **Status:** b1cadfd

### 270. A `>` pasted within a line is lost
- **Where:** `Paste` in `internal/ui/blockedit/doc.go:556`, which reads the text as a draft of its own. A line that starts with `> ` is a quote there, and joined to the line before the caret it loses its mark.
- **What happens:** "echo hi " with `> out.txt` pasted behind it becomes "echo hi out.txt". The command that is sent is another one.
- **Fix:** a single line pasted within another keeps its `> `. Several lines of a quote are still joined without the first mark, as a test of the original wants it.
- **Repeat:** as above.
- **Test:** "a > pasted within a line stays, and one at its start makes a quote" in `app/richtext/draft/draft_tests.blood`.
- **Status:** 1307edd

### 271. A word copied out of a quote brings a `> ` along
- **Where:** `Fragment` in `internal/ui/blockedit/doc.go:497`, which writes every paragraph as Markdown, also when only a part of it is selected.
- **What happens:** in the composer, select one word of a quoted line, copy it and paste it elsewhere: "> word".
- **Fix:** a part of one line of a quote is copied as it is. Whole lines, and more than one, stay a quote.
- **Test:** "words copied out of a quote are only the words" in `app/richtext/draft/draft_tests.blood`.
- **Status:** 1307edd

### 272. Copying a reply that starts or ends with code mixes up code and text
- **Where:** `ownMarkdown` in `internal/ui/markdown/copy.go:362`. It takes a code block's fences along only when that block alone is selected.
- **What happens:** Select All in a reply that starts with a code block copies the code without its opening fence but with the closing one. Pasted into the composer, a document or a mail, the code is text and all that follows it is code. The same when the selection starts or ends within a code block.
- **Fix:** code that goes on into other blocks, or comes after them, always has both fences.
- **Repeat:** Select All and Copy on such a reply, then paste it into the composer.
- **Test:** "code copied with what is around it stays code" in `app/richtext/view/markdown_tests.blood`.
- **Status:** 1307edd

### 273. Lines of code and cells of a table arrive in other apps as something else
- **Where:** `copyData` in `internal/ui/markdown/copy.go:132`. It makes the HTML by reading the selected source as Markdown, which lines of code are not, and rows without their header neither. For front matter the code says so itself.
- **What happens:** some lines of a script pasted into Notes, a mail or a document: `# setup` is a heading, `- x` a list, and `*` is gone. Rows of a table pasted into a spreadsheet are one column of text with `|` in it. A selected part of an HTML block, which Nova shows as text, is pasted as real HTML.
- **Fix:** the HTML of a selection within one code or HTML block is that text as code, and that of cells of one table a table.
- **Test:** "code and cells go to other apps as what they are" in `app/richtext/view/markdown_tests.blood`.
- **Status:** 1307edd

### 274. A link to a file in a message does nothing
- **Where:** `OnLink` in `internal/ui/thread/timeline.go:962`. It knows `file:` links only, but agents write `[app.go](src/app.go)`, `[app.go:12](src/app.go#L12)` or a path from `/`.
- **What happens:** the link looks like one, and a click on it does nothing. A code span with a line, `src/app.go:12`, does open the file, but at its start. A web address with its `HTTPS://` in capitals does nothing either.
- **Fix:** an address without a scheme that reads as a path opens the file, and any link to a file opens it at the line it names. What may be a site without its `https://`, such as `example.com/docs`, still does nothing.
- **Repeat:** ask an agent for a link to a file of the project, and click it.
- **Test:** "a link to a path opens the file, at its line" in `app/ui/state/text_tests.blood`; "a link to a path in a message opens the file at its line" in `app/ui/thread/timeline_tests.blood`; "a link in a text opens the file it names at its line, and no other address" in `app/ui/panes/overview_tests.blood`.
- **Status:** 1307edd

### 275. Copying a command and pasting it in a terminal runs it at once
- **Where:** `CopyButton` in `internal/ui/markdown/code.go:293`, which copies the code with its last newline.
- **What happens:** the Copy button over a code block of one line gives the command and Enter. A shell that doesn't hold pasted text back, such as macOS's own bash, runs it as it is pasted.
- **Fix:** copy the code without its last newline.
- **Test:** "a code block is copied and run by its buttons, which say so for a while" in `app/richtext/draw/draw_tests.blood`.
- **Status:** 1307edd

### 276. A link to a heading with letters beyond ASCII goes nowhere
- **Where:** `headingNamed` in `internal/ui/markdown/view.go:1525`, which compares the link as it is written.
- **What happens:** GitHub and most editors write the links of a table of contents encoded: `#%C3%BCber-uns` for "Über uns". A click on one does nothing.
- **Fix:** decode it first.
- **Test:** "anchors name headings as GitHub does" in `app/richtext/view/markdown_tests.blood`.
- **Status:** 1307edd

### 283. A tool call in one thread takes the place of another thread's
- **Where:** `internal/daemon/orchestrator/engine.go` stores a call under the agent's own name for it (`ID: tc.ItemID`), and `UpsertTurnItem` in `internal/daemon/store/threads.go:2241` updates the row with that ID, whichever thread it belongs to.
- **What happens:** names are only unique within one process of an agent. If a second thread's agent uses a name again, its call overwrites the first thread's: that chat then shows the other's command and output, and the second shows none. The same for the same thread after a restart, whose new calls appear in the old place, and for imported sessions.
- **Fix:** the hub gives every call an ID of its own, and keeps the agent's name in `toolCallId`. The live output, the row and the journal go by the hub's. A name that is used again in a later turn is another call. A row of another thread is never changed; trying to is an error in the daemon's log. Calls stored before keep their IDs. An imported call gets a new ID if its name is taken.
- **Repeat:** in the test bench, let the fake agent run a command in two threads.
- **Test:** `app/orchestrator/call_ids_tests.blood`; "turn items: one is never replaced by another thread's" in `app/store/turn_items_tests.blood`; "daemon: imported sessions keep their calls, though others have the same names" in `app/server/repeat_tests.blood`; `bugs/283-calls-named-alike-codex`, `-claude` and `-antigravity` in `conformance`.
- **Status:** fixed in `app/orchestrator`, `app/store` and `app/server`

### 284. Somebody named in a chat, such as `@octocat`, looks like a link that does nothing
- **Where:** `internal/ui/thread/timeline.go:958` gives every GitHub login or team in a message the address `mention:@…`, which `OnLink` in the same file doesn't know.
- **What happens:** the name is bold, has the pointer of a link and a stop for Tab, and a screen reader calls it a link. A click does nothing.
- **Fix:** it is plain text, as the user decided. Issues, files and threads, which lead somewhere, stay links.
- **Test:** "somebody named in a message is text, and what leads somewhere a link" in `app/ui/thread/timeline_tests.blood`
- **Status:** fixed in `app/ui/thread`

### 296. Saving a file loses its Finder tags, its access list and the day it was made
- **Where:** `FS.WriteFile` in `internal/daemon/runtime/workspace/fs.go:525`. A save writes a new file and renames it over the old one, and gives it the owner and the rights of that, but nothing else.
- **What happens:** with each save in a file tab, Finder's tags and comments, the quarantine mark, attributes of other programs, an access list, the creation date and Finder's "hidden" are gone. And the new file takes the access list that its folder hands down: a private `.env` (0600) in a folder with "everyone allow read,file_inherit" is readable for everyone after a save. Saving a skill over its `SKILL.md` does the same.
- **Fix:** the new file gets them before it takes the old one's place, for a save, a revert, its undoing and a skill. On Linux these are the `user.*` attributes and the POSIX access list. The folder's list is taken off before there is any text in the new file; only a file that wasn't there before gets it. What can't be copied is left out, and the file is saved all the same.
- **Still lost:** when Revert deletes a new file and Undo makes it again, it has only its text and its rights. If it was for its owner alone, it doesn't get the folder's list.
- **Test:** `app/workspace/attributes_tests.blood`. For Linux there is only a trial by hand, in a container, of copying; taking the folder's list off is neither compiled nor tried there yet.
- **Status:** e0fa7bf and 3316d19

### 297. In a narrow Diffs pane a comment on a line can't be finished, and its field never takes the keys by itself
- **Where:** `renderAnnotation` in `internal/ui/panes/diffs.go:1465`, and `placeAnnotations` in MyGo's `ui/editor/diffmount.go`, which gives a comment the width of its side's column.
- **What happens:** side by side with the list of files open, a column is little more than 100 points wide. The field has at least 120, so Queue, Send and Cancel are cut off. `startComment` doesn't focus the field: one has to click it first. (From the code.) In the port the field had no least width, so there was none left to see, and the focus went to a place that doesn't exist.
- **Fix:** where its column is narrow, a comment goes on over the other side, which is empty there, and has its buttons under the field. The list of files leaves the changes at least 200 points, and in a very narrow pane goes away while a comment is written. The button on a line, a press on its number and the button over the file bring the field into view and give it the keys.
- **Test:** "a comment has room to write in at every width..." in `app/ui/panes/diffs_tests.blood`; the scene `pane-diff-comment`; the journey `a_comment_on_a_line_of_a_diff`
- **Status:** dd4d2b8

### 300. Option+click in a terminal goes too far over letters with marks
- **Where:** `newPromptRow` and `promptArrows` in MyGo's `plugins/terminal/prompt.go`; `RowText` in its `internal/vt/terminal.go` gives every code point of a cell.
- **What happens:** it sends an arrow key for each code point, but `/bin/sh` moves over a letter and its marks, or a joiner, in one step. A click left of such a letter lands a place too far left for each mark between. Plain zsh counts code points, unless it has `COMBINING_CHARS` set, as macOS's `/etc/zshrc` does.
- **Fix:** don't count code points without a width of their own.
- **Repeat:** in a shell that marks its prompt (OSC 133), type `echo é x` with a combining accent, and Option+click on the `h`.
- **Test:** "Option+click goes over a letter with its marks in one step, as a shell does" in `app/ui/terminal/recorded_tests.blood`; `testdata/prompt.jsonl` beside it has what the original sends ("marks", "emoji").
- **Status:** 8499bce

### 301. A link to an FTP address in a terminal opens as a file
- **Where:** `parseFileLineLink` in `internal/ui/panes/shell.go:825`, which lets only `http`, `https` and `mailto` through to the system.
- **What happens:** Command+click on `ftp://host/file` opens a tab for a file of that name, which doesn't exist.
- **Fix:** leave every address with a scheme but `file` to the system.
- **Repeat:** `echo ftp://example.com/a.txt` in a shell, and Command+click on it.
- **Test:** "a link in the output names a file of the thread, or an address" in `app/ui/terminal/terminal_tests.blood`
- **Status:** 8499bce; 9b41a2e for the desktop, which let only web pages and mail through

### 302. A link to a file that names its machine, or has a space in it, opens a file that doesn't exist
- **Where:** `parseFileLineLink` in `internal/ui/panes/shell.go:835`, which only cuts `file://` off.
- **What happens:** `rg` and `ls --hyperlink` print links as `file://mac.local/work/my%20notes.txt`. Command+click on one opens a tab for `mac.local/work/my%20notes.txt` in the thread's folder.
- **Fix:** drop what comes before the path's first slash, and decode `%20` and the like, as MyGo's own `fileURLPath` does for the shell's folder.
- **Repeat:** in a shell, `printf '\e]8;;file://%s%s/README.md\e\\link\e]8;;\e\\\n' $(hostname) "$PWD"`, and Command+click on "link".
- **Test:** "a file's address opens the file, whatever machine it names and however it is written" in `app/ui/terminal/terminal_tests.blood`
- **Status:** 8499bce

### 304. On a busy Mac an agent's screenshot can be an empty picture
- **Where:** `CapturePage` in MyGo's `internal/darwin/window.go:2823`, used by `internal/browse/sysweb/sysweb.go:54` and `internal/ui/visuals/preview_host.go:308`, which only check for a file without bytes.
- **What happens:** WebKit's graphics process draws the picture. WebKit ends that process when it answers too slowly, and the picture then comes out fully clear, at its right size and without an error. `browser_screenshot` and `html_preview` hand it to the agent as the page. A page out of the window may get WebKit's unnamed error instead.
- **Fix:** take the picture again when that process has changed meanwhile, WebKit gives an error or nothing at all was drawn, for up to 8 seconds; then say why there is none.
- **Repeat:** take a picture and at once halt the page's `com.apple.WebKit.GPU` process for 4.5 seconds (`kill -STOP`, `kill -CONT`), or end it. Seen without either on a Mac with a load of 48.
- **Test:** "a picture has the page though WebKit's graphics process ends while it is taken" in `pkg/ui/webview/webview_tests.blood`
- **Status:** e811788

### 310. A preview tab opens a file with a server's rights, and a server with a file's
- **Where:** `ensureWebView`, `setDirectURL` and `selectPort` in `internal/ui/panes/preview.go`: whether the page is untrusted is settled by the tab's first address. After that only the address changes, in the same web view.
- **What happens:** a file in a server's page may ask in dialogs, download, and take the whole page to any site, also to the server the user is logged in to there. A server after a file finds the file one step back. It can't read the file, and the file reads no cookies and no files outside its folder: WebKit sees to that, as it does that no server's page goes to a file by itself.
- **How it comes to that:** only through the hub. A listening port comes with an address of the hub's, which is opened as it is, so a hub that isn't honest can name a `file://` one. It needs a click on that port, or none if it is the first. Files and visuals from a chat get a tab of their own. No page and no agent's tool changes a preview's address.
- **Fix:** a new page for each file, and for a server after one; for a port only addresses on http and https, else that port of this machine.
- **Test:** "a file never opens in a server's page, nor a server in a file's, and a hub's port is a server" in `app/ui/panes/preview_tests.blood`, and with real pages `app/ui/panes/preview_page_tests.blood`
- **Status:** 9c16c86

### 210. Started with `--hub`, the app takes the hub used last for the one shown
- **Where:** `ListHubs` in `cmd/nova/hub_manager.go:316`, which gives the active hub from `hubs.json`. `connectTargetLocked` (`:395`) names the right one at first.
- **What happens:** `--hub NAME` with a saved hub shows it without making it the one for the next start. The next time the list of hubs is read, as after pairing, the app takes the other one for active: the top bar says "Local" over a remote hub, or the other way round, and files count as this Mac's.
- **Fix:** list the hub that is shown as active, from the moment one was chosen.
- **Repeat:** Save a hub, switch back to the local one, quit, and start with `--hub <its name>`.
- **Test:** "and only that one is active" and "--hub local shows this Mac" in `app/nova/headless/drive.py`
- **Status:** 01b1902. The port had it from the start, not only after the next read

### 211. Pairing with a saved hub again takes its name away
- **Where:** `buildHubProfileFromRedeem` and `buildHubProfileFromAuth` in `cmd/nova/hub_manager.go:1122`, `:1138`. They always fill in a name, so "keep the existing one" in `AddAndConnectHub` (`:622`) never happens.
- **What happens:** a hub the user called "Work" is called by its host's name after pairing without typing a name.
- **Fix:** keep the saved name unless the user gave one. From the list of Tailscale peers the peer's name is sent along, so there it is still taken.
- **Test:** "pairing again without a name keeps the name" in `app/nova/headless/drive.py`
- **Status:** 01b1902

### 212. `--hub-pair` saves the same hub again each time
- **Where:** `resolveInitialTargetLocked` in `cmd/nova/hub_manager.go:234`, which saves without looking for a hub at that address, as `AddAndConnectHub` does.
- **What happens:** each start with `--hub URL --hub-pair CODE` adds another hub with the same address to the list.
- **Fix:** look for it first, and keep its ID and name.
- **Test:** "--hub-pair with a hub that is saved doesn't save it twice" in `app/nova/headless/drive.py`
- **Status:** 01b1902

### 213. Removing another hub can switch the app away from the one shown
- **Where:** `RemoveHub` in `cmd/nova/hub_manager.go:767`: the hub used last counts as active too.
- **What happens:** after a start with `--hub`, removing the hub that was used last switches to the local one and closes all tabs.
- **Fix:** switch only if the hub that is shown goes.
- **Test:** "removing the hub used last leaves the one shown alone" in `app/nova/headless/drive.py`
- **Status:** 01b1902

### 214. A hub that is away at the start is never tried again
- **Where:** `connectTargetLocked` in `cmd/nova/hub_manager.go:505` closes the client when the first connection fails, and `OnDidBecomeActive` in `cmd/nova/gui.go:881` does nothing without one.
- **What happens:** the app starts before the VPN is up, say at login. It stays "Offline" however long it runs. The way out is to switch to another hub and back, or to start it again. Once connected, a broken link is tried for ever.
- **Fix:** try again when the user comes back to the window. A pairing code isn't sent twice.
- **Test:** "coming back to the window finds it once it is there" in `app/nova/headless/drive.py`
- **Status:** 01b1902

### 215. What a busy hub didn't answer is never asked for again
- **Where:** `Hydrate` in `cmd/nova/backend.go:876` and the reads after a change (`cdcRefresher`).
- **What happens:** if the hub takes longer than the limit while the link stays up, the lists stay as they are until something in them changes: empty at the start. If neither projects nor threads came, nothing that did come is used, the preferences aren't asked for again either, and so no setting is saved in this session.
- **Fix:** ask again after 1, 2, 4, 8 and 16 seconds, but not for what the hub refuses or doesn't know.
- **Test:** "a busy hub is asked for everything again, though the link never broke" and "a list the hub didn't answer is read again, one it doesn't know isn't" in `app/nova/live/live_tests.blood`
- **Status:** b8574d2

### 216. A switch to a hub that doesn't answer leaves "Reconnecting" on
- **Where:** `connectTargetLocked` in `cmd/nova/hub_manager.go:439`, `:509`, with the 20 seconds of `runHubOp` (`internal/ui/pages/settings_machines.go:185`).
- **What happens:** when that time runs out, only the mark for the switch is taken back. The connection still says "Reconnecting", but nothing is connecting any more. Found by reading, not tried.
- **Fix:** show it as disconnected, with the error, unless the app is closing.
- **Status:** the port never had it: `connect` in `app/nova/hub/manager.blood` tells `.Failed`

### 217. A change to a visual can be missed when another one is deleted
- **Where:** `cdcRefresher` in `cmd/nova/backend.go:1709`, which keeps the last change for each thread's visuals.
- **What happens:** one visual changes and another of the same thread is deleted within 40 ms. Only the deletion is left, and for that nothing is read (`:1845`), so the change doesn't show until the next one. Found by reading, not tried.
- **Fix:** keep a change that needs a read when a deletion follows it.
- **Status:** the port never had it: `apply_hint` in `app/ui/state/live.blood` orders the read at once

### 218. The focus ring of a row as wide as its list has no sides
- **Where:** `focusRing` in MyGo's `ui/paint.go:1138`. It draws the ring 1 point outside the row, and the list cuts off what is outside it.
- **What happens:** in Drive's tree of files, the row with the focus shows a line above and one below it.
- **Fix:** keep the ring within what the row is cut to, over the row's own ground.
- **Test:** "a row as wide as its list keeps the sides of its ring" in `pkg/ui/focus_ring_tests.blood`
- **Status:** 5c28c76

### 219. Pressing ⌘Q twice asks twice
- **Where:** `ConfirmQuitIfActiveRuns` in `internal/ui/shell/desktop.go:659`, which starts a new question each time.
- **What happens:** while agents run, a second ⌘Q, the menu bar's Quit or the red button puts another question behind the one that is open. After Cancel it comes up again. Found by reading; in the port a test shows it.
- **Fix:** ask nothing while the question is open.
- **Test:** "quitting twice asks once, and again only after an answer" in `app/nova/desktop/desktop_tests.blood`
- **Status:** a7aaec9

### 320. Claude's cost counts every turn again with each one after it
- **Where:** `handleResult` and `mergeUsage` in `internal/daemon/provider/claude.go` (`:1942`, `:2860`, `:3167`), and the `cost` of `usage_update` in `internal/daemon/provider/acp.go`. `RecordUsage` stores it for each run. The Usage page (by day, model and project), a thread's usage and `captain_status` add the runs up (`internal/daemon/store/settings_misc.go:755`). No limit of an automation rests on it.
- **What happens:** three mistakes.
  1. `total_cost_usd` in a result is what the session has cost since the CLI started, not the turn. A process that answers three turns of $0.10 is stored as 0.10, 0.20 and 0.30, so the thread shows $0.60. ACP defines its `cost` as the session's total, too. Codex tells no cost.
  2. The tokens are the turn's own, but a figure that is zero keeps the value of the turn before. A turn that used nothing, such as one of the CLI's own commands, counts the last one again.
  3. Antigravity's cost is lost if the end of the turn brings usage without one.
- **Fix:** store what the total has grown by since the last one, and begin each turn's usage at zero. A new process of a new session counts from zero. A total that has fallen, or that equals the turn's own tokens, is a new count. After a resume it depends on the CLI: recordings of 2.1.111 begin at zero, one of 2.1.281 can be read either way. The turn has a cost only if its tokens, or the last total seen of the session, show which it is. Otherwise it's stored without one, which the Usage page counts as "unpriced". In the port `app/provider/spending.blood`.
- **Old rows:** they stay as they are; nothing converts them. Sums that reach back before the fix are too high.
- **Not in the sums, as before:** the tokens of Claude's subagents, whose cost is in the total, and what silent compactions, predictions and reviews use.
- **Repeat:** two turns in one Claude thread; compare the runs' `usage_json` with the results in the journal.
- **Scenario:** `bugs/320-running-cost`: seven turns of $0.0125 are $0.1875 in the original and $0.0875 in the port. The fake CLI counts as recordings of the real one do (0.168 after one turn, 0.197 after the next, with 2.1.285). That ACP agents do rests on the specification alone.
- **Test:** `app/provider/spending_tests.blood`
- **Status:** 3e8a5b1

## Found by closing the gaps of the texts and editors

### 321. Left can go to the end of a selection, and Right to its start
- **Where:** `collapseVisual` in MyGo's `ui/textedit_visual.go:107`, used by every plain text area and field. It compares how far right the two ends are, but not which lines they are on.
- **What happens:** select from the end of one wrapped line to the start of the next, in the same paragraph, and press Left: the caret goes to the end of the selection. Right goes to its start. Every other Mac app does it the other way round.
- **Fix:** compare the lines first, and the places on a line only when both are on it.
- **Repeat:** in Settings, Prompts, write a paragraph that wraps, select a few words across the wrap, and press Left.
- **Test:** "Left and Right leave a selection at its start and its end, also across a wrap" in `app/richtext/draw/draw_tests.blood`.
- **Status:** the port never did it

## Found on Linux and with real Docker sandboxes

### 330. The Ports pane is always empty in a sandbox, and on servers without `lsof`
- **Where:** `PortScanner` in `internal/daemon/runtime/workspace/ports.go:22`, which asks `lsof` and takes its absence for "no ports"; `dockerBaseToolchainPrepScript` in `internal/daemon/sandbox/docker.go:77` installs none.
- **What happens:** a dev server that an agent starts in a sandbox never shows, though `ports.probe` reaches it.
- **Fix:** without `lsof`, read `/proc/net/tcp`, `/proc/net/tcp6` and the sockets, folder and parent of each process below `/proc`.
- **Repeat:** in a Docker sandbox run `python3 -m http.server 3123` and call `ports.list` with its `hostId`: `{"ports":null}`.
- **Test:** "without lsof Linux's own tables tell the ports" and "330: a server is found where lsof isn't installed" (Linux only) in `app/workspace/ports_tests.blood`
- **Status:** 54d9641

### 331. A sandbox whose stop failed looks offline though it runs
- **Where:** the case `MethodSandboxStop` in `internal/daemon/server/handlers_multihost.go:860`: it ends the connection first, then asks Docker, and returns when that fails.
- **What happens:** with the engine unreachable, say, the container runs on, but its host is "offline" until something calls it. If the daemon starts again meanwhile, its threads are missing from the list, so none can be opened to wake it. Both seen with the port; the first with the original too.
- **Fix:** when the stop fails, connect again if it was connected before.
- **Repeat:** make the engine unreachable, stop the sandbox, look at `host.get`, start the daemon again and call `thread.list`.
- **Elsewhere:** `sleepSandboxHost`, which stops Boat machines and idle sandboxes, disconnects first too.
- **Test:** "daemon: threads in a sandbox come, sleep, wake and go" in `app/server/sandbox_thread_tests.blood`; tried with the real engine out of reach
- **Status:** 927b4e8

### 332. Finished programs pile up in a Docker sandbox
- **Where:** `Create` in `internal/daemon/sandbox/docker.go:311`: the container's first process is `sleep infinity`, which never collects children that lost their parent.
- **What happens:** each background program whose shell has ended stays as a defunct entry until the sandbox stops. It costs only an entry in the table of processes.
- **Fix:** `"Init": true` in `HostConfig`, with which Docker puts an init in front.
- **Repeat:** in a sandbox's shell run `sleep 555`, close the shell, then `ps -eo pid,ppid,stat,args`.
- **Test:** "Docker: every operation, over a Unix socket" in `app/sandbox/docker_tests.blood`; tried with the real engine, where stopping then takes 0.2 s instead of 5, as `sleep` heeds the signal, and starting as long as before
- **Status:** 927b4e8

### 333. What is made in a sandbox is readable by root alone
- **Where:** the start command in `internal/daemon/sandbox/bootstrap.go:261`: `umask 077`, meant for the token's file, holds for the `novad` started after it and all its programs.
- **What happens:** folders get the mode 700 and files 600 where 755 and 644 were asked for, as every program started there inherits the mask. A server in the sandbox that runs as another user can't read the project.
- **Fix:** set the mask in a subshell with the writing of the token, and `umask 022` before: what `docker exec` starts may have no mask at all, and then anyone could write to all of it.
- **Repeat:** `fs.mkdir` in a sandbox, then `fs.list`: `drwx------`, where the same daemon elsewhere makes `drwxr-xr-x`.
- **Test:** "333: what a sandbox's daemon makes has the usual rights, and only its secrets are for the owner alone" in `app/sandbox/bootstrap_tests.blood`; tried with the real engine
- **Status:** 927b4e8

### 334. A limit, a lost connection or a crash in the first turn after a restart costs the conversation
- **Where:** `EventTurnCompleted` in `internal/daemon/orchestrator/engine.go:3826`: any turn that ends with an error before its first output goes to `tryResumeFallback` if its session was resumed, whatever the error says. The same for a fatal error and a process that ends, for a session that can't be resumed (`ensureSession`), for a first turn that the agent refuses, and in `internal/daemon/provider` for an ACP agent's `session/load`.
- **What happens:** Nova takes a used-up plan, an overloaded API or a missing connection for a conversation that the agent no longer knows. It marks the conversation as gone, starts a new one with an excerpt of the old, and sends the message a second time. The agent goes on from the excerpt, and the real conversation is never used again.
- **When:** the first message after a start of the daemon. In the port also the first one after an hour without work, as the agent's process is ended then (bug 224), which made it likely after a limit.
- **Fix:** one rule for all of them (`Attempt` in `app/orchestrator/session.blood`). An agent that says it doesn't know the conversation gets a new one at once. What the agent says counts, not the words that Nova or the CLI's other output put around it, and not a folder or a model that isn't found; an earlier conversation of the thread isn't taken in its place, as it wouldn't know what was said since. After any other failure to resume, or an end before the first output or before the turn was sent, the same conversation is resumed once more; if that fails too, a new one begins. The old one is given up only when the new one has had output: until then the next message tries the old one first, also after a restart. A turn that ends properly with an error, such as a limit, stays failed, except for Claude Code's "Failed to resume session". After a stop, or when the daemon ends, nothing is started again.
- **Repeat:** let Claude's plan run out, start the daemon again and send a message: `claude` is started twice, the second time without `--resume`.
- **Test:** "basics: a limit in the first turn after a resume doesn't cost the conversation" in `app/orchestrator/basics_tests.blood`, and "daemon: a thread that meets the next limit waits again" in `app/server/limit_tests.blood`, which found it; "resume: …" in `app/orchestrator/resume_tests.blood`, "daemon: after a restart the old conversation is tried first, if the new one has said nothing" in `app/server/resume_tests.blood`, and "an ACP agent gets a new session only if it doesn't know the old one" in `app/provider/session_tests.blood`
- **Status:** de0779a for limits and other errors of a turn; the rest in the commit that says so here

### 335. A long card pushes its own buttons out of the window
- **Where:** `renderPermissionTakeover`, `renderClarifyTakeover` and `renderEnvRequestTakeover` in `internal/ui/thread/takeovers.go:789`, `:378` and `:898`: none has a highest height or scrolls.
- **What happens:** a card is as high as its text. With a long command or a long question, or many options or variables, Allow and Deny are below the window's edge, and one can answer only with the keyboard, or not at all. The composer goes with them. Seen in the port; read in the original.
- **Fix:** what stands under the chat is never higher than its pane. The card's text gives way first and scrolls, down to four lines and a half; then the attachments (one row), the queue (one message) and the draft (two lines), which scroll too; then the line with the workspace and the branch goes, the queue shrinks to its title, and the card's text to two lines. The card's title and buttons never give way, and where all fits nothing changes.
- **Repeat:** in a window of 900 x 600, let an agent ask to run a command of 4,000 characters.
- **Test:** "a long card scrolls, and its title and buttons stay in view whatever stands under it" and the four after it in `app/ui/window/window_tests.blood`
- **Status:** 7545949

### 336. A stop is lost while a turn moves to another session
- **Where:** `retryTurnWithFreshSession` and `dispatchTurnToSession` in `internal/daemon/orchestrator/engine.go:2688` on; `StopThread` at `:1465`.
- **What happens:** when a resumed session fails before its first output, Nova starts another one and sends the message again (see 334). Until that one has started, which takes seconds, the thread has no session. A stop finds nothing to stop, and only raises the thread's stop count, at which the retry doesn't look. The agent then works on the message that the user has stopped. A subagent is spared, as its run is ended by the stop itself.
  The same with a message that interrupts, or a changed one, while the turn has no session: the old one runs as well.
- **Fix:** the retry remembers the count from when its turn was first sent, and looks whether the thread's run is still its own. If not, no session is started, or the one that just started doesn't get the turn, and the run ends as interrupted.
- **Repeat:** found by reading the original's code. In the port: "resume: a stop meanwhile" without the comparison in `claim_turn`.
- **Test:** "resume: a stop while the turn has no session ends it", "resume: another message or a changed one while the turn has no session goes out alone", "resume: a stopped turn ends as interrupted, and what was begun for it isn't used" and "resume: after a stop, or when the daemon ends, no other session is started" in `app/orchestrator/resume_tests.blood`
- **Status:** fixed in the commit that adds this entry

### 337. A thread that is stopped and gets a message at once looks idle while it works
- **Where:** `EffectProviderTurnInterrupt` in `internal/daemon/orchestrator/engine.go:2427` and `stopActiveSessionLocked` at `:4698`.
- **What happens:** a stop ends the session at once, and once more a moment later from the queue of the thread's effects. If there's no session, both set the thread idle and take its run away, whatever run that is. A message sent in between has made a new one: the thread then shows as idle until the turn ends, and what is sent meanwhile isn't taken for a steer.
- **Fix:** the second one only stops a session that has started since (`stop_late` in `app/orchestrator/turns.blood`).
- **Repeat:** stop a thread and end its process, as archiving does, and send a message at once. In the port the cases for 334 failed by it on a busy machine.
- **Test:** "resume: a stop that is carried out late doesn't take the next turn from the thread" in `app/orchestrator/resume_tests.blood`
- **Status:** fixed in the commit that adds this entry

### 338. A run that is over can be shown as running for good
- **Where:** `EventSessionStarted` in `internal/daemon/orchestrator/engine.go:3365`, and `dispatchTurnToSession` at `:2628`.
- **What happens:** when the agent says that its session has started, Nova stores the session's name with the run and sets the run to "running" as well. It does the same just after a session has taken a turn. If the turn ends at that moment, on another thread of the daemon, the end is overwritten: the run stays "running" until the next start of the daemon, which then takes it for one that was cut off.
- **Fix:** the session's start only stores the name. The sending of a turn sets a run going only if it isn't over, and else sends nothing (`begin_run` in `app/store/runs.blood`).
- **Repeat:** found by reading, after a test failed now and then on a busy machine. Forced in the tests.
- **Test:** "resume: a run that is over stays so when its session's name comes late" and "resume: a run that is over before it was shown as running stays so" in `app/orchestrator/resume_tests.blood`
- **Status:** bd14a71 for the session's start; the sending of a turn in the commit that says so here

### 339. A conversation can be compacted right after a turn, for the cache of the turn before
- **Where:** `settleTurn` in `internal/daemon/orchestrator/engine.go:4150`.
- **What happens:** at a turn's end Nova makes the thread idle first, and then writes when the agent's cache expires. In between, an idle thread has the time from the turn before. If that is near or past, and the plan for silent compactions is made at that moment, the conversation is compacted at once: it costs a call, and the agent goes on from a summary.
- **Fix:** the expiry and the turn's end are written before the thread is made idle.
- **Repeat:** found by reading. Forced in the test.
- **Test:** "upkeep: an idle thread never has the cache's expiry of the turn before" in `app/orchestrator/upkeep_tests.blood`
- **Status:** fixed in the commit that adds this entry

### 340. On macOS 14 a browser tab stays empty, without a reason, at a port WebKit refuses
- **Where:** `open` in `internal/browse/sysweb/sysweb.go`, which hears of failures only through `OnDidFailLoad`; MyGo sends that from `didFailProvisionalNavigation` and `didFailNavigation` (`internal/darwin/window.go:3443`).
- **What happens:** WebKit opens no address with a port it keeps for another service, such as 6000 or 6667. On macOS 14 it reports no failure then but shows `about:blank`, which `OnDidNavigate` leaves out. So the tab is empty under the address typed and says nothing, and an agent's `browser_navigate` hears that the page loaded.
- **Fix:** a load that set out for another address and arrives at `about:blank` is a failed one. A link or script that leads to such a port does nothing at all on macOS 14, as in the port: WebKit tells nobody.
- **Repeat:** on macOS 14, open `http://localhost:6000` in a Browser pane. What WebKit tells was seen on 14.8.7; what the original makes of it was read, not tried.
- **Test:** "an address with a port the engine refuses fails, and an empty page that was asked for doesn't" in `pkg/ui/webview/webview_tests.blood`
- **Status:** 504f303

## Found by the user

### 322. Home always scrolls a little, and has a scroll bar
- **Where:** `s.MinHeight` of `nova-home-center` in `internal/ui/thread/home.go:176`: the window's height less 86.
- **What happens:** what is around Home takes 90 points (the tabs 40, the page's header 40, the panel's lines and its margin 10). So Home is always 4 points higher than its place, at any size of the window. With a mouse, macOS shows its scroll bar all the time. Seen in the port; read in the original.
- **Fix:** give the column the height of its place. To leave everything where it is, add the 4 points to its padding at the top.
- **Test:** "Home fits its place exactly, so that it has nothing to scroll and no bar" in `app/ui/window/window_tests.blood`
- **Status:** fixed in the commit that adds this entry
