// The part of SQLite's C API that nova.store.sqlite uses, behind calls that only take byte
// slices and integers. Behaviour follows MyGo's sqlite plugin (sqlitecore.zig), which the
// original Glitched Nova links: extended result codes, exactly one statement per run, and
// change counts that are 0 for statements that change nothing.

#include <sqlite3.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    uint8_t *data;
    size_t len, cap;
    int failed;
} Buf;

static void put(Buf *b, const void *p, size_t n) {
    if (b->failed || n == 0) return;
    if (n > SIZE_MAX / 4 - b->len) {
        b->failed = 1;
        return;
    }
    if (b->len + n > b->cap) {
        size_t cap = b->cap ? b->cap : 256;
        while (cap < b->len + n) cap *= 2;
        uint8_t *d = realloc(b->data, cap);
        if (!d) {
            b->failed = 1;
            return;
        }
        b->data = d;
        b->cap = cap;
    }
    memcpy(b->data + b->len, p, n);
    b->len += n;
}

static void put_u8(Buf *b, uint8_t v) { put(b, &v, 1); }

static void put_u64(Buf *b, uint64_t v) {
    uint8_t w[8];
    for (int i = 0; i < 8; i++) w[i] = (uint8_t)(v >> (8 * i));
    put(b, w, 8);
}

static void put_bytes(Buf *b, const void *p, size_t n) {
    put_u64(b, n);
    put(b, p, n);
}

static uint64_t get_u64(const uint8_t *p) {
    uint64_t v = 0;
    for (int i = 0; i < 8; i++) v |= (uint64_t)p[i] << (8 * i);
    return v;
}

// Hands the buffer to Blood, which copies and frees it with nova_sqlite_take.
static int32_t give(Buf *b, int32_t rc, uint64_t *out, uint64_t *out_len) {
    if (b->failed) {
        free(b->data);
        *out = 0;
        *out_len = 0;
        return SQLITE_NOMEM;
    }
    *out = (uint64_t)(uintptr_t)b->data;
    *out_len = b->len;
    return rc;
}

static int32_t fail_text(int32_t rc, const char *msg, uint64_t *out, uint64_t *out_len) {
    Buf b = {0};
    put(&b, msg, strlen(msg));
    return give(&b, rc, out, out_len);
}

static int32_t fail_db(sqlite3 *db, uint64_t *out, uint64_t *out_len) {
    int rc = sqlite3_extended_errcode(db);
    return fail_text(rc ? rc : SQLITE_ERROR, sqlite3_errmsg(db), out, out_len);
}

void nova_sqlite_take(uint64_t buf, uint8_t *dst, size_t len) {
    if (len) memcpy(dst, (void *)(uintptr_t)buf, len);
    free((void *)(uintptr_t)buf);
}

// SQLITE_MISUSE range is never produced by SQLite with these values: they mark errors this file
// reports itself, which Go reports without an SQLite code.
#define NOVA_USAGE (-1)

int32_t nova_sqlite_open(const uint8_t *path, size_t path_len, int32_t read_only, int32_t busy_ms,
                         uint64_t *db_out, uint64_t *out, uint64_t *out_len) {
    *db_out = 0;
    *out = 0;
    *out_len = 0;
    char *name = malloc(path_len + 1);
    if (!name) return SQLITE_NOMEM;
    if (path_len) memcpy(name, path, path_len);
    name[path_len] = 0;
    int flags = SQLITE_OPEN_FULLMUTEX |
                (read_only ? SQLITE_OPEN_READONLY : SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE);
    sqlite3 *db = NULL;
    int rc = sqlite3_open_v2(name, &db, flags, NULL);
    free(name);
    if (rc != SQLITE_OK) {
        int32_t r = db ? fail_db(db, out, out_len)
                       : fail_text(rc, "could not open database", out, out_len);
        if (db) sqlite3_close_v2(db);
        return r;
    }
    sqlite3_extended_result_codes(db, 1);
    sqlite3_busy_timeout(db, busy_ms);
    // The original's SQLite is built with SQLITE_DQS=0 and foreign keys on.
    sqlite3_db_config(db, SQLITE_DBCONFIG_DQS_DML, 0, NULL);
    sqlite3_db_config(db, SQLITE_DBCONFIG_DQS_DDL, 0, NULL);
    sqlite3_db_config(db, SQLITE_DBCONFIG_ENABLE_FKEY, 1, NULL);
    *db_out = (uint64_t)(uintptr_t)db;
    return SQLITE_OK;
}

