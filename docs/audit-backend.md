# Audit of the backend

What of the original's Go code outside its UI has a counterpart here, what is missing or different, and which of its tests have no equivalent. Made on 25 December 2026 from the original at `3615bcc` and the port at `57cd6ae`. `internal/ui`, `cmd/nova/gui.go` and the phone app (`cmd/nova/mobile_*`) are left out.

## Result

222 Go files, 6,536 functions, types and constants. Apart from code for Windows and phones, one file has no counterpart at all: `internal/daemon/server/mdns.go`. No call answers "not implemented" any more. What is missing sits almost only in `app/server`, where the parts are joined:

| | What | Matters | Whose |
|---|---|---|---|
| 1 | Other devices can't find this Mac: the listener on its Tailscale address and the announcement on the local network are missing | high: phones and other machines connect by it | `app/server` |
| 2 | Our daemon doesn't lend its accounts to its sandboxes | high: agents there have no login through the pool | `app/server`, being written |
| 3 | A sandbox needs the original's Linux `novad` | high: without one, or Go and the sources, no sandbox can be set up | `app/sandbox`, being written |
| 4 | Deleting a Captain in a sandbox leaves its crew and the machine, and fails when the machine no longer answers | high: a cloud machine may go on costing money | `app/server` |
| 5 | A temporary sandbox can be deleted with archived threads still in it, when a thread is deleted from inside | medium: the archived threads are lost | `app/server` |
| 6 | A Captain can get a second Drive when its first exists as a manifest only | low | `app/server` |
| 7 | An account pool that can't start ends the daemon instead of being logged | low | `app/server` |
| 8 | The check for CLI updates in the background leaves out other hosts | low | `app/server` |
| 9 | One host that hangs delays news of subagents on the others by 15 s, not 5 | low | `app/server` |
| 10 | "Prompt queued" isn't said when a visual sends a prompt while the agent works | low | `app/ui/visuals` |
| 11 | What follows `invalid params:` isn't worded as in Go, which agents read | low | `app/rpc` |

`GAPS.md` has the differences that stay, and those of this list that wait for their owner.

Ported with this audit: what is wrong with a corrupt journal line, and with a widget's JSON, in Go's words.

## How far to trust it

- The comparison of the two daemons (`conformance/`) covers all 285 methods, 19 routes, 41 CLI commands and 85 MCP tools. In the run for this audit 2 of its entries differed, both only in the words of an error: an invalid regular expression without `rg`, and a request to the pool's relay that is no WebSocket. The 12 CLI commands of `nova` itself weren't part of that run, and the event of an available CLI update isn't covered by any.
- Of the list that `tools/audit` makes, every missing text was looked at. The functions with neither a text nor a namesake, some 1,300, were skimmed, those of `internal/daemon/server` and `cmd/nova` with more care. For most that means finding where a function went, not reading both sides line by line.
- Read against each other in full: `internal/daemon/orchestrator`, half of `internal/daemon/store`, and in `internal/daemon/server` sandboxes, calls to other hosts, launches, CLI updates and going on after a limit. A fault in the logic of the rest, with every text in place, would only show in the comparison or the tests.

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
| `manager.go` | app/ptyhost: terminals, serve, shell, error | – | – |
| `ring.go` | app/ptyhost/ring | – | – |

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
| `adapter.go` | app/sandbox: provider, secrets, error | – | – |
| `boat.go` | app/sandbox: boat, boat_fork, boat_snapshots | – | – |
| `boat_oauth.go` | app/sandbox: oauth, oauth_tokens, oauth_state | – | – |
| `bootstrap.go` | app/sandbox: bootstrap, bundle, scripts | A sandbox runs the original's `novad` (in GAPS). The original's app brings a Linux build of it along; ours does only when `tools/build-macos.sh` is given one, and otherwise needs `go` and the Go sources. The sandbox agent works on a Linux build of ours | high |
| `docker.go` | app/sandbox: docker, docker_image, scripts | – | – |
| `progress.go` | app/sandbox/progress | – | – |
| `registry.go` | app/sandbox/sandboxes | – | – |
| `secrets.go` | app/sandbox/secrets | – | – |

### `internal/daemon/secrets`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `dotenv.go` | app/secrets/dotenv | – | – |
| `redact.go` | app/secrets/redact | – | – |
| `secrets.go` | app/secrets: vault, names, files | A secret file that isn't UTF-8 (in GAPS) | none |

### `internal/daemon/server`

