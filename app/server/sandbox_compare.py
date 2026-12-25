"""Sandboxes with a daemon in them, in the original and in the port:
    sandbox_compare.py ORIGINAL PORT FAKE_CLI [PART...]
runs each part with both `novad` programs at once, prints what happened in the port and where the original
differs. FAKE_CLI plays `claude` and the like: the program that `go build` makes of `conformance/`.

A stand-in for Docker and boat.dev answers `exec` for a sandbox by starting the same `novad` on a free port.
Every daemon has a temporary HOME and data folder. Nothing leaves this machine."""
import base64, difflib, http.server, json, os, re, shutil, socket, struct, subprocess, sys, tempfile, threading, time, urllib.parse
class WS:
    def __init__(s,data,agent=False):
        info=json.load(open(data+"/daemon.json")); tok=open(data+("/ipc-token-agent" if agent else "/ipc-token")).read().strip()
        s.k=socket.create_connection(("127.0.0.1",info["port"])); s.b=b""; s.id=0; s.pid=info.get("pid")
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
        p=json.dumps(o).encode()+b"\n"; m=os.urandom(4); n=len(p)
        h=b"\x81"+(bytes([0x80|n]) if n<126 else b"\xfe"+struct.pack(">H",n) if n<65536 else b"\xff"+struct.pack(">Q",n))
        s.k.sendall(h+m+bytes(c^m[i%4] for i,c in enumerate(p)))
    def frame(s):
        a,l=s.need(2); l&=127
        if l==126: l=struct.unpack(">H",s.need(2))[0]
        elif l==127: l=struct.unpack(">Q",s.need(8))[0]
        return s.need(l)
    def call(s,m,p=None,t=10):
        s.id+=1; i=s.id; s.send({"id":i,"method":m,"params":p or {}}); s.k.settimeout(t)
        while True:
            o=json.loads(s.frame())
            if o["id"]==i and "item" not in o: return o

PARTS = ['life', 'launch', 'idle', 'boat', 'crew', 'inside', 'pool', 'start', 'files']
if sys.argv[1] != '--one':
    original, port, cli = map(os.path.abspath, sys.argv[1:4]); parts = sys.argv[4:] or PARTS
    run = {(p, b): subprocess.Popen([sys.executable, os.path.abspath(__file__), '--one', b, cli, p], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) for p in parts for b in (original, port)}
    # Folders, ports and the time differ from run to run.
    said = {k: re.sub(r'nova-sbx-\w+|127\.0\.0\.1:\d+', '#', p.communicate()[0]).splitlines() for k, p in run.items()}
    bad = 0
    for p in parts:
        print(f'=== {p}', *said[p, port], sep='\n'); d = [l for l in difflib.ndiff(said[p, original], said[p, port]) if l[0] in '+-']; bad += bool(d); print('--- the same' if not d else '--- differs (- original, + port):', *d, sep='\n')
    sys.exit(bad > 0)
