"""A small client for a daemon of ours, for trial.py. Only for containers: it uses HOME as it is."""
import base64, json, os, re, signal, socket, struct, subprocess, time

class Err(Exception): pass

class Conn:
    def __init__(s, port, token):
        s.k = socket.create_connection(('127.0.0.1', port), 5); s.k.settimeout(30); s.n = 0; s.buf = b''; s.events = []
        key = base64.b64encode(os.urandom(16)).decode()
        s.k.sendall(f'GET /ws HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n'
                    f'Sec-WebSocket-Key: {key}\r\nAuthorization: Bearer {token}\r\n\r\n'.encode())
        while b'\r\n\r\n' not in s.buf: s.buf += s.k.recv(4096)
        head, s.buf = s.buf.split(b'\r\n\r\n', 1)
        assert b' 101 ' in head, head
    def need(s, n):
        while len(s.buf) < n:
            d = s.k.recv(1 << 16)
            if not d: raise EOFError('closed')
            s.buf += d
        o, s.buf = s.buf[:n], s.buf[n:]
        return o
    def frame(s, op, p):
        k, n = os.urandom(4), len(p)
        h = bytes([0x80 | op]) + (bytes([0x80 | n]) if n < 126 else b'\xfe' + struct.pack('>H', n) if n < 65536 else b'\xff' + struct.pack('>Q', n))
        s.k.sendall(h + k + bytes(b ^ k[i & 3] for i, b in enumerate(p)))
    def read(s):
        out = b''
        while True:
            a, b = s.need(2); n = b & 127
            if n == 126: n = struct.unpack('>H', s.need(2))[0]
            elif n == 127: n = struct.unpack('>Q', s.need(8))[0]
            p = s.need(n); op = a & 15
            if op == 9: s.frame(10, p); continue
            if op == 8: raise EOFError('closed')
            out += p
            if a & 128: return json.loads(out)
    def call(s, method, **params):
        s.n += 1; i = s.n
        s.frame(1, json.dumps({'id': i, 'method': method, 'params': params}).encode())
        while True:
            m = s.read()
            if m.get('id') != i or not ('ok' in m or 'err' in m): s.events.append(m); continue
            if m.get('err'): raise Err(m['err'].get('code', '') + ': ' + m['err'].get('message', ''))
            return m.get('ok')
    def tries(s, method, **params):
        try: return s.call(method, **params)
        except Err as e: return 'ERR ' + str(e)

class Daemon:
    def __init__(s, bin, data, env={}, wrap=[]):
        s.bin, s.data, s.wrap = bin, data, wrap
        os.makedirs(data, exist_ok=True); os.makedirs(os.environ['HOME'], exist_ok=True)
        s.env = {'HOME': os.environ['HOME'], 'PATH': os.environ['PATH'], 'SHELL': '/bin/bash', 'LANG': 'C.UTF-8', 'NOVA_DISABLE_KEYCHAIN': '1',
                 'NOVA_SKIP_SHELL_PATH': '1', 'NOVA_DISABLE_TAILSCALE_LISTEN': '1', **env}
        s.logfile = '/work/' + data.strip('/').replace('/', '_') + '.log'; s.log = open(s.logfile, 'ab'); s.start()
    def said(s): return open(s.logfile).read()
    def start(s):
        s.p = subprocess.Popen(s.wrap + [s.bin, 'daemon', '--data-dir', s.data, '--port', '0'], env=s.env, stdout=s.log, stderr=s.log, cwd=os.environ['HOME'])
        for _ in range(300):
            if s.p.poll() is not None: raise RuntimeError(f'daemon exit {s.p.returncode}: ' + s.said()[-400:])
            try:
                i = json.load(open(s.data + '/daemon.json')); u = i.get('daemon') or i
                if s.p.pid in (i.get('pid'), u.get('pid')):
                    s.port = int(re.search(r':(\d+)', u['httpUrl']).group(1)); s.c = s.conn(); return s
            except (OSError, ValueError, KeyError): pass
            time.sleep(.05)
        raise RuntimeError('not ready: ' + s.said()[-400:])
    def conn(s): return Conn(s.port, open(s.data + '/ipc-token').read().strip())
    def cli(s, *a): return subprocess.run([s.bin, *a, '--data-dir', s.data], env=s.env, capture_output=True, text=True, timeout=30)
    def stop(s, sig=signal.SIGTERM): s.p.send_signal(sig); s.p.wait(20); return s.p.returncode

def sh(cmd): return subprocess.run(cmd, shell=True, capture_output=True, text=True).stdout.strip()
def b64(text): return base64.b64encode(text.encode()).decode()
