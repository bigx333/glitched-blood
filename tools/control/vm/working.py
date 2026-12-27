"""Parts of check.py about a chat whose agent works: a web page beside it, less motion, and hands on it while an answer
comes in; and a web address that WebKit refuses."""
import json, shlex, time
from vm import AREA, HERE, TALK, hand, run, vm
from still import CORNER, DOTS, EMPTY, HEAD, RIBBON, SIDE, SIDEBAR, TEXT, Eyes, home, less_motion, rate
from start import tool

# Counts up twice a second and changes its color with it, so that a page that stands still shows.
TICKS = """<title>Ticks</title><style>body{font:24px sans-serif}#s{height:120px}</style><div id=s></div><p id=n>count 0</p>
<input id=i aria-label="Page field"> <button onclick="c.textContent='clicks '+(++k)">Count clicks</button> <span id=c>clicks 0</span>
<script>k=0;j=0;setInterval(()=>{j++;n.textContent='count '+j;s.style.background=j%2?'#2050ff':'#ffd020'},500)</script>
"""


def fake(a, script):
    run("mkdir -p kept; ln -sf $PWD/fakes kept/claude; rm -f bin/claude; cat > bin/claude; chmod +x bin/claude", stdin=script)


def caller():
    vm("put", AREA, HERE + "/nvcall.py")
    return lambda method, **params: json.loads(run(f"python3 nvcall.py {method} " + shlex.quote(json.dumps(params))) or "null")


def composer(a):
    """The lowest one: a long answer is a text area too."""
    return max((n for n in a.tree() if n.role == "AXTextArea" and n.w > 150 and 220 < n.x < 800), key=lambda n: n.y)


def go_to(a, url):
    a.click(a.one("Address", role=""))
    a.key("Cmd+A")
    a.type(url)
    a.key("Return")


def pages(a):
    """A web page over the panes and docked beside a chat whose agent works, silent and then answering."""
    a.check("less motion is off in the VM", not less_motion(a))
    tool("pace", "IOSurface")
    call = caller()
    fake(a, TALK)
    a.project()
    time.sleep(6)  # The notification
    e = Eyes(a)
    run("echo nothing > talk; mkdir -p site; cat > site/index.html", stdin=TICKS)
    run("cd site; nohup python3 -m http.server 8123 --bind 127.0.0.1 > /dev/null 2>&1 & echo $! > site.pid")
    a.send("[hang] Say nothing")
    a.one("Stop", exact=True, limit=15)
    a.click("Open browser")
    time.sleep(1)
    go_to(a, "http://127.0.0.1:8123/")
    a.shows("Count clicks", limit=10)

    def count(): return next((int((n.name or n.value).split()[-1].strip("'")) for n in a.tree() if (n.name or n.value).startswith("count ")), -1)

    def together(name, clicks):
        """The page goes on, the chat's dots too, and each hears its clicks and keys."""
        time.sleep(1)
        button = a.one("Count clicks", role="")
        # What is colored ends just above the count; a floating page is drawn smaller.
        n = next(n for n in a.tree() if (n.name or n.value).startswith("count "))
        place = (n.x + 2, n.y - 1.6 * n.h, 60, n.h / 2)
        was, seen, dots = count(), [], []
        p = e.see(name)
        for wait in (0.1, 0.35, 0.3, 0.45):
            time.sleep(wait)
            q = e.see(name + "-later")
            seen.append(e.other(p, q, place)); dots.append(e.other(p, q, DOTS))
        a.check(f"{name}: the page goes on by itself", count() > was and max(seen) > 90, (was, count(), seen))
        a.check(f"{name}: and the chat's dots", max(dots) > 1, dots)
        a.click(button)
        a.shows(f"clicks {clicks}", called=f"{name}: the page hears a click")
        a.click(a.one("Page field", role=""))
        a.type("x")
        a.until(f"{name}: and a key", lambda: any(n.name == "Page field" and n.value.count("x") == clicks for n in a.tree()))
        c = composer(a)
        a.click(c)
        a.type("beside the page")
        time.sleep(0.6)
        a.check(f"{name}: the composer shows what is typed", e.other(q, e.see(name + "-typed"), (c.x, c.y, 200, 24)) > 2 and a.has("beside the page"))
        a.key("Cmd+A", "Backspace")
        p = e.see(name + "-before")
        call("thread.create", title=f"Came {name}", providerId="claude", modelId="sonnet")
        time.sleep(1.2)
        a.check(f"{name}: a thread that comes shows in the sidebar", e.other(p, e.see(name + "-came"), SIDE) > 0.3)

    together("floating", 1)
    rate(a, "a page that floats, a silent agent", 10, 62)
    a.click("Dock to pane")
    time.sleep(1)
    together("docked", 2)
    rate(a, "a docked page, a silent agent", 10, 62)
    a.click("Stop", exact=True)
    a.shows("Stopped")
    run("echo text > talk")
    a.click(composer(a))
    a.type("[hang] Say much")
    a.key("Return")
    a.one("The parser reads", role="", limit=15)
    time.sleep(3)
    together("answering", 3)
    p = e.see("text")
    time.sleep(1)
    a.check("the answer goes on beside the page", e.other(p, e.see("text-later"), (262, 170, 560, 400)) > 0.5)
    a.click("Stop", exact=True)
    time.sleep(2)
    p, was = e.see("stopped"), count()
    time.sleep(1.3)
    q = e.see("stopped-later")
    a.check("stopped: the chat stands still, the page doesn't", e.other(p, q, (262, 170, 560, 400)) < 0.05 and count() > was, (e.other(p, q, (262, 170, 560, 400)), was, count()))


