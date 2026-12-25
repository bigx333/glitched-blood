"""What the conformance suite can't see of a daemon on Linux. In a container, one `name: value` a line, so that
the port and the original can be compared with diff:
  tools/linux/box.sh -i base --tmpfs /small:size=48m,uid=1000 -v $PWD/tools/linux:/t:ro -v DIR:/b:ro -- python3 /t/trial.py /b/novad"""
import json, os, re, signal, subprocess, sys, time
sys.path.insert(0, os.path.dirname(__file__))
from nova import *

B, W = sys.argv[1], '/work/t'
os.makedirs(W, exist_ok=True)
def say(name, v): print(f'{name}: ' + (v if isinstance(v, str) else json.dumps(v, ensure_ascii=False, sort_keys=True)), flush=True)
def found(r):
    # rg finds in an order of its own, and how long it took is no matter.
    if isinstance(r, dict): r.pop('elapsedMs', None); r['matches'] = r['matches'] if r.get('truncated') else sorted(r.get('matches', []), key=lambda m: (m['path'], m['line'])); r['matches'] = len(r['matches']) if r.get('truncated') else r['matches']
    return r
def plain(t): return re.sub(r'\b\d{2,}\b|[0-9a-f]{8}-[0-9a-f-]{27}|(?<=tmp-)[0-9a-f]+', 'N', t)
def part(f):
    print(f'-- {f.__name__}', flush=True)
    try: f()
    except Exception as e: say('!!', f'{type(e).__name__}: {e}'[:400])

d = Daemon(B, W + '/data', wrap=['bash', '-c', 'ulimit -Sn 256; exec "$0" "$@"'])
def shell(cwd=W):
    t = d.c.call('terminal.create', cwd=cwd, shell='/bin/bash', env={'PS1': '$ '}); i = t.get('id') or t['session']['id']
    return i, lambda x, wait=.6: (d.c.call('terminal.write', terminalId=i, dataBase64=b64(x)), time.sleep(wait))

def open_files():
    say('the daemon may open', [x for x in open(f'/proc/{d.p.pid}/limits') if 'open files' in x][0].split()[3:5])
    i, type_ = shell(); type_('ulimit -Sn > lim; ulimit -Hn >> lim\n'); say('a shell of it', open(W + '/lim').read().split()); d.c.call('terminal.close', id=i)

def shells():
    i, type_ = shell()
    type_('tty > tty; echo $TERM > term; stty size > size\n')
    say('terminal', [open(W + '/' + f).read().strip()[:14] for f in ('term', 'size')] + [open(W + '/tty').read()[:9]])
    type_('sleep 1111 &\n(trap "" HUP; exec sleep 2222) &\nsetsid sleep 3333 &\n')
    # In front, and deaf to being asked.
    type_('bash -c \'trap "" HUP TERM INT; while :; do sleep 0.2; done\'\n')
    s = [x for x in d.c.call('terminal.list')['sessions'] if x['id'] == i][0]
    say('in front', s.get('foreground', '(not told)'))
    d.c.k.settimeout(12); t0 = time.time()
    try: say('closed', d.c.tries('terminal.close', id=i))
    except TimeoutError: say('closed', 'no answer in 12 s'); d.c = d.conn()
    d.c.k.settimeout(30); say('in under 6 s', time.time() - t0 < 6); time.sleep(1)
    say('left', sorted(set(sh('ps -eo args | grep -E "sleep (1111|2222|3333)|trap" | grep -v grep').split('\n'))))
    sh('pkill -f "sleep (1111|2222|3333)"; pkill -9 -f trap')

def saving():
    f = W + '/attr.txt'; open(f, 'w').write('one\n'); os.chmod(f, 0o664)
    os.setxattr(f, 'user.note', b'kept'); sh(f'setfacl -m u:daemon:rw,g:adm:r {f}')
    d.c.call('fs.write', rootPath=W, relPath='attr.txt', content='two\n')
    say('text and rights', [open(f).read(), oct(os.stat(f).st_mode)]); say('attributes', sorted(os.listxattr(f))); say('access', sh(f'getfacl -cn {f}').split('\n'))
    os.symlink('attr.txt', W + '/ln'); d.c.call('fs.write', rootPath=W, relPath='ln', content='3\n'); say('a link stays one', [os.path.islink(W + '/ln'), open(f).read()])
    os.makedirs(W + '/shut', exist_ok=True); os.chmod(W + '/shut', 0o555); say('a folder without rights', plain(str(d.c.tries('fs.write', rootPath=W, relPath='shut/x', content='')))); os.chmod(W + '/shut', 0o755)