BIN, CLI, PART = sys.argv[2:5]
R = os.path.realpath(tempfile.mkdtemp(prefix='nova-sbx-'))
for d in ('home', 'bin', 'data'): os.mkdir(f'{R}/{d}')
for n in ('claude', 'codex', 'agy', 'gh'): os.symlink(CLI, f'{R}/bin/{n}')
for n in ('novad-linux', 'sqlite.so'): open(f'{R}/{n}', 'w').write('x')
BASE = {'PATH': f'{R}/bin:/usr/bin:/bin:/usr/sbin:/sbin', 'NOVA_DISABLE_KEYCHAIN': '1', 'NOVA_SKIP_SHELL_PATH': '1', 'NOVA_CONFORMANCE_ROOT': R, 'SHELL': '/bin/sh', 'TMPDIR': R}
G = {**BASE, 'HOME': f'{R}/home', 'GIT_AUTHOR_NAME': 'a', 'GIT_AUTHOR_EMAIL': 'a@b', 'GIT_COMMITTER_NAME': 'a', 'GIT_COMMITTER_EMAIL': 'a@b'}
def git(*a): subprocess.run(['git', *a], env=G, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
git('init', '-qb', 'main', f'{R}/up/acme/widget.git'); open(f'{R}/up/acme/widget.git/a', 'w').write('a')
git('-C', f'{R}/up/acme/widget.git', 'add', 'a'); git('-C', f'{R}/up/acme/widget.git', 'commit', '-qm', 'a')
git('clone', '-q', f'{R}/up/acme/widget.git', f'{R}/repo'); git('-C', f'{R}/repo', 'remote', 'set-url', 'origin', 'https://github.com/acme/widget.git')
CONF = f'[url "file://{R}/up/"]\n\tinsteadOf = https://github.com/\n[user]\n\tname = a\n\temail = a@b\n'
boxes, log, slow, snaps, hidden = {}, [], {'exec': 0}, [], set()

class Box:
    def __init__(s, id, name, body):
        s.id, s.name, s.body, s.state, s.p, s.to = id, name, body, 'created', None, None
        s.dir = f'{R}/box-{id}'; os.makedirs(s.dir + '/home'); open(s.dir + '/home/.gitconfig', 'w').write(CONF)
        s.l = socket.create_server(('127.0.0.1', 0)); s.port = s.l.getsockname()[1]
        threading.Thread(target=s.serve, daemon=True).start()
    def serve(s):
        while True:
            try: c, _ = s.l.accept()
            except OSError: return
            try: u = socket.create_connection(('127.0.0.1', s.to)) if s.to else None
            except OSError: u = None
            if not u: c.close(); continue
            for a, b in ((c, u), (u, c)): threading.Thread(target=pump, args=(a, b), daemon=True).start()
    def boot(s, token):
        s.kill(); log.append(f'start novad in {s.name}')
        open(s.dir + '/tok', 'w').write(token); os.chmod(s.dir + '/tok', 0o600)
        s.p = subprocess.Popen([BIN, 'daemon', '--data-dir', s.dir + '/data', '--port', '0', '--remote-token-file', s.dir + '/tok'], env={**BASE, 'HOME': s.dir + '/home'}, stdout=subprocess.PIPE, stderr=open(s.dir + '/err', 'a'), cwd=s.dir)
        s.p.stdout.readline(); s.to = json.load(open(s.dir + '/data/daemon.json'))['port']
    def kill(s):
        s.to = None
        if s.p:
            s.p.terminate()
            try: s.p.wait(8)
            except subprocess.TimeoutExpired: log.append('box daemon did not stop'); s.p.kill(); s.p.wait()
            s.p = None
    def shown(s):
        ports = {k: [{'HostIp': '127.0.0.1', 'HostPort': str(s.port)}] for k in (s.body.get('ExposedPorts') or {})}
        return {'Id': s.id, 'Name': '/' + s.name, 'Created': '2020-01-01T00:00:00Z', 'Platform': 'linux', 'Image': 'sha256:i', 'State': {'Status': s.state},
                'Config': {'Image': s.body['Image'], 'WorkingDir': '/workspace', 'Labels': s.body.get('Labels')}, 'NetworkSettings': {'Ports': ports if s.state == 'running' else {}}}

def pump(a, b):
    try:
        while d := a.recv(65536): b.sendall(d)
    except OSError: pass
    for x in (a, b):
        try: x.shutdown(socket.SHUT_RDWR)
        except OSError: pass

class H(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    def log_message(*a): pass
    def out(s, code, o=None):
        b = o if isinstance(o, bytes) else b'' if o is None else json.dumps(o).encode()
        s.send_response(code); s.send_header('Content-Type', 'application/json')
        if code != 204: s.send_header('Content-Length', str(len(b)))
        s.end_headers(); s.wfile.write(b)
    def any(s):
        raw = s.rfile.read(int(s.headers.get('Content-Length') or 0)) if s.headers.get('Transfer-Encoding') != 'chunked' else s.chunks()
        u = urllib.parse.urlparse(s.path); q = urllib.parse.parse_qs(u.query)
        try: body = json.loads(raw) if raw else {}
        except ValueError: body = {}
        if u.path.startswith('/api/'): return s.boat(u.path, body)
        if u.path.startswith('/up/'):
            log.append(f'provider {u.path} {s.headers.get("X-Api-Key")} {raw.decode()[:60]}')
            if body.get('stream'):
                s.send_response(200); s.send_header('Content-Type', 'text/event-stream'); s.send_header('Transfer-Encoding', 'chunked'); s.end_headers()
                for i in range(40): d = f'data: {i} ' + 'x' * 50000 + '\n\n'; s.wfile.write(f'{len(d):x}\r\n{d}\r\n'.encode())
                s.wfile.write(b'0\r\n\r\n'); return
            return s.out(200, {'echo': len(raw)})
        if u.path == '/_ping': return s.out(200, b'OK')
        p = u.path.split('/')[2:]
        if p[0] == 'version': return s.out(200, {'Version': '29', 'ApiVersion': '1.50'})
        if p[0] == 'info': return s.out(200, {'Architecture': 'aarch64'})
        if p[0] == 'images': return s.out(200, {'Architecture': 'arm64', 'Os': 'linux'})
        if p[0] == 'exec':
            if p[2] == 'start': return s.out(200, b'')
            return s.out(200, {'Running': False, 'ExitCode': 0})
        if p[:2] == ['containers', 'create']:
            id = f'{len(log):02d}{len(boxes):02d}' + 'c' * 8; name = (q.get('name') or ['x'])[0]
            boxes[id] = Box(id, name, body); log.append(f'create {name}'); return s.out(201, {'Id': id, 'Warnings': []})
        if p[:2] == ['containers', 'json']:
            return s.out(200, [{'Id': b.id, 'Names': ['/' + b.name], 'Image': b.body['Image'], 'State': b.state, 'Labels': b.body.get('Labels'), 'Created': 1, 'Ports': []} for b in list(boxes.values())])
        if p[0] == 'containers' and p[1] in boxes:
            b = boxes[p[1]]
            if s.command == 'DELETE': log.append(f'delete {b.name}'); b.kill(); b.l.close(); del boxes[p[1]]; return s.out(204)
            if p[2] == 'start': log.append(f'start {b.name}'); b.state = 'running'; return s.out(204)
            if p[2] == 'stop': log.append(f'stop {b.name}'); b.kill(); b.state = 'exited'; return s.out(204)
            if p[2] == 'json': return s.out(200, b.shown())
            if p[2] == 'exec':
                time.sleep(slow['exec'])
                env = dict(e.split('=', 1) for e in body.get('Env') or [])
                if 'nohup' in ' '.join(body.get('Cmd') or []): b.boot(env['NOVA_REMOTE_TOKEN'])
                return s.out(201, {'Id': 'e'})
        s.out(404, {'message': 'No such container'})
    def boat(s, path, body):
        if path.startswith('/api/boat/oauth2/token'): return s.out(200, {'access_token': 'at', 'refresh_token': 'rt', 'expires_in': 360000, 'scope': 'sandboxes'})
        if path.startswith('/api/boat/'): return s.out(200, {})
        p = path.split('/')[3:]
        no = lambda: s.out(404, {'ok': False, 'error': {'code': 'not_found', 'message': 'No such sandbox'}})
        if p[0] == 'me': return s.out(200, {'ok': True, 'user': {'login': 'octo', 'email': 'o@e'}})
        def show(b): return {'id': b.id, 'name': b.name, 'state': b.state, 'type': 'small', 'url': 'https://x.invalid', 'createdAt': '2020-01-01T00:00:00Z', 'updatedAt': '2020-01-01T00:00:00Z', 'labels': {}, 'visibility': 'private', 'snapshotCompletedAt': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(time.time() + 5)), 'snapshotVerifiedAt': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(time.time() + 5))}
        def make(name):
            b = Box(f'sb_{len(log)}', name, {}); b.state = 'ready'; boxes[b.id] = b; return b
        if p[0] == 'saved-snapshots':
            if s.command == 'GET' and len(p) == 1: return s.out(200, {'ok': True, 'snapshots': snaps})
            if s.command == 'POST': snaps.append({'name': body['name'], 'status': 'ready', 'sandboxId': body.get('sandboxId'), 'createdAt': '2020-01-01T00:00:00Z'}); log.append('save snapshot'); return s.out(201, {'ok': True, 'snapshot': snaps[-1]})
            x = next((x for x in snaps if x['name'] == p[1]), None); return s.out(200, {'ok': True, 'snapshot': x}) if x else no()
        if len(p) == 1:
            if s.command == 'POST': b = make(body.get('name') or 'x'); log.append(f'create {b.name}'); return s.out(201, {'ok': True, 'sandbox': show(b)})
            return s.out(200, {'ok': True, 'sandboxes': [show(b) for b in list(boxes.values()) if b.id not in hidden], 'pageInfo': {'hasMore': False}})
        b = boxes.get(p[1])
        if not b: return no()
        if len(p) == 2:
            if s.command == 'DELETE': log.append(f'delete {b.name}'); b.kill(); del boxes[p[1]]; return s.out(200, {'ok': True})
            return s.out(200, {'ok': True, 'sandbox': show(b)})
        if p[2] == 'commands':
            c = body['command']
            if 'nohup' in c: b.boot(base64.b64decode(re.search(r"printf '%s' '?([A-Za-z0-9+/=]+)'? \| base64 -d", c).group(1)).decode())
            return s.out(200, {'ok': True, 'type': 'command', 'success': True, 'commandId': 'c', 'exitCode': 0, 'stdout': '', 'stderr': ''})
        if p[2] == 'host': return s.out(200, {'ok': True, 'url': f'http://127.0.0.1:{b.port}/?_token=ptok&_generation=1'})
        if p[2] in ('desktop', 'browser'): return s.out(200, {'ok': True, 'desktopUrl': 'https://s.invalid/d', 'browserUrl': 'https://s.invalid/b'})
        if p[2] == 'stop': log.append(f'stop {b.name}'); b.kill(); b.state = 'archived'; return s.out(200, {'ok': True, 'sandbox': show(b)})
        if p[2] == 'resume': log.append(f'resume {b.name}'); b.state = 'ready'; return s.out(200, {'ok': True, 'sandbox': show(b)})
        if p[2] == 'fork': n = make(body.get('name') or b.name + '-copy'); log.append(f'fork {b.name}'); return s.out(201, {'ok': True, 'sandbox': show(n)})
        s.out(200, {'ok': True, 'sandbox': show(b)})
    def chunks(s):
        out = b''
        while n := int(s.rfile.readline(), 16): out += s.rfile.read(n); s.rfile.readline()
        s.rfile.readline(); return out
    do_GET = do_POST = do_DELETE = do_PUT = do_HEAD = do_PATCH = any

