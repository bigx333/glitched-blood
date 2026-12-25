"""Nova's own Docker sandboxes with the real engine, from a daemon on the Mac with temporary data:
    sandboxes.py NOVAD LINUX_NOVAD FAKES [PART...]
NOVAD runs on this Mac, LINUX_NOVAD is what it puts into the sandbox, FAKES plays `claude` there (conformance/ built
for Linux). The daemon reaches the engine through engine.py only, and what was made is removed at the end, also
after a failure. Making the first sandbox installs the agents' tools in an image, which takes minutes and a network."""
import json, os, re, shutil, subprocess, sys, tempfile, threading, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine
from nova import Conn, Err, b64

NOVAD, LINUX, FAKES = map(os.path.abspath, sys.argv[1:4]); PARTS = sys.argv[4:]
R = tempfile.mkdtemp(prefix='nova-sbx-', dir='/tmp'); os.makedirs(R + '/home'); os.makedirs(R + '/data')
LOG = R + '/engine.log'; T0 = time.time()
open(R + '/home/.gitconfig', 'w').write('[user]\n name = Nova Test\n email = test@nova.local\n')
ENV = {'HOME': R + '/home', 'PATH': '/usr/bin:/bin:/usr/sbin:/sbin', 'TMPDIR': R, 'SHELL': '/bin/zsh', 'LANG': 'en_US.UTF-8', 'NOVA_DISABLE_KEYCHAIN': '1', 'NOVA_SKIP_SHELL_PATH': '1',
       'NOVA_DISABLE_TAILSCALE_LISTEN': '1', 'DOCKER_HOST': f'unix://{R}/engine.sock', 'BOAT_API_URL': 'http://127.0.0.1:1/api/v1', 'NOVA_LINUX_NOVAD_BIN': LINUX}
if os.path.exists(os.path.dirname(LINUX) + '/libSqlitecore.so'): ENV['NOVA_LINUX_SQLITECORE_LIB'] = os.path.dirname(LINUX) + '/libSqlitecore.so'

def say(k, v=''): print(f'{k}: ' + (v if isinstance(v, str) else json.dumps(v, ensure_ascii=False, sort_keys=True))[:500], flush=True)
def pick(o, *ks): return o if isinstance(o, str) else {k: o.get(k) for k in ks}
def until(f, secs, every=.3):
    end = time.time() + secs
    while time.time() < end:
        if v := f(): return v
        time.sleep(every)
    return None
def timed(what, f):
    t = time.time(); v = f(); print(f'   [{what} took {time.time() - t:.1f} s]', flush=True); return v

class Daemon:
    def start(s):
        s.out = open(R + '/daemon.log', 'ab')
        s.p = subprocess.Popen([NOVAD, 'daemon', '--data-dir', R + '/data', '--port', '0'], env=ENV, stdout=s.out, stderr=s.out, cwd=R)
        def ready():
            if s.p.poll() is not None: raise RuntimeError(open(R + '/daemon.log').read()[-500:])
            try: i = json.load(open(R + '/data/daemon.json'))
            except (OSError, ValueError): return None
            u = i.get('daemon') or i
            return u if s.p.pid in (i.get('pid'), u.get('pid')) else None
        u = until(ready, 20, .05); s.port = int(re.search(r':(\d+)', u['httpUrl'])[1]); s.c = s.conn()
    def conn(s): c = Conn(s.port, open(R + '/data/ipc-token').read().strip()); c.k.settimeout(900); return c
    def stop(s): s.p.terminate(); s.p.wait(20)

def door():
    d = engine.Door(R + '/engine.sock', LOG); threading.Thread(target=d.serve, daemon=True).start(); return d

# Its turn, for up to $WAIT minutes (10): never beside the VM or another container of ours.
if not until(lambda: not engine.vm_runs() and not engine.others_run(), int(os.environ.get('WAIT', 10)) * 60, 3): sys.exit('the VM or another container of ours runs')
d, gate = Daemon(), door()
def call(m, **p): return d.c.tries(m, **p)
def host(h):
    o = call('host.get', id=h)
    return o if isinstance(o, str) else pick(o, 'status', 'lastError') | {'sandbox': (o.get('sandbox') or {}).get('sandboxState')}
def inside(id, cmd): return subprocess.run(['docker', 'exec', id, 'sh', '-lc', cmd], capture_output=True, text=True, timeout=60).stdout.strip()
def said(t): return [m for m in (call('message.list', threadId=t) or {}).get('messages') or [] if m['role'] == 'assistant' and m.get('status') != 'streaming']
def text(m): return ''.join(p.get('text', '') for p in m.get('parts') or []) or m.get('text') or m.get('content') or ''
state = {}

def providers():
    for p in call('sandbox.providers').get('providers', []):
        if p.get('id') == 'docker': say('docker', {k: v for k, v in p.items() if k.startswith('supports') or k in ('capabilities', 'configured')})
    say('asked', pick(call('sandbox.testCredentials', providerId='docker'), 'valid', 'source', 'error'))
    say('list', call('sandbox.list', refresh=True))