# In the VM: browse.py THREAD TOOL JSON: calls a tool of `nova browser-mcp` as an agent does, and prints the answer.
BROWSE = """import json, os, subprocess, sys
here = os.getcwd()
env = {"HOME": here + "/home", "PATH": here + "/bin:/usr/bin:/bin", "NOVA_DISABLE_KEYCHAIN": "1", "TMPDIR": here + "/home"}
p = subprocess.Popen(["./Glitched Nova Blood.app/Contents/MacOS/nova", "browser-mcp", "-dir", here + "/home/.nova-blood", "-thread", sys.argv[1]], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env)
def ask(n, method, params):
    p.stdin.write(json.dumps({"jsonrpc": "2.0", "id": n, "method": method, "params": params}) + "\\n"); p.stdin.flush()
    for l in p.stdout:
        r = json.loads(l) if l.startswith("{") else {}
        if r.get("id") == n: return r
ask(1, "initialize", {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "check", "version": "1.0"}})
print(json.dumps(ask(2, "tools/call", {"name": sys.argv[2], "arguments": json.loads(sys.argv[3])})))
p.stdin.close(); p.wait(5)
"""


def refused_port(a):
    """An address that can't be loaded: an agent that opens it is told so, and the tab says why it stays empty. One port
    WebKit keeps for another service, and at the other nothing listens. Up to 304ce5a the tab says nothing."""
    run("cat > browse.py", stdin=BROWSE)
    a.project()
    run("mkdir -p site; cat > site/index.html", stdin=TICKS)
    run("cd site; nohup python3 -m http.server 8123 --bind 127.0.0.1 > /dev/null 2>&1 & echo $! > site.pid")
    thread = a.sql("SELECT id FROM threads LIMIT 1")

    def told(url):
        """What an agent hears that opens an address: whether it's an error, and the words."""
        r = json.loads(run("python3 browse.py " + " ".join(shlex.quote(x) for x in (thread, "browser_navigate", json.dumps({"url": url}))) + " 2> mcp.log") or "{}")
        got = r.get("result", {})
        words = " ".join(c.get("text", "") for c in got.get("content", [])) or json.dumps(r.get("error", r)) or run("tail -3 mcp.log")
        a.say(f"an agent at {url} hears{' an error' if got.get('isError') or 'error' in r else ''}: {words[:300]!r}")
        return bool(got.get("isError") or "error" in r), words

    a.check("an agent hears that a page has loaded", not told("http://127.0.0.1:8123/")[0])
    for url in ("http://localhost:6000", "http://127.0.0.1:1/"):
        a.check(f"an agent hears that {url} has failed", told(url)[0])
        a.shot("agent-" + url.rsplit(":", 1)[1].strip("/"))
    for url, why in (("http://localhost:6000", "does not open this address"), ("http://127.0.0.1:1/", "connect")):
        go_to(a, url)
        a.shows(why, limit=6, called=f"the tab at {url} says why it is empty")
        a.shot("tab-" + url.rsplit(":", 1)[1].strip("/"))
    go_to(a, "http://127.0.0.1:8123/")
    a.shows("Count clicks", limit=10, called="another address opens after it")


