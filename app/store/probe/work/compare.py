import re,shutil,sqlite3,subprocess,sys,os,tempfile
# Runs the same calls through the original's store and the port, then compares results and rows.
#   compare.py GO_BINARY BLOOD_BINARY calls.txt...
# See README.md for building both.
tools=[os.path.abspath(p) for p in sys.argv[1:3]]; root=tempfile.mkdtemp(prefix="store-work-"); bad=0; total=0
UU=re.compile(r'\b([a-z]+_)[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}')
def norm():
    seen={}
    def f(s):
        s=UU.sub(lambda m: seen.setdefault(m[0], f"{m[1]}#{len(seen)}"),s)
        s=re.sub(r'"20(?:26-1[12]|27-01)-[0-9T:.]+Z"','"NOW"',s)
        return re.sub(r'\b17(?:9|98)\d{16,17}\b|\b179\d{16}\b','NOWNS',s)
    return f
def dump(p,f):
    c=sqlite3.connect(p); out=[]
    for (t,) in c.execute("select name from sqlite_master where type='table' and name not like 'sqlite_%' order by name").fetchall():
        if t=="schema_migrations": continue
        for r in c.execute(f"select * from {t} order by rowid"): out.append(f(t+" "+repr(r)))
    return out
for script in sys.argv[3:]:
    got=[]
    for b,tool in zip(("go","blood"),tools):
        d=tempfile.mkdtemp(prefix=f"data-{b}-",dir=root)
        r=subprocess.run([tool,d,script],capture_output=True,text=True)
        if r.returncode: print(b,"exit",r.returncode,r.stderr[-800:])
        f=norm(); got.append(([f(l) for l in r.stdout.splitlines()],dump(d+"/nova.sqlite",f)))
    for what,i in (("result",0),("row",1)):
        a,b=got[0][i],got[1][i]; total+=len(a)
        if len(a)!=len(b): print(what,"count",len(a),len(b)); bad+=1
        for n,(x,y) in enumerate(zip(a,b)):
            if x!=y: bad+=1; print(f"{what} {n}\n  go    {x[:700]}\n  blood {y[:700]}")
    if os.environ.get("ERRORS"): print("\n".join(l[:150] for l in got[0][0] if " ! " in l))
    print(os.path.basename(script), "results", len(got[0][0]), "rows", len(got[0][1]), "errors", sum(" ! " in l for l in got[0][0]))
print(bad,"differences of",total)
shutil.rmtree(root)
sys.exit(1 if bad else 0)
