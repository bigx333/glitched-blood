# nova.pele

Draws Mermaid diagrams as SVG. It is a port of [pele-go](https://github.com/Broderick-Westrope/pele-go) v0.2.0,
itself a port of [Pele](https://github.com/obsidianmd/pele), and gives the same SVG byte for byte. Both are MIT;
see [LICENSE](LICENSE). No UI, no files, no network: text in, SVG out.

```blood
let drawing = nova.pele.render(source, nova.pele.Options {})?   // .svg .width .height .links .kind
```

`render` fails with `nova.pele.Error`: a code, a message, and the line, column and snippet when they are
known. It stops with the code `Canceled` when the caller's scope is cancelled, so a time limit is the
caller's `std.tasks.with_timeout`.

The original app calls pele-go with empty options, which measures text with the built-in Arial table
(`Measurer.Arial`), not with `fontmeasure`. `Measurer.Fonts` is the port of `fontmeasure`, for a host that
has the font files.

`gantt` needs to know what time it is and in which zone, and rendering can't look: a host passes `now`, in
milliseconds since 1970, and `zone`, from `time.load_system`. Without them it is 1970 in UTC.

## What is where

| Directory | What it does |
|---|---|
| `pele.blood`, `types.blood` | The entry, the options, and the list of diagram types |
| `core/` | Errors and where they are in the source, type detection, front matter, directives, comments |
| `js/` | What JavaScript does to text, numbers, JSON, YAML and math, where the output depends on it |
| `text/` | Measuring, labels (Markdown, HTML, entities, icons, math), wrapping |
| `svg/` | Numbers and escaping, the document and its theme, edges, markers, shapes, groups, titles |
| `layout/` | Layered layout, nested groups, components, swimlanes |
| `common/` | What several types share, from pele-go's `internal/diagrams/common` |
| `date/` | Dates as JavaScript has them, in a time zone |
| `url/` | Which links are safe, and WHATWG and IDNA parsing of them |
| `flowchart/`, `sequence/`, … | One directory for each type |
| `parity/` | A program that compares with pele-go, and the committed cases |
| `port/` | The tools for porting a type |

Directories are only for order: everything but the types is in the namespace `nova.pele`, except
`nova.pele.layout`, `nova.pele.yaml` and `nova.pele.json`. A type has its own, such as `nova.pele.pie`.

## Porting a type

A type is a directory with `<type>.blood` in it, which has:

```blood
pub fn diagram() -> nova.pele.DiagramType { nova.pele.DiagramType { kind: "pie", math: false, draw } }

priv fn draw(input: nova.pele.Input, rc: nova.pele.Context) -> Result<nova.pele.Rendered, nova.pele.Error> {
    try { … }
}
```

`kind`, `section`, `keep_comments` and `math` are the fields of the Go `core.Diagram`. `draw` does the work of
its `Parse` and `Render`. Registration is the line `nova.pele.pie.diagram(),` in `types.blood`.

Don't port by hand from an empty file. `port/draft` is a program that reads the Go code with its types and
writes most of the Blood. What it can't decide it writes as `TODO_…`, which doesn't compile.

```sh
export PELE_AREA=pele-b            # your own scratch directory, /tmp/nova-port/pele-b
app/pele/port/port.sh setup        # go: a copy of pele-go for you to change; oracle: one to leave alone
app/pele/port/port.sh draft pie    # /tmp/nova-port/pele-b/draft/pie
```

1. **Change the Go copy first**, wherever it shares data through pointers (next section), and prove the
   change with `port.sh gotest pie`. That runs pele-go's own tests, against the TypeScript library, in about a
   second. Bugs found there are far cheaper than in Blood.
2. **Draft**, and copy the files to `app/pele/pie/`. Give each a first line that says what it holds. Write
   `pie.blood` by hand from the Go file with `core.Diagram`.
3. **Check**: `port.sh check pie`. It checks a private copy of the last commit plus your directories, and adds
   the registration line there by itself. Name a shared directory too if you changed it: `check pie common`.
4. **Compare**: `port.sh build pie`, then `port.sh compare pie`. The cases are every example of the type in
   pele-go's corpus, under 7 sets of options and 2 measurers, at 3 widths, plus 40 damaged variants of each.
   Errors are compared too: message, line, column and snippet. All of them must match. If the corpus has few
   examples (the split below says how many), write more, as a JSON list of sources in
   `port/extra/pie.json`, and delete `cases/pie.jsonl` to export again. Cover each
   statement and each config key the renderer reads.
5. **Commit** the directory, the line in `types.blood`, and `parity/testdata/pie.jsonl` from `port.sh golden pie`,
   together and by path. `types.blood` is shared: add your line right before you commit, and look at its diff
   first, so that you don't commit a line whose directory isn't in yet.

`flowchart/` and `sequence/` are finished examples, and `port/pele-go.patch` shows what was changed in their
Go code to get there.

### Pointers in the Go code

Blood values don't alias. Where Go keeps a pointer to an element and writes through it, the copy must become:

- `[]*node` and `map[string]*node` → `[]node` and `map[string]int` of indexes, with -1 for nil. Compare
  indexes where Go compares pointers.
- A pointer taken to an element while the list grows → look it up again by index.
- A value changed after it was appended → make it complete first, then append it.
- A slice that two names write through → one owner, passed as `mut`.
- A tree with parent pointers → a list of nodes with indexes.
- Tables (`map[int]T` literals) → `switch` functions. Regular expressions → matchers by hand.
- `any` models and method tables → concrete types, or an enum.

`p := &list[i]` for a few lines is fine: the tool writes `list[i]` for `p`. So are closures: it lifts them to
functions, and the variables that several of them change to a state struct.

### Watch out for

- **Float order.** `a + b + c` must stay in that order, and `float64(x*y)` in Go only prevents fused
  multiply-add, which Blood does not do by itself. Use `nova.pele.sin`, `cos`, `pow`, `hypot`, `atan2` and so on, never `std`'s:
  the last bit shows in the output.
- **Numbers as text.** `x.px()` is `svg.Num`; `x.js()` is JavaScript's `String(x)`.
- **Text.** Offsets are bytes in `str` and units in `source.utf16()`; keep the one Go uses. Characters are `i64`,
  -1 for none. Use `js_trim`, `is_space`, `js_lower` and the like, which are JavaScript's idea of them. Take text out
  of a string at character boundaries only. `s[a..b]` is a view: `.clone()` it before you trim, return or keep it.
- **Map order.** `Map` keeps insertion order as JavaScript does. Where Go sorts keys, keep the sort.
- **Order of evaluation.** `return m, fill(&m)` gives the filled `m` in Go and an empty one in the draft. Call first, then return.
- **Unsigned arithmetic** wraps in Go and traps here: `wrapping_mul` and the like.
- **`map[K]bool`** becomes a set. If a stored `false` means something, give the map another value type.
- **Counting.** `0..n` with constant bounds can become `u64`, and then `i - 1` traps: write `0i64..3`.
- **Untyped results.** `let x: f64 = if a { 1.0 } else { -1.0 }` needs the type.
- **`nil` against empty.** Pointers to text, numbers and booleans are `Option`. The tool's list of struct types that
  need it is `nullable` in `port/draft/names.go`; add yours in your copy.
- **Visibility.** Methods of a `priv` struct can't be called from another file. Make the struct `pub`.
- **Recursion.** Go's stack grows and ours doesn't: 50,000 characters are room for 24,000 nested brackets. Keep the nesting on
  a list, as `parse_nested` in `usecase/json.blood` does, and move values instead of cloning them at each level.
- **Long loops.** Keep the `check_canceled()?` calls, and add one to any loop that a source can make long.
- **Recursion.** Nothing may call itself for each level of a source: 50,000 characters hold 24,000 levels, a worker has
  8 MiB of stack, and running out ends the app. Keep a stack of your own. YAML values, and JSON ones, are at most 64
  levels deep. `port/deep.py` writes sources that nest as deep as fits, and `parity deep` renders and draws them on a worker.
- **Lone surrogates** are kept as U+10F800 to U+10FFFF inside the package and written as U+FFFD.

### Shared helpers

| For | Use |
|---|---|
| Fitting the host's width | `turn_to_fit`, `tighten`, `fit_width`, `cap_width`, `title_room` |
| Labels | `layout_label`, `plain_label`, `fit_label`, `literal_label`, `break_label`, `fit_text`; drawn by `label_svg`, `left_label_svg` |
| Styles and colours | `resolve_style`, `class_names`, `series_color`, `rounded`, `text_style` |
| Edges | `route_path`, `marker`, `marker_trim`, `edge_label_svg`, `loop_path`, `SideReach` |
| Shapes | `shape_size_of`, `draw_shape`, `inset_route`, `end_side` |
| Graph layout | `nova.pele.layout.compound_layout` with `CNode` and `CEdge`, `lane_layout`, `wrap_components` |
| Errors | `syntax_error` for a place in the source, `new_error` otherwise, both with your `kind` |
| Line scanners | `skip_trivia`, `keyword_at`, `src_line_end`, `accessibility`, `word_at`, `parse_generic_types` |
| Token grammars | `new_reader` with a list of `TokenType`, from `keyword_token`, `string_token`, `title_token` and so on; `string_value`, `title_value`, `acc_descr_value` |
| Indented outlines | `parse_outline` |
| The whole SVG | `document`, with `rc.document_options()`, and `title_label` |

In the original's names: `text.Layout` is `layout_label`, `common.LineEnd` `src_line_end`, and otherwise `CamelCase`
is `snake_case`. The tool knows these.

Shared directories are open to all three of us for additions. A change to what a helper does needs a run of
`compare` for the types already in, and a message to the others. Commit it by itself, at once.

## Who ports what

33 types, of which `flowchart` and `sequence` are the examples. The other 31 are 48,600 lines of Go, split into three
parts of about 16,000. Types that share code are together, and the common ones come first. In brackets: lines of
Go, and examples in the corpus.

**A**, done: `pie` (513, 2), `git` (1360, 35), `mindmap` (544, 13), `kanban` (537, 3), `swimlane` (94, 13), `info` (151, 2),
`packet` (519, 4), `radar` (771, 3), `treemap` (913, 8), `treeview` (1231, 13), `architecture` (1835, 6), `cynefin` (762, 3),
`eventmodeling` (1237, 12), `railroad` (1824, 14), `wardley` (1711, 19), `venn` (1493, 8). 15,500 lines.

**B**: `class` (3006, 38), `state` (2901, 22), `er` (2338, 25), `requirement` (1722, 9), `usecase` (4017, 24), `block`
(2408, 30). 16,400 lines. All but `block` use the compound layout, as `flowchart` does. Done.

**C**, done: `gantt` (3251, 11) with `jsdate` (1024) and `Options.now` and a time zone, `journey` (702, 1), `timeline` (716, 14),
`quadrant` (1192, 3), `xychart` (1554, 8), `sankey` (1272, 8), `c4` (2862, 6), `ishikawa` (654, 1), `agentflow` (4506, 12), which
is a variant of `flowchart` (see `FlowVariant`). 16,700 lines without `jsdate`.

## Tests

`port.sh test <type>` runs the package's tests and `parity/golden_tests.blood`, which draws every line of
`parity/testdata/*.jsonl`. A committed case holds the source, the options, and the SHA-256 of the drawing or the whole
error, so a mismatch there is best looked at with `port.sh compare`.

Beyond those, `parity layout FILE` compares layouts alone, for changes to `layout/`. `parity helpers parity/fixtures/helpers.jsonl`
compares what the helpers give for addresses, YAML, invalid JSON, math and text widths; the tests run it too. Its lines
come from pele-go's own fixtures and `port/fixture_export_test.go`, and the DejaVu fonts it measures with have their
licence beside them. `parity time FILE` lists the slowest drawings of a file of cases.

pele-go's tests of its Go API (options as functions, the registry, `context`), of its fuzzing and of its race safety are
not ported: there is nothing here they would test.

## Limits

- A source with the private-use characters U+10F800 to U+10FFFF shows U+FFFD for them: they stand for lone surrogates.
- Drawing is quick: a flowchart of 1,000 nodes takes 5 ms, 20 groups with 340 edges between them 11 ms, on an M-series Mac.
