# Gaps against the original

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/store` | Cancelling a task doesn't interrupt an SQLite statement that is already running or waiting for a lock (up to 5 s) | Go calls `sqlite3_interrupt` from another goroutine; the port only checks before each statement | `internal/daemon/store/db.go` |
| `app/protocol` | A raw JSON value or unknown key nested more than 128 deep is refused (Go: 10,000); NaN and infinities are written as `null` (Go fails to encode them); an object given twice under one key replaces the first instead of merging into it | `std.json` stops at 128 to bound the stack; `encode` can't fail; one read per key | `internal/protocol` (`encoding/json`) |
| `app/protocol`, `app/visual` | What an error says about malformed or mistyped JSON, or an unreadable local image, is worded differently | Those texts come from Go's own packages | `internal/visual/widget_validate.go`, `html.go` |
| `app/secrets/keychain` | Only the login Keychain is used: no device-only or Touch ID secrets, empty secrets are refused, and items get no label | `ui.desktop.CredentialHost` offers no more. The original's desktop builds never use the Keychain, only its mobile hub does | `cmd/nova/mobile_hub.go` (MyGo `internal/darwin/secrets.go`) |
| `app/secrets` | A secret file that isn't UTF-8 is refused instead of read; the vault can then neither add to nor forget that thread, but `delete` works | Values are `str`; reading it loosely would write a damaged value back | `internal/daemon/secrets/secrets.go` |
| `app/lifecycle`, `app/cliupdate` | Environment variables that aren't UTF-8 aren't passed to the daemon or an updater | `std.sys.Command.env` is text | `internal/daemon/lifecycle/manager.go`, `internal/daemon/cliupdate/runner.go` |
| `app/annotate` | A cropped screenshot is always written as 8-bit RGBA | `pkg/image` decodes to RGBA8 only | `internal/annotate/crop.go` |
| `app/git`, `app/ptyhost` | Child processes don't get environment variables whose value isn't UTF-8 (Go passes the raw bytes) | `std.sys.Command` and `pty.EnvPolicy` take text | `internal/daemon/runtime/git/runner.go`, `internal/daemon/runtime/pty/manager.go` |
| `app/theme` | A focused field gets its accent edge but not the 3 pt ring around it | `ui.Shadow` can't show on focus alone, only on hover and focus together | `internal/ui/theme/field.go` |
| `app/theme` | Raised buttons don't shrink to 97% while pressed, and menus and dialogs have no scale and rise as they appear | `ui.Style` has no scale; upstream's is to be backported | `internal/ui/theme/button.go`, `motion.go` |
| `app/theme` | The spinner turns at a steady speed (the original eases each turn), and the thinking dots breathe instead of bouncing | `ui.canvas.Drift` has no easing or vertical movement, and redrawing every frame for a spinner costs too much | `internal/ui/theme/components.go` (MyGo `plugins/loading`) |
| `app/theme` | The dots around an empty state's icon don't lean toward the pointer, and the charged danger button doesn't flicker as it is hovered | Both need per-widget state the views don't keep yet | `internal/ui/theme/orbit.go`, `danger.go` |
| `app/theme` | A provider tile's gradient runs down instead of from corner to corner | `ui.Gradient` is only horizontal or vertical | `internal/ui/theme/glitched.go` |
| `app/theme` | Groups such as a segmented control have no accessible name | `pkg/ui` can give a container a value but no name | `internal/ui/theme/segmented.go` |
| `app/theme` | A lit surface (`contour`) has no drop shadow that follows its notch | Its shader draws only inside the surface; a style's shadow follows the full box | `internal/ui/theme/contour.go` |
| `app/theme` | No completion sounds and no frosted glass yet | Not ported: the sounds need an audio output, which `pkg/audio` doesn't have; the glass draws the flat surface the original uses without a GPU | `internal/ui/theme/sound.go`, `glitched.go` |
