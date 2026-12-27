# Glitched Blood

A port of [Glitched Nova](https://github.com/bigx333/glitched-nova), a Mac app and daemon for running coding agents side by side, from Go and MyGo to [Blood](https://github.com/anomalyco/blood). It keeps the original's protocol, database, command line and MCP tools, so either one's app works with the other's daemon.

**New, and not yet used with real accounts for long.** Use the original for your work.

| Part | State |
|---|---|
| Daemon (`novad`, `nova daemon`), command line, MCP servers | Works. `conformance/` compares it with the original call by call |
| Mac app | Works, with all of the original's screens. Compared with the original picture by picture |
| Phones | Not ported |

What differs from the original for good or for now is in [GAPS.md](GAPS.md). Bugs of the original that turned up on the way are in [docs/original-bugs.md](docs/original-bugs.md).

## Build and start

You need a Mac with Apple silicon, macOS 15 or later (to build; the app is built for macOS 14.4 or later, and was tried on 14 and 27), Xcode's command line tools, and [Blood](https://github.com/anomalyco/blood#get-started) 0.0.25: after its installer, run `blood toolchain install 0.0.25`.

```sh
tools/start.sh                          # build if needed, and try the app on temporary data
tools/start.sh --data-dir ~/nova-try    # keep the data
tools/start.sh --data-dir ~/nova-try --real-home   # with your agents' logins

tools/build-macos.sh                    # build/darwin-arm64/Glitched Nova Blood.app
tools/build-macos.sh --novad            # build/darwin-arm64/novad, the daemon alone
```

The first build takes a few minutes. `--help` on either script lists the rest.

**Next to an installed Nova.** These builds are an app of their own, "Glitched Nova Blood": own identifier, own settings, data in `~/.nova-blood`, no `nova://` links. They refuse to open `~/.glitched-nova`. Two things are still shared if you give one your own home folder: skills you install go to `~/.glitched-nova/skills`, and programs for sandboxes are kept in `~/.glitched-nova/bin`.

`tools/build-macos.sh --release-identity` makes a build that takes the original's place, with its name, links and data. Don't open one beside the original.

A bare `nova` or `novad` you build with `blood build` has no such protection. Give it `--data-dir` and `--port 0`.

## Test

```sh
tools/blood check
tools/blood test app/orchestrator       # one package
tools/confined.sh COMMAND...            # kills COMMAND if it touches your real data
cd conformance && go run . check -bin ../build/darwin-arm64/novad
```

`tools/blood` is the compiler, limited to a few runs at once.

## Around the repository

`app/` is Nova, one package per directory. `pkg/` has Blood's packages with our changes ([list](pkg/UPSTREAM.md)). [PORTING.md](PORTING.md) has the layout and the rules for working here.

## License

None yet: the original has none, and this is a port of it. See [LICENSE](LICENSE). Parts by others are in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
