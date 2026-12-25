# Gaps against the original

What the port does differently, sorted by area. A new row goes to its area's others. How this was checked against the original's code is in `docs/audit-backend.md`.

## Waiting for their owner

Nothing stands in the way of these. The row goes with the fix.

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/server`, `app/novad/cli` | No build listens on this Mac's Tailscale address or announces itself on the local network yet. Both are ported (`app/server/nearby.blood`) and off by default | The build that takes the original's place has to set `DaemonConfig.replaces_original` in `run_daemon_command` | `internal/daemon/server/mdns.go` |
| `app/rpc` | What follows `invalid params: ` in an error is worded differently, and so is the refusal of a request to `/api/pool/relay` that is no WebSocket | `nova.protocol.json_syntax_error` and `json_type_error` have Go's words, but aren't used here yet; the other text is of Go's WebSocket library | `internal/daemon/server/handlers.go`, `handlers_pool_relay.go` |
| `app/ui/visuals` | HTML pages in a chat are live, but only their shutting in was tried with real web views, not how they show in a chat | It needs a window; being tried in the VM | `internal/ui/visuals/pool.go` |

## Reaching other machines and services

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/rpc`, `app/client`, `app/hosts` | A client can't reach a hub that only has an IPv6 address, one whose proxy speaks TLS 1.2 at most, or one behind an `HTTPS_PROXY` | `pkg/http` dials IPv4 only and has no proxies, and `pkg/tls` is TLS 1.3 only; each fails with an error that says so, except the proxy, which is ignored | `internal/client/client.go` (Go's `net/http`) |
| `app/client`, `app/hosts` | Looking up a name can't be cut short: finding hubs, and closing or cancelling a connection while it is being made, wait until the system's lookup ends | `std.sys.Dns` blocks in `getaddrinfo` | `internal/client/discover.go`, `internal/daemon/hosts/manager.go` |
| `app/client` | A streamed download doesn't follow redirects. Daemons don't send any; a proxy in front of one might | `http.Client.open` follows none | `internal/client/client.go` |
| `app/accountpool` | Providers aren't reached through an `HTTPS_PROXY`, over IPv6, or with TLS 1.2 | `pkg/http` dials IPv4 only and has no proxies, and `pkg/tls` is TLS 1.3 only | `internal/daemon/accountpool/adapter.go` (Go's `net/http`) |

