# nova.ui.code

Code on screen: a diff viewer and an editor. Ports what Nova uses of MyGo's `ui/editor` and `internal/diff`.

```blood
// state
let e = nova.ui.code.Editor.new("main.go", text)
// before each frame, while `e.wants_frame()`
e.scale = app.scale
e.lay_out(mut highlighter, font_size, measure)
// view; `m` goes back to `e.on(m, now_ns)`, whose answer says what the app has to do
nova.ui.code.draw_editor(e, t, mut v, "editor", "main.go", { m => .Edit(m.clone()) })
```

A diff is `Diff.of_file(path, old, new, patch)` or `Diff.of_patch(p)`, with `on`, `lay_out`, `next_blink` and `draw_diff` alike. Each side is an `Editor` that only looks: it has its own carets, keys and text field, and borrows its text while a command runs (`diff_select`). In one column there is only the new text's. The last closure of `draw_diff` draws what goes under a line: `Diff.notes` says where, and how high.

| File | What |
|---|---|
| `compare`, `slide`, `patch` | Finding what changed, by lines and words; reading patches |
| `text` | A text by its lines: colors, the widths of characters, wrapping |
| `diff`, `diff_input`, `diff_select`, `diff_find`, `diff_view` | The diff viewer |
| `editor`, `editor_input`, `editor_view` | The editor: its state and edits, its keys and pointer, drawing it |
| `carets`, `edits`, `lines`, `brackets` | Many carets, many edits at once, whole lines, and brackets with their other halves |
| `folds` | Folding: what folds, and the lines that show |
| `find`, `bars` | Finding and replacing, and the bars for it and for going to a line |
| `rules` | Comments, quotes, words, indents and imports by language |
| `headers`, `transform` | Guides and pinned headers; the editor's menu, case and lines |
| `look` | Colors and painting |

- **Settings:** `wrap`, `line_height`, `placeholder`, `read_only`, `keep_bars` of an editor; `split`, `wrap`, `vivid`, `expanded` of a diff. `vivid` takes MyGo's own green and red, as on the page of a pull request.
- **Carets:** `Editor.select(anchor, head)` puts one, `Editor.head()` says where the newest is. An app with several editors copies `Editor.clip` from the one that copied to the one that pastes, before `Editor.paste`.
- **`EditorEvent` and `DiffEvent`** ask for the clipboard, the focus and a menu. `EDITOR_TEXT`, `find_field` and `go_field` name what gets the focus.
- Only what is in view is drawn. The highlighter reads on for a few frames in a long file; until then lines are plain.
