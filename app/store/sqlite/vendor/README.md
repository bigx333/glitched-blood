SQLite 3.53.4, the release that MyGo's sqlite plugin links into the original (`plugins/sqlite/internal/sqlitecore/zig/build.zig.zon`).
Unchanged from <https://sqlite.org/2026/sqlite-amalgamation-3530400.zip>. The SHA3-256 of `sqlite3.c` is the one in
<https://sqlite.org/releaselog/3_53_4.html>: `67f423e9ebbbdc473cbc4772c872ee6b89f31fde4ed0279a5c25d5f65c043a16`.
Public domain. Only the Linux build uses it (`../sqlite_linux.c`); on a Mac the system's SQLite is used.