## Daemon, command line and MCP

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/lifecycle`, `app/cliupdate`, `app/provider`, `app/git`, `app/ptyhost`, `app/workspace`, `app/skills` | Programs that Nova starts don't get environment variables whose value isn't UTF-8: the daemon, updaters, agent CLIs, `git`, `rg`, shells and MCP servers | `std.sys.Command.env`, `std.sys.Env` and `pty.EnvPolicy` are text; Go passes the bytes on | `internal/daemon/lifecycle/manager.go`, `internal/daemon/cliupdate/runner.go`, `internal/daemon/provider/adapter.go`, `internal/daemon/runtime` |
| `app/store` | Cancelling a task doesn't interrupt an SQLite statement that is already running or waiting for a lock (up to 5 s) | Go calls `sqlite3_interrupt` from another goroutine; the port only checks before each statement | `internal/daemon/store/db.go` |
| `app/protocol` | A raw JSON value or unknown key nested more than 128 deep is refused (Go: 10,000); NaN and infinities are written as `null` (Go fails to encode them); an object given twice under one key replaces the first instead of merging into it | `std.json` stops at 128 to bound the stack; `encode` can't fail; one read per key | `internal/protocol` (`encoding/json`) |
| `app/secrets` | A secret file that isn't UTF-8 is refused instead of read; the vault can then neither add to nor forget that thread, but `delete` works | Values are `str`; reading it loosely would write a damaged value back | `internal/daemon/secrets/secrets.go` |
| `app/secrets/keychain` | Only the login Keychain is used: no device-only or Touch ID secrets, empty secrets are refused, and items get no label | `ui.desktop.CredentialHost` offers no more. The original's desktop builds never use the Keychain, only its mobile hub does | `cmd/nova/mobile_hub.go` (MyGo `internal/darwin/secrets.go`) |
| `app/provider` | Session files whose name isn't UTF-8 aren't offered for import, and at most 512 sessions run at once | `std.sys.Fs.list` is text; sessions are slots in a fixed table, which is what lets one task serve them all | `internal/daemon/provider/importer.go`, `registry.go` |
| `app/workspace`, `app/skills` | Frontmatter is read as YAML 1.2: a tab may stand before a value, U+0085, U+2028 and U+2029 don't end a line, and unknown tags are accepted, all of which Go's reader refuses or treats as breaks. Texts with U+2028 or U+2029 are written in quotes | `pkg/yaml` is a YAML 1.2 reader; written as Go does, such a text would grow each time it's saved | `internal/daemon/runtime/workspace/skills.go`, `memory.go` (`go.yaml.in/yaml/v3`) |
| `app/workspace` | Without `rg`, regular expressions are those of `pkg/regex`, and the second line of the message about an invalid one is worded differently after `error parsing regexp: ` | Go's `regexp` words that | `internal/daemon/runtime/workspace/search.go` |
| `app/workspace`, `app/skills` | MCP servers and skills.sh are reached under the same limits as in `app/sandbox`: HTTP/1.1, IPv4, TLS 1.3 only, no proxy; an `https` reply over 8 MiB (MCP) or 4 MiB (search) fails instead of being cut there | `pkg/http`, see `app/sandbox` | `internal/daemon/runtime/workspace/mcp.go`, `internal/daemon/skills/registry.go` |
| `app/server` | On a Mac in several networks, the address announced on the local network is the first the system lists, not the one its traffic leaves by | `std.sys.Net` can't tell a socket's own address | `internal/daemon/server/mdns.go` |
| `app/sandbox` | Requests to boat.dev, Docker and GitHub are HTTP/1.1 over IPv4, with TLS 1.3 only, and ignore `HTTPS_PROXY` and the like. Over `https`, a reply over 16 MiB fails instead of being cut there | `pkg/http`'s clients do no more; Go's `http.Client` speaks HTTP/2, IPv6 and TLS 1.2, and reads proxies from the environment | `internal/daemon/sandbox/*.go` |
| `app/sandbox` | Sandboxes get this port's `novad`, which has SQLite in it, so the library the original's needs is only sent along when `NOVA_LINUX_SQLITECORE_LIB` names it. Without a prebuilt `novad-linux-<arch>`, `tools/novad-linux.sh` builds one, which needs Zig, LLVM and the Blood compiler | The original builds its own with Go | `internal/daemon/sandbox/bootstrap.go` |
| `app/skills`, `app/sandbox` | A build that doesn't take the original's place (`replaces_original` is off, the default) keeps global skills and their `skills-lock.json`, a built `novad` (`bin`) and Antigravity's sign-in for containers (`sandbox-auth`) in its data folder. With it on, they are in `~/.agents` and `~/.glitched-nova` as in the original, whatever the data folder is | On purpose: otherwise a development build would change the installed Nova's files, automatic skill updates included | `internal/daemon/skills/registry.go`, `internal/daemon/sandbox/bootstrap.go`, `docker.go` |
| `app/sandbox` | Uploading to a Docker container fails for a file name over 100 bytes or with other characters than ASCII. Nova uploads none | Go writes a PAX header for those | `internal/daemon/sandbox/docker.go` |
| `app/mcp` | An HTML file that isn't UTF-8 is shown with its bad bytes replaced; the original passes them on | `nova.visual.prepare_html` takes text | `internal/daemon/mcp/tools_visuals.go` |
| `app/visual` | Why a local image can't be read is worded differently | The text is of Go's `os` package | `internal/visual/html.go` |
| `app/poolcli` | Ctrl-C ends `nova pool` with the signal and no message, instead of `context canceled` and code 1. `login-poll`, which has to cancel the login first, does as the original | Only there is the signal watched for | `internal/poolcli/poolcli.go` |

## The app

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/nova` | A window that filled the screen opens at its normal size at the next start | `ui.set_window_chrome` places and zooms a window but can't make it full screen | `cmd/nova/gui.go` (MyGo's `window_state.go`) |
| `app/nova` | The menu of the status item says `Needs you`, `Active` or `Error` in the system's own badge, without the original's colors, and only from macOS 14 | `ui.NativeItem` has a badge text only | `internal/ui/shell/desktop.go` |
| `app/nova` | Nova for phones isn't ported | Left out of this port so far. `pkg/ui` has parts for iOS and Android, which nobody has tried with Nova | `cmd/nova/mobile_*.go`, `internal/ui/mobile` |
| `app/nova` | A shell's output is acknowledged chunk by chunk, not every fourth chunk. On purpose: the daemon stops at 64 KiB without an acknowledgement and a chunk can have over 16 KiB, so in the original a flood of output leaves both sides waiting for each other for good | Our client is right to differ; the calls are the same | `internal/client/terminal_conn.go:23`, `internal/daemon/server/server.go:60` |
| `app/nova` | A shell is attached without a size, and told its size separately. On purpose: the original names 120 by 32 as it attaches, under a viewer name the daemon makes up, and from then on the daemon ignores the sizes it sends under its own, so the shell keeps that size however large the pane is | As above | `cmd/nova/gui.go:293`, `internal/daemon/server/handlers_workspace.go:890` |
| `app/nova` | A shell opens on the machine of its thread. On purpose: the original looks the machine up by folder, using the thread drawn last, so two threads with the same path on different machines can get each other's | As above | `cmd/nova/gui.go:182` |
| `app/nova` | `SIGTERM` and `SIGINT` quit without asking about runs in progress; the runs go on. The original asks | Whoever sends a signal may not be at the screen to answer | `cmd/nova/gui.go:548` (MyGo's `signal_unix.go`) |
| `app/browse` | Pages show on macOS only; elsewhere a tab says it couldn't start | `ui.webview` has no engine on Linux and Windows | `internal/browse/sysweb/sysweb.go` |
| `app/annotate` | A cropped screenshot is always written as 8-bit RGBA | `pkg/image` decodes to RGBA8 only | `internal/annotate/crop.go` |
| `app/theme` | Menus and dialogs fade out in place, where the original also shrinks them to 97% and lowers them 4 points, in 120 ms rather than 200 | `pkg/ui` scales and moves entrances (`enter_scale`, `enter_dy`) but not exits, which take the entrance's time | `internal/ui/theme/motion.go` |
| `app/theme` | The dots around an empty state's icon don't lean toward the pointer | It needs the pointer's place and a pressure per icon in the state, for a detail few would miss | `internal/ui/theme/orbit.go` |
| `app/theme` | A lit surface (`contour`) has no drop shadow that follows its notch | Its shader draws only inside the surface; a style's shadow follows the full box | `internal/ui/theme/contour.go` |
| `app/theme/sound` | Sounds play on macOS only | The original's audio library also plays on Linux and Windows; `pkg/audio` has no output, so `sound_mac.c` is ours | `internal/ui/theme/sound.go` |
| `app/ui/composer` | The composer's edge lights up when its text has the focus, not when Tab reaches one of its buttons | `pkg/ui` tells a box about its own focus, not about the focus of what is in it | `internal/ui/thread/composer.go` |
| `app/ui/composer` | The light that sweeps over the composer leaves out a square around the send button instead of following the round notch, and the glow after a change of permissions follows the full box | As the shadow of `contour` above | `internal/ui/thread/access_fx.go` |
| `app/ui/code` | The code editor has one caret: no others with Option+click, by columns, or on each match (Select All Occurrences, Split into Lines), and no Expand Selection | The editor is written for this app, with one selection throughout | MyGo's `ui/editor` |
| `app/ui/code` | Code can't be folded, and find has neither regular expressions nor a search within the selection. A diff has no find | Not written yet | MyGo's `ui/editor` |
| `app/ui/panes` | Without a daemon, the Files pane lists nothing, where the original reads the folder on this Mac | `Desk` can't list a folder; only a window without any hub needs it | `internal/ui/panes/files.go` (`scanLocalEntries`) |
| `app/ui/panes` | A file tab on the address of a picture on the web shows the address and Open in Browser, not the picture | The window itself loads nothing from the web | `internal/ui/panes/files.go` (`renderBinaryOrMediaFile`) |
| `app/ui/panes` | A screen reader hears how a table is sorted as a description of the title, not as the column's own state | `pkg/ui` has no sort state | `internal/ui/panes/files.go`, MyGo's `ui/table.go` |
| `app/nova/desktop` | An SVG shown as a picture has no text | `Desk.picture` draws without fonts unless the desktop gives it `nova.svg.system`'s, which is being joined | `internal/ui/visuals/image_view.go` (MyGo's `ui.ParseSVG`) |
| `app/ui/settings` | The color wells of a custom theme show their color but don't open the Mac's color panel; a color is typed as hex | `pkg/ui` has no color well | `internal/ui/pages/settings.go` (`ui.ColorWell`) |
| `app/ui/settings` | Pictures in the previews of the global instructions and the prompts show their descriptions | `app/ui/pictures` loads files, attachments and visuals, not links | `internal/ui/pages/settings.go` |
| `app/ui/settings` | A browser that loads the boat.dev return page again right after signing in gets no page, where the original says "Already connected" for half a second more | The page stops listening once it has answered | `internal/ui/pages/boat_oauth_local.go` |
| `app/ui/shell` | Three-finger swipes don't step through the sidebar's threads | macOS sends them as Back and Forward keys, which `pkg/ui` is about to pass on. `State.step_thread` waits for them | `internal/ui/shell/thread_swipe.go` |
| `app/ui/shell` | Toasts fade in place as they leave, where the original also slides them 24 points to the right | As the exits of `app/theme` above | `internal/ui/shell/overlays.go` |
| `app/ui/shell` | A click on Home starts the wind's ripple as the button goes down, not up | Only the box that took the press hears the release, and the page has to keep its presses | `internal/ui/shell/shell.go` |
| `app/ui/shell` | A Captain's rename field closes, and saves, when it is scrolled far out of view | The list draws only the rows near the view, which keeps it fast with thousands of threads | `internal/ui/shell/sidebar.go` |
| `app/ui/shell` | Items of the needs-you menu have no tooltip | An item of `nova.ui.menu` holds none; what it would say is in the thread's own | `internal/ui/shell/needs_you_queue.go` |
| `app/ui/shell` | A screen reader doesn't follow the palette's choice as the arrow keys move it | The focus stays in the field, and `pkg/ui` has no active descendant | `internal/ui/shell/palette.go` |
| `app/ui/shell`, `app/ui/tile` | The pointer doesn't change to resize arrows over the sidebar's edge and the grips between panes, and a screen reader hears those as buttons | `pkg/ui` has neither a pointer per node nor a splitter's role | `internal/ui/shell/shell.go`, `internal/ui/tile/surface.go` |
| `app/ui/state` | A shortcut on the Insert key does nothing | `ui.KeyIn` has no such key | `internal/ui/state/shortcuts.go` |
| `app/ui/terminal` | In a terminal, Option+click doesn't move the shell's cursor to the place clicked | It takes the shell's marks around its prompt and a count of arrow keys; few shells send the marks | `plugins/terminal/view.go` of MyGo (`clickToMove`) |
| `app/ui/terminal` | Some paths in a terminal's output aren't links: names without a slash whose extension isn't a common one, and quoted paths with spaces | `pkg/ui/terminal` finds paths by its own rules, the original by three regular expressions | `plugins/terminal/links.go` of MyGo |
| `app/ui/terminal` | A program that copies with Kitty's own sequence (OSC 5522) copies nothing, and one that asks to read with it hears nothing, where the original says `EPERM` | Few programs use it; OSC 52 and iTerm2's `Copy` work by the original's rules | `plugins/terminal` of MyGo |
| `app/ui/terminal` | A trackpad's scrolling follows each event, where the original evens the events out over frames | To be judged by hand on a real trackpad first | `plugins/terminal/smooth.go` of MyGo |
| `app/ui/visuals` | A slider's knob doesn't grow into a lens of glass while it is held | The glass effect is the toolkit's own drawing there; `pkg/ui` has none for a control | MyGo's `ui/slider.go` |
| `app/ui/visuals` | A visual that the hub can't send isn't read from this Mac's data folder instead | `Backend.download_visual` takes no path; only daemons older than its route need it | `cmd/nova/visuals.go` |
| `app/svg/system` | SVGs have no text on Linux and Windows | Only Core Text is ported; Pango and DirectWrite are not | MyGo's `internal/text` |

## Text and diagrams

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/richtext` | Only Mermaid flowcharts render. The other 32 types (sequence, state, class, ER, gantt, pie, mindmap, git and so on) show an error that names them, above their source | `pkg/mermaid` has flowcharts alone; the original uses the Go library `pele-go` | `internal/ui/mermaid/render.go` |
| `app/richtext` | A flowchart is laid out differently, and one that is too large is refused by size instead of after 2 s | `pkg/mermaid` has its own layout and limits (400 nodes, 1,500 edges) | `internal/ui/mermaid/render.go` |
| `app/pele` | In a diagram, the private-use characters U+10F800 to U+10FFFF are drawn as U+FFFD | They stand for lone surrogates, which a Blood `str` can't hold | `pele-go` (`internal/jsstr`) |
| `app/richtext` | While a single paragraph of 200 KB without a line break streams in, each update takes about 1 ms and grows with it | The open paragraph's text is parsed again on every update, as the original does; ordinary messages take microseconds | `internal/ui/markdown/view.go` |
| `app/richtext` | Links in a text can't be reached with Tab, and a screen reader hears them as part of their paragraph | A node per link would take the pointer from selecting text; `pkg/ui` has no control that only the keyboard reaches | `internal/ui/markdown/view.go` |
| `app/richtext` | Underlines cross the descenders of letters | `pkg/ui` doesn't tell a view where a glyph's ink is | `internal/ui/markdown/spans.go` |
| `app/richtext` | In a plain text area, a line that wraps right at a tab may wrap a word earlier or later, lines with Chinese, Japanese or emoji are as high as others, and Left or Right from a selection that ends where a line wraps goes to its other end | Core Text doesn't say how it fits tabs, `pkg/ui` doesn't tell the height of a fallback font, and MyGo picks the end by where it shows | `ui/textedit.go` of MyGo |
| `app/richtext` | A screen reader hears the editors as a group with their text as its value, not as a text field, and Tab selects a plain text area's text only as the key is let go | A node with `on_input` has no role of its own, and `Focus` doesn't say that Tab brought it | `ui/textedit_client.go` of MyGo |
| `app/richtext` | Text that runs right to left is drawn, but selected and measured as if it ran left to right | The line breaking and hit testing are ours, without bidirectional reordering | `internal/ui/markdown/view.go`, `internal/ui/blockedit/editor.go` |
| `app/richtext` | An input method can't read the draft around its caret, for reconversion and suggestions | `pkg/ui` tells the system only where the caret is | `internal/ui/blockedit/editor.go` |
| `app/nova` | Not tried on macOS 13, which the original supports | `tools/build-macos.sh` builds for 13.0 (`MACOSX_DEPLOYMENT_TARGET`). That bundle opens in the macOS 14.8 VM, and clang finds no unguarded call that came after 13.0. There is no macOS 13 here to try it on. Builds without the variable need macOS 15 | `mygo.json` (`minimumSystemVersion`) |

## Bugs of the original that the port repeats

| Area | Bug | Why | Original file |
|---|---|---|---|
| `app/ui/pages` | Taking the last label off an issue isn't saved: the page shows none, and the next load brings the label back | `labelIds` is left out of `issue.update` when it is empty (`omitempty`), and the hub reads that as no change. To fix it, the parameters have to send `[]`; the hub already clears the labels then | `internal/protocol/methods.go:1485`, `internal/ui/pages/issues.go` |