| Go file | Here | Missing or different | Matters |
|---|---|---|---|
| `boat_lifecycle.go` | app/server/sandboxes | – | – |
| `handlers.go` | app/server/providers_rpc, app/rpc: envelope, registry | – | – |
| `handlers_artifacts.go` | app/server/artifacts_rpc | – | – |
| `handlers_cliupdate.go` | app/server/providers_rpc | **The check in the background looks at this machine only**; the original's asks connected hosts too. A check the user asks for does both | low |
| `handlers_drive_mount.go` | app/server/drive_rpc | – | – |
| `handlers_features.go` | app/server: issues_rpc, automations_rpc, mcp_rpc, drive_rpc, skills_rpc | – | – |
| `handlers_multihost.go` | app/server: hosts_rpc, hosts_routing, sandboxes, sandboxes_rpc | **A thread deleted by someone in a sandbox** can take the sandbox with it although archived threads are left there: `others_there` skips those, the original counts them | medium |
| `handlers_pool.go` | app/server/pool_rpc | – | – |
| `handlers_pool_relay.go` | app/server: pool_rpc (receiving), pool_lending (being written) | **Our daemon doesn't lend its accounts to its sandboxes** (`servePoolRelay`), so agents there have no login through the pool. The daemon agent is at it | high |
| `handlers_pr_autopilot.go` | app/server/pulls_rpc | – | – |
| `handlers_providers.go` | app/server/providers_rpc | – | – |
| `handlers_ratelimits.go` | app/server/providers_rpc | – | – |
| `handlers_reply_actions.go` | app/server/reply_actions_rpc | – | – |
| `handlers_subagent.go` | app/server/subagents_rpc | – | – |
| `handlers_threads.go` | app/server: threads_rpc, captains_rpc, projects_rpc, folders_rpc, worktrees_rpc, messages_rpc, thread_workspace, project_detect | **Deleting a Captain that lives in a sandbox** only passes the call on. The original deletes its crew too, then the sandbox if nothing else is in it, also one that isn't temporary: here that machine stays, and may cost money. And when a sandbox no longer answers, the original forgets a Captain, or any thread of a temporary sandbox, and deletes the machine; here the call fails and the thread can't be got rid of. **A Captain made from a thread** gets a second Drive when its first exists as a manifest only (`captain_volume` asks the store, not `nova.workspace.list_volumes`) | high, low |
| `handlers_visuals.go` | app/server: visuals_rpc, visual_files | – | – |
| `handlers_workspace.go` | app/server: terminals_rpc, git_rpc, files_rpc, pulls_rpc, events_rpc | – | – |
| `launches.go` | app/server/launches | – | – |
| `mdns.go` | none | **Nothing of it is ported.** On its usual port the original also listens on this machine's Tailscale address, looks every 30 s whether that is still right, and tells the local network where it is (`_glitched-nova._tcp`). `NOVA_DISABLE_TAILSCALE_LISTEN` turns it off | high |
| `server.go` | app/server: run, jobs, access, attachments, facts; app/rpc: server, reactor, worker | **An account pool that can't start** (its tables can't be read) ends our daemon; the original writes a line and goes on. A request to the pool's relay that is no WebSocket is refused in other words | low |
| `subagent_peers.go` | app/server/subagents_rpc | Asks each host with the general limit of 15 s, the original 5 s, so one that hangs delays the others longer | low |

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

`app/server` has 9 tests for what 27 test files do in the original. The rest is left to `conformance/`, which plays a scenario against both daemons. What neither covers:

| Go test in `internal/daemon/server` | Why not | Matters |
|---|---|---|
| `AutoResumeAfterLimitResets`, `AutoResumeCanBeDisabled`, `AutoResumeSkippedAfterUserMessage`, `AutoResumeIgnoresUnrelatedFailure` | It takes a limit that ends, so minutes, or a clock the test sets | high: it sends messages by itself |
| `Secrets_ZeroExposureEndToEnd`, `Secrets_ProjectScopeSeedsSiblingThreadWithoutSQLite` | Only the parts are tested (`app/secrets`, `app/mcp`), not that a secret shows up nowhere in events, database and journals | high |
| `EphemeralSandbox_*`, `CaptainSandboxLinkedLifecycle` | The two sandbox scenarios have no thread in the sandbox. Points 4 and 5 above went unnoticed for it | high |
| `DockerAutoSleep_*` | It takes minutes without use | medium |
| `SandboxUsesHubAccountPool` | Not ported yet, point 2 | high |
| `ServeMDNSConnRepliesUnicastOnQU`, `AttachTailscaleCompanionListenerAuthAndShutdown` | Not ported, point 1 | high |
| `NewbornCaptainAutoStartFailureAutoCleansUp`, `EstablishedCaptainFailurePreservedWithLastError` | No scenario lets a Captain's first run fail | medium |
| `ServerShutdownConcurrentWithRequestResolveAndCaptainCreate` | Timing. The orchestrator has a test of its own part under the thread sanitizer | medium |
| `CLIUpdateBusyRejectionAndWhenIdle`, `CLIUpdatesMultiHostFanoutAndRemoteUpdate`, `BackgroundCLIUpdateCheckerBroadcastsNeverAutoUpdates` | The scenario `providers/updates` has one host and nothing that runs | medium |
| `LaunchSurvivesHubRestart`, `LaunchDismissStopsSetup` | `launches/lifecycle` covers part of it | low |
| `KeepAwakeSettingsAndRuntimeWiring` | The orchestrator tests when it stays awake, not that the setting reaches it | low |
| `ProviderRateLimitsRPCAndDelta` | The numbers are tested in `app/provider`, the event isn't | low |

The first three are worth writing first, in that order. They need a daemon whose clock and sandboxes a test can stand in for.