def create(name='nova-port-box', **k):
    seen = []; watch = d.conn(); watch.n += 1
    watch.frame(1, json.dumps({'id': watch.n, 'method': 'subscribe.events', 'params': {}}).encode())
    def listen():
        try:
            while True:
                m = json.dumps(watch.read())
                for x in re.findall(r'"detail": "([^"]+)"', m):
                    if x not in seen: seen.append(x); print(f'   … {x}', flush=True)
        except (OSError, EOFError): pass
    threading.Thread(target=listen, daemon=True).start()
    make = lambda: timed('create', lambda: call('sandbox.create', providerId='docker', name=name, size='small', **k)); a = make()
    # The VM may start between two containers. Then this waits for the next turn.
    while isinstance(a, str) and 'engine.py: the VM' in a and until(lambda: not engine.vm_runs() and not engine.others_run(), int(os.environ.get('WAIT', 10)) * 60, 3): a = make()
    watch.k.close()
    if isinstance(a, str): raise RuntimeError(a)
    state.update(id=a['sandbox']['id'], h=a['host']['id']); say('sandbox', pick(a['sandbox'], 'name', 'state', 'image', 'size', 'platform')); say('host', host(state['h']))
    i = inside(state['id'], 'mkdir -p /fakelog /gates; . /etc/os-release; echo $PRETTY_NAME; id -un; ls -la $HOME/.local/bin | tail -n +4 | awk "{print \\$1, \\$9}"; pgrep -af novad | cut -c1-160; for x in claude codex agy node git rg; do printf "%s " $x; command -v $x || echo -; done')
    say('inside', i.split('\n'))
    for n in ('claude', 'codex'): subprocess.run(['docker', 'cp', '-q', FAKES, f'{state["id"]}:/root/.local/bin/{n}'], check=True)
    say('its limits', json.loads(subprocess.run(['docker', 'inspect', '-f', '{"memory":{{.HostConfig.Memory}},"cpus":{{.HostConfig.NanoCpus}},"ports":{{json .NetworkSettings.Ports}}}', state['id']], capture_output=True, text=True).stdout))

def turn():
    h = state['h']; t = call('thread.create', title='In a box', hostId=h, worktreeMode='scratch', providerId='claude', modelId='sonnet', permissionMode='supervised'); say('thread', pick(t, 'title', 'status', 'worktreePath')); state['t'] = t = t['id']
    def ask(words, secs=40):
        n = len(said(t)); r = call('message.send', threadId=t, text=words)
        if isinstance(r, str): say('send', r); return
        got = until(lambda: len(said(t)) > n, secs); say(words, text(said(t)[-1])[:160] if got else 'no answer')
    ask('hello'); ask('[tool] do it')
    n = len(said(t)); call('message.send', threadId=t, text='[ask] may you')
    q = until(lambda: (call('request.list', threadId=t, status='pending') or {}).get('requests'), 30); say('a card', [pick(x, 'kind', 'status', 'title') for x in q or []])
    if q: say('allowed', call('request.resolve', id=q[0]['id'], resolution={'decision': 'allow'})); say('went on', bool(until(lambda: len(said(t)) > n, 30)))
    say('git', pick(call('git.status', threadId=t), 'branch', 'clean'))

def files():
    h, root = state['h'], '/workspace/trial'
    say('rights', inside(state['id'], 'stat -c "%a %n" $HOME/.glitched-nova $HOME/.glitched-nova/scratch $HOME/.glitched-nova/scratch/* $HOME/.glitched-nova/remote-token $HOME/.glitched-nova/novad.log $HOME/.glitched-nova/ipc-token').split('\n'))
    say('mkdir', call('fs.mkdir', hostId=h, rootPath='/workspace', relPath='trial'))
    say('write', pick(call('fs.write', hostId=h, rootPath=root, relPath='a.txt', content='needle in a box\n'), 'size', 'sha256')); say('there', inside(state['id'], f'cat {root}/a.txt; stat -c "%a %U %n" {root} {root}/a.txt').split('\n'))
    say('read', pick(call('fs.read', hostId=h, rootPath=root, relPath='a.txt'), 'content', 'mimeType')); say('search', [m['path'] for m in (call('search.content', hostId=h, rootPath=root, query='needle') or {}).get('matches', [])])
    say('on the Mac nothing', not os.path.exists(root)); say('outside its folder', call('fs.read', hostId=h, rootPath=root, relPath='../../etc/passwd'))

def shell():
    h = state['h']; s = call('terminal.create', hostId=h, cwd='/workspace', shell='/bin/bash', cols=90, rows=30); i = s.get('id') or s['session']['id']; say('shell', pick(s.get('session') or s, 'shell', 'cwd', 'running'))
    w = lambda x: call('terminal.write', hostId=h, terminalId=i, dataBase64=b64(x))
    w('stty size > /tmp/size; ulimit -Sn > /tmp/lim; umask > /tmp/mask; (python3 -m http.server 3123 --bind 127.0.0.1 >/dev/null 2>&1 &) ; sleep 555\n'); time.sleep(2)
    say('its size, limit and mask', inside(state['id'], 'cat /tmp/size /tmp/lim /tmp/mask').split('\n')); say('in front', [x.get('foreground') for x in call('terminal.list', hostId=h)['sessions']])
    say('ports', call('ports.list', hostId=h)); say('by thread', call('ports.list', threadId=state['t']) if state.get('t') else ''); say('probe', call('ports.probe', hostId=h, port=3123))
    d.c.k.settimeout(12)
    try: say('close', call('terminal.close', hostId=h, id=i))
    except TimeoutError: say('close', 'no answer in 12 s'); d.c = d.conn()
    d.c.k.settimeout(900); time.sleep(1)
    say('left', inside(state['id'], 'ps -eo pid,ppid,stat,args | grep -E "sleep|http.server" | grep -v grep').split('\n'))

