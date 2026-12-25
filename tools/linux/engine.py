"""A door to the user's Docker engine that lets a daemon under test touch only the containers it made itself:
    engine.py SOCKET LOG            serves SOCKET until it is ended; LOG gets a line for each request
Nova lists, stops and deletes every container with its label, and the user's own Nova uses the same one. So:
- a container is made only under a name that begins with nova-port-, with at most 3 GB and 2 cores, and only while
  neither another container of ours nor the VM runs; one without a name becomes nova-port-builder
- of a list only ours are shown, and every other request about a container that isn't ours is refused
- nothing is pulled; an image is committed only from a container of ours
LOG.made names what was made (containers, images), for clean_up()."""
import http.client, json, os, re, socket, subprocess, sys, threading, urllib.parse

ENGINE = os.path.expanduser('~' + os.environ.get('USER', '')) + '/.orbstack/run/docker.sock'
ours, runs, lock = {}, {}, threading.Lock()

class Engine(http.client.HTTPConnection):
    def __init__(s): super().__init__('docker')
    def connect(s): s.sock = socket.socket(socket.AF_UNIX); s.sock.connect(ENGINE)

def vm_runs():
    return any(re.search(r'(^|/)tart$', (l.split() or [''])[0]) and l.split()[1:2] == ['run'] for l in subprocess.run(['ps', '-axo', 'args='], capture_output=True, text=True).stdout.splitlines())

def others_run():
    out = subprocess.run(['docker', 'ps', '--filter', 'name=^nova-port-', '--format', '{{.Names}}'], capture_output=True, text=True).stdout.split()
    return ', '.join(out)

class Door:
    def __init__(s, path, log):
        s.log, s.made = open(log, 'a', buffering=1), log + '.made'
        if os.path.exists(path): os.unlink(path)
        s.l = socket.socket(socket.AF_UNIX); s.l.bind(path); os.chmod(path, 0o600); s.l.listen(64)
    def serve(s):
        while True:
            try: c, _ = s.l.accept()
            except OSError: return
            threading.Thread(target=s.one, args=(c,), daemon=True).start()
    def note(s, kind, what): open(s.made, 'a').write(f'{kind} {what}\n')
    def say(s, c, code, o):
        b = json.dumps(o).encode() if not isinstance(o, bytes) else o
        c.sendall(f'HTTP/1.1 {code} X\r\nContent-Type: application/json\r\nContent-Length: {len(b)}\r\nConnection: close\r\n\r\n'.encode() + b)
    def one(s, c):
        try:
            f = c.makefile('rb'); line = f.readline().decode()
            if not line: return
            method, target, _ = line.split(); heads = {}
            while (h := f.readline().decode().strip()): k, v = h.split(':', 1); heads[k.lower()] = v.strip()
            if heads.get('transfer-encoding') == 'chunked':
                body = b''
                while n := int(f.readline(), 16): body += f.read(n); f.readline()
                f.readline()
            else: body = f.read(int(heads.get('content-length') or 0))
            s.answer(c, method, target, heads, body)
        except (OSError, ValueError) as e: s.log.write(f'broken: {e}\n')
        finally: c.close()
    def refuse(s, c, method, target, why):
        s.log.write(f'REFUSED {method} {target}: {why}\n'); s.say(c, 403, {'message': 'engine.py: ' + why})
    def answer(s, c, method, target, heads, body):
        u = urllib.parse.urlparse(target); q = urllib.parse.parse_qs(u.query); p = [urllib.parse.unquote(x) for x in re.sub(r'^/v[\d.]+', '', u.path).strip('/').split('/')]
        s.log.write(f'{method} {u.path[:90]}\n'); keep = None
        if method == 'GET' and p[0] in ('_ping', 'version', 'info'): pass
        elif method == 'GET' and p[0] == 'images' and p[-1] == 'json': pass
        elif method == 'GET' and p == ['containers', 'json']: keep = 'list'
        elif method == 'POST' and p == ['containers', 'create']:
            name = (q.get('name') or ['nova-port-builder'])[0]
            if not name.startswith('nova-port-'): return s.refuse(c, method, target, 'its name must begin with nova-port-')
            if vm_runs() or others_run(): return s.refuse(c, method, target, 'the VM or another container of ours runs: ' + others_run())
            o = json.loads(body); h = o.setdefault('HostConfig', {}) or {}; o['HostConfig'] = h
            h['Memory'] = min(h.get('Memory') or 3 << 30, 3 << 30); h['MemorySwap'] = h['Memory']; h['NanoCpus'] = min(h.get('NanoCpus') or 2 * 10**9, 2 * 10**9)
            for b in h.get('Binds') or []:
                if not b.startswith(('/tmp/', '/private/tmp/')): return s.refuse(c, method, target, 'it would mount ' + b)
            for ports in (h.get('PortBindings') or {}).values():
                if any(x.get('HostIp') != '127.0.0.1' for x in ports): return s.refuse(c, method, target, 'a port beyond this machine')
            body = json.dumps(o).encode(); target = f'{u.path}?name={urllib.parse.quote(name)}'; keep = 'made ' + name
        elif p[0] == 'containers' and len(p) > 1:
            if not s.is_ours(p[1]): return s.refuse(c, method, target, 'not a container of ours') if method != 'GET' and method != 'DELETE' else s.say(c, 404, {'message': 'No such container: ' + p[1]})
            if p[2:] == ['start'] and (vm_runs() or [n for n in others_run().split(', ') if n and n != ours.get(s.is_ours(p[1]))]): return s.refuse(c, method, target, 'the VM or another container of ours runs')
            if p[2:] == ['exec']: keep = 'exec'
        elif p[0] == 'exec' and p[1] in runs: pass
        elif method == 'POST' and p == ['commit'] and s.is_ours(q['container'][0]): s.note('image', q['repo'][0] + ':' + q['tag'][0])
        else: return s.refuse(c, method, target, 'not needed by Nova')
        e = Engine(); e.request(method, target, body or None, {'Content-Type': heads.get('content-type', 'application/json'), 'Connection': 'close'})
        r = e.getresponse()
        if keep:
            raw = r.read()
            if keep == 'list' and r.status == 200: raw = json.dumps([x for x in json.loads(raw) if x['Id'] in ours]).encode()
            elif keep.startswith('made ') and r.status == 201: ours[json.loads(raw)['Id']] = keep[5:]; s.note('container', json.loads(raw)['Id'])
            elif keep == 'exec' and r.status == 201: runs[json.loads(raw)['Id']] = True
            return s.say(c, r.status, raw)
        c.sendall(f'HTTP/1.1 {r.status} X\r\nContent-Type: {r.headers.get("Content-Type", "")}\r\nConnection: close\r\n\r\n'.encode() if r.status not in (204, 304) else f'HTTP/1.1 {r.status} X\r\nConnection: close\r\n\r\n'.encode())
        while d := r.read1(65536): c.sendall(d)
    def is_ours(s, id): return next((x for x in ours if x == id or len(id) >= 12 and x.startswith(id)), None)

def clean_up(log):
    """Removes what LOG.made names, and nothing else."""
    left = []
    # Containers first ("container" sorts before "image"): an image can't go while one uses it.
    for l in sorted(open(log + '.made')) if os.path.exists(log + '.made') else []:
        kind, what = l.split()
        r = subprocess.run(['docker', 'rm', '-f', what] if kind == 'container' else ['docker', 'rmi', what], capture_output=True, text=True)
        if r.returncode and 'No such' not in r.stderr: left.append(r.stderr.strip())
    return left

if __name__ == '__main__': Door(sys.argv[1], sys.argv[2]).serve()