srv = http.server.ThreadingHTTPServer(('127.0.0.1', 0), H); srv.daemon_threads = True; threading.Thread(target=srv.serve_forever, daemon=True).start()
env = {**BASE, 'HOME': f'{R}/home', 'DOCKER_HOST': f'tcp://127.0.0.1:{srv.server_port}', 'BOAT_API_URL': f'http://127.0.0.1:{srv.server_port}/api/v1', 'NOVA_LINUX_NOVAD_BIN': f'{R}/novad-linux', 'NOVA_LINUX_SQLITECORE_LIB': f'{R}/sqlite.so'}
few = {}
if PART == 'files':
    # As macOS starts programs. Both CLIs say what limit they get.
    import resource
    few = {'preexec_fn': lambda: resource.setrlimit(resource.RLIMIT_NOFILE, (256, resource.getrlimit(resource.RLIMIT_NOFILE)[1]))}
    for n, real in (('claude', CLI), ('git', '/usr/bin/git')):
        os.path.lexists(f'{R}/bin/{n}') and os.unlink(f'{R}/bin/{n}')
        open(f'{R}/bin/{n}', 'w').write(f'#!/bin/bash\necho "{n} $(ulimit -Sn)" >> {R}/limits\nexec -a {n} {real} "$@"\n'); os.chmod(f'{R}/bin/{n}', 0o755)