def searching():
    r = W + '/tree'
    for p, t in {'a/one.txt': 'Needle here\n', 'a/two.md': 'no\nneedle, needle\n', '.hidden/x.txt': 'needle\n', 'skip/x.txt': 'needle\n', '.gitignore': 'skip/\n', 'ü/grün.txt': 'Nädel needle\n', 'bin': 'needle\0\1'}.items():
        os.makedirs(os.path.dirname(f'{r}/{p}') or r, exist_ok=True); open(f'{r}/{p}', 'w').write(t)
    sh(f'git -C {r} init -q')
    def ask(c):
        for q in ({'query': 'needle'}, {'query': 'needle', 'caseSensitive': True}, {'query': 'n[eä]+d', 'regex': True}, {'query': 'needle', 'globs': ['*.md']}, {'query': 'needle', 'limit': 2}, {'query': '(', 'regex': True}):
            say('content ' + json.dumps(q, ensure_ascii=False), found(c.tries('search.content', rootPath=r, **q)))
        say('files', c.tries('search.files', rootPath=r, query='x'))
    say('with rg', sh('command -v rg')); ask(d.c)
    os.makedirs('/work/norg', exist_ok=True)
    for x in ('git', 'bash', 'sh', 'ps', 'sleep'): os.path.exists('/work/norg/' + x) or os.symlink('/usr/bin/' + x, '/work/norg/' + x)
    o = Daemon(B, W + '/data2', env={'PATH': '/work/norg'}); say('without rg', ''); ask(o.c); o.stop()

def twice():
    r = d.cli('daemon', '--port', '0'); say('a second daemon', [r.returncode, plain(r.stderr + r.stdout)])

def stopping():
    d.c.call('project.create', name='P', rootPath=W); d.c.call('issue.create', title='kept')
    i, type_ = shell(); type_('sleep 4444\n'); d.p.kill(); d.p.wait(); time.sleep(1)
    say('a shell after a crash', sh('ps -eo args | grep -c "^sleep 4444"')); say('files left', sorted(os.listdir(d.data)))
    d.start(); say('kept', [len(d.c.call('project.list')['projects']), len(d.c.call('issue.list')['issues'])])
    for s in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        try: say(s.name, d.stop(s)); d.start()
        except subprocess.TimeoutExpired: say(s.name, 'goes on')
    say('left after a stop', [x for x in ('daemon.json', 'nova.sqlite-wal') if d.stop() is None or os.path.exists(d.data + '/' + x)] if d.p.poll() is None else '')
    say('database', sh(f"python3 -c \"import sqlite3;print(sqlite3.connect('{d.data}/nova.sqlite').execute('pragma integrity_check').fetchone())\"")); d.start()
    # Reaps it, as whoever started it would.
    import threading; threading.Thread(target=d.p.wait, daemon=True).start()
    r = d.cli('stop'); say('novad stop', [r.returncode, plain(r.stdout + r.stderr)]); time.sleep(.3); say('its exit', d.p.poll())

def full_disk():
    s = '/small'; os.makedirs(s + '/w', exist_ok=True); o = Daemon(B, s + '/data'); c = o.c
    c.call('project.create', name='P', rootPath=s + '/w'); c.call('issue.create', title='before'); c.call('fs.write', rootPath=s + '/w', relPath='f.txt', content='whole\n')
    sh(f'dd if=/dev/zero of={s}/fill bs=64k 2>/dev/null; dd if=/dev/zero of={s}/fill2 bs=512 2>/dev/null')
    say('room', sh(f'df --output=avail {s} | tail -1'))
    say('a file saved', plain(str(c.tries('fs.write', rootPath=s + '/w', relPath='f.txt', content='x' * 20000)))[:300]); say('the old text stays', open(s + '/w/f.txt').read()[:20]); say('nothing beside it', sorted(os.listdir(s + '/w')))
    for k in range(3):
        r = c.tries('issue.create', title='full ' + 'y' * 30000); say('a row', plain(r)[:200] if isinstance(r, str) else 'went in')
    say('it reads', [len(c.call('project.list')['projects']), any(i['title'] == 'before' for i in c.call('issue.list')['issues'])]); say('it lives', o.p.poll() is None)
    os.remove(s + '/fill'); os.remove(s + '/fill2'); r = c.tries('issue.create', title='after'); say('with room again', r if isinstance(r, str) else 'went in')
    say('and saves', type(c.tries('fs.write', rootPath=s + '/w', relPath='f.txt', content='new\n')).__name__)
    o.stop(); o.start(); say('after a restart', any(i['title'] == 'after' for i in o.c.call('issue.list')['issues'])); o.stop()
    say('its database', sh(f"python3 -c \"import sqlite3;print(sqlite3.connect('{o.data}/nova.sqlite').execute('pragma integrity_check').fetchone())\""))
    # One that starts on a full disk.
    sh(f'dd if=/dev/zero of={s}/fill bs=64k 2>/dev/null; dd if=/dev/zero of={s}/fill2 bs=512 2>/dev/null')
    try: Daemon(B, s + '/fresh'); say('a new one', 'started')
    except Exception as e: say('a new one', plain(str(e))[:300])

def left_over():
    say('zombies', sh(f"ps -eo stat,ppid | awk '$1 ~ /Z/ && $2 == {d.p.pid}' | wc -l"))
    say('its files', sorted(sh(f"cd {d.data} && find . -maxdepth 1 -printf '%m %f\\n'").split('\n')))

chosen = sys.argv[2:]
for f in (open_files, shells, saving, searching, twice, left_over, stopping, full_disk):
    if not chosen or f.__name__ in chosen: part(f)
say('said', plain(re.sub(r'novad [^\n]* listening on [^\n]*\n', '', d.said()))[:900])
