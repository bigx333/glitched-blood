# nova.richtext

Markdown, code highlighting, the block editor's model and Mermaid, up to the point of drawing. Ported from `internal/ui/markdown`, `internal/ui/blockedit`, `internal/ui/mermaid`, and MyGo's Markdown parser and `ui/syntax`. It draws nothing and knows no colors: a view walks a list of parts and takes colors, icons and spacing from `app/theme`.

| Directory | What |
|---|---|
| `markdown/` | The parser: a document that grows as text is appended |
| `syntax/` | 37 languages, a line at a time |
| `view/` | `Markdown`: the parts to draw, reveal, links, copying |
| `draft/` | `Draft`: the composer's text, code blocks, undo, paste |
| `diagram/` | Mermaid flowcharts and their cache |

All offsets are bytes of UTF-8 (the original counts runes in places). `NIL` means none.

## Showing Markdown

Keep one `Markdown` per message and one `Highlighter` per app.

```blood
let h = Highlighter.new()
let m = Markdown.new(Options { look: chat_look })
m.set_streaming(true)
m.append(chunk)                      // or m.set(whole_text), which finds what is new itself
let again = m.update(mut h, resolver, Update { now: v.now_ns, reduce_motion, resolver_revision })
```

`update` brings the parts up to date. While it returns true, text is still coming in or fading: ask for another frame. When the stream is done call `set_streaming(false)`; what is left still comes in. `is_revealed` says when to show a reply's time and actions. For text that doesn't stream, `m.show(mut h, resolver, text)` does it all at once.

`Options.extensions` says which syntax beyond CommonMark is read; all of it is by default, except front matter and math between single dollar signs. `Reveal` sets the unit (word by default), the catch-up time and the fade.

### Walking the parts

`m.parts()` is a tree in a flat list. A part's children follow it, up to its `next`:

```blood
fn draw_parts(m: Markdown, from: u64, to: u64) {
    let i = from
    while i < to {
        let next = m.parts()[i].next
        // Draw part i here; a container draws its children inside it:
        if next > i + 1 { draw_parts(m, i + 1, next) }
        i = next
    }
}
draw_parts(m, 0, m.parts().len())
```

Quotes and lists nest at most 100 deep, as in the original, whatever the text.

| `kind` | Shows |
|---|---|
| `Paragraph`, `Heading`, `Cell` | `text` |
| `Code` | `code`, highlighted, with its language |
| `Html`, `Math`, `FrontMatter` | `code`, as plain text in the code font |
| `Images` | `images`: a paragraph of images alone. `pending` ones have no address yet |
| `Rule` | A line |
| `Quote`, `Alert` | Children, beside a bar. The alert's title and icon are the view's |
| `List` → `Item` | Children. The item's `Marker` is a bullet, a number or a check box (`line` is where it is in the source) |
| `Table` → `Row` → `Cell` | Row 0 is the header |
| `Footnotes` → `Footnote` | Children, below a rule |

- `gap` is the room above the part in points. Nothing else separates blocks.
- `alpha` is the opacity of a part fading in whole. Text fades by its runs instead.
- **Memoize by `id` and `revision`.** The id stays while the part is the same block; the revision changes when anything in it does, children included. While a reply streams, only the last parts change.
- Table columns: start at 0 and call `look.column_width(current, text_width)` for each cell. While the table is `open`, keep the widths from the last frame, so that columns only grow.

### Text

`Text.plain` is one string to shape. `Text.runs` cover it in order, each with a `RunStyle`: size in points, weight, italic, underline, strike, `mono`, `chip` (a code span's background), `marked` (a highlight) and an `Ink` (`Body`, `Strong`, `Muted`, `Quote`, `Heading`, `Link`, `Code`) that the theme turns into a color. Multiply that color's opacity by the run's `alpha`.

- **Links:** a run's `link` is an index in `Text.links`; `text.link_at(byte)` finds the one under the pointer. `Open` goes to `dest` (check `safe_to_open` before giving it to the browser), `Anchor` scrolls to `m.anchor(dest)`, `Footnote` to `m.footnote(dest)`; both return a part's index. A link that isn't `live` is still being written: show it, but don't act on it.
- **Widgets:** a run whose `widget` isn't `NIL` is a single U+FFFC, where the view puts an element of its own, such as an action's button.
- **Resolver:** the app implements `Resolver` to say how a link shows, and where code spans, mentions and references go. Change `resolver_revision` when its answers may have changed, such as when files are found; only the texts whose answers differ are made again. `NoResolver` resolves nothing.

### Code

`Code` has a line per `CodeLine`: `text`, its `tokens` and its `start` in the code. A token has a `TokenKind`, which the theme maps to a color; what no token covers is plain. `code.text()` is what Copy takes. For files, use `grammar_for_file(name)` or `grammar_for_text(name, text)`, which also looks at a script's first line, with `Highlighter.tokenize`, passing each line the state the one before returned.

### Selecting and copying

A `Place` is a part's index and a byte of its text. `Selection.between(a, b)` orders two of them, `m.select_all()` takes everything, and `m.text_len(part)` is `NIL` for parts without text. Indexes hold until the next `update`. Copy with `copy_text`, `copy_markdown` and `copy_html`; put the text and the HTML on the clipboard together.

## The editor

`Draft` holds paragraphs, the selection and the history. The view shapes `paragraphs()`, draws `blocks()` (prose, or a code block with its language) and sends it the keys:

| Key | Call |
|---|---|
| Typing | `type_text(text, now)` |
| Enter, Shift+Enter | `enter(shift)`. False: plain Enter in prose, which sends |
| Tab, Shift+Tab | `tab(out)`. False: move the focus |
| Up, Down | `up(first_row)`, `down()`. False: move the caret |
| Backspace, Delete | `backspace(unit, now)`, `delete_forward(unit, now)` |
| Undo, redo | `undo()`, `redo()` |
| Copy, cut, paste | `selected_markdown()`, `cut()`, `paste(markdown)` |
| Double click | `word_at(at)`, then `select` |

`markdown()` is what is sent and saved, `reset(markdown)` loads a draft without history, and `version()` changes with the text. Moving the caret between rows and showing an input method's composition need the layout, so they are the view's; commit a composition with `replace_range`.

## Mermaid

A `Code` part whose language `is_mermaid`:

1. While `code.open`, show its source. Half a diagram never shows an error.
2. Then make its key: `diagram_key(source, colors, day)`, the day being the local calendar day.
3. When `cache.touch(key)` is false, run `render_diagram(source, colors, measure)` in a task, showing the source meanwhile, and `put` the result under that key.
4. Draw `cache.get_view(key)`: its `scene` at `fit_diagram(width, height, DIAGRAM_MAX_WIDTH, DIAGRAM_MAX_HEIGHT)`, or `Unable to render diagram: ` and its `error` above the source.

`caption` and `title` name it. `DiagramColors` must be opaque: draw the theme's colors over the code block's background first. Only flowcharts render; every other type gives an error that names it (`GAPS.md`).

## Checking it

`blood test app/richtext`. The cases in `testdata/` were recorded from the Go code:

- `markdown_cases.json`: 872 documents and MyGo's HTML for them, from its parser's tests.
- `token_cases.json`: tokens in 25 languages, from MyGo's highlighter tests.

`tables/` and `syntax/rules.blood` are generated from Go's Unicode tables and MyGo's language definitions. Don't edit them by hand.

The parser, highlighter and Markdown view are ports of MyGo's code, under its license: see `LICENSE`.