d = subprocess.Popen([BIN, 'daemon', '--data-dir', f'{R}/data', '--port', '0'], env=env, stdout=subprocess.PIPE, stderr=open(f'{R}/err', 'w'), cwd=R, **few)
d.stdout.readline(); w = WS(f'{R}/data'); T0 = time.time()
def say(l, o=''): print(f'{l}: {o if isinstance(o, str) else json.dumps(o)}'[:330], flush=True)
def call(m, p=None, t=60):
    o = w.call(m, p, t); return o['ok'] if 'ok' in o else {'ERR': o['err']['code'] + ': ' + o['err']['message']}
def pick(o, *ks): return o if 'ERR' in o else {k: o.get(k) for k in ks}
def until(f, t=30):
    e = time.time() + t
    while time.time() < e:
        if f(): return True
        time.sleep(.1)
    return False
def host(h): o = call('host.get', {'id': h}); return pick(o, 'status', 'lastError') | {'state': (o.get('sandbox') or {}).get('sandboxState'), 'kept': len((o.get('sandbox') or {}).get('cachedThreads') or [])} if 'ERR' not in o else o
def threads(**p): return sorted((t['title'], t.get('hostId', '')[:10]) for t in call('thread.list', p).get('threads') or [])
def launch(id, title, host='cloud:docker', wait=60, **th):
    say(f'launch {id}', pick(call('launch.start', {'id': id, 'title': title, **th}), 'status', 'hostId'))
    if not wait: return
    get = lambda: next((l for l in call('launch.list')['launches'] if l['id'] == id), {})
    say(' ended', str(until(lambda: get().get('status') not in ('running', None), wait))); l = get()
    say(' result', {'status': l.get('status'), 'error': l.get('error'), 'steps': [(x['key'], x.get('status')) for x in l.get('steps') or []]}); return l.get('thread') or {}