int32_t nova_sqlite_close(uint64_t h) { return sqlite3_close_v2((sqlite3 *)(uintptr_t)h); }

int32_t nova_sqlite_autocommit(uint64_t h) {
    return sqlite3_get_autocommit((sqlite3 *)(uintptr_t)h);
}

static int bind_all(sqlite3_stmt *st, const uint8_t *p, size_t len, int count) {
    size_t at = 0;
    for (int i = 1; i <= count; i++) {
        if (at + 9 > len) return SQLITE_MISUSE;
        uint8_t tag = p[at];
        uint64_t v = get_u64(p + at + 1);
        at += 9;
        int rc;
        if (tag == 0) {
            rc = sqlite3_bind_null(st, i);
        } else if (tag == 1) {
            rc = sqlite3_bind_int64(st, i, (sqlite3_int64)v);
        } else if (tag == 2) {
            double d;
            memcpy(&d, &v, 8);
            rc = sqlite3_bind_double(st, i, d);
        } else {
            if (v > len - at) return SQLITE_MISUSE;
            // A pointer that is not null keeps an empty value from being NULL.
            const char *data = v ? (const char *)p + at : "";
            rc = tag == 3 ? sqlite3_bind_text64(st, i, data, v, SQLITE_TRANSIENT, SQLITE_UTF8)
                          : sqlite3_bind_blob64(st, i, data, v, SQLITE_TRANSIENT);
            at += v;
        }
        if (rc != SQLITE_OK) return rc;
    }
    return at == len ? SQLITE_OK : SQLITE_MISUSE;
}

static void put_row(Buf *b, sqlite3_stmt *st, int n) {
    if (n == 0) return; // PRAGMA incremental_vacuum steps once per page.
    put_u8(b, 1);
    for (int i = 0; i < n; i++) {
        int type = sqlite3_column_type(st, i);
        if (type == SQLITE_INTEGER) {
            put_u8(b, 1);
            put_u64(b, (uint64_t)sqlite3_column_int64(st, i));
        } else if (type == SQLITE_FLOAT) {
            double d = sqlite3_column_double(st, i);
            uint64_t v;
            memcpy(&v, &d, 8);
            put_u8(b, 2);
            put_u64(b, v);
        } else if (type == SQLITE_TEXT) {
            const void *p = sqlite3_column_text(st, i);
            put_u8(b, 3);
            put_bytes(b, p, (size_t)sqlite3_column_bytes(st, i));
        } else if (type == SQLITE_BLOB) {
            const void *p = sqlite3_column_blob(st, i);
            put_u8(b, 4);
            put_bytes(b, p, (size_t)sqlite3_column_bytes(st, i));
        } else {
            put_u8(b, 0);
        }
    }
}

