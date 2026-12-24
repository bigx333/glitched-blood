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
