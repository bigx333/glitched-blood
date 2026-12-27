"""The user's bundle in the VM: starts it with a home of its own and the fake CLIs, and uses it with real clicks and keys."""
import json, os, re, shlex, subprocess, sys, time

HERE = os.path.dirname(os.path.realpath(__file__))
ROOT = os.path.realpath(HERE + "/../../..")
AREA, DIR = "control", "/Users/admin/t/control"
LOCK = "/tmp/nova-port/vm/lock/area"
NODE = re.compile(r'^ *(AX\w+|\?) "', re.M)
BOX = re.compile(r"((?: focused| disabled)*) \[([-\d.e+]+),([-\d.e+]+) ([-\d.e+]+)x([-\d.e+]+)\]\s*$")


class Node:
    def __init__(self, text):
        m = BOX.search(text)
        self.flags = m[1].split() if m else []
        self.x, self.y, self.w, self.h = (float(v) for v in m.groups()[1:]) if m else (0, 0, 0, 0)
        role, rest = text.strip().split(' "', 1)
        rest = rest[:rest.rfind(m[0].rstrip())] if m else rest
        self.role = role
        self.name, eq, self.value = rest.partition('" = ')
        if not eq: self.name = rest.rstrip()[:-1]

    @property
    def mid(self): return self.x + self.w / 2, self.y + self.h / 2

    def __repr__(self): return f'{self.role} "{self.name}"' + (f" = {self.value[:60]!r}" if self.value else "") + f" [{self.x:g},{self.y:g} {self.w:g}x{self.h:g}]"


class Missing(Exception): pass


def vm(*args, stdin=None):
    r = subprocess.run([ROOT + "/tools/vm.sh", *args], input=stdin, capture_output=True, text=True)
    if r.returncode and args[0] != "run": raise Missing(f"vm.sh {args[0]}: {r.stderr.strip()}")
    return r.stdout


def run(command, stdin=None):
    """A shell command in the VM, in our folder there."""
    if os.path.exists(LOCK): os.utime(LOCK)  # Whoever does nothing for ten minutes loses the desktop.
    return vm("run", AREA, command, stdin=stdin)


def hand(*args): return run("~/hand " + " ".join(shlex.quote(str(a)) for a in args) + " 2>&1")


