# Porting Glitched Nova from Go/MyGo to Blood

Goal: the same product. Same UI, same wire protocol, same database, same CLI and MCP tools.

- **Original (READ ONLY, never edit, build or commit in it):** `/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6` at `3615bcc`. MyGo: `/Users/ncamargo/go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.15`.
- **References (gitignored):** `/Users/ncamargo/Projects/glitched-nova-blood/reference/` holds `desktop/*.png` (42 scenes, dark and light, 1440x900 @2x), `mobile/*.png`, and `nova-go`, the original binary.
- **Compiler:** Blood 0.0.25, `$HOME/.blood/toolchains/v0.0.25/blood`. Language guide: `$HOME/.blood/toolchains/v0.0.25/share/skill/SKILL.md` and its `references/`, else `blood guide list`. Read SKILL.md before writing code.

## Rules

1. **Compatibility is the spec.** JSON keys, omitted-when-empty behaviour, null vs [], error codes, SQL schema, file names, file modes, env vars, CLI flags and output match the Go code. A Go `nova` client must work against the Blood daemon and the reverse, on the same data directory.
2. **Port behaviour, not Go syntax.** Write idiomatic Blood: services and layers for effects, `match`, structured tasks. Port the Go tests that pin behaviour next to the code (`*_tests.blood`); drop those that only test Go or MyGo mechanics, and say which.
3. **No silent gaps.** Never stub, fake or hardcode a result to look finished. If something can't be done, fail with a clear error, add a row to `GAPS.md` (what, why, original file) and report it.
   **Bugs of the original** are the exception to rules 1 and 2: the user wants them fixed in the port, and kept in `docs/original-bugs.md` so that they can be fixed in the original later. Found one? Add it there with place, effect and fix, and report it; fix it once the coordinator says so. The conformance harness names each deliberate difference with its number.
4. **Stay in your directories.** Each package has one owner at a time. Need a change elsewhere? Report it. Changes under `pkg/` go in `pkg/UPSTREAM.md`.
5. **Colors, type, spacing and radii come from `app/theme`**, never literals in views.
6. **Never touch real user state.** The user's own Nova runs on this machine, on `~/.glitched-nova` and port 28480. A Nova program started without a data directory opens those files, replaces that daemon and migrates its database; an unknown word or a lone flag opens the window. This happened once, through `nova-go serve --help`. So:
   - Start every Nova program (`nova`, `novad`, `nova-go`, anything you built, any test or script that starts one) with **both** `HOME=<temp dir>` and `--data-dir <temp dir>`, and `--port 0`. To read about a command, read its source, not `<command> --help`.
   - `reference/nova-go` and `reference/novad-go` refuse to run otherwise. Don't call `reference/bin/` directly. Programs you build have no such guard.
   - No `~/.glitched-nova*`, no ports 28480/28481/27480/27481, no Keychain (`NOVA_DISABLE_KEYCHAIN=1`), no real provider logins or paid API calls. Stop only processes you started, by PID: no `pkill`, no `killall`, whatever the pattern.
   - Open and save panels run outside your program and show the user's real folders even with another `HOME`. Open one only in a confined program that can't read them, or leave it untested and say so.
   - `tools/confined.sh COMMAND...` runs tests or programs that are killed as soon as they touch `~/.glitched-nova*`, `~/.claude*` or `~/.codex*`, or connect beyond loopback. It checks itself first; its header says what it can't stop, such as connecting to the user's Nova on port 28480. It comes on top of the rules above, not instead.
   - If it goes wrong anyway: stop, change nothing more, and report exactly what you ran and when.
