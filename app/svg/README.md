# nova.svg

Draws SVG as the original does. It is a port of MyGo's `internal/svg` and `internal/vec`: XML, CSS with
variables and media queries, shapes, strokes, dashes, markers, gradients, clips, masks, `use`, text and
embedded `data:image/svg+xml` images, rasterized on the CPU at the exact size in pixels.

`pkg/svg` stays for small icons. Over 524 documents (diagrams of `nova.pele` with the app's theme, icons,
MyGo's and the app's test documents) it differs from MyGo in 38 % of the pixels, as it has no text, CSS,
markers, dashes or clips. This package gives the same bytes for 493 of them, and is off by at most 2 of
255 in the others.

## Calls

```blood
let doc = nova.svg.parse(bytes)?                  // Error: Malformed(why), TooComplex, Canceled
doc.w, doc.h                                      // its size in points
doc.unsupported                                   // what isn't drawn, as "<pattern>"
doc.uses_color_scheme()                           // draw it again when the appearance changes
doc.uses_current_color()

let o = nova.svg.Options { dark: true, current: 0xe4e4e7ff }     // 0xrrggbbaa; `stretch` ignores its proportions
let p = doc.draw(w, h, o)?                        // w and h in device pixels, 4096 at most
let p = doc.draw_part(w, h, nova.svg.Part { x, y, w: 900, h: 600 }, o)?   // a part of what draw(w, h) would make
```

Both need `nova.svg.Fonts`. The program provides the system's once:

```blood
provide { nova.svg.system.Lines, nova.svg.system.Fonts.System } { … }
Dep { name: "nova.svg" }, Dep { name: "nova.svg.system", allow_ffi: true }
```

`nova.svg.Fonts.None` draws no text, for tests. A `Picture` is premultiplied RGBA; `p.straight()` gives
the straight colors that `nova.ui.pictures.Pixels` and PNG files hold.

## In the window

- Parse and draw off the UI thread. A `Doc` never changes, so keep it and share it between tasks.
- Draw at the device's scale: `round(doc.w * scale * zoom)`. Draw again when the zoom or scale changes
  and show the old picture stretched until then.
- Up to 4096 pixels a side, `draw` the whole. Beyond, `draw_part` what shows, with some room around it.
- Cancel the scope to stop a drawing: it fails with `Canceled`.

## Limits

Documents come from agents and files. Nothing outside the document is ever loaded: links only work
inside it, and images only as SVG data URLs of up to 4 MiB in all, without images of their own. There are
limits on elements (262,144), their depth (256), attributes of one (4,096), nodes (131,072), nesting
through `use`, markers and masks (400), CSS work, drawing work and layer memory (1 GiB). Beyond them an
error is returned, or the rest is left out where MyGo does so. A drawing that reaches a limit has taken a
few seconds by then.

Shapes in one color are cheap where they are even: each row remembers where edges touched it, and what
lies between is drawn as one run. What stays expensive is lines with very many dashes: a dash is stroked
on its own even when it is a hundredth of a pixel, as in MyGo.

## Comparing with MyGo

`tools/blood build app/svg/parity -o /tmp/svg && /tmp/svg IN OUT 2` draws each `.svg` of `IN` into
`OUT/<name>@2.rgba` and prints its times. MyGo's `ui.ParseSVG(data).Image(w, h, color)` gives the same
bytes. Its colons between digits depend on what its font cache held before, so draw such files alone.
`fit1200` for the scale makes the longer side 1200 pixels.

Nine diagrams with thousands of nested boxes or lanes, over 75,000 units
wide, at 1200 pixels:

| | here | MyGo |
|---|---|---|
| nested boxes (six diagrams) | 0.5 to 7.4 s | 3.0 to 40 s |
| dashed borders and lanes (three) | refused: too complex | 2.2 to 11 s |

The times are from a busy machine, where a second of work takes two or more. The pixels are the same but
for one in the largest, whose channels differ by 1.
