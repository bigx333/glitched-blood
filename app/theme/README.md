# nova.theme

The design system every screen draws from: palettes, type, spacing, icons and controls. Ported from `internal/ui/theme`. Views never write a literal color, size, weight or radius.

## Build a screen

Everything hangs off a `Look`: the palette and the frame's motion state.

```blood
fn draw_card(t: nova.theme.Look, mut v: ui.View<Msg>, title: str) {
    v.col("card", ui.Box { gap: 8.0, pad: nova.theme.edge_pad(12.0, 12.0), style: v.style(t.card_style()) }) { mut v =>
        t.text(mut v, "title", title, .{ style: .Title, w: .Fill })
        t.text(mut v, "body", "Two lines at most.", .{ w: .Fill, wrap: true })
        t.button(mut v, "open", .{ variant: .Primary, icon: "plus", label: "Open" }, .Open)
    }
}
```

- Make one `Look` per frame: `Look { now_ns: v.now_ns, reduce_motion: …, ..Look.new(palette_for(dark, overrides)) }`.
- `.{ … }` fills in the options struct (`Text`, `Button`, `Chip`, `ListRow`, `Field`…), so you don't spell its name.
- At startup, before the first window, call `nova.theme.setup()`: it turns on sRGB blending and font smoothing and compiles the shaders. On each window, call `install_fonts(mut sh, "<repo>/app/theme/fonts")` before the first frame, or text falls back to the system font and app icons go missing.
- A color goes into a `ui.Style` as `t.p.card.to_ui()`. Translucent tokens blend as they do in the original.
- See each control in `app/gallery/kitchen_sink.blood` and `extras.blood`.

Surfaces come as styles (`panel_style`, `card_style`, `popover_style`, `modal_style`…), with their borders and shadows. One that appears over the screen gets `t.enter(.Pop, t.popover_style())`, the original's `Enter(EnterPop)`.

A theme can bring more than colors (`vampire.blood`, `Palette.flair`): inks for what glows, a face for Home's title, an icon. So take the window's palette from `AppState.colors()`, the light's colors from `Palette.spectrum()`, and draw thin marks such as bars, carets and spinners in `accent_bright`: an accent can be too dark for them. Its change soaks through the window (`soak.blood`); `app/ui/window/soak.blood` says when, and to look at it frame by frame, draw `soak_draw` over two pictures with a `time` of your own.

Effects: `shimmer`, `wave`, `contour` (the composer's notched, lit surface), `effort_glow`, `electric_border` and `background`. The references were drawn without a GPU, so `frozen: true` draws the flat fallbacks they show. `app/gallery/effects.blood` has the live ones.

The ribbon is up to 27,000 small squares. The GPU places and colors them itself (`SHEET` in `shaders.blood`) from the numbers of `Look.sheet`, and moves them by the window's clock: while nobody touches it, the app draws nothing for it. `sheet_tests.blood` says the same in Blood and compares the pictures, so a change to one belongs in both.

## From MyGo to `ui.Box`

| MyGo | Here |
|---|---|
| `Grow(1), MinWidth(0)` on a text | `w: .Fill` |
| `Grow(1), Basis(0)` on siblings | `w: .Fill`, if their paddings are equal. MyGo shares out the *content* width, so with different paddings give fixed widths |
| `Width(Fill)` | the default: `ui.Box` fills its width and hugs its height |
| no width, or `NoShrink` | `w: .Hug` |
| `Align(Center)` in a row | `align: .Center`. The default is `.Start`, not stretch |
| `Align(Stretch)` in a row | `h: .Fill` on each child |
| `Padding(v, h)` | `pad(v, h)`. `ui.Insets.xy` takes horizontal first |
| `BorderWidth(1)` with padding | `edge_pad(v, h)`. A border takes room in MyGo and none here |
| `Margin(16, 0, 0, 0)` | a `v.spacer`, or `pad` on a wrapper |
| `Wrap(true)` | `v.wrap(key, box, -1.0)`; its children are `.Hug` or fixed |
| `SingleLine(true)` | the default of `t.text`; `wrap: true` turns it off |
| `Balance(true)` | `t.balanced` |
| `Hover(TextColor(…))` | `hover:` on `t.text`, `t.icon` and `t.glyph`; it follows the control around it |
| `Position(Absolute)` over a box | a `v.stack` with a `.Fill` child |
| `Icon("plus", 14, c)` | `t.icon(mut v, "key", "plus", 14.0, c)` |
| `GlitchedSVG("clock")` | `t.glyph(mut v, "key", .Clock, 14.0, c)` |

A new SF Symbol needs a line in `tools/symbols.txt` and a run of `tools/symbols.swift`; without it `t.icon` draws a circle. A new SVG goes in `icons/`; then run `tools/iconfont.swift` and add it to `Glyph`, in file name order.

## Traps

- `draw` runs when something changes, not every frame. Anything drawn at `now_ns` (orbit, strike) moves only while the app asks for redraws. What shows for as long as something works (`activity`, `spinner`, `breathing_dot`, `shimmer`) is a shader on the window's clock and needs none: keep it so, as a single stroke with a `Drift` makes the app draw the whole window for each picture. The constants say for how long: `ORBIT_NS`, `STRIKE_NS`, `ZAP_NS`.
- Text cut with an ellipsis needs a bounded parent: `w: .Fill`, or `.Hug` in a row that is too narrow. `pkg/ui` lets text run over by up to 1 pt before it cuts.
- `v.on_click` goes first inside a container, or right after it closes. After a child, it attaches to that child.
- An icon-only control needs a `tooltip`: that is its accessible name. A container can't be given a name in `pkg/ui`, so group labels ("View", "Grouping") are missing.
- A handler that answers a press with `.Send` takes the pointer, so the control no longer sees its click. `charged_button` shows how to send both.
- Measured widths (`button_width`, `text_width`) are exact only with the window's fonts, not with `ui.OutlineText` in tests.
- In a row, a hidden or empty child still costs a `gap`.
- A trailing closure can't be called from two places in an `@inline` function; take a `fn(…) -> Msg` instead.

## Check it

`palette_tests.blood` holds every token of 20 themes as the original prints them. Pixels and positions are checked by `app/gallery` and `app/parity`.

## Sounds

`app/theme/sound` holds the completion and alert cues: `nova.theme.sound.Player {}.play("chime")`, inside `provide { nova.theme.sound.Speaker }`. It returns at once, and does nothing for `""` or an unknown name.