7. **Be light on the machine:** about twenty agents share 18 cores and 48 GB. Run every `build`, `check`, `test` and `lint` through `/Users/ncamargo/Projects/glitched-nova-blood/tools/blood` instead of the compiler itself: same arguments, but at most six run at once and the rest wait. Leave room for waiting in your timeouts. Test the files you touch while iterating, and the whole package once at the end. One conformance run at a time per agent. The disk is short too: keep at most 3 GB in your folders under `/tmp/nova-port`, and delete your own old stores, builds and copies.
   - **The user's screen.** They allowed window tests on this Mac on 25 Dec, 04:25, while using it. So keep it for what only a real Mac can show (real speed, the real GPU and display, macOS 15 and later), and do everything else in the VM. One at a time: `mkdir /tmp/nova-port/screen` before, `rmdir` right after, and wait while it exists. At most two minutes each, ended by the program itself. Never go full screen, minimise or hide other apps, change Spaces, move the pointer, type or click, play sound, open the user's browser or a panel, or photograph more than your own window. Show the window without taking the focus (`orderFrontRegardless` in an accessory app) unless the test is about the focus; for that, ask the coordinator. Temporary data and home, as always. If the user complains, everything stops. `tools/blood test pkg/ui` leaves out the native tests, which open windows; to run one, name its file.
   - **No tool that asks for a password.** `sample`, `spindump`, `vmmap`, `heap`, `leaks`, `footprint`, `lldb`, `dtrace` and Instruments put a password dialog on the user's screen, as developer mode is off here; `sudo` and `osascript` do so too. Use them in the VM only. On this Mac `ps`, `lsof` and `proc_pid_rusage` tell memory and CPU without asking. If a tool stands still without using CPU, stop it by its PID and tell the coordinator.
   - **Half the cores.** The user needs the Mac beside us (25 Dec, 15:00; it restarted at 14:59 under our load, cause unknown). `tools/blood` runs two compilers with four threads each and lower priority; don't go round it, nor raise it. While the user is away there is a file `build/away`, made and removed by the coordinator only, and it runs three. One `build` at a time in any case: a release build of the app takes 18 GB of memory, which may be what brought the Mac down. One VM run or one container at a time, never both, and no load on purpose on this Mac. `/tmp` is emptied by a restart: keep patches, scripts and notes you can't lose in `build/paused/`, and commit small and often.
   - **Containers.** The user allowed Docker on 25 Dec, 14:40. It is their own engine (OrbStack), with their databases and images: never stop, change, delete or enter a container, image, volume or network that isn't ours, never `prune`, never restart the engine. Ours are named `nova-port-…`, run with limits (`--memory 3g --cpus 2`), one at a time, publish no port beyond 127.0.0.1, never mount a home folder or the Docker socket, and are removed when done, with the images and volumes made for them, by name. No real accounts or keys inside.
   - **A compiler store belongs to one folder.** Never copy one, nor point `BLOOD_DB` at another folder's: Blood would build that folder's code and only warn. `tools/blood` refuses it.
   - **`check` before `test`.** With an error in the types `blood test` can compute for ten minutes and more before it says anything. `tools/blood test` therefore runs `check` on the same paths first, which takes seconds. If somebody else's error on main is in the way, `NOVA_NO_CHECK=1` runs the rest.
   - **Windows go in the VM:** `tools/vm.sh` (its header explains it) runs programs in a macOS 14 desktop of its own and takes pictures of it. There's one desktop for everybody: `take` it just before you need it, build beforehand, and `free` it within ten minutes. Use temporary data there too, and never put anything of the user's in it. Build for it with `MACOSX_DEPLOYMENT_TARGET=14.4`, as `tools/build-macos.sh` does by itself; without that a build needs macOS 15. The compiler caches each target apart, so set it only for what goes into the VM. It is slower than this Mac, so don't measure speed in it, and it can't show what needs macOS 15 or later. Its window server sometimes stops showing new frames of a Metal window, also of a plain one without any of our code. So a still picture there proves no fault: if VoiceOver's tree is right and the picture isn't, start the program again.
8. **One shared checkout.** Everyone works in `/Users/ncamargo/Projects/glitched-nova-blood` at the same time, on `main`. So:
   - `cd` there in every command, or use absolute paths. Your session starts in the original's directory, which is read-only for you.
   - Edit only files in directories you own. Never run `git stash`, `reset`, `checkout`, `restore`, `clean`, `rebase`, `commit -a` or `add -A`, and don't switch branches.
   - Commit only your paths, often, and only when they compile: `git add <your paths> && git commit -m "..." -- <your paths>`. If `index.lock` exists, wait and retry; never delete it. Don't push.
   - To commit a change in files where somebody else has unfinished edits, make it a patch against HEAD, test it in a scratch copy, then run `tools/commit-patch.sh PATCH "message"`. It commits the patch alone and leaves their edits in place. Tell the owner.
   - Use your own compiler store: `export BLOOD_DB=/tmp/nova-port/<area>/store`. Put build output and scratch files in `/tmp/nova-port/<area>/`.
   - Blood refuses to run if any package in the workspace fails to load, even one you don't name. So build, check and test in a private copy: `cd "$(tools/scratch.sh <area> <your paths>)"`. It holds everyone's committed code plus your live files; rerun it after each edit. Edit and commit in the shared checkout only.
   - `workspace.blood` finds new packages by itself. `package.lock` should not need changes.