def less_moving(a):
    """With less motion a working chat, the Threads page and Home hold still, and show what is new all the same."""
    tool("pace", "IOSurface")
    call = caller()
    a.stop()
    run("defaults write com.apple.universalaccess reduceMotion -bool true")
    try:
        fake(a, TALK)
        run("echo nothing > talk")
        a.start()
        a.check("less motion is on in the VM", less_motion(a))
        a.project()
        time.sleep(6)
        e = Eyes(a)

        def still(name, *places):
            """Pictures at uneven times are alike."""
            p, seen = e.see(name), []
            for wait in (0.3, 0.7, 1.1):
                time.sleep(wait)
                seen.append(max(e.other(p, e.see(name + "-later"), *places, (0, 0, 1, 1), by=4)))
            a.check(f"{name}: holds still", max(seen) < 0.03, seen)
            rate(a, name, 0, 4)
            return p

        a.send("[hang] Say nothing")
        a.one("Stop", exact=True, limit=15)
        hand("scroll", *CORNER, 0)
        time.sleep(2)
        p = still("a silent agent", DOTS, HEAD, SIDE, (262, 158, 560, 440))
        call("thread.create", title="Came by itself", providerId="claude", modelId="sonnet")
        time.sleep(1)
        a.check("a thread that comes shows in the sidebar", e.other(p, e.see("thread-came"), SIDE) > 0.3)
        c = composer(a)
        a.click(c)
        p = e.see("before-typing")
        a.type("Words that have to show")
        time.sleep(0.5)
        a.check("what is typed shows", e.other(p, e.see("typed"), (c.x, c.y, 300, 24)) > 2)
        a.key("Cmd+A", "Backspace")

        a.click("Threads", exact=True, where=lambda n: n.x < 220)
        a.one("Search threads by title", role="")
        hand("scroll", 1300, 780, 0)
        time.sleep(1.5)
        p = still("Threads", (240, 62, 1190, 740), SIDE)
        call("thread.create", title="Came to the page", providerId="claude", modelId="sonnet")
        time.sleep(1)
        a.check("Threads: one that comes shows on the page", e.other(p, e.see("threads-came"), (240, 62, 1190, 740)) > 0.05 and a.has("Came to the page"))

        home(a)
        time.sleep(2)
        p = still("Home", RIBBON, SIDEBAR, TEXT)
        a.click(a.composer())
        a.type("Words on Home")
        time.sleep(0.5)
        c = a.composer()
        a.check("Home: what is typed shows", e.other(p, e.see("home-typed"), (c.x, c.y, 300, 24)) > 2)
        a.key("Cmd+A", "Backspace")
        hand("scroll", *EMPTY, 0)
        time.sleep(1)

        p = e.see("home-one-works")
        run("echo text > talk")
        t = call("thread.create", title="Answers", providerId="claude", modelId="sonnet")["id"]
        call("message.send", threadId=t, text="[hang] Say much")
        time.sleep(2.5)
        a.check("Home: one more that works shows", e.other(p, e.see("home-two-work"), SIDEBAR) > 0.3)
        a.click("Answers", where=lambda n: n.x < 220)
        a.one("The parser reads", role="", limit=15)
        hand("scroll", *CORNER, 0)
        time.sleep(2)
        p = e.see("answering")
        time.sleep(1)
        q = e.see("answering-later")
        a.check("an answer that comes in shows", e.other(p, q, (262, 170, 560, 400)) > 0.5, e.other(p, q, (262, 170, 560, 400)))
        a.check("beside dots that hold still", e.other(p, q, DOTS, by=4) < 0.1, e.other(p, q, DOTS, by=4))
        a.click("Stop", exact=True)
        a.shows("Stopped")
        time.sleep(1)
        a.check("stopped: its dots go", e.other(q, e.see("stopped"), DOTS) > 1)
    finally:
        run("defaults delete com.apple.universalaccess reduceMotion")
    a.check("less motion is off again", not less_motion(a))


