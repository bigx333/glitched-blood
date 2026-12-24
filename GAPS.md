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
