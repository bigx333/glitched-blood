#!/usr/bin/env python3
"""Sends the daemon broken HTTP requests, WebSocket frames and messages, and says which end it. Fenced in as wild.py.

    tools/wild/bytes.py [SEED]    WILD_SERVER: another daemon   WILD_S: for how long"""
import os,sys,json,time,random,socket,struct,base64
HERE=os.path.dirname(os.path.realpath(__file__)); sys.path.insert(0,HERE+'/../control')
import run as runs
import signal; signal.signal(signal.SIGTERM,lambda *_:sys.exit(1))
R=random.Random(int(sys.argv[1]) if len(sys.argv)>1 else 1); end=time.time()+float(os.environ.get('WILD_S','45'))
NUMS=[0,-1,1,2**31,2**32,2**63-1,2**63,2**64-1,2**64,-2**63,1e308,0.5]
ODD=[None,True,'','x','漢','\ud800',[],{},[[]],{'a':1}]
def broken(b):
    b=bytearray(b)
    for _ in range(R.randrange(1,4)):
        if not b: break
        i=R.randrange(len(b)); k=R.randrange(6)
        if k==0: b[i]=R.randrange(256)
        elif k==1: del b[i:i+R.randrange(1,9)]
        elif k==2: b[i:i]=bytes(R.randrange(256) for _ in range(R.randrange(1,9)))
        elif k==3: del b[i:]
        elif k==4: b[i:i]=b[max(0,i-20):i]*R.randrange(1,5)
        else: b[i:i+1]=R.choice([b'\r\n',b'\n',b'\0',b'\xff',b'%',b'%zz',b':',b' '])
    return bytes(b)
def message():
    m={'id':R.choice([1,2,1,*NUMS,*ODD]),'method':R.choice(['thread.list','message.list','subscribe.events','search.global','drive.read','x','',*ODD]),
       'params':R.choice([{'limit':R.choice(NUMS+ODD)},{'threadId':R.choice(ODD),'afterSeq':R.choice(NUMS)},*ODD])}
    if R.random()<.4: m['ack']=R.choice(NUMS+ODD); 
    if R.random()<.2: m.pop('method')
    if R.random()<.2: m['cancel']=R.choice([True,1])
    t=json.dumps(m).encode()
    return broken(t) if R.random()<.5 else t
def frame(d,op=None):
    op=op if op is not None else R.choice([1,1,1,1,2,0,8,9,10,3,15]); fin=R.choice([0x80,0x80,0x80,0,0xf0]); k=os.urandom(4); n=len(d); mask=0x80 if R.random()<.95 else 0
    if R.random()<.1: n=R.choice([0,126,127,65535,2**31,2**63-1,2**64-1])
    size=bytes([mask|n]) if n<126 else bytes([mask|126])+struct.pack('>H',n) if n<65536 else bytes([mask|127])+struct.pack('>Q',n)
    return bytes([fin|op])+size+(k if mask else b'')+bytes(b^k[i%4] for i,b in enumerate(d))
def http(tok):
    path=R.choice(['/ws','/api/attachments','/api/attachments/x','/api/visuals/x/1','/api/artifacts/x','/health','/','/rpc','/%','/%zz','/..%2f..','/?a=%'])
    body=os.urandom(R.randrange(40)); cl=R.choice([len(body),len(body),0,-1,10**9,2**64,'x','1, 2'])
    h=[f'{R.choice(["GET","POST","PUT","HEAD","OPTIONS","X"])} {path} HTTP/{R.choice(["1.1","1.1","1.0","2","9.9"])}','Host: 127.0.0.1',f'Authorization: Bearer {tok}',f'Content-Length: {cl}',
       f'Range: bytes={R.choice(["0-","-0","-1","5-1","18446744073709551615-","0-18446744073709551616","x",""])}',
       f'Content-Type: {R.choice(["application/json","multipart/form-data; boundary=b","multipart/form-data; boundary=","multipart/form-data"])}']
    if R.random()<.2: h.append('Transfer-Encoding: chunked'); body=R.choice([b'5\r\nabc',b'ffffffffffffffff\r\n',b'-1\r\n',b'0\r\n\r\n',b'x\r\n'])
    if R.random()<.3: body=b'--b\r\nContent-Disposition: form-data; name="file"; filename="%s"\r\n\r\nx\r\n--b--\r\n'%R.choice([b'',b'a',b'"',b'\\',b'\xff'])
    t=('\r\n'.join(h)+'\r\n\r\n').encode()+body
    return broken(t) if R.random()<.6 else t
def main():
    r=runs.Run(f'bytes{os.getpid()}'); r.create(daemon=os.environ.get('WILD_SERVER','ours')); r.start_daemon(); n=ends=0
    try:
        while time.time()<end:
            tok=open(r.data+'/ipc-token').read().strip(); sent=[]; n+=1
            try:
                with socket.create_connection(('127.0.0.1',r.state['port']),timeout=2) as c:
                    c.settimeout(.02)
                    if R.random()<.5: sent=[http(tok)]
                    else:
                        c.sendall(f'GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {tok}\r\n\r\n'.encode())
                        try: c.recv(400)
                        except TimeoutError: pass
                        sent=[(broken if R.random()<.15 else bytes)(frame(message())) for _ in range(R.randrange(1,12))]
                    for x in sent:
                        cut=R.randrange(len(x)+1) if R.random()<.3 else len(x); c.sendall(x[:cut])
                        if cut<len(x): time.sleep(.001); c.sendall(x[cut:])
                    try: c.recv(65536)
                    except TimeoutError: pass
            except OSError: pass
            if n%10==0 and not runs.alive(r.state['daemon_pid'],r.data):
                ends+=1; print('ENDED',n,[l for l in r.tail('daemon.log',400).split('\n') if 'blood trap' in l][-1:],sent[-3:],flush=True); r.start_daemon()
        print(n,'connections,',ends,'times it ended;','answers still:',type(r.call('thread.list')).__name__)
    finally: r.cleanup()
main()
