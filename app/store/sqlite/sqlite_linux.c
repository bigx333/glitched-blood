// SQLite itself, for Linux, where servers may have none. The release and its options are those of
// MyGo's sqlite plugin, which the original links. `vendor/README.md` says where it's from.
#define SQLITE_THREADSAFE 1
#define SQLITE_DQS 0
#define SQLITE_DEFAULT_FOREIGN_KEYS 1
#define SQLITE_ENABLE_FTS5 1
#define SQLITE_ENABLE_RTREE 1
#define SQLITE_OMIT_LOAD_EXTENSION 1
#define SQLITE_OMIT_DEPRECATED 1
#define SQLITE_OMIT_SHARED_CACHE 1
// Not ours to fix, and this package's own C is built with -Werror.
#pragma clang diagnostic ignored "-Weverything"
#include "vendor/sqlite3.c"