def refused():
    who = dict(providerId='docker', sandboxId=state['id'])
    for m, k in (('fork', {'name': 'nova-port-fork'}), ('snapshotCreate', {'name': 's'}), ('streamUrl', {})): say(m, call('sandbox.' + m, **who, **k))
    say('snapshots', call('sandbox.snapshotList', providerId='docker'))

def sleep_and_wake():
    h = state['h']; say('stop', timed('stop', lambda: call('sandbox.stop', hostId=h))); say('host', host(h)); say('its threads stay in the list', [t['title'] for t in call('thread.list')['threads']])
    say('start', pick(timed('start', lambda: call('sandbox.start', hostId=h)), 'state', 'status')); say('host', host(h)); say('messages kept', len((call('message.list', threadId=state['t']) or {}).get('messages', [])))
    call('sandbox.stop', hostId=h); r = timed('a message to one asleep', lambda: call('message.send', threadId=state['t'], text='hello again')); say('it wakes', r if isinstance(r, str) else host(h)); say('answered', bool(until(lambda: text(said(state['t'])[-1:][0] if said(state['t']) else {}).find('hello again') >= 0, 30)))

def killed():
    h = state['h']; subprocess.run(['docker', 'kill', state['id']], capture_output=True); until(lambda: 'online' != (host(h) or {}).get('status'), 20); time.sleep(1); say('host when it dies', host(h))
    say('list', [pick(x, 'name', 'state') for x in call('sandbox.list', refresh=True)['sandboxes']]); say('start', pick(call('sandbox.start', hostId=h), 'state', 'status')); say('host', host(h))

def engine_off():
    global gate
    gate.l.close(); os.unlink(R + '/engine.sock'); time.sleep(1); say('host', host(state['h'])); say('asked', pick(call('sandbox.testCredentials', providerId='docker'), 'valid', 'error')); say('list', call('sandbox.list', providerId='docker', refresh=True))
    say('create', call('sandbox.create', providerId='docker', name='nova-port-off')); say('stop', call('sandbox.stop', hostId=state['h'])); say('host after it failed', host(state['h'])); say('threads', [t['title'] for t in call('thread.list')['threads']]); gate = door(); say('back', pick(call('sandbox.testCredentials', providerId='docker'), 'valid'))
    say('host once it is back', until(lambda: (lambda o: o if o.get('status') == 'online' else None)(host(state['h'])), 25) or host(state['h'])); say('a call', call('fs.list', hostId=state['h'], rootPath='/workspace', depth=1)); say('host', host(state['h']))
    say('start', pick(call('sandbox.start', hostId=state['h']), 'state')); say('host', host(state['h']))

def restart():
    d.stop(); d.start(); h = state['h']; say('host after the daemon began again', until(lambda: (lambda o: o if o.get('status') == 'online' else None)(host(h)), 30) or host(h)); say('threads', [t['title'] for t in call('thread.list')['threads']])

def remove():
    h = state['h']; say('delete', call('sandbox.delete', hostId=h)); say('gone', subprocess.run(['docker', 'inspect', state['id']], capture_output=True).returncode != 0)
    say('hosts', [x.get('kind') for x in call('host.list')['hosts']]); say('threads', [t['title'] for t in call('thread.list')['threads']]); say('delete again', call('sandbox.delete', providerId='docker', sandboxId=state['id']))

def again(): create('nova-port-second', ephemeral=True); say('container', subprocess.run(['docker', 'inspect', '-f', '{{.Name}}', state['id']], capture_output=True, text=True).stdout.strip()); remove()

try:
    d.start()
    for f in (providers, create, turn, files, shell, refused, sleep_and_wake, killed, restart, engine_off, remove, again):
        if PARTS and f.__name__ not in PARTS + ['create', 'remove']: continue
        print(f'-- {f.__name__} ({time.time() - T0:.0f} s)', flush=True)
        try: f()
        except Exception as e:
            say('!!', f'{type(e).__name__}: {e}')
            if f is create: raise
finally:
    try: d.stop()
    except Exception as e: say('daemon', str(e))
    left = engine.clean_up(LOG)
    say('left behind', left or 'nothing'); say('refused by the door', [l.strip() for l in open(LOG) if l.startswith('REFUSED')])
    say('the daemon said', re.sub(r'novad [^\n]* listening on [^\n]*\n', '', open(R + '/daemon.log').read())[-1500:])
    if not os.environ.get('KEEP'): shutil.rmtree(R, ignore_errors=True)
