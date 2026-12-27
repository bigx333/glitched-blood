# nova.ui.wind

The texture behind the chat pane: monospaced characters that a wind lights in passing gusts, that the pointer warms and clicks ripple. It ports `internal/ui/wind`, which is adapted from MyGo's wind example (MIT License, Copyright (c) 2026 MyGo contributors).

```blood
nova.ui.wind.setup()?                                        // beside nova.theme.setup, once
let glyphs = nova.ui.wind.load_glyphs(mut sh, scale)          // per window, again when its scale changes
let texture = nova.ui.wind.Texture.new(seed)                  // in the state

texture.move_to(x, y, now_ns)                                 // the pointer moved over the pane
texture.tap(x, y, now_ns)                                     // the left button came up
texture.set_still(reduce_motion)
texture.tick(now_ns)                                          // before each redraw
texture.next_frame(now_ns)                                    // when to redraw; .None: no need
texture.draw(mut v, "wind", glyphs, w, h, dark)               // under the pane's content
```

- Times are `v.now_ns`, places points of the pane. Redraws in between are harmless: the texture moves at its own pace, 25 frames a second, or 100 while a click's ripple runs out. Once it has come in and no hand stirs it, it blows by the window's clock (`Texture.runs`) and wants no redraws; call `rest` where it is to stop, as behind another app.
- `load_glyphs` answers `.None` where the host can't draw offscreen. Then show no texture, as the original does without a GPU: the gallery's references have a plain canvas there.
- `reseed` starts another wind, in other characters. The original's `Wake` has no counterpart, since the wind no longer rests.
- `WIND_MSL` works the wind out at two samples a cell and `GLYPHS_MSL` lights the characters with it. `app/parity/effects` compares both with the original's.
