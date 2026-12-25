# nova.parity

Compares rendered scenes with `reference/desktop`. All 84 pictures take about a second in a release build.

```sh
blood build nova.parity.main -o /tmp/nova-port/<area>/parity      # in your scratch workspace
/tmp/nova-port/<area>/parity --only chat OURS OUT                 # from the repository root
/tmp/nova-port/<area>/parity --crop 03-chat-dark 600 60 170 90 6 OURS OUT
```

OURS is the gallery's output directory. OUT gets, per scene, one picture with the reference, ours and the difference side by side, and `report.md`:

- **Score:** the share of pixels within 24 of 255 of the reference, overall and for the lowest 180 x 100 pt cells. Differences in text smoothing alone cost a few points, so read the list below first.
- **Problems:** each text, named element or box that is missing or more than 1 pt off, with its position. This needs the gallery's `--dump`.

`--crop SCENE X Y W H ZOOM` writes `OUT/crop.png`: that rectangle, in points, with the reference above ours.

## Dumps of the original

`dumps/<scene>.json` holds what each original scene shows: text lines with their x and baseline, accessible elements, and filled boxes. `original/dump.sh [outdir] [scene]` makes them again in about 20 seconds, from a scratch copy of the original and of MyGo with two files added.

## Scenes `reference/desktop` lacks

`original/rest.sh OUTDIR` draws the original's version of the gallery's own scenes in about two minutes: the shell, menus, tips, the editor, rich text, the browser, pages, Drive, side panes, Settings and visuals. Home and New Tab come with their shaders. Put `reference/desktop` and OUTDIR into one folder, OUTDIR's last, and compare with `nova.parity --ref THAT OURS OUT`: that is every scene with a counterpart. The scenes are in `original/rest/`; to add one, give it the name it has in `app/gallery`.

The ribbon's clock counts painted frames, so the scenes that show it set the phase the original's picture has (`ribbon_at` in `app/gallery/app_scenes.blood`).

## Shader effects

The references were drawn without a GPU, so `nova.parity.effects` compares the live effects instead: the wind's field and glyphs, the aurora, dots, stars, wave, electricity, shimmer, effort ring, composer edge, usage rings and usage summaries, 165 pictures at fixed inputs and times, dark and light. It also compares every sample of the sounds.

```sh
app/parity/original/effects.sh /tmp/nova-port/<area>/fx-go                       # the original's, 30 s
blood build nova.parity.effects.main --dev -o /tmp/nova-port/<area>/fx           # in your scratch workspace
/tmp/nova-port/<area>/fx --only wind /tmp/nova-port/<area>/fx-go OUT             # from the repository root
```

`effects.sh` runs the original's own code and `.kage` files in a scratch copy, on MyGo's CPU renderer, which it tells to report a GPU. The report gives the largest and mean difference of a channel, out of 255, and the share of pixels more than 4 off. `OUT/<shot>.png` stacks the original, the port, and their difference times 8. To add a shot, name it the same in one of the `original/*_effects_test.go` and in `effects/shots.blood`.