def hands_on(a):
    """While an answer comes in: scrolling up, selecting and copying, and Stop."""
    a.check("less motion is off in the VM", not less_motion(a))
    fake(a, TALK)
    run("echo text > talk")
    a.project()
    time.sleep(6)
    e = Eyes(a)
    a.send("[hang] Say much")
    a.one("The parser reads", role="", limit=15)
    time.sleep(7)
    for _ in range(4):
        hand("scroll", 560, 400, -200)
        time.sleep(0.15)
    a.shows("Scroll to latest", called="scrolled up while it comes")
    view = (262, 170, 560, 330)
    length = lambda: int(a.sql("SELECT coalesce(max(length(text)), 0) FROM messages WHERE role = 'assistant'") or 0)
    p = e.see("scrolled-up")
    time.sleep(1.5)
    a.check("the text stays where it is", e.other(p, e.see("scrolled-up-later"), view) < 0.2)
    run("printf nothing | pbcopy")
    hand("drag", 300, 330, 620, 400, 0.5)
    time.sleep(0.4)
    q = e.see("selected")
    a.check("a selection shows", e.other(p, q, view, by=8) > 2, e.other(p, q, view, by=8))
    a.key("Cmd+C")
    time.sleep(0.3)
    first = a.copied()
    a.check("and is copied", len(first) > 20 and first != "nothing", first)
    time.sleep(2)
    r = e.see("selected-later")
    a.check("it stays while more comes", e.other(q, r, view, by=8) < 0.2, e.other(q, r, view, by=8))
    a.key("Cmd+C")
    time.sleep(0.3)
    a.equal("and is the same text", a.copied(), first)
    a.say(f"selected: {first[:70]!r}")
    began = time.time()
    a.click("Stop", exact=True)
    a.until("Stop ends it", lambda: not a.tree() or not a.find("Stop", "Button", exact=True), limit=4)
    a.say(f"Stop took {time.time() - began:.1f} s with the click")
    time.sleep(1.5)
    p, n = e.see("stopped"), length()
    a.check("Stop leaves the view and the selection where they were", e.other(r, p, view, by=8) < 1, e.other(r, p, view, by=8))
    time.sleep(1.5)
    a.check("nothing comes any more, and nothing moves", length() == n and max(e.other(p, e.see("stopped-later"), view, HEAD, DOTS)) < 0.05, (n, length()))
    a.click("Scroll to latest", role="")
    time.sleep(1)
    a.shows("Stopped", called="at the end it says that it was stopped")
    a.shot("end")
    a.click(composer(a))
    a.type("And now?")
    a.key("Return")
    a.shows("Echo: And now?", limit=12, called="the next message is answered")


PARTS = (pages, refused_port, less_moving, hands_on)
