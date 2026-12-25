#!/usr/bin/env python3
"""Sends each method of the daemon that takes numbers or times extreme ones, and says which of them end it. The daemon runs in
a fence with a temporary home, as in tools/control, whose README says how to build what it needs (NOVA_CONTROL_BIN).

    tools/wild/wild.py [METHOD...]    WILD_SERVER: another daemon   WILD_S: for how long   WILD_PART: 0/3, a third of them

What would leave the machine, as sandboxes, hosts and searches on the web, is left out."""
import os,sys,json,time,itertools,re
HERE=os.path.dirname(os.path.realpath(__file__)); sys.path[:0]=[HERE+'/../control',HERE]
import run as runs, params
from params import structs,methods,numeric
SKIP=re.compile(r'^(subscribe\.|skill\.search|sandbox\.|host\.(add|test|update|discover)|pool\.account\.add|project\.searchGitHub)')
I=[-1,0,1,2,65536,10**12,2**63-1,2**63-2,-2**63]; F=[-1.0,0.0,1e18,1e300,-1e300,5e-324]
T=['0000-01-01T00:00:00+23:59','9999-12-31T23:59:59-23:59','0001-01-01T00:00:00Z','2262-04-12T00:00:00Z','1600-01-01T00:00:00Z']
def inner(t): m=re.match(r'(?:Option|Vec|List)<(.*)>$',t); return m[1] if m else None
def wild(t):
    t=t.replace('nova.protocol.','')
    if t in('i64','i32','u64'): return I
    if t=='f64': return F
    if t=='Time': return T
    i=inner(t)
    if i: return [[x] if t.startswith(('Vec','List')) else x for x in wild(i)]
    return []
def plain(name,t,ids):
    t=t.replace('nova.protocol.','')
    if name in ids: return ids[name]
    if t=='str': return ids['words'].get(name)
    return None
def cases(m,ids):
    fs=structs[methods[m]]; base={n:v for n,t in fs if (v:=plain(n,t,ids)) is not None}
    nums=[(n,t) for n,t in fs if wild(t)]
    for n,t in nums:
        for v in wild(t): yield {**base,n:v}
    for a,b in itertools.combinations(nums,2):
        for v,w in [(2**63-1,2**63-1),(-2**63,2**63-1),(2**63-1,-2**63),(1,2**63-1),(2**63-1,1),(-1,-1)]:
            if wild(a[1]) is I and wild(b[1]) is I: yield {**base,a[0]:v,b[0]:w}
import signal; signal.signal(signal.SIGTERM,lambda *_:sys.exit(1)); end=time.time()+float(os.environ.get('WILD_S','75'))
PART,OF=map(int,os.environ.get('WILD_PART','0/1').split('/'))
def main():
    r=runs.Run(f'wild{os.getpid()}'); r.create(daemon=os.environ.get('WILD_SERVER','ours')); r.start_daemon(); ends={}; slow={}; n=0; said={}
    try:
        repo=r.seed_repo('alpha'); p=r.call('project.create',name='alpha',rootPath=repo)['id']
        t=r.call('thread.create',projectId=p,title='one',providerId='claude',modelId='sonnet')['id']
        i=r.call('issue.create',projectId=p,title='an issue')['id']; r.call('issue.create',projectId=p,title='another')
        r.call('message.send',threadId=t,text='hello'); time.sleep(3)
        fo=(r.call('folder.create',name='box') or {}).get('id',''); ms=r.call('message.list',threadId=t)['messages']
        ids={'threadId':t,'projectId':p,'issueId':i,'folderId':fo,'worktreePath':repo,'root':repo,'messageId':(ms or [{'id':'m'}])[0]['id'],
             'words':{'path':'notes.txt','query':'a','title':'wild','name':'wild','cwd':repo,'text':'x','body':'x','html':'<p>x</p>','repoPath':repo,'dir':repo,'scope':'uncommitted','filename':'a.txt','event':'comment','content':'x'}}
        for m in (sys.argv[1:] or sorted(k for k,v in methods.items() if v and numeric(v) and not SKIP.search(k))[PART::OF]):
            if time.time()>end: print('not reached:',m); continue
            ids['id']={'issue':i,'thread':t,'project':p,'folder':fo,'message':ids['messageId']}.get(m.split('.')[0],t)
            if m.startswith('terminal.'):
                try: ids['id']=ids['terminalId']=r.call('terminal.create',threadId=t,cwd=repo,cols=80,rows=24).get('id','x')
                except runs.Error as e: print('no terminal',e)
            for c in cases(m,ids):
                if sum(v for k,v in ends.items() if k[0]==m)>=4: break
                n+=1; t0=time.time()
                if t0>end: print('cut short:',m); break
                try: a=r.call(m,**c); said.setdefault(m,'ok')
                except runs.Error as e: a=str(e); said.setdefault(m,a[:110])
                except Exception as e: a=f'{type(e).__name__} {e}'
                if time.time()-t0>3: slow[m]=slow.get(m,0)+1
                if slow.get(m,0)>1: print('slow, left:',m,a if isinstance(a,str) else ''); break
                if not runs.alive(r.state['daemon_pid'],r.data):
                    why=[l for l in r.tail('daemon.log',400).split('\n') if 'blood trap' in l][-1:] or ['? '+r.tail('daemon.log',3)[-200:]]
                    k=(m,re.sub(r'#[0-9a-f]+|: index.*','',why[0])[:260]); ends[k]=ends.get(k,0)+1
                    if ends[k]==1: print('ENDED',m,json.dumps({k:v for k,v in c.items() if k!='projectId'})[:300],'|',k[1],flush=True)
                    r.start_daemon()
        # Kept now, and used only later.
        if not sys.argv[1:]:
            r.call('project.setupUpdate',projectId=p,hooks=[{'name':'h','command':'echo hi','timeoutSeconds':2**63-1}])
            for c in I: r.call('thread.update',id=t,compactAt=max(c,0)); r.call('message.send',threadId=t,text='on')
            try: print('setup:',r.call('project.setupRun',projectId=p).get('lastStatus'))
            except Exception as e: print('setup:',e)
            time.sleep(3)
            if not runs.alive(r.state['daemon_pid'],r.data): print('ENDED by what was kept',[l for l in r.tail('daemon.log',400).split('\n') if 'blood trap' in l][-1:]); r.start_daemon()
        print(n,'calls,',len(ends),'ways to end it')
        print({k:v for k,v in said.items() if v!='ok'})
    finally: r.cleanup()
main()