class App:
    """One start of the bundle, and what is in its window."""
    def __init__(self, pictures):
        self.pictures, self.pid, self.name, self.bad, self.good = pictures, 0, "", [], 0

    # What came out

    def say(self, text): print("  " + text, flush=True)

    def check(self, what, ok, seen=""):
        if ok: self.good += 1; self.say("ok: " + what)
        else:
            self.bad.append(what)
            self.say(f"WRONG: {what}" + (f": {str(seen)[:300]}" if seen != "" else ""))
            self.shot("wrong-" + re.sub(r"\W+", "-", what)[:40])
        return bool(ok)

    def equal(self, what, seen, wanted): return self.check(what, seen == wanted, f"{seen!r} instead of {wanted!r}")

    def until(self, what, ask, limit=6.0):
        end = time.time() + limit
        while True:
            a = ask()
            if a or time.time() > end: return self.check(what, a, f"still {a!r} after {limit:g} s") and a
            time.sleep(0.25)

    def shot(self, name): vm("shot", AREA, f"{self.pictures}/{self.name}-{name}.png")

    # Start and end

    def clear(self):
        self.stop()
        run("find . -mindepth 1 -maxdepth 1 ! -name '*.app' ! -name fakes ! -name vmsetup.sh ! -name bundle.of -exec rm -rf {} +; sh vmsetup.sh")

    def start(self, env=""):
        run(env + ' HOME=$PWD/home TMPDIR=$PWD/home PATH=$PWD/bin:/usr/bin:/bin:/usr/sbin:/sbin SHELL=/bin/sh NOVA_DISABLE_KEYCHAIN=1 NOVA_SKIP_SHELL_PATH=1 NOVA_DISABLE_TAILSCALE_LISTEN=1 '
            'GIT_CONFIG_NOSYSTEM=1 nohup "./Glitched Nova Blood.app/Contents/MacOS/Glitched Nova Blood" >> app.log 2>&1 < /dev/null &')
        for _ in range(40):
            p = run("ps -axo pid=,command= | awk '/t\\/control\\/.*MacOS\\/nova$/ { print $1; exit }'").strip()
            if p and '"title":"Glitched' in hand("windows", p): self.pid = p; return
            time.sleep(0.4)
        raise Missing("the window didn't come: " + run("tail -5 app.log"))

    def stop(self): run("for s in TERM KILL; do for p in $(pgrep -f 't/control/Glitched'); do kill -$s $p; done; sleep 1; done; [ -f site.pid ] && kill $(cat site.pid); true")

    def restless(self):
        """What the app said of a loop that turns for nothing (app/ui/window/restless.blood), which takes a whole core."""
        return run("grep \"the window's loop doesn't rest\" app.log").strip()

    def alive(self, pid=None): return run(f"kill -0 {pid or self.pid} 2>/dev/null && echo yes").strip() == "yes"

    # The window

    def tree(self):
        text = hand("tree", self.pid)
        at = [m.start() for m in NODE.finditer(text)] + [len(text)]
        self.nodes = [Node(text[a:b]) for a, b in zip(at, at[1:])]
        return self.nodes

    def find(self, name, role="", where=None, exact=False):
        """Nodes that are called so, or start so; text counts by what it says."""
        fits = lambda s: s == name if exact else s.startswith(name)
        return [n for n in self.nodes if (not role or n.role == "AX" + role) and (fits(n.name) or not n.name and fits(n.value)) and (not where or where(n))]

    def has(self, text):
        """Whether the text is anywhere in the window now."""
        return any(text in n.name or text in n.value for n in self.tree())

    def one(self, name, role="", where=None, exact=False, limit=6.0, last=False):
        end = time.time() + limit
        while True:
            self.tree()
            found = self.find(name, role, where, exact)
            if found: return found[-1 if last else 0]
            if time.time() > end: raise Missing(f"no {role or 'node'} {name!r}")
            time.sleep(0.3)

    def shows(self, text, limit=6.0, gone=False, called=None):
        return self.until(called or f"{'no longer shows' if gone else 'shows'} {text!r}", lambda: self.has(text) != gone, limit)

    def click(self, name, *how, role="Button", **which):
        """Clicks a node or a place. Buttons unless told otherwise."""
        if isinstance(name, str): name = self.one(name, role, **which)
        at = name.mid if isinstance(name, Node) else name
        out = hand("click", *at, *how)
        if "Notification Center" in out:  # It lies over the window's upper right corner for five seconds.
            time.sleep(6)
            out = hand("click", *at, *how)
        if out.strip(): self.say(out.strip())
        time.sleep(0.25)

    def hover(self, x, y): hand("scroll", x, y, 0); time.sleep(0.35)

    def key(self, *chords):
        for c in chords: hand("key", c)

    def type(self, text, fast=True): hand("type", text, *(["fast"] if fast else [])); time.sleep(0.2)

    def paste(self, text):
        run("LC_ALL=en_US.UTF-8 pbcopy", stdin=text)
        self.key("Cmd+V")
        time.sleep(0.4)

    def copied(self): return run("LC_ALL=en_US.UTF-8 pbpaste")

    def focused(self): return next((n for n in reversed(self.tree()) if "focused" in n.flags and n.role != "AXWindow"), None)

    def window(self): return json.loads(hand("windows", self.pid))

    def box(self): return [round(v) for v in self.window()["ax"][0]["at"]]

    # Nova

    def sql(self, query): return run(f"sqlite3 -readonly home/.nova-blood/nova.sqlite {shlex.quote(query)}").strip()

    def model(self, provider, name):
        """Home starts from the preferences' model on each visit."""
        self.one("Model: ", "Button")
        if self.find("Model: " + name): return
        self.click("Model: ")
        self.click(provider)
        self.click(name)
        self.key("Escape")
        time.sleep(0.3)

    def composer(self): return self.one("", "TextArea", lambda n: n.w > 150 and 220 < n.x < 800 and n.name not in ("Old text", "New text", "Code editor"))

    def write(self, text):
        self.click(self.composer())
        self.type(text)

    def send(self, text):
        self.write(text)
        self.key("Return")

    def thread(self, text, provider="Anthropic", model="Sonnet 5.6", answer=True):
        """A new thread from Home, and its answer."""
        self.key("Cmd+N")
        self.one("What should we build?", role="")
        self.model(provider, model)
        self.send(text)
        if answer: return self.shows("Echo: " + text, limit=10)

    def theme(self, name):
        """Chooses a theme in Settings > Appearance."""
        self.themes()
        n = self.one(name, "Button", exact=True)
        self.click((n.x + 30, n.y + 60))

    def themes(self):
        if any(n.name == "Glitched Dark" and n.role == "AXButton" for n in self.tree()): return
        if not self.find("Back to Workspace"): self.click("Settings (")
        self.click("Appearance", exact=True)
        time.sleep(0.8)

    def project(self):
        """The sample project, and a thread in it."""
        self.click("Add a project")
        self.click("Folder path", role="")
        self.type(DIR + "/work/alpha")
        self.one("Git repository", role="", limit=15)  # The dialog has looked at the folder; before, its button does nothing.
        time.sleep(0.3)
        self.click("Add Project", last=True, exact=True)
        self.shows("Runs in alpha")
        self.thread("Hello project")
        self.work = run('dirname "$(find $PWD/home/.nova-blood -path "*Hello-project/long.txt" | head -1)"').strip()

    def file(self, name): return run(f"cat {shlex.quote(self.work + '/' + name)} 2>/dev/null")

    def put(self, name, text): run(f"cat > {shlex.quote(self.work + '/' + name)}", stdin=text)

    def tab(self, name): self.click(name, exact=True, where=lambda n: n.x > 800 and n.y < 110); time.sleep(0.6)

    def close(self, name): self.click("Close " + name, exact=True, where=lambda n: n.x > 800)

    def new_text(self): return self.one("New text", role="")


