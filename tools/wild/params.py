"""The daemon's methods with their parameters, read from app/protocol and app/client."""
import re,pathlib,json,sys
R=pathlib.Path(__file__).resolve().parents[2]
src='\n'.join(p.read_text() for p in (R/'app/protocol').glob('*.blood') if '_tests' not in p.name)
consts=dict(re.findall(r'pub const (METHOD_\w+): str = "([^"]+)"',src))
structs={}
for m in re.finditer(r'\npub struct (\w+)(?:<\w+>)? \{\n(.*?)\n\}',src,re.S):
    fs=[]
    for l in m[2].split('\n'):
        f=re.match(r'\s*(@Wire\(([^)]*)\) )?pub (r#)?(\w+): (.+?)(?: = .*)?,?$',l)
        if f:
            n=re.search(r'(?:name|key|rename): "([^"]+)"',f[2] or '')
            w=n[1] if n else re.sub(r'_(\w)',lambda k:k[1].upper(),f[4])
            fs.append((w,f[5].rstrip(',')))
    structs[m[1]]=fs
cl=(R/'app/client/methods.blood').read_text()
methods={}
for m in re.finditer(r'pub fn (\w+)\((.*?)\) ->.*?\n(.*?)\n\}',cl,re.S):
    c=re.search(r'nova\.protocol\.(METHOD_\w+)',m[3]); p=re.search(r'\bp: nova\.protocol\.(\w+)',m[2]) or re.search(r'encode\(nova\.protocol\.(\w+) \{',m[3])
    if c: methods[consts[c[1]]]=p[1] if p else None
def numeric(t,seen=()):
    t=t.replace('nova.protocol.','')
    if re.search(r'\b(i64|f64|i32|u64|Time)\b',t): return True
    return any(s in structs and s not in seen and any(numeric(f[1],seen+(s,)) for f in structs[s]) for s in re.findall(r'\w+',t))
if __name__=='__main__':
    print(len(consts),len(methods),len(set(consts.values())-set(methods)), sorted(set(consts.values())-set(methods))[:40])
    for k,v in sorted(methods.items()):
        if v and numeric(v): print(k,v,[f for f in structs.get(v,[]) if numeric(f[1])])
