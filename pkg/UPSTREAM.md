# Vendored Blood packages

Copied unchanged from https://github.com/anomalyco/blood at `v0.0.22` (`0d07ddcf89721ce27cff19f8a346029fc0f28937`), MIT (see `LICENSE`).
They live at the path upstream uses so their manifests need no edits. Every local change must be listed here.

## Local changes

New files are ours alone; "hook" marks an edit to an upstream file to carry over on a rebase.

### ui: right and middle mouse buttons (macOS)

- New: `ui/context.blood` (`View.on_context`, `View.on_middle_click`), `ui/context_tests.blood`, `ui/mac/pointer_mac.inc`, `ui/mac/nova_smoke_mac.m`, `ui/nova_mac_tests.blood`.
- Hook, `ui/mac/shell_mac.m`: `MacShell.alt_owner` and `ctrl_click`; `#include "pointer_mac.inc"` before `blood_ui_poll_impl`; the first branch of its mouse dispatch calls `shell_route_alt_button`; a left `EV_UP` carries modifiers.
- Docs: the button notes in `ui/README.md` and `ui/AGENTS.md`.

### ui: letter spacing, line height and tabular digits on `ui.Font`

Backported from upstream `origin/dev` (`7d6d509`), same fields, defaults and wire bits, without dev's presentation scale, soft breaks and right-to-left changes. On a rebase to a release that has them, drop every hook here except the macOS drawing, which upstream lacks.

- New: `ui/mac/text_style_mac.inc`, `ui/font_style_tests.blood`.
- Hooks from upstream: `ui/slab/slab.blood` (`Font`), `ui/slab/{field,rev}.blood`, `ui/gpu/{encode,paint_text,abi}.blood` (`run_style` in clip lane 1), `ui/host/text.blood`, `ui/text/measure_cache.blood`, `ui/inspect/tape.blood`, `ui/field/layout.blood`, `ui/view.blood` (`measure_bytes`), and their tests. `size_of<ui.Style>()` is now 432.
- Hook, ours, `ui/mac/metal_mac.m`: the font, width, label and frame caches key on slot plus feature bits; text attributes come from `copy_text_attrs`; `shape_runs_to_glyphs` places lines at the run's pitch.

### Known upstream test failure here

`ui.rounded_clip_tests.rounded_clip_abi_nested_hit_and_metal` reads `tools/ui-preview/build.sh`, which we don't vendor.
