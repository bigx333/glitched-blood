# nova.ui.menu

What opens beside a button or at the pointer: popovers with contents of your own, and menus. It looks and behaves as MyGo's `PopoverBase`, `PopoverMenuButton` and `ContextMenu` do in the original.

Depend on it with `Dep { name: "nova.ui.menu", allow_ffi: true }`. A panel is drawn where its button is, inside your area's view. Nothing around it clips it, and `window` needs no change.

## A popover

```blood
pub struct State { …, pub pop: nova.ui.menu.Popover = nova.ui.menu.Popover.new() }
pub enum Msg { …, Pop(nova.ui.menu.PopoverMsg) }

.Pop(m) => s.pop.on(m, mut cx.cmds),                                    // in `on`

v.stack("model", ui.Box.hug()) { mut v =>                               // in the view
    t.button(mut v, "button", .{ label: "Model" }, .Nothing)
    s.pop.panel(mut v, t, "model", .{ w: 512.0, place: .{ side: .Top, offset: 8.0 } }, Msg.Pop) { mut v => … }
}
```

`s.pop.close(mut cx.cmds)` closes it, as after a choice. `surface` is `.Floating` (pickers), `.Plain` (MyGo's own popover) or `.Bare`. Set `max_h`, `pad` and `gap` as in a `ui.Box`. The panel goes to the side where its contents fit, also when they grow while it's open, and scrolls when they fit on neither. To focus a control in it, `cmds.focus(nova.ui.menu.contents_id(<the stack's id>).child("search"))`.

## A menu

```blood
pub struct State { …, pub menu: nova.ui.menu.Menu = nova.ui.menu.Menu.new() }
pub enum Msg { …, Menu(nova.ui.menu.MenuMsg<Msg>) }

.Menu(m) => if s.menu.on(m.clone(), mut cx.cmds) is .Some(chosen) { on(mut app, mut s, chosen.clone(), mut cx) },

v.stack("more", ui.Box.hug()) { mut v =>
    t.icon_button(mut v, "button", "ellipsis", "More", s.menu.is_open("more"), .Nothing)
    s.menu.button(mut v, t, "more", .{ align: .End }, { m => .Menu(m.clone()) }) {
        [nova.ui.menu.action("Rename", .Rename), nova.ui.menu.separator(), nova.ui.menu.Item { danger: true, ..nova.ui.menu.action("Delete", .Delete) }]
    }
}
```

A choice closes the menu and comes back from `Menu.on` as your own message.

- **Items:** `action`, `check`, `radio`, `submenu(label, [items])`, `heading` (a title, which can't be chosen) and `separator`. An `Item` also has `subtitle`, `trailing`, `keys`, `icon`, `danger` and `disabled`.
- **At the pointer:** `s.menu.context(mut v, t, "row", { m => … }) { items }`, after what is right-clicked. A view that hears of right clicks itself, as the Markdown reader does, calls `s.menu.open_at(key, x, y, focus)` and draws the menu with `s.menu.overlay(…)`.

## Rules

- What opens it has the key `button`, in a `v.stack` of its own. The message you give that control is not sent.
- Keys are unique in the area. One `Popover` and one `Menu` are enough for all of an area's; a popover inside another needs its own.
- A press outside closes it and does what it was for, as in the original: what lies under it lights up too. For a list that a value is picked from, the original's `ui.Select`, give `Place { holds_press: true }`: there the first press outside only closes it.
- Escape closes it and gives the focus back.
- It closes when the window is resized, where the original's follows its button.
- `pkg/ui` has no accessible roles for menus: items are read as buttons, with their mark and shortcut.
- On its way to an open submenu the pointer may cross other items. In the original one that rests there for 0.3 s takes the highlight; here it does when the pointer moves again.
- A long menu scrolls by the wheel and the keys, without a scroll bar.
