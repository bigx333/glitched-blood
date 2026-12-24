"""Compares what two runs of a script printed and stored. usage: diff.py GO_DIR BLOOD_DIR

Each directory has out.txt and nova.sqlite. Random ids become their place in the order they first
appear, and a time from the run becomes the number of the call that made it."""
import bisect
import collections
import datetime
import json
import re
import sqlite3
import sys

ID = re.compile(r"\b(thr|fld|tag|run|msg|ti|req|qm|cp|td|br|act)_[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}")
ISO = re.compile(r"\b(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z")
NS = re.compile(r"\b1[6-9]\d{17}\b")


def load(d):
    calls = [line.split("\t", 2) for line in open(d + "/out.txt", encoding="utf-8").read().splitlines()]
    starts = [int(c[0]) for c in calls]
    ids = {}

    def when(ns, text):
        if ns < starts[0] or ns > starts[-1] + 60 * 10**9:
            return text
        return "<call %d>" % bisect.bisect_right(starts, ns)

    def iso(m):
        secs = int(datetime.datetime.fromisoformat(m[1] + "+00:00").timestamp())
        return when(secs * 10**9 + int((m[2] or "").ljust(9, "0")), m[0])

    # Tags given in one call have the same time, and come back in the order of their random ids.
    def tags(m):
        return '"tags":[%s]' % ",".join(sorted(m[1].split(",")))

    def tidy(s):
        s = ID.sub(lambda m: ids.setdefault(m[0], "%s#%d" % (m[1], len(ids))), s)
        s = NS.sub(lambda m: when(int(m[0]), m[0]), ISO.sub(iso, s))
        return re.sub(r'"tags":\[([^]]*)\]', tags, s)

    def result(op, text):
        # Go returns a nil slice where the port returns an empty list.
        if text == "null" and op != "dequeue_next_message":
            return "[]"
        # These come in the order of their random ids.
        if op == "recover_subagent_reports" and text.startswith("["):
            return "[%s]" % ",".join(sorted(map(tidy, json.loads(text))))
        return tidy(text)

    out = ["call %d %s %s" % (i + 1, c[1], result(c[1], c[2])) for i, c in enumerate(calls)]
    db = sqlite3.connect("file:%s/nova.sqlite?mode=ro" % d, uri=True)
    rows = 0
    for (table,) in db.execute("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'schema_migrations' ORDER BY name").fetchall():
        for row in db.execute('SELECT * FROM "%s" ORDER BY rowid' % table):
            out.append("row %s %s" % (table, tidy(repr(row))))
            rows += 1
    return out, rows, calls


go, rows, calls = load(sys.argv[1])
blood, _, _ = load(sys.argv[2])
bad = [(a, b) for a, b in zip(go, blood) if a != b]
for a, b in bad[:8]:
    print("go    " + a[:1500] + "\nblood " + b[:1500] + "\n")
if bad or len(go) != len(blood):
    sys.exit("%d of %d lines differ (blood has %d)" % (len(bad), len(go), len(blood)))
errors = sum('{"error":' in c[2][:9] for c in calls)
used = collections.Counter(c[1] for c in calls if '{"error":' not in c[2][:9])
print("identical: %d calls (%d of them errors), %d rows, %d kinds of calls that succeeded" % (len(calls), errors, rows, len(used)))
if len(sys.argv) > 3:
    print(" ".join("%s=%d" % x for x in sorted(used.items())))
    print("never succeeded:", " ".join(sorted({c[1] for c in calls} - set(used))))
    print(collections.Counter(re.sub(r"[0-9a-f-]{36}", "", c[1] + c[2]) for c in calls if '{"error":' in c[2][:9]).most_common(25))
