# Third-party notices

What Glitched Nova (Blood) contains or was ported from. The full license texts are in [licenses/](licenses/), and in an app's bundle in `Contents/Resources/licenses`.

| Work | Where | License | Copyright |
|---|---|---|---|
| [Blood](https://github.com/anomalyco/blood) 0.0.22 | `pkg/`, changed as `pkg/UPSTREAM.md` lists, and its standard library in every program | MIT: [Blood.txt](licenses/Blood.txt) | 2026 Anomaly |
| Works in Blood: Unicode data, zstd, libdeflate, Ghostty, musl and others | `pkg/`, standard library | Each its own: [pkg/THIRD-PARTY-NOTICES.md](pkg/THIRD-PARTY-NOTICES.md) (`Blood-third-party.md` in a bundle), [Unicode.txt](licenses/Unicode.txt) | See there |
| [MyGo](https://github.com/egoist/mygo) 1.0.0-beta.15 | Ported: the Markdown parser and view and the highlighter in `app/richtext`, effects in `app/theme`, the background in `app/ui/wind` | MIT: [MyGo.txt](licenses/MyGo.txt) | 2026 MyGo contributors |
| [pele-go](https://github.com/Broderick-Westrope/pele-go) 0.2.0, a port of [Pele](https://github.com/obsidianmd/pele) | Ported: `app/pele` | MIT: [Pele.txt](licenses/Pele.txt) | 2026 Brodie Westrope; 2026 kepano |
| [Space Grotesk](https://github.com/floriankarsten/space-grotesk) Medium | `app/theme/fonts/SpaceGrotesk-Medium.ttf` | SIL Open Font License 1.1: [SpaceGrotesk.txt](licenses/SpaceGrotesk.txt) | 2020 The Space Grotesk Project Authors |
| [Bodoni Moda](https://github.com/indestructible-type/Bodoni) Regular | `app/theme/fonts/BodoniModa-Regular.ttf` | SIL Open Font License 1.1: [BodoniModa.txt](licenses/BodoniModa.txt) | 2020 The Bodoni Moda Project Authors. Changed: one weight at one optical size (400, 26) of the variable font, with its Latin letters only |
| [Solar Icons](https://www.figma.com/community/file/1166831539721848736) | `app/theme/icons`, except the brand marks and the lightning bolts; as glyphs in `NovaIcons.ttf` | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | 480 Design. Changed: turned into a font |
| [Octicons](https://github.com/primer/octicons) | `app/richtext/draw/icons`; as glyphs in `RichIcons.ttf` | MIT, the text of [MyGo.txt](licenses/MyGo.txt) | GitHub Inc. |
| [robfig/cron](https://github.com/robfig/cron) 3.0.1 | Behaviour and error texts: `app/orchestrator/cron.blood` | MIT: [cron.txt](licenses/cron.txt) | 2012 Rob Figueiredo |
| [doublestar](https://github.com/bmatcuk/doublestar) 4 | Behaviour: `app/workspace/glob.blood` | MIT: [doublestar.txt](licenses/doublestar.txt) | 2014 Bob Matcuk |
| [go-yaml](https://github.com/yaml/go-yaml) 3 | Behaviour: `app/workspace/frontmatter.blood`, `yaml_*.blood` | MIT and Apache 2.0: [yaml.txt](licenses/yaml.txt) | 2006-2011 Kirill Simonov; 2011-2019 Canonical Ltd |
| [Go](https://go.dev) standard library | Behaviour, tables and error texts, such as URLs, JSON and media types: `app/protocol`, `app/workspace` | BSD 3-Clause: [Go.txt](licenses/Go.txt) | 2009 The Go Authors |
| [musl](https://musl.libc.org) 1.2.5 | The C library in `novad` for Linux | MIT and others: [musl.txt](licenses/musl.txt) | 2005-2020 Rich Felker and others |
| [Zig](https://ziglang.org) 0.16 | Parts of the C library and compiler helpers in `novad` for Linux | MIT: [Zig.txt](licenses/Zig.txt) | Zig contributors |
| [SQLite](https://sqlite.org) 3.53.4 | `app/store/sqlite/vendor`, in `novad` for Linux | Public domain | |

Not included, but used on the machine: SQLite, as macOS has it; and Apple's system fonts and SF Symbols, which the app draws through the system.

The marks of Claude, OpenAI, Gemini and Grok in `app/theme/icons` belong to their owners. They only show which provider an agent runs on.
