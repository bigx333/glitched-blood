# nova.ui.pagekit

The pieces every full page is built of, with the original's measures (`internal/ui/pages/pages.go`). They are plain functions over your own message type. Depend on it with `Dep { name: "nova.ui.pagekit", caps: [.Fs], allow_ffi: true }`.

```blood
v.row("bar", nova.ui.pagekit.bar()) { mut v =>
    v.wrap("lead", nova.ui.pagekit.lead(), nova.ui.pagekit.LEAD_LINE_GAP) { mut v =>
        nova.ui.pagekit.search(t, mut v, "search", s.search, "Search issues...", 288.0) { move x => .Search(move x) }
        v.row("filters", nova.ui.pagekit.filters()) { mut v =>
            v.stack("project", ui.Box.hug()) { mut v =>
                nova.ui.pagekit.filter_button(t, mut v, "Project", name, s.menu.is_open("project"), .Nothing)
                s.menu.button(mut v, t, "project", .{}, { m => .Menu(m.clone()) }) { [nova.ui.menu.radio("All projects", s.project == "", .Project(""))] }
            }
        }
    }
    nova.ui.pagekit.page_action(t, mut v, "new", "plus", "New Issue", !empty, .New)
}
v.row("tabs", nova.ui.pagekit.tabs()) { mut v => nova.ui.pagekit.tab(t, mut v, "all", "issues", .{ label: "All", count: "11", on: true }, .Tab(.All)) }
t.divider(mut v, "under-tabs")
v.row("head", nova.ui.pagekit.header(t, mut v)) { mut v => … }
t.divider(mut v, "under-head")
s.lane.draw(mut v, "list", "Issues", heights, Msg.Lane) { mut v, i => … }
```

| File | What |
|---|---|
| `bar.blood` | The bar, search, filter buttons and chips, the main action, tabs, the bar for selected rows |
| `row.blood` | List header, column widths, check box, title, code, date, diff and label cells |
| `lane.blood` | `Lane`: a list that draws only the rows in view, however many there are |
| `detail.blood` | Property rows and their menu buttons, titled sections, cards, comments |
| `text.blood` | `when` ("5m ago"), `month_day`, `file_size`, names of projects and folders, `matches` |

- **`Lane`:** keep one per list in your state, and `.Lane(m) => s.lane.on(m)`. It needs each row's height up front, so group titles, gaps and the 8 pt above the first row are rows too. When a control in a row takes the focus, `lane.reveal(heights, i)` says how to bring the row into view.
- **`record`:** a row is one button with the row's name; its check box and actions are controls inside it. What shows only under the pointer (`inherit_hover`) looks for the nearest control around it, so without that button it would be the list, and one row under the pointer would light them all.
- **`prop_pick`** is the box for a property's button and its menu; **`wide_button`** is a button as wide as its place; **`switch`** is an on-off switch without a label.
- **Empty lists** are `t.empty_state`, as wide as the page. While one shows, the bar's action isn't primary.
- **Narrow pages:** the room comes to your `lay_out`; keep it in your state. The original goes to two-line records below 1040 pt.
