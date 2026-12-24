# Gaps against the original

| Area | Gap | Why | Original file |
|---|---|---|---|
| `app/store` | Cancelling a task doesn't interrupt an SQLite statement that is already running or waiting for a lock (up to 5 s) | Go calls `sqlite3_interrupt` from another goroutine; the port only checks before each statement | `internal/daemon/store/db.go` |
