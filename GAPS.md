# Gaps against the original

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/store` | Cancelling a task doesn't interrupt an SQLite statement that is already running or waiting for a lock (up to 5 s) | Go calls `sqlite3_interrupt` from another goroutine; the port only checks before each statement | `internal/daemon/store/db.go` |
| `app/protocol` | A raw JSON value or unknown key nested more than 128 deep is refused (Go: 10,000); NaN and infinities are written as `null` (Go fails to encode them); an object given twice under one key replaces the first instead of merging into it | `std.json` stops at 128 to bound the stack; `encode` can't fail; one read per key | `internal/protocol` (`encoding/json`) |
| `app/protocol`, `app/visual` | What an error says about malformed or mistyped JSON, or an unreadable local image, is worded differently | Those texts come from Go's own packages | `internal/visual/widget_validate.go`, `html.go` |