## Traps we have hit

- A channel closes when its last `sink()` is released. Whoever reads from a changing set of senders holds a sink of its own, or it goes deaf when the last sender leaves.
- `blood check` can pass where `blood build` refuses (`unsupported ownership: UseUninit`), for example with several `fork`s in one function that use the same service, or a layer that holds state. Fork in one place, or move those forks into a function of their own. Build a small program with your layers now and then.
- A `race` over layers that hold state, taking text or structs along, passes `check` and is refused by `build`. Pass only a number and look the rest up (`app/orchestrator/errands.blood`).
- Check and forward the same value. Go's JSON decoder folds letters in keys (`ſ`, `K`) and takes the last of two equal keys; ours doesn't fold. So what passed a check here can mean something else to a Go peer. Decode once, check that, and send on `encode(p)`, never the text that came in.
- Looking at shared state, then clearing a flag in a second locked step, loses whatever arrives in between. Do both under one lock, or look again after clearing.
- A blocked task holds a thread, and there are 16 per core. One task owns many sockets, processes or sessions; don't give each its own waiting task.
- A cancelled task can't write to the store. Work that must finish runs detached from its caller.

## Layout

One package per directory, `Package { name: "nova.<name>" }`, namespace `nova.<name>`, dependencies as plain workspace `Dep`s. Any `Dep` that leads to a package with C code (`ui`, `ui.desktop`, `pty`, our own `ffi` packages) needs `allow_ffi: true`; leaving it out breaks that package for everyone.

| Directory | Ports |
|---|---|
| `app/protocol` | `internal/protocol` except `rpc.go` |
| `app/visual` | `internal/visual` |
| `app/rpc` | `protocol/rpc.go`, HTTP + WebSocket transport, auth, streaming and credits, for server and client |
| `app/store` | `internal/daemon/store` |
| `app/secrets`, `app/lifecycle`, `app/cliupdate`, `app/browsermcp`, `app/exteditor`, `app/webtarget`, `app/annotate` | same-named Go packages |
| `app/git`, `app/ptyhost`, `app/workspace` | `internal/daemon/runtime/{git,pty,workspace}` |
| `app/skills`, `app/hosts`, `app/sandbox`, `app/accountpool`, `app/provider`, `app/orchestrator`, `app/mcp`, `app/server`, `app/client`, `app/poolcli` | same-named Go packages |
| `app/theme` | `internal/ui/theme` |
| `app/richtext` | `internal/ui/{blockedit,markdown,mermaid}` |
| `app/ui` | the remaining `internal/ui/*`, one subdirectory each |
| `app/nova`, `app/novad` | `cmd/nova`, `cmd/novad` |
| `app/gallery` | the scenes of `cmd/nova/ui_gallery_test.go`, rendered headless to PNG |
| `app/parity` | tools that compare the port with the original |

## UI architecture

Blood's `ui` is `draw(state, mut view)` plus `on(mut state, msg)`; MyGo is retained signals. So:

- One `AppState` value holds everything the Go `AppState` and the view-local signals held. View-local state gets a struct in the state, keyed by thread, tab or pane id. `draw` never does I/O and never mutates.
- One root `Msg` with one variant per area, each wrapping that area's own enum: `Msg.Shell(ShellMsg)`, `Msg.Thread(ThreadMsg)`, and so on. Areas define their enum and their `on_*` in their own directory.
- Background work posts results to the UI thread as messages.
- MyGo's flex layout differs from `ui.Box`. Match the reference picture, not the call structure.
- Sizes are DIPs in the original and points here: 1:1.

## Done means

UI: the scene rendered by `app/gallery` matches `reference/desktop/<scene>.png` in dark and light: same text, icons, colors, and positions within 1 pt. Look at both images yourself; a diff score alone doesn't count. The references come from a software rasterizer without glass, blur or shaders: for those, port the Go code and `.kage` sources.
Backend: ported tests pass, and the area's calls behave the same against `reference/nova-go`.