try:
    if PART == 'life':
        a = call('sandbox.create', {'providerId': 'docker', 'name': 'Dev', 'image': 'debian:12'}); h = (a.get('host') or {}).get('id')
        say('create', pick(a, 'host') if 'ERR' in a else {'status': a['host']['status'], 'state': a['sandbox']['state']})
        t = call('thread.create', {'title': 'there', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}); say('thread', pick(t, 'title', 'status')); tid = t.get('id')
        say('threads', threads()); say('stop', call('sandbox.stop', {'hostId': h})); say('host', host(h)); say('threads asleep', threads())
        say('a look', pick(call('git.status', {'threadId': tid}), 'branch')); say('host after a look', host(h))
        say('send', pick(call('message.send', {'threadId': tid, 'text': 'hello'}), 'ERR')); say('answered', str(until(lambda: any(m['role'] == 'assistant' for m in call('message.list', {'threadId': tid}).get('messages') or []), 20)))
        say('host', host(h)); say('stop', call('sandbox.stop', {'hostId': h})); say('start', pick(call('sandbox.start', {'hostId': h}), 'state')); say('host', host(h)); say('threads', threads())
        git('clone', '-q', f'{R}/up/acme/widget.git', f'{R}/there'); p = call('project.create', {'name': 'w', 'rootPath': f'{R}/there', 'hostId': h}); say('project', pick(p, 'name'))
        c = call('captain.create', {'title': 'Cap', 'hostId': h, 'projectId': p.get('id'), 'providerId': 'claude', 'modelId': 'sonnet', 'worktreeMode': 'checkout'}); say('captain', pick(c, 'title')); say('captains', sorted(x['title'] for x in call('captain.list')['captains']))
        say('stop', call('sandbox.stop', {'hostId': h})); say('captains asleep', sorted(x['title'] for x in call('captain.list')['captains']))
        say('delete with a captain', call('sandbox.delete', {'hostId': h})); say('remove with a captain', call('host.remove', {'id': h, 'deleteSandbox': True}))
        say('delete captain', call('thread.delete', {'id': c.get('id')})); say('remove', call('host.remove', {'id': h, 'deleteSandbox': True})); say('left', [len(call('sandbox.list')['sandboxes']), len(boxes)]); say('threads', threads())
    if PART == 'launch':
        p = call('project.create', {'name': 'widget', 'rootPath': f'{R}/repo'}); say('project', pick(p, 'name')); pid = p.get('id')
        t = launch('l1', 'Fix it now', thread={'hostId': 'cloud:docker', 'projectId': pid, 'title': 'Fix it now', 'providerId': 'claude', 'modelId': 'sonnet', 'baseBranch': 'only-here'})
        say(' thread', pick(t, 'title', 'status', 'worktreeMode')); say(' far', str(t.get('hostId', '').startswith('sbx_docker')))
        fp = call('project.list', {'hostId': t.get('hostId')}); say(' projects there', [x['name'] for x in fp.get('projects') or []] if 'ERR' not in fp else fp)
        say(' delete it', call('thread.delete', {'id': t.get('id')})); say(' box gone', str(until(lambda: not boxes, 15))); say(' hosts', str(len(call('host.list')['hosts'])))
        t = launch('l2', '', thread={'hostId': 'cloud:docker', 'title': '', 'providerId': 'claude', 'modelId': 'sonnet'}); say(' thread', pick(t, 'title', 'worktreeMode'))
        say(' archive', pick(call('thread.archive', {'id': t.get('id'), 'value': True}), 'archived')); say(' asleep', str(until(lambda: any(b.state == 'exited' for b in boxes.values()), 10))); say(' host', host(t.get('hostId')))
        git('-C', f'{R}/repo', 'remote', 'set-url', 'origin', 'https://github.com/acme/missing.git'); os.mkdir(f'{R}/r2'); git('init', '-q', f'{R}/r2'); git('-C', f'{R}/r2', 'remote', 'add', 'origin', 'https://github.com/acme/missing.git')
        p2 = call('project.create', {'name': 'missing', 'rootPath': f'{R}/r2'}); n = len(boxes)
        launch('l3', 'Captain', captain={'hostId': 'cloud:docker', 'projectId': p2.get('id'), 'title': 'Captain', 'providerId': 'claude', 'modelId': 'sonnet'}); say(' boxes more', str(len(boxes) - n))
        t = launch('l4', 'Anyway', thread={'hostId': 'cloud:docker', 'projectId': p2.get('id'), 'title': 'Anyway', 'providerId': 'claude', 'modelId': 'sonnet'}); say(' thread', pick(t, 'title', 'worktreeMode'))
        n = len(boxes); slow['exec'] = 1.5; launch('l5', 'Never mind', wait=0, thread={'hostId': 'cloud:docker', 'title': 'x', 'providerId': 'claude', 'modelId': 'sonnet'})
        say(' made', str(until(lambda: len(boxes) > n, 15))); time.sleep(.5); say(' dismiss', call('launch.dismiss', {'id': 'l5'})); say(' box gone', str(until(lambda: len(boxes) == n, 15)))
    if PART == 'crew':
        def box(name, **k):
            a = call('sandbox.create', {'providerId': 'docker', 'name': name, 'image': 'debian:12', **k}); h = (a.get('host') or {}).get('id')
            if not os.path.exists(f'{R}/w-{name}'): git('clone', '-q', f'{R}/up/acme/widget.git', f'{R}/w-{name}')
            p = call('project.create', {'name': 'w', 'rootPath': f'{R}/w-{name}', 'hostId': h}); return h, p.get('id'), boxes[a['sandbox']['id']]
        def cap(h, p):
            c = call('captain.create', {'title': 'Cap', 'hostId': h, 'projectId': p, 'providerId': 'claude', 'modelId': 'sonnet', 'worktreeMode': 'checkout'}); say(' captain', pick(c, 'title'))
            for i in range(2): say(' crew', pick(call('thread.create', {'title': f'crew {i}', 'hostId': h, 'captainId': c.get('id'), 'projectId': p, 'worktreeMode': 'checkout', 'providerId': 'claude', 'modelId': 'sonnet'}), 'title'))
            return c.get('id')
        h, p, b = box('One'); c = cap(h, p); say('threads', threads()); say('delete captain', call('thread.delete', {'id': c})); say(' boxes', str(len(boxes))); say(' threads', threads()); say(' hosts', str(len(call('host.list')['hosts'])))
        h, p, b = box('Two'); c = cap(h, p); say('other', pick(call('thread.create', {'title': 'other', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}), 'title'))
        say('delete captain', call('thread.delete', {'id': c})); say(' boxes', str(len(boxes))); say(' threads', threads()); call('sandbox.delete', {'hostId': h})
        h, p, b = box('Three'); c = cap(h, p); b.kill(); time.sleep(.5); say('dead; delete captain', call('thread.delete', {'id': c})); say(' boxes', str(len(boxes))); say(' threads', threads())
        h, p, b = box('Four'); t = call('thread.create', {'title': 'plain', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}); b.kill(); time.sleep(.5); o = call('thread.delete', {'id': t['id']}); say('dead; delete a thread of a lasting box', str('ERR' in o)); say(' boxes', str(len(boxes)))
        h, p, b = box('Five', ephemeral=True); t = call('thread.create', {'title': 'plain', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}); b.kill(); time.sleep(.5); say('dead; delete a thread of a passing box', call('thread.delete', {'id': t['id']})); say(' boxes', str(len(boxes)))
    if PART == 'inside':
        a = call('sandbox.create', {'providerId': 'docker', 'name': 'In', 'image': 'debian:12', 'ephemeral': True}); h = a['host']['id']; b = boxes[a['sandbox']['id']]
        new = lambda n: call('thread.create', {'title': n, 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'})['id']
        t1, t2 = new('old'), new('live'); say('archive', pick(call('thread.archive', {'id': t1, 'value': True}), 'archived')); i = WS(b.dir + '/data')
        say('delete inside', i.call('thread.delete', {'id': t2}).get('ok')); time.sleep(3); say(' boxes', str(len(boxes))); say(' threads', threads(includeArchived=True))
        if boxes: say('delete the last inside', i.call('thread.delete', {'id': t1}).get('ok')); say(' box gone', str(until(lambda: not boxes, 10)))
    if PART == 'pool':
        import urllib.request, urllib.error
        up = f'http://127.0.0.1:{srv.server_port}/up'
        say('config', str('ERR' not in call('pool.config.set', {'anthropicUpstreamBaseUrl': up}))); say('account', str('ERR' not in call('pool.account.add', {'provider': 'claude', 'sourceKind': 'api-key', 'apiKey': 'sk-ant-hub', 'label': 'One'})))
        say('routing', str('ERR' not in call('pool.routing.set', {'provider': 'claude', 'enabled': True})))
        a = call('sandbox.create', {'providerId': 'docker', 'name': 'Lent', 'image': 'debian:12'}); h = a['host']['id']; b = boxes[a['sandbox']['id']]
        i = WS(b.dir + '/data'); t = i.call('thread.create', {'title': 'x', 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'})['ok']
        i.call('message.send', {'threadId': t['id'], 'text': 'hello'}); until(lambda: any(m['role'] == 'assistant' for m in i.call('message.list', {'threadId': t['id']})['ok']['messages']), 10)
        tok = ''
        for dp, _, fs in os.walk(b.dir + '/data/account-pool'):
            for n in fs:
                m = re.search(r'[A-Za-z0-9_-]{43}', open(f'{dp}/{n}').read()); tok = m[0] if m else tok
        say('has a token', str(bool(tok)))
        def http_(path, data=None):
            q = urllib.request.Request(f'http://127.0.0.1:{b.port}/api/pool{path}', data=data, headers={'x-nova-account-pool-token': tok, 'Content-Type': 'application/json', 'anthropic-version': '2023-06-01'})
            try: r = urllib.request.urlopen(q, timeout=20); return r.status, r.read()
            except urllib.error.HTTPError as e: return e.code, e.read()
        say('availability', str(until(lambda: http_('/availability')[1].find(b'"claude":true') > 0, 15)))
        say('ask', str(http_('/v1/messages', b'{"model":"m"}'))); s_, o = http_('/v1/messages', b'{"model":"m","stream":true}'); say('stream', f'{s_} {len(o)}')
        big = b'{"model":"m","x":"' + b'y' * 3000000 + b'"}'; say('big', str(http_('/v1/messages', big)))
        from concurrent.futures import ThreadPoolExecutor
        with ThreadPoolExecutor(20) as ex: say('many', str(sorted({(c, len(x)) for c, x in ex.map(lambda _: http_('/v1/messages', b'{"model":"m","stream":true}'), range(60))})))
        say('stop', call('sandbox.stop', {'hostId': h})); say('start', pick(call('sandbox.start', {'hostId': h}), 'state')); say('ask again', str(http_('/v1/messages', b'{"model":"m"}'))); log[:] = sorted(set(log))
    if PART == 'start':
        def again(change):
            global d, w
            d.terminate(); d.wait(12); change(); d = subprocess.Popen([BIN, 'daemon', '--data-dir', f'{R}/data', '--port', '0'], env=env, stdout=subprocess.PIPE, stderr=open(f'{R}/err', 'a'), cwd=R)
            line = d.stdout.readline(); say('started', str(b'listening' in line)); w = WS(f'{R}/data')
        p = call('project.create', {'name': 'w', 'rootPath': f'{R}/repo'}); t = call('thread.create', {'title': 'Lead', 'projectId': p.get('id'), 'providerId': 'claude', 'modelId': 'sonnet', 'worktreeMode': 'checkout'}); tid = t.get('id')
        def old_drive():
            v = f'{R}/data/drive/vol_old'; os.makedirs(v + '/versions'); at = '2026-01-01T00:00:00Z'
            json.dump({'id': 'vol_old', 'scope': 'captain', 'scopeId': tid, 'name': 'Old', 'createdAt': at, 'updatedAt': at}, open(v + '/meta.json', 'w'))
        again(old_drive); say('promote', pick(call('captain.promoteThread', {'threadId': tid}), 'kind')); say('drives', sorted(v['name'] for v in call('drive.volumeList', {'scope': 'captain', 'scopeId': tid}).get('volumes') or []))
        import sqlite3
        def break_pool():
            db = sqlite3.connect(f'{R}/data/nova.sqlite')
            for (n,) in db.execute("select name from sqlite_master where type='table' and name like 'pool_%'").fetchall(): db.execute(f'alter table {n} rename to broken_{n}')
            db.commit(); db.close()
        again(break_pool); say('threads', threads()); say('pool', str('ERR' in call('pool.status')))
    if PART == 'files':
        import resource
        resource.setrlimit(resource.RLIMIT_NOFILE, (4096, resource.getrlimit(resource.RLIMIT_NOFILE)[1]))
        p = call('project.create', {'name': 'w', 'rootPath': f'{R}/repo'}); t = call('thread.create', {'title': 'T', 'projectId': p.get('id'), 'providerId': 'claude', 'modelId': 'sonnet', 'worktreeMode': 'checkout'})
        call('git.status', {'worktreePath': f'{R}/repo'}); call('message.send', {'threadId': t.get('id'), 'text': 'hello'}); say('answered', str(until(lambda: any(m['role'] == 'assistant' for m in call('message.list', {'threadId': t.get('id')}).get('messages') or []), 20)))
        s_ = call('terminal.create', {'threadId': t.get('id'), 'cwd': f'{R}/repo', 'cols': 80, 'rows': 24}); say('terminal', str('ERR' not in s_))
        call('terminal.write', {'terminalId': s_.get('id'), 'dataBase64': base64.b64encode(f'echo "terminal $(ulimit -Sn)" >> {R}/limits\n'.encode()).decode()}); until(lambda: 'terminal' in open(f'{R}/limits').read(), 10)
        say('limits', sorted(set(open(f'{R}/limits').read().splitlines())))
        many = []
        for i in range(600):
            try: c = WS(f'{R}/data'); c.call('daemon.health'); many.append(c)
            except Exception as e: say('stopped at', f'{i} {type(e).__name__}'); break
        say('connections', str(len(many))); say('still works', pick(call('git.status', {'worktreePath': f'{R}/repo'}), 'branch'))
    if PART == 'idle':
        a = call('sandbox.create', {'providerId': 'docker', 'name': 'Idle', 'image': 'debian:12', 'autoStopIdleMs': 1000}); h = (a.get('host') or {}).get('id'); say('create', str('ERR' not in a))
        t = call('thread.create', {'title': 'kept', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}); say('thread', pick(t, 'title'))
        say('slept by itself', str(until(lambda: any(b.state == 'exited' for b in boxes.values()), 50))); time.sleep(.5); say('host', host(h)); say('threads', threads())
        d.terminate(); d.wait(10); d = subprocess.Popen([BIN, 'daemon', '--data-dir', f'{R}/data', '--port', '0'], env=env, stdout=subprocess.PIPE, stderr=open(f'{R}/err', 'a'), cwd=R); d.stdout.readline(); w = WS(f'{R}/data')
        say('threads after a restart', threads()); say('update', pick(call('thread.update', {'id': t.get('id'), 'title': 'new'}), 'title')); say('host', host(h))
    if PART == 'boat':
        url = f'http://127.0.0.1:{srv.server_port}/api/v1'
        o = call('sandbox.oauthStart', {'mode': 'pkce', 'clientId': 'cid', 'redirectUri': 'http://127.0.0.1:9/cb', 'baseUrl': url}); st = urllib.parse.parse_qs(urllib.parse.urlparse(o.get('authUrl', '')).query).get('state', [''])[0]
        say('sign in', pick(call('sandbox.oauthComplete', {'state': st, 'code': 'c'}), 'connected'))
        a = call('sandbox.create', {'providerId': 'boat', 'name': 'Cloud'}); h = (a.get('host') or {}).get('id'); b = boxes.get((a.get('sandbox') or {}).get('id'))
        say('create', pick(a, 'host') if 'ERR' in a else {'status': a['host']['status'], 'state': a['sandbox']['state']})
        t = call('thread.create', {'title': 'far', 'hostId': h, 'worktreeMode': 'scratch', 'providerId': 'claude', 'modelId': 'sonnet'}); tid = t.get('id'); say('thread', pick(t, 'title'))
        said = lambda: sum(m['role'] == 'assistant' and m.get('status') != 'streaming' for m in call('message.list', {'threadId': tid}).get('messages') or [])
        def send(text): n = said(); o = pick(call('message.send', {'threadId': tid, 'text': text}), 'ERR'); say('send', o); 'ERR' in o and o['ERR'] or say(' answered', str(until(lambda: said() > n, 20)))
        look = lambda: (call('sandbox.list', {'providerId': 'boat', 'refresh': True}), say(' host', host(h)))
        send('one'); b.kill(); b.state = 'archived'; say('ended from outside'); send('two'); say(' host', host(h))
        b.kill(); b.state = 'archived'; say('ended again'); look(); say(' threads', threads()); say(' threads there', threads(hostId=h)); say(' host', host(h))
        b.state = 'ready'; say('resumed from outside'); look(); say(' threads there', threads(hostId=h)); send('three'); say(' host', host(h))
        hidden.add(b.id); say('left out of the list'); look(); hidden.clear()
        say('stream', call('sandbox.streamUrl', {'hostId': h})); say('stop', call('sandbox.stop', {'hostId': h})); say(' host', host(h)); say('start', pick(call('sandbox.start', {'hostId': h}), 'state')); say(' host', host(h))
        k = call('sandbox.fork', {'hostId': h, 'name': 'Copy'}); say('fork', k if 'ERR' in k else {'name': k['sandbox']['name'], 'status': k['host']['status']})
        b.state = 'error'; b.kill(); say('broken'); send('four'); say(' host', host(h)); b.state = 'ready'; look(); send('five')
        b.kill(); del boxes[b.id]; say('deleted from outside'); send('six'); say(' host', host(h)); say(' threads', threads()); say('delete', call('sandbox.delete', {'hostId': h})); say('threads', threads())
finally:
    t = time.time(); d.terminate()
    try: d.wait(12); say('stopped', str(time.time() - t < 6))
    except subprocess.TimeoutExpired: say('DID NOT STOP'); d.kill()
    for b in list(boxes.values()): b.kill()
    say('engine', re.sub(r'-[0-9a-f]{6}\b', '-#', ', '.join(log))); e = open(f'{R}/err').read(); print(e[:600], end=''); shutil.rmtree(R, ignore_errors=True)
