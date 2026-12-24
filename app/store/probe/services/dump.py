"""prepare WORK: the worktree the probes scan. dump DIR: a probe's output, rows and files, with ids
numbered and times of this run left out, so that two runs can be compared."""
import hashlib, os, re, sqlite3, struct, sys, time, zlib

def png(n):
    def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d))
    rows = (b"\0" + b"\0\0\0\0" * n) * n
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", n, n, 8, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")

if sys.argv[1] == "prepare":
    # The probes copy this to the drop directory, whose name has the thread's id.
    os.makedirs(sys.argv[2] + "/src", exist_ok=True)
    open(sys.argv[2] + "/src/a.png", "wb").write(png(4))
    sys.exit()

top, seen, out = sys.argv[2], {}, []
db = sqlite3.connect(top + "/data/nova.sqlite")
now = time.time()

def clean(text):
    text = text.replace(top, "TOP")
    text = re.sub(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", lambda m: "ID%d" % seen.setdefault(m[0], len(seen)), text)
    text = re.sub(r"\b1[0-9]{12}\b", lambda m: "NOW" if abs(int(m[0]) / 1e3 - now) < 3600 else m[0], text)
    return re.sub(r'"%d-[0-9T:.Z-]+"' % time.gmtime().tm_year, '"NOW"', text)

def cell(v):
    if isinstance(v, int) and (abs(v / 1e9 - now) < 3600 or abs(v / 1e3 - now) < 3600): return "NOW"
    return clean(v) if isinstance(v, str) else repr(v)

print(clean(open(top + "/out").read()), end="")
tables = [r[0] for r in db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")]
for t in tables:
    if t in ("schema_migrations", "issue_states"): continue
    cols = "id, needs_attention" if t == "threads" else "*"
    for r in db.execute(f"SELECT {cols} FROM {t} ORDER BY rowid"): print(t, " | ".join(cell(v) for v in r))
for root, dirs, files in sorted(os.walk(top)):
    for f in sorted(files):
        p = os.path.join(root, f)
        if "nova.sqlite" in f or f == "out": continue
        print("file", clean(p), oct(os.stat(p).st_mode & 0o777), hashlib.sha256(open(p, "rb").read()).hexdigest())
    if "artifacts" in root: print("dir", clean(root), oct(os.stat(root).st_mode & 0o777))