# The fake Claude. While there is a file `busy`, a turn that hangs runs a command and a subagent that don't end, in place
# of saying something.
BUSY = """#!/bin/sh
R=$(cd "$(dirname "$0")/.." && pwd -P)
"$R/kept/claude" "$@" | awk -v f="$R/busy" '
function tool(id, name, input) { printf "{\\"type\\":\\"assistant\\",%s,\\"message\\":{\\"id\\":\\"msg_busy\\",\\"role\\":\\"assistant\\",\\"content\\":[{\\"type\\":\\"tool_use\\",\\"id\\":\\"%s\\",\\"name\\":\\"%s\\",\\"input\\":{%s}}]}}\\n", s, id, name, input }
/Working on it/ { if ((getline x < f) >= 0) { close(f); match($0, /"session_id":"[^"]*"/); s = substr($0, RSTART, RLENGTH)
  tool("toolu_busy_1", "Bash", "\\"command\\":\\"npm test\\",\\"description\\":\\"Run the tests\\"")
  tool("toolu_busy_2", "Task", "\\"description\\":\\"Look around\\",\\"prompt\\":\\"Look\\",\\"subagent_type\\":\\"general-purpose\\""); fflush(); next } }
{ print; fflush() }'
"""

# The fake Claude, whose turns that hang do what the file `talk` says when they begin: "nothing" and they say nothing, as
# one that thinks; "text" and they answer without end, 20 pieces of text a second, 400 characters.
TALK = r"""#!/usr/bin/python3 -I
import json, os, queue, subprocess, sys, threading
R = os.path.dirname(os.path.dirname(os.path.abspath(sys.argv[0])))
PART = ("The parser reads **one line at a time** and keeps what it knows of the block it is in, so that `next_line` never has to look back further than the start of a paragraph.\n\n"
        "- It takes the *first* mark that fits, as the others can't begin inside it\n- A `list` ends with the first line that isn't indented\n- Blank lines count for the item before\n\n"
        "```go\nfunc next(line string) (Block, bool) {\n\tif strings.TrimSpace(line) == \"\" {\n\t\treturn Block{}, false\n\t}\n\treturn read(line), true\n}\n```\n\n"
        "What is left over goes to the paragraph that is open, and is measured once it is complete; see [the notes](https://example.com/notes) for why.\n\n")
child = subprocess.Popen([R + "/kept/claude", *sys.argv[1:]], stdout=subprocess.PIPE)
lines = queue.Queue()
def read():
    for l in child.stdout: lines.put(l)
    lines.put(None)
threading.Thread(target=read, daemon=True).start()
def out(l): sys.stdout.buffer.write(l); sys.stdout.buffer.flush()
while (l := lines.get()) is not None:
    try: talk = open(R + "/talk").read().strip() if b"Working on it" in l else ""
    except OSError: talk = ""
    if not talk: out(l); continue
    if talk == "nothing": continue
    e, at = json.loads(l), 0
    while True:
        e["event"]["delta"]["text"] = "".join(PART[(at + i) % len(PART)] for i in range(20)); at += 20
        out(json.dumps(e).encode() + b"\n")
        try: l = lines.get(timeout=0.05); break
        except queue.Empty: pass
    if l is None: break
    out(l)
sys.exit(child.wait())
"""


def ready(bundle):
    """Puts the bundle into the VM, unless it is there already."""
    me = subprocess.run(["/usr/bin/shasum", bundle + "/Contents/MacOS/nova"], capture_output=True, text=True, check=True).stdout[:40]
    subprocess.run(["/usr/bin/codesign", "--verify", "--deep", "--strict", bundle], check=True)
    if run("cat bundle.of").strip() != me:
        run("rm -rf ./*.app")
        vm("put", AREA, bundle)
        run(f"echo {me} > bundle.of")
    vm("put", AREA, HERE + "/vmsetup.sh")
    hand_is_new()


def hand_is_new(): vm("hand", AREA, "windows")  # vm.sh builds and copies it when its source has changed.


def fakes(path):
    if run("shasum < fakes | cut -c1-40").strip() != subprocess.run(f"/usr/bin/shasum < {shlex.quote(path)} | cut -c1-40", shell=True, capture_output=True, text=True).stdout.strip(): vm("put", AREA, path)
