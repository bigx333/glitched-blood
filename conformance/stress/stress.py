"""stress.py NOVAD [SECONDS] [DAEMONS]: starts daemons (3) on new temp directories and calls each in a loop from one
client for some SECONDS (30). At the first call without an answer within 3 s it samples that daemon's stacks, says
where the sample is and exits with 1."""
import base64,json,os,signal,socket,struct,subprocess,sys,tempfile,threading,time
novad,secs,n=sys.argv[1],float((sys.argv+["30"])[2]),int((sys.argv+["30","3"][len(sys.argv)-2:])[3])
work=tempfile.mkdtemp(prefix="nova-stress-")
stop=threading.Event(); failed=threading.Event(); total=[0]; lock=threading.Lock()
class WS:
    def __init__(s,port,tok):
        s.k=socket.create_connection(("127.0.0.1",port)); s.b=b""; s.id=0
        key=base64.b64encode(os.urandom(16)).decode()
        s.k.sendall(f"GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {tok}\r\n\r\n".encode())
        while b"\r\n\r\n" not in s.b: s.b+=s.k.recv(4096)
        h,s.b=s.b.split(b"\r\n\r\n",1); assert b" 101 " in h.split(b"\r\n")[0],h
    def need(s,n):
        while len(s.b)<n:
            d=s.k.recv(65536)
            if not d: raise EOFError
            s.b+=d
        r,s.b=s.b[:n],s.b[n:]; return r
    def send(s,o):
        p=json.dumps(o).encode()+b"\n"; m=os.urandom(4)
        h=b"\x81"+(bytes([0x80|len(p)]) if len(p)<126 else b"\xfe"+struct.pack(">H",len(p)))
        s.k.sendall(h+m+bytes(c^m[i%4] for i,c in enumerate(p)))
    def frame(s):
        a,l=s.need(2); l&=127
        if l==126: l=struct.unpack(">H",s.need(2))[0]
        elif l==127: l=struct.unpack(">Q",s.need(8))[0]
        return s.need(l)
    def call(s,m,p=None):
        s.id+=1; i=s.id; s.send({"id":i,"method":m,"params":p or {}}); s.k.settimeout(3)
        while True:
            o=json.loads(s.frame())
            if o["id"]==i and "item" not in o: return o
def one(k):
    root=f"{work}/{k}"; os.makedirs(root+"/home")
    env={"PATH":"/usr/bin:/bin:/usr/sbin:/sbin","HOME":root+"/home","NOVA_DISABLE_KEYCHAIN":"1"}
    d=subprocess.Popen([novad,"daemon","--data-dir",root+"/data","--port","0"],env=env,stdout=subprocess.PIPE,stderr=open(root+"/err","w"))
    try:
        d.stdout.readline(); info=json.load(open(root+"/data/daemon.json")); tok=open(root+"/data/ipc-token").read().strip()
        w=WS(info["port"],tok); w.send({"id":9999999,"method":"subscribe.events","params":{"tables":["folders","folder_items"]}})
        while not stop.is_set():
            try:
                a=w.call("folder.create",{"name":"A"})["ok"]["id"]; t=w.call("thread.create",{"title":"T"})["ok"]["id"]
                for m,p in [("folder.assignThread",{"folderId":a,"threadId":t}),("folder.list",{}),("thread.list",{"folderId":a}),("folder.unassignThread",{"folderId":a,"threadId":t}),("folder.delete",{"id":a}),("folder.delete",{"id":"x"}),("thread.get",{"id":t}),("thread.delete",{"id":t})]:
                    last=m; w.call(m,p)
                with lock: total[0]+=10
            except socket.timeout:
                if not stop.is_set():
                    stop.set(); failed.set(); out=f"{work}/sample.txt"
                    subprocess.run(["sample",str(d.pid),"1","-file",out],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
                    print("HUNG in",last,"after",total[0],"calls; sample in",out)
                return
    except Exception as e: print("client",k,repr(e)); failed.set(); stop.set()
    finally: d.send_signal(signal.SIGTERM); d.wait(15)
ts=[threading.Thread(target=one,args=(k,)) for k in range(n)]
[t.start() for t in ts]; stop.wait(secs); stop.set(); [t.join() for t in ts]
print("calls",total[0]); sys.exit(1 if failed.is_set() else 0)
