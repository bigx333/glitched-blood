# Vendored Blood packages

Copied unchanged from https://github.com/anomalyco/blood at `v0.0.22` (`0d07ddcf89721ce27cff19f8a346029fc0f28937`), MIT (see `LICENSE`).
They live at the path upstream uses so their manifests need no edits. Every local change must be listed here.

## Local changes

New files are ours alone; "hook" marks an edit to an upstream file to carry over on a rebase.

### ui: right and middle mouse buttons (macOS)

- New: `ui/context.blood` (`View.on_context`, `View.on_middle_click`), `ui/context_tests.blood`, `ui/mac/pointer_mac.inc`, `ui/mac/nova_smoke_mac.m`, `ui/nova_mac_tests.blood`.
- Hook, `ui/mac/shell_mac.m`: `MacShell.alt_owner` and `ctrl_click`; `#include "pointer_mac.inc"` before `blood_ui_poll_impl`; the first branch of its mouse dispatch calls `shell_route_alt_button`; a left `EV_UP` carries modifiers.
- Docs: the button notes in `ui/README.md` and `ui/AGENTS.md`.