// Runs exactly one statement to completion. On success the buffer holds: changes, last insert
// rowid, the column count and names, then rows (a 1 byte and the cells), then a 0 byte. On
// failure it holds the message. params is `count` packed values: tag, 8 bytes, payload.
int32_t nova_sqlite_run(uint64_t h, const uint8_t *sql, size_t sql_len, const uint8_t *params,
                        size_t params_len, uint32_t count, uint64_t *out, uint64_t *out_len) {
    sqlite3 *db = (sqlite3 *)(uintptr_t)h;
    *out = 0;
    *out_len = 0;
    if (sql_len > INT32_MAX - 1 || (sql_len && memchr(sql, 0, sql_len)))
        return fail_text(NOVA_USAGE, "sqlite: SQL must be UTF-8 without NUL and fit in a C int", out, out_len);
    const char *text = (const char *)sql, *end = text + sql_len, *tail = NULL;
    sqlite3_stmt *st = NULL;
    if (sqlite3_prepare_v2(db, text, (int)sql_len, &st, &tail) != SQLITE_OK)
        return fail_db(db, out, out_len);
    if (!st) return fail_text(NOVA_USAGE, "sqlite: SQL contains no statement", out, out_len);
    // Compile what follows before anything runs, so extra SQL never runs a part of an operation.
    while (tail && tail < end) {
        sqlite3_stmt *extra = NULL;
        const char *next = NULL;
        int rc = sqlite3_prepare_v2(db, tail, (int)(end - tail), &extra, &next);
        if (rc != SQLITE_OK || extra) {
            int32_t r = rc != SQLITE_OK
                            ? fail_db(db, out, out_len)
                            : fail_text(NOVA_USAGE, "sqlite: expected exactly one statement", out, out_len);
            sqlite3_finalize(extra);
            sqlite3_finalize(st);
            return r;
        }
        if (!next || next <= tail) break;
        tail = next;
    }
    int need = sqlite3_bind_parameter_count(st);
    if ((uint32_t)need != count) {
        char msg[96];
        sqlite3_snprintf(sizeof msg, msg, "sqlite: statement needs %d parameters, got %u", need, count);
        sqlite3_finalize(st);
        return fail_text(NOVA_USAGE, msg, out, out_len);
    }
    int rc = bind_all(st, params, params_len, need);
    if (rc != SQLITE_OK) {
        int32_t r = rc == SQLITE_MISUSE ? fail_text(rc, "bad parameter encoding", out, out_len)
                                        : fail_db(db, out, out_len);
        sqlite3_finalize(st);
        return r;
    }

    sqlite3_int64 before = sqlite3_total_changes64(db);
    int n = sqlite3_column_count(st);
    Buf rows = {0};
    while ((rc = sqlite3_step(st)) == SQLITE_ROW && !rows.failed) put_row(&rows, st, n);
    if (rc != SQLITE_DONE) {
        int32_t r = rc == SQLITE_ROW ? SQLITE_NOMEM : fail_db(db, out, out_len);
        sqlite3_finalize(st);
        free(rows.data);
        return r;
    }
    Buf b = {0};
    put_u64(&b, sqlite3_total_changes64(db) != before ? (uint64_t)sqlite3_changes64(db) : 0);
    put_u64(&b, (uint64_t)sqlite3_last_insert_rowid(db));
    put_u64(&b, (uint64_t)n);
    for (int i = 0; i < n; i++) {
        // Read after stepping: a schema change can re-prepare the statement.
        const char *name = sqlite3_column_name(st, i);
        put_bytes(&b, name, name ? strlen(name) : 0);
    }
    put(&b, rows.data, rows.len);
    put_u8(&b, 0);
    if (rows.failed) b.failed = 1;
    free(rows.data);
    sqlite3_finalize(st);
    return give(&b, SQLITE_OK, out, out_len);
}

// Runs every statement of a script and discards rows.
int32_t nova_sqlite_script(uint64_t h, const uint8_t *sql, size_t sql_len, uint64_t *out, uint64_t *out_len) {
    sqlite3 *db = (sqlite3 *)(uintptr_t)h;
    *out = 0;
    *out_len = 0;
    if (sql_len > INT32_MAX - 1 || (sql_len && memchr(sql, 0, sql_len)))
        return fail_text(NOVA_USAGE, "sqlite: SQL must be UTF-8 without NUL and fit in a C int", out, out_len);
    const char *at = (const char *)sql, *end = at + sql_len;
    while (at < end) {
        sqlite3_stmt *st = NULL;
        const char *tail = NULL;
        if (sqlite3_prepare_v2(db, at, (int)(end - at), &st, &tail) != SQLITE_OK)
            return fail_db(db, out, out_len);
        if (st) {
            int rc;
            while ((rc = sqlite3_step(st)) == SQLITE_ROW) {}
            int32_t r = rc == SQLITE_DONE ? SQLITE_OK : fail_db(db, out, out_len);
            sqlite3_finalize(st);
            if (r != SQLITE_OK) return r;
        }
        if (!tail || tail <= at) break;
        at = tail;
    }
    return SQLITE_OK;
}

void nova_sqlite_version(uint8_t *dst, size_t len) {
    const char *v = sqlite3_libversion();
    size_t n = strlen(v);
    for (size_t i = 0; i < len; i++) dst[i] = i < n ? (uint8_t)v[i] : 0;
}
