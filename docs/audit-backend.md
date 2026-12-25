# Audit of the backend

What of the original's Go code outside its UI has a counterpart here, what is missing or different, and which of its tests have no equivalent. Made on 25 December 2026 from the original at `3615bcc` and the port at `57cd6ae`. `internal/ui`, `cmd/nova/gui.go` and the phone app (`cmd/nova/mobile_*`) are left out.

## Result

222 Go files, 6,536 functions, types and constants. Every file but the code for Windows and phones has a counterpart, and no call answers "not implemented". What this audit found missing or wrong on 25 December has been fixed since, almost all of it in `app/server`: being found by other devices (on in a release build only), lending the account pool to sandboxes, our own Linux `novad` for them, what deleting a Captain or the last thread of a sandbox leaves behind, and seven smaller things.

Found since, by the tests written after it and by going on reading, and fixed: an agent could open a thread outside its projects through a folder whose name ends in a space; a cloud machine, a worktree or a clone could be left behind when the call that made it was given up; a sandbox could outlive its last thread the same way. What a client asked for now goes on when the client leaves (`Method.detached` in `app/rpc`), and what is stopped all the same is undone in `nova.lifecycle.undisturbed`.

`GAPS.md` has the differences that stay, and `docs/original-bugs.md` what is wrong in the original too.

## How far to trust it

- The comparison of the two daemons (`conformance/`) covers all 285 methods, 19 routes, 41 CLI commands and 85 MCP tools. In the run for this audit 2 of its entries differed, both only in the words of an error: an invalid regular expression without `rg`, and a request to the pool's relay that is no WebSocket. The 12 CLI commands of `nova` itself weren't part of that run, and the event of an available CLI update isn't covered by any.
- Of the list that `tools/audit` makes, every missing text was looked at. The functions with neither a text nor a namesake, some 1,300, were skimmed, those of `internal/daemon/server` and `cmd/nova` with more care. For most that means finding where a function went, not reading both sides line by line.
- Read against each other in full: `internal/daemon/orchestrator`, `store`, `provider`, `runtime/git`, `runtime/workspace`, `accountpool`, `hosts`, `server` and `mcp`; in `internal/daemon/sandbox` Boat with its sign-in, Docker and setting up `novad`; `internal/client`; `cmd/nova` without the phone app; and, added by the backend audit, `internal/daemon/secrets`, `internal/daemon/runtime/pty`, and the rest of `internal/daemon/sandbox` (`adapter.go`, `registry.go`, `secrets.go`, `progress.go`). What that found is in `docs/original-bugs.md` (bug 100).
- Read the same way after that: `internal/daemon/lifecycle`, `skills` and `cliupdate`, `internal/browsermcp`, `visual`, `annotate`, `poolcli`, `exteditor`, `browse` with `sysweb`, `cmd/novad`, the functions of `internal/protocol`, and `internal/webtarget`, whose `snapshot.js` is the original's byte for byte, as is `overlay.js` of `annotate`. That found bugs 72 to 76, in `lifecycle`, `skills` and `cmd/novad`; the others match.
- The command line, `cmd/nova/cli.go` and what `cmd/novad/main.go` shares with it, once more line by line and by running both side by side: arguments, exit codes, what goes to which stream, `--json`, a hub that is wrong or gone, a closed pipe, Ctrl-C, and each program with the other's daemon. That found bugs 277 to 282. With a daemon of another protocol version only `status` was run; what the other commands say then comes from `app/client`, and was only read.
- Not read against each other: `internal/browse/conformance` (1,319 lines), tests for an engine of the browser pane, which here are `app/browse/conformance_*`; `palette.go` of `visual`, whose recorded calls are compared; the scripts in pages, as they are copies; and the types of `internal/protocol`, which the comparison and the recorded JSON cover.
- Every use of `context.WithoutCancel` in the original was looked up here, since a cancelled task of ours can't send a request any more, except in a `defer`. That found two of the faults above.
- The backend audit then read `secrets`, `runtime/pty` and the rest of `sandbox` line by line, and checked the sandbox HTTP helpers (`web.blood`) against local fake servers. The ports are faithful, security included: credential files stay `0600` with an atomic replace, the vault's name and thread-id checks and its redaction (text, stream and JSON) match, the terminal caps, the replay ring, the smallest-viewer size and the per-client input de-duplication match, Boat keeps no static key and wipes the same ten token keys when its origin changes, and the HTTP helpers match Go's 16 MiB body cap, 401/403→unauthorized and 404→not-found mapping, ten-redirect limit with credentials dropped on a cross-host hop, and error messages that carry no query or userinfo. The one original defect found is bug 100 (`kill(-1)`), which the port never had. Two port differences were fixed in 912c9bb: a non-UTF-8 secret file, still refused for writing (GAPS), no longer stops the thread's readable secrets from being redacted after a restart; and a shell with no cwd and no `HOME` now starts in the daemon's own working folder, not `/`.
- The page↔app and agent↔app boundary was then read line by line: `internal/browse` (page, remote) vs `app/browse`, `internal/browsermcp`, `internal/annotate` and the visual-preview path (`internal/ui/visuals`, `internal/browsermcp/visual_preview.go`) vs `app/browsermcp`, `app/annotate` and `app/webvisual`. All four are faithful and no new copied bug was found. Security confirmed: an agent's tools work only on an http/https (or `about:blank`) tab, checked against the live document both when a call starts and when it answers (`app/browse/serve.blood`), and `window.open` to a non-web address is dropped (`serve.blood:54`) — so bug 25 is fixed (c9661ed), not copied. A visual's page is sealed — CSP `connect-src 'self'` (no network or loopback), the `novavisual` scheme only, a private store, a bounded bridge, and a preview (agents' HTML) may send only `preview_metrics`/`resize`/`console`, never the user-confirmed `send_prompt`/`open_file`/`open_link`/`copy`; its bootstrap carries no hub address, IPC token or data path. `browsermcp` tightens the original (an HMAC thread proof the original lacks, fail-closed peer and token checks); bug 41 (naming another thread) is closed against the Blood daemon and left open only against a non-proof one, as tracked. `annotate` is pinned to the original's golden fixtures and keeps every control: screenshot filename reduced to a basename, HTML escaping, the 64 Mi-pixel cap and bounded crop, the 256 KiB/16-level answer budget, and the field and text-sanitisation limits. No windows were opened; checked with local fake servers and code trace.

## Open points

Behaviour of the original that is kept for now, though it can surprise:

- After a message is edited, the agent's own session still holds the earlier version and what followed it. Decided: it stays as in the original.
- Files attached to a deleted thread stay on the disk in `blobs/`, which Drive and forks use too. The user is being asked.
- After an update of the app, a daemon without running agents is replaced though terminals are open, which ends their shells: `shouldRestartStaleDaemon` in `internal/daemon/lifecycle/manager.go`, `is_stale` in `app/lifecycle/manager.blood`. Not decided.
- A clone goes on when the user cancels it, since the protocol has the same message for that and for a client whose time is up (bug 47).

## How to repeat it

`tools/audit` makes the raw lists. `ORIGINAL` is a checkout of the original.

```sh
go build -o /tmp/audit ./tools/audit/main.go
/tmp/audit -src ORIGINAL -port .            # functions with a text the port lacks, or with neither texts nor a namesake
/tmp/audit -src ORIGINAL -port . -files     # a line per Go file, with the port's files most like it
/tmp/audit -src ORIGINAL -port . -limits    # sizes, times and counts that the counterpart lacks
/tmp/audit -src ORIGINAL -port . -tests     # the same for tests
```

`-only internal/daemon/hosts` keeps to a part, `-all` lists what looks ported too. The plain list has 1,609 entries of 6,536. Most are no gaps: messages put together in another way, types that became something else, functions only named differently. The list for tests is rougher, since a test here is rarely named or worded like Go's.

Two things no text shows were looked for by hand: work in the background (`go func`, `time.NewTicker`, `time.AfterFunc` in the original), and environment variables (`os.Getenv`).

Not counted as missing, because nothing in the original uses it either: collecting old snapshots, `PruneEvents`, `Forget`, `Held` and `Values` of the vault, `AddSSHKey`, `DeleteAttachment`, `ListAttachments`, `DeleteDriveVolume`, `DeleteMemoryTopic`, `MintWSTicket`, `SpawnCrewThread`, `GetTurnItem`, `SetRiftBinary`. Some of it was ported all the same.

## File by file

"–" means that nothing was found missing. "In GAPS" points to a row of `GAPS.md`. File names under "Here" are without `.blood`.

### `cmd/nova`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `backend.go` | app/nova/live, app/client/methods | A prompt sent from a visual while the agent works doesn't say "Prompt queued" (see visuals.go). Being joined to the screens now | low |
| `captain_rosters.go` | app/nova/live/crews | – | – |
| `cli.go` | app/nova/main, app/nova/hub_commands, app/novad/cli/commands | – | – |
| `hub_manager.go` | app/nova/hub: manager, join, session, reach | – | – |
| `main.go` | app/nova/main, app/nova/desktop | – | – |
| `main_mobile.go` | none | Phones aren't ported | out of scope |
| `visuals.go` | app/ui/visuals, app/webvisual | A visual the hub can't send isn't read from this Mac's data folder (in GAPS). A prompt that was queued gives no toast "Prompt queued" | low |

### `cmd/novad`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `main.go` | app/novad/main, app/novad/cli/commands | – | – |

### `internal/annotate`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `annotate.go` | app/annotate: annotate, card/marks | – | – |
| `crop.go` | app/annotate/crop | Always 8-bit RGBA (in GAPS) | none |
| `payload.go` | app/annotate/card/payload | – | – |

### `internal/browse`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `browse.go` | app/browse: page, tabs | Interfaces for the engine; the port has one engine and no interface | – |

### `internal/browse/conformance`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `conformance.go` | app/browse/conformance_tests | A test suite. Its cases are tests of the port | – |

### `internal/browse/sysweb`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `sysweb.go` | app/browse: page, web, remote; app/webviews | macOS only (in GAPS) | low |

### `internal/browsermcp`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `bridge.go` | app/browsermcp/bridge | – | – |
| `denied_other.go` | app/browsermcp/bridge | – | – |
| `denied_windows.go` | none | Windows only | out of scope |
| `mcp.go` | app/browsermcp: tools, server | – | – |
| `peer_darwin.go` | app/browsermcp/bridge | – | – |
| `peer_linux.go` | app/browsermcp/bridge | – | – |
| `peer_other.go` | none | Neither macOS nor Linux | out of scope |
| `visual_preview.go` | app/browsermcp/visual_preview, app/browsermcp/contract | – | – |

### `internal/client`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `client.go` | app/rpc/client, app/client/downloads | No IPv6-only hubs, TLS 1.2 or HTTPS_PROXY; downloads follow no redirect (in GAPS) | low |
| `discover.go` | app/client/discover | Works, but nothing uses it: only the original's phone app looks for hubs | none |
| `hub.go` | app/client/hub_store, app/rpc: hub, address | – | – |
| `mdns.go` | app/client/mdns | The client's half is ported. The daemon's half is missing, see internal/daemon/server/mdns.go | – |
| `methods.go` | app/client/methods | – | – |
| `methods_pool.go` | app/client/methods | – | – |
| `methods_visuals.go` | app/client: methods, downloads | – | – |
| `model_cache.go` | app/client/provider_cache | – | – |
| `subagent.go` | app/client/methods, app/mcp/subagents | – | – |
| `terminal_conn.go` | app/rpc/terminal, app/nova/hub/terminals | – | – |

### `internal/daemon/accountpool`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `adapter.go` | app/accountpool/adapter | No proxy, IPv6 or TLS 1.2 (in GAPS) | low |
| `claude_adapter.go` | app/accountpool/adapter | – | – |
| `codex_adapter.go` | app/accountpool/adapter | – | – |
| `credentials.go` | app/accountpool/credentials | – | – |
| `hub.go` | app/accountpool: forward, refresh, routing, parent | – | – |
| `oauth_login.go` | app/accountpool/login | – | – |
| `parent_pool.go` | app/accountpool/parent | – | – |
| `quota.go` | app/accountpool/quota | – | – |
| `relay.go` | app/accountpool/relay | Both ends are ported and tested, but the daemon only used the receiving one, see handlers_pool_relay.go | – |
| `request_body.go` | app/accountpool/request_body | – | – |
| `secrets.go` | app/accountpool/secrets | – | – |
| `service.go` | app/accountpool/service | – | – |

### `internal/daemon/cliupdate`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `checker.go` | app/cliupdate/checker | – | – |
| `cliupdate.go` | app/cliupdate/package | – | – |
| `detect.go` | app/cliupdate/detect | – | – |
| `group_other.go` | none | Windows only | out of scope |
| `group_unix.go` | app/cliupdate/runner | – | – |
| `http.go` | app/cliupdate/lookup | – | – |
| `runner.go` | app/cliupdate/runner | Variables that aren't UTF-8 (in GAPS) | none |
| `version.go` | app/cliupdate/version | – | – |
| `writable_other.go` | none | Windows only | out of scope |
| `writable_unix.go` | app/cliupdate/detect | – | – |

### `internal/daemon/hosts`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `handoff.go` | app/hosts: handoff, patch | – | – |
| `manager.go` | app/hosts: hosts, connect, endpoints, records, peer, health | Looking up a name can't be cut short (in GAPS) | low |
| `ssh.go` | app/hosts/ssh | – | – |
| `tailscale.go` | app/hosts/tailscale | – | – |

### `internal/daemon/lifecycle`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `hostid.go` | app/lifecycle/hostid | – | – |
| `lock.go` | app/lifecycle/lock | – | – |
| `manager.go` | app/lifecycle/manager | Variables that aren't UTF-8 (in GAPS) | none |
| `paths.go` | app/lifecycle/paths | – | – |
| `tokens.go` | app/lifecycle: tokens, info, files | – | – |

### `internal/daemon/mcp`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `codex_config.go` | app/mcp/config | – | – |
| `server.go` | app/mcp: server, stdio | – | – |
| `tools.go` | app/mcp/tools and a file per area | – | – |
| `tools_artifacts.go` | app/mcp/pulls | – | – |
| `tools_discovery.go` | app/mcp/discovery | – | – |
| `tools_items_html.go` | app/mcp: threads, workspace | – | – |
| `tools_multihost.go` | app/mcp/hosts | – | – |
| `tools_orchestration.go` | app/mcp: crew, threads, drive, workspace | – | – |
| `tools_pool.go` | app/mcp/hosts | – | – |
| `tools_pr_autopilot.go` | app/mcp/pulls | – | – |
| `tools_providers.go` | app/mcp/tools | – | – |
| `tools_reply_actions.go` | app/mcp/threads | – | – |
| `tools_secrets.go` | app/mcp/credentials | – | – |
| `tools_subagent.go` | app/mcp/subagents | – | – |
| `tools_visuals.go` | app/mcp/visuals | HTML that isn't UTF-8 (in GAPS) | none |

### `internal/daemon/orchestrator`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `artifacts.go` | app/orchestrator/engine | – | – |
| `captain_reactor.go` | app/orchestrator: reactor, notify | – | – |
| `drive_mount.go` | app/orchestrator/drive_mount | – | – |
| `drive_mount_fs.go` | app/orchestrator/drive_mount_fs | – | – |
| `engine.go` | app/orchestrator: engine, turns, events, settle, requests, prompts, base_prompt and others | – | – |
| `handoff.go` | app/orchestrator/handoff | – | – |
| `hub.go` | app/server/engine: realtime, filter, command_output | – | – |
| `idle_compact.go` | app/orchestrator/idle_compact | – | – |
| `interleave_split.go` | app/orchestrator/split | – | – |
| `keepawake.go` | app/orchestrator/keep_awake | – | – |
| `linked_threads.go` | app/orchestrator/prompts | – | – |
| `pr_autopilot.go` | app/orchestrator: autopilot, publisher, publish_fix | – | – |
| `pr_review_agent.go` | app/orchestrator/review | – | – |
| `prompt_suggestions.go` | app/orchestrator/suggestions | – | – |
| `scheduler.go` | app/orchestrator/scheduler | – | – |
| `steer_followup.go` | app/orchestrator/follow_up | – | – |
| `steer_pending.go` | app/orchestrator/steer_pending | – | – |
| `subagent_git.go` | app/orchestrator/subagent_git | – | – |
| `subagent_manager.go` | app/orchestrator/subagents | – | – |

### `internal/daemon/provider`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `acp.go` | app/provider: acp, acp_lines, acp_models | – | – |
| `adapter.go` | app/provider: env, tools, suggestion, providers | – | – |
| `annotations.go` | app/provider/annotations | – | – |
| `claude.go` | app/provider: claude, claude_lines, claude_models, claude_context | – | – |
| `claude_idle.go` | app/provider/claude_settings | – | – |
| `codex.go` | app/provider: codex, codex_lines, codex_models | – | – |
| `importer.go` | app/provider/importer | Session files whose name isn't UTF-8 (in GAPS) | none |
| `mock.go` | app/provider/mock | – | – |
| `ratelimits.go` | app/provider/ratelimits | – | – |
| `registry.go` | app/provider: registry, providers | At most 512 sessions at once (in GAPS) | none |

### `internal/daemon/runtime/git`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `artifacts.go` | app/git/artifacts | – | – |
| `github_repos.go` | app/git/github_repos | – | – |
| `open_regular_other.go` | none | Windows only | out of scope |
| `open_regular_unix.go` | app/git/files | – | – |
| `pr_autopilot.go` | app/git/autopilot | – | – |
| `pulllink.go` | app/git/pull_link | – | – |
| `pulls.go` | app/git: pulls, github, error | – | – |
| `repo.go` | app/git/repo | – | – |
| `rift.go` | app/git/rift | – | – |
| `rift_install.go` | app/git/rift_install | – | – |
| `runner.go` | app/git: runner, host_env | Variables that aren't UTF-8 (in GAPS) | none |
| `sandbox_creds.go` | app/git/creds | – | – |
| `snapshot.go` | app/git: snapshot, diff_parse | – | – |
| `worktree.go` | app/git: worktree, archive | – | – |

### `internal/daemon/runtime/pty`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `manager.go` | app/ptyhost: terminals, serve, shell, error | Read in full; the port guards `kill(-1)` (bug 100). A shell with no cwd and no `HOME` starts in the daemon's folder (912c9bb) | – |
| `ring.go` | app/ptyhost/ring | Read in full; faithful | – |

### `internal/daemon/runtime/workspace`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `drive.go` | app/workspace/drive_files | – | – |
| `drive_volumes.go` | app/workspace: drive, drive_files | Ported, but one caller passes it by, see handlers_threads.go | – |
| `fs.go` | app/workspace: files, path, mime | – | – |
| `mcp.go` | app/workspace: mcp, mcp_stdio, mcp_rpc | HTTP limits (in GAPS) | low |
| `memory.go` | app/workspace/memory | YAML 1.2 (in GAPS) | none |
| `open_other.go` | none | Windows only | out of scope |
| `open_unix.go` | app/workspace/files | – | – |
| `ownership_other.go` | none | Windows only | out of scope |
| `ownership_unix.go` | app/workspace/files | – | – |
| `ports.go` | app/workspace/ports | – | – |
| `procgroup_other.go` | none | Windows only | out of scope |
| `procgroup_unix.go` | app/workspace/mcp_stdio | – | – |
| `search.go` | app/workspace: search, index | Without rg, the words about an invalid expression (in GAPS) | none |
| `skills.go` | app/workspace/skills | YAML 1.2 (in GAPS) | none |
| `watch.go` | app/workspace/watch | – | – |

### `internal/daemon/sandbox`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `adapter.go` | app/sandbox: provider, secrets, error | Read in full; faithful. HTTP body cap, status→error mapping and URL redaction live in the port's web/boat layer | – |
| `boat.go` | app/sandbox: boat, boat_fork, boat_snapshots | – | – |
| `boat_oauth.go` | app/sandbox: oauth, oauth_tokens, oauth_state | – | – |
| `bootstrap.go` | app/sandbox: bootstrap, bundle, scripts | A sandbox runs the original's `novad` (in GAPS). The original's app brings a Linux build of it along; ours does only when `tools/build-macos.sh` is given one, and otherwise needs `go` and the Go sources. The sandbox agent works on a Linux build of ours | high |
| `docker.go` | app/sandbox: docker, docker_image, scripts | – | – |
| `progress.go` | app/sandbox/progress | Read in full; the port adds a `[REDACTED]` scrub the original lacks | – |
| `registry.go` | app/sandbox/sandboxes | Read in full; faithful for the built-in providers | – |
| `secrets.go` | app/sandbox/secrets | Read in full; faithful (`0600` atomic write, same token-key wipe, same mask policy) | – |

### `internal/daemon/secrets`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `dotenv.go` | app/secrets/dotenv | – | – |
| `redact.go` | app/secrets/redact | – | – |
| `secrets.go` | app/secrets: vault, names, files | A secret file that isn't UTF-8 is still refused for writing (GAPS), but its readable siblings are redacted again after a restart (912c9bb) | – |

### `internal/daemon/server`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `boat_lifecycle.go` | app/server/sandboxes | – | – |
| `handlers.go` | app/server/providers_rpc, app/rpc: envelope, registry | – | – |
| `handlers_artifacts.go` | app/server/artifacts_rpc | – | – |
| `handlers_cliupdate.go` | app/server/providers_rpc | – | – |
| `handlers_drive_mount.go` | app/server/drive_rpc | – | – |
| `handlers_features.go` | app/server: issues_rpc, automations_rpc, mcp_rpc, drive_rpc, skills_rpc | – | – |
| `handlers_multihost.go` | app/server: hosts_rpc, hosts_routing, sandboxes, sandboxes_rpc | The copy of a machine whose call was given up runs on, see 2 above | high |
| `handlers_pool.go` | app/server/pool_rpc | – | – |
| `handlers_pool_relay.go` | app/server: pool_rpc (receiving), pool_lending | – | – |
| `handlers_pr_autopilot.go` | app/server/pulls_rpc | – | – |
| `handlers_providers.go` | app/server/providers_rpc | – | – |
| `handlers_ratelimits.go` | app/server/providers_rpc | – | – |
| `handlers_reply_actions.go` | app/server/reply_actions_rpc | – | – |
| `handlers_subagent.go` | app/server/subagents_rpc | – | – |
| `handlers_threads.go` | app/server: threads_rpc, captains_rpc, projects_rpc, folders_rpc, worktrees_rpc, messages_rpc, thread_workspace, project_detect | An agent's path that ends in a space, see 1 above | high |
| `handlers_visuals.go` | app/server: visuals_rpc, visual_files | – | – |
| `handlers_workspace.go` | app/server: terminals_rpc, git_rpc, files_rpc, pulls_rpc, events_rpc | – | – |
| `launches.go` | app/server/launches | – | – |
| `mdns.go` | app/server/nearby | Only a release build listens on the Tailscale address and announces itself | none |
| `server.go` | app/server: run, jobs, access, attachments, facts; app/rpc: server, reactor, worker | A request to the pool's relay that is no WebSocket is refused in other words. At most 128 terminals and folders are watched at once (in GAPS) | low |
| `subagent_peers.go` | app/server/subagents_rpc | – | – |

### `internal/daemon/skills`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `links_other.go` | none | Windows only | out of scope |
| `links_unix.go` | app/skills/tree | – | – |
| `overlay.go` | app/skills/overlay | – | – |
| `overlay_tree.go` | app/skills/tree | – | – |
| `registry.go` | app/skills: registry, install, source, lock | HTTP limits (in GAPS) | low |

### `internal/daemon/store`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `accountpool.go` | app/store/accountpool | – | – |
| `artifact_duration.go` | app/store/artifact_duration | – | – |
| `artifact_files.go` | app/store/artifact_files | – | – |
| `artifacts.go` | app/store/artifacts | – | – |
| `automations.go` | app/store/automations | – | – |
| `db.go` | app/store/db, app/store/sqlite | A running statement can't be cut short (in GAPS) | low |
| `drive_condition.go` | app/store/drive_condition | – | – |
| `drive_memory.go` | app/store: drive, memory, attachments | – | – |
| `eventsink.go` | app/store/eventsink | – | – |
| `hosts.go` | app/store/hosts | – | – |
| `issues.go` | app/store/issues | – | – |
| `journal.go` | app/store/journal | The detail of a corrupt line was missing; ported with this audit | – |
| `launches.go` | app/store/launches | – | – |
| `migrations.go` | app/store/schema | – | – |
| `pr_autopilot.go` | app/store/pr_autopilot | – | – |
| `projects.go` | app/store/projects | – | – |
| `reply_actions.go` | app/store/reply_actions | – | – |
| `settings_misc.go` | app/store: preferences, mcp_servers, skills, notifications | – | – |
| `subagent_peers.go` | app/store/subagent_peers | – | – |
| `subagents.go` | app/store/subagents | – | – |
| `threads.go` | app/store: threads, messages, runs, folders, turn_items | – | – |
| `visuals.go` | app/store/visuals | – | – |

### `internal/exteditor`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `editor.go` | app/exteditor/exteditor | – | – |

### `internal/poolcli`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `format.go` | app/poolcli/format | – | – |
| `poolcli.go` | app/poolcli: command, run | Ctrl-C (in GAPS) | none |

### `internal/protocol`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `accountpool.go` | app/protocol/accountpool | – | – |
| `artifacts.go` | app/protocol/artifacts | – | – |
| `clone_url.go` | app/protocol/clone_url | – | – |
| `events.go` | app/protocol/events | – | – |
| `launch.go` | app/protocol/launch | – | – |
| `methods.go` | app/protocol/methods | – | – |
| `models.go` | app/protocol/models | – | – |
| `pr_autopilot.go` | app/protocol/models | – | – |
| `ratelimits.go` | app/protocol/ratelimits | – | – |
| `reply_actions.go` | app/protocol/reply_actions | – | – |
| `rpc.go` | app/rpc/envelope | What follows `invalid params:` is worded differently (in GAPS). `nova.protocol.json_syntax_error` and `json_type_error` now have Go's words | low |
| `subagent.go` | app/protocol/subagent | – | – |
| `thread_links.go` | app/protocol/thread_links | – | – |
| `visuals.go` | app/protocol/visuals | – | – |

### `internal/visual`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `bootstrap.go` | app/visual: bootstrap, script | – | – |
| `html.go` | app/visual/html | Why a local image can't be read is worded differently (in GAPS) | none |
| `image.go` | app/visual/image | – | – |
| `palette.go` | app/visual/palette | – | – |
| `types.go` | app/visual/types | – | – |
| `widget.go` | app/visual/widget | – | – |
| `widget_validate.go` | app/visual/widget_validate | What was wrong with a widget's JSON was worded differently; ported with this audit | – |

### `internal/webtarget`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `webtarget.go` | app/webtarget: webtarget, page, script | – | – |

## Tests

Outside `app/server` each package has tests of the same behaviour, often fewer and longer ones, or compares recorded answers of the Go code: `app/protocol`, `app/visual`, `app/provider`, `app/mcp`, `app/annotate`, `app/sandbox`, `app/skills` and `app/workspace` do both. These Go tests have no equivalent there:

| Go test | Why |
|---|---|
| `internal/daemon/sandbox`: `DockerLiveBootstrapNovadWithSqlitecore` | Needs a real Docker. The original skips it unless asked too |
| `cmd/nova`: `PluginsSQLiteSmoke` | Tests MyGo's SQLite plugin |
| `cmd/nova`: `StartScriptAutoRebuildAndDaemonRestart` | Tests the original's `start.sh`; ours is another script |
| `cmd/nova`: `UIGallery`, `FloatingBrowserEndToEnd`, `BrowserGlobeAndPopOutEndToEnd` and the like | Tests of the window, see the audit of the UI |
| `cmd/nova/app_test.go`, `cmd/novad/main_test.go` | No tests of the port, but covered by `app/nova/headless/drive.py`, which runs the app's state on real daemons, and by the `cli/` scenarios. Neither runs with `blood test` |

`app/server` has 37 tests for what 27 test files do in the original. The rest is left to `conformance/`, which plays a scenario against both daemons. `rig_tests.blood` runs a whole daemon in the test's process, with a fake Claude Code and Codex and a clock the test moves. On it are the tests for going on after a usage limit, for secrets, and for threads in sandboxes, which were missing at first. What neither covers:

| Go test in `internal/daemon/server` | Why not | Matters |
|---|---|---|
| `SandboxUsesHubAccountPool` | `app/server/sandbox_compare.py` tries it with real daemons; it isn't part of `blood test` | low |
| `NewbornCaptainAutoStartFailureAutoCleansUp`, `EstablishedCaptainFailurePreservedWithLastError` | No scenario lets a Captain's first run fail | medium |
| `ServerShutdownConcurrentWithRequestResolveAndCaptainCreate` | Timing. The orchestrator has a test of its own part under the thread sanitizer | medium |
| `CLIUpdateBusyRejectionAndWhenIdle`, `CLIUpdatesMultiHostFanoutAndRemoteUpdate`, `BackgroundCLIUpdateCheckerBroadcastsNeverAutoUpdates` | The scenario `providers/updates` has one host and nothing that runs | medium |
| `LaunchSurvivesHubRestart`, `LaunchDismissStopsSetup` | `launches/lifecycle` covers part of it | low |
| `KeepAwakeSettingsAndRuntimeWiring` | The orchestrator tests when it stays awake, not that the setting reaches it | low |
| `ProviderRateLimitsRPCAndDelta` | The numbers are tested in `app/provider`, the event isn't | low |
