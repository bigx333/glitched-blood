"""Parts of check.py: Home moves by itself, as the renderer shows the last frame again (pkg/ui/mac/again_mac.inc). So what
changes has to be in the picture at once, nothing old may stay, and the ribbon has to go on."""
import json, os, shlex, subprocess, time
from vm import AREA, HERE, Missing, hand, run, vm
from start import tool

# In points of the screen, with the window as it opens: 1440 x 797 at (0, 25)
SIDEBAR, TOP, TEXT, BELOW, RIBBON = (0, 60, 236, 750), (240, 62, 1190, 40), (462, 420, 740, 70), (456, 590, 760, 140), (300, 170, 1080, 130)
WINDOW = (0, 30, 1440, 780)
EMPTY = (1390, 640)  # A place on Home where nothing is


class Eyes:
    """Compares pictures of the VM's screen, here."""
    def __init__(self, a):
        self.a, self.n = a, 0
        self.tool = "/tmp/nova-port/vm/differ"
        subprocess.run(["/usr/bin/clang", "-fobjc-arc", "-framework", "AppKit", "-o", self.tool, HERE + "/differ.m"], check=True)

    def see(self, name):
        self.n += 1
        name = f"{self.n:02}-{name}"
        self.a.shot(name)
        return f"{self.a.pictures}/{self.a.name}-{name}.png"

    def other(self, p, q, *places, by=16):
        """How much of each place looks different, in per cent: by more than `by` of 255."""
        r = subprocess.run([self.tool, p, q, *(str(round(v)) for at in places for v in at)], capture_output=True, text=True, env={**os.environ, "BY": str(by)})
        if r.returncode: raise Missing(r.stderr.strip())
        out = [float(l) for l in r.stdout.split()]
        return out[0] if len(out) == 1 else out

    def settled(self, what, places=(SIDEBAR, TOP, TEXT), wait=1.2, moves=True):
        """After a change: what shows by itself is what a frame shows that the app draws anew, and the ribbon goes on."""
        time.sleep(wait)
        p = self.see(what)
        if moves:
            q = self.see(what + "-later")
            self.a.check(f"{what}: the ribbon goes on", self.other(p, q, RIBBON) > 1, self.other(p, q, RIBBON))
        for dx in (0, 6, 0): hand("scroll", EMPTY[0] + dx, EMPTY[1], 0)  # The pointer moves, and the app draws
        time.sleep(0.3)
        q = self.see(what + "-drawn")
        d = self.other(p, q, *places, (0, 0, 1, 1))[:-1]
        self.a.check(f"{what}: nothing old is left in the picture", max(d) < 0.4, f"{d} % differ from a new drawing")
        return p


def less_motion(a):
    """Whether the VM's macOS asks for less motion, which stops all this."""
    return run("defaults read com.apple.universalaccess reduceMotion 2>/dev/null").strip() not in ("", "0")


def home(a):
    a.key("Cmd+N")
    a.one("What should we build?", role="")
    hand("scroll", *EMPTY, 0)
    time.sleep(1)


def rate(a, name, least, most):
    out = json.loads(run("./pace 3"))
    n = out["pictures"] / out["seconds"]
    a.check(f"{name}: {least} to {most} pictures a second", least <= n <= most, f"{n:.1f}")
    a.say(f"{name}: {n:.1f} pictures a second")


def home_alone(a):
    """Home while nobody draws it: typing, menus, tips, hovering, a notice, the sidebar, agents, and another theme."""
    a.check("less motion is off in the VM", not less_motion(a))
    tool("pace", "IOSurface")
    vm("put", AREA, HERE + "/nvcall.py")
    call = lambda method, **params: json.loads(run(f"python3 nvcall.py {method} " + shlex.quote(json.dumps(params))) or "null")
    a.project()
    time.sleep(6)  # The notification
    e = Eyes(a)
    home(a)
    time.sleep(4)  # The wind comes in.
    rate(a, "Home left alone", 24, 36)
    was = e.settled("home")

    a.click(a.composer())
    a.type("Words that have to show")
    hand("scroll", *EMPTY, 0)
    p = e.settled("typed")
    a.check("typed: the words show", e.other(was, p, TEXT) > 0.5, e.other(was, p, TEXT))
    a.type(" and more", fast=False)
    q = e.see("typed-slowly")
    a.check("typed letter by letter: they show too", e.other(p, q, TEXT) > 0.1, e.other(p, q, TEXT))
    a.key("Cmd+A", "Backspace")
    p = e.settled("emptied")
    a.check("emptied: nothing of them is left", e.other(was, p, TEXT) < 0.4, e.other(was, p, TEXT))

    a.click("Model: ")
    time.sleep(0.8)
    p = e.see("menu")
    a.check("a menu shows", e.other(was, p, (460, 390, 360, 160)) > 5, "")
    a.key("Escape")
    p = e.settled("menu-closed")
    a.check("closed: nothing of it is left", e.other(was, p, TEXT) < 0.4, e.other(was, p, TEXT))

    search = a.one("Search (", "Button")
    above = (search.x - 40, search.y - 26, 90, 20)
    before = e.see("before-the-tip")
    hand("scroll", *search.mid, 0)
    time.sleep(1.8)
    p = e.see("tip")
    a.check("a tip shows over what lies still", e.other(before, p, above) > 3, e.other(before, p, above))
    hand("scroll", *EMPTY, 0)
    p = e.settled("tip-gone")
    a.check("the tip goes", e.other(before, p, above) < 0.4, e.other(before, p, above))

    row = a.one("Threads", "Button", where=lambda n: n.x < 220, exact=True)
    at = (row.x + 60, row.y + 2, 100, row.h - 4)
    hand("scroll", *row.mid, 0)
    time.sleep(0.8)
    p = e.see("hover")
    hand("scroll", *EMPTY, 0)
    q = e.settled("hover-gone")
    a.check("a row under the pointer is lit, if faintly", e.other(before, p, at, by=0) > 50, e.other(before, p, at, by=0))
    a.check("and not any more after", e.other(before, q, at, by=0) < 0.4, e.other(before, q, at, by=0))

    # What comes from the daemon, without a hand on the window
    t = call("thread.create", title="Came by itself", providerId="claude", modelId="sonnet")["id"]
    p = e.settled("thread-came")
    a.check("a thread that comes by itself shows in the sidebar", e.other(q, p, SIDEBAR) > 0.3, e.other(q, p, SIDEBAR))
    call("message.send", threadId=t, text="[hang] Work on")
    q = e.settled("agent-works", places=(TEXT,), wait=2.5)
    a.check("an agent that starts shows in the sidebar and above", min(e.other(p, q, SIDEBAR, TOP)) > 0.05, e.other(p, q, SIDEBAR, TOP))
    rate(a, "Home while an agent works", 24, 62)
    r, s = e.see("dots"), None
    time.sleep(0.4)
    s = e.see("dots-later")
    a.check("its dots move", e.other(r, s, SIDEBAR) > 0.005, e.other(r, s, SIDEBAR))
    a.click("Came by itself", where=lambda n: n.x < 220)
    a.click("Stop", exact=True)
    home(a)
    r = e.settled("agent-ended", wait=7)
    a.check("one that ended doesn't show as working", not a.find("Working", role="") if a.tree() else False)
    s = e.see("ended-later")
    a.check("and nothing moves in the sidebar any more", e.other(r, s, SIDEBAR) < 0.05, e.other(r, s, SIDEBAR))

    # A notice, brought along from Settings
    a.theme("Glitched Light")
    a.key("Cmd+N")
    time.sleep(0.8)
    corner = (1080, 730, 340, 80)
    p = e.see("notice")
    hand("scroll", *EMPTY, 0)
    time.sleep(8)
    q = e.settled("notice-gone")
    a.check("a notice shows on Home and goes by itself", e.other(p, q, corner) > 2, e.other(p, q, corner))

    # Another theme, from Home itself
    for name in ("dark", "light"):
        was = e.see("before-" + name)
        a.key("Cmd+K")
        a.one("Search threads, issues", role="")
        a.type("> toggle light")
        time.sleep(0.5)
        a.click("Toggle Light / Dark Mode", role="")
        p = e.settled("theme-" + name, places=(SIDEBAR, TOP, TEXT, BELOW))
        a.check(f"to {name} from Home: all of the window changes", min(e.other(was, p, SIDEBAR, TOP, TEXT)) > 90, e.other(was, p, SIDEBAR, TOP, TEXT))

    a.key("Cmd+B")
    p = e.settled("sidebar-away", places=(TOP, TEXT))
    a.check("the sidebar goes", e.other(q, p, SIDEBAR) > 5, e.other(q, p, SIDEBAR))
    a.key("Cmd+B")
    p = e.settled("sidebar-back")
    a.check("and comes back as it was", e.other(q, p, SIDEBAR) < 0.6, e.other(q, p, SIDEBAR))


def home_window(a):
    """Home when its window changes: its size, in the Dock, covered, another page and back; and Aurora and Stars."""
    a.check("less motion is off in the VM", not less_motion(a))
    tool("pace", "IOSurface")
    vm("put", AREA, HERE + "/nvcall.py")
    call = lambda method, **params: json.loads(run(f"python3 nvcall.py {method} " + shlex.quote(json.dumps(params))) or "null")
    a.project()
    time.sleep(6)
    e = Eyes(a)
    home(a)
    time.sleep(4)
    was = e.settled("home")

    x, y, w, h = a.box()
    hand("drag", x + w - 1, y + h // 2, x + w - 241, y + h // 2, 0.4)
    time.sleep(1)
    n = a.one("What should we build?", role="")
    a.check("smaller: Home is in the middle of what's left", a.box()[2] == w - 240 and abs(n.mid[0] - (236 + (w - 240 - 236) / 2)) < 12, (a.box(), n))
    p = e.see("smaller")
    q = e.see("smaller-later")
    a.check("smaller: the ribbon goes on", e.other(p, q, (300, 170, 800, 130)) > 1, e.other(p, q, (300, 170, 800, 130)))
    hand("scroll", 1150, 640, 0); hand("scroll", 1156, 640, 0)
    time.sleep(0.3)
    q = e.see("smaller-drawn")
    d = e.other(p, q, SIDEBAR, (240, 62, 950, 40), (360, 425, 700, 60))
    a.check("smaller: nothing old is left in the picture", max(d) < 0.4, d)
    hand("drag", x + w - 241, y + h // 2, x + w - 1, y + h // 2, 0.4)
    p = e.settled("as-before")
    a.check("as large as before: the same picture", a.box()[2] == w and max(e.other(was, p, SIDEBAR, TOP, TEXT)) < 0.6, (a.box(), e.other(was, p, SIDEBAR, TOP, TEXT)))

    hand("window", a.pid, "minimise")
    time.sleep(2)
    call("thread.create", title="While away", providerId="claude", modelId="sonnet")
    time.sleep(1)
    hand("window", a.pid, "restore")
    hand("window", a.pid, "front")
    q = e.settled("restored", wait=2.5)
    a.check("out of the Dock: what came meanwhile shows", e.other(p, q, SIDEBAR) > 0.3 and a.has("While away"), e.other(p, q, SIDEBAR))
    rate(a, "out of the Dock", 24, 36)

    # Calculator is too small to cover it; a window of ours in full size is quick to have.
    subprocess.run(["/usr/bin/clang", "-fobjc-arc", "-mmacosx-version-min=13.0", "-framework", "AppKit", "-x", "objective-c", "-", "-o", "/tmp/nova-port/vm/cover"], input=COVER, text=True, check=True)
    vm("put", AREA, "/tmp/nova-port/vm/cover")
    run("nohup ./cover 6 > /dev/null 2>&1 &")
    time.sleep(2)
    p = e.see("covered")
    a.check("another window covers it", e.other(q, p, WINDOW) > 80, e.other(q, p, WINDOW))
    call("thread.create", title="While covered", providerId="claude", modelId="sonnet")
    time.sleep(6)
    p = e.settled("uncovered")
    a.check("uncovered: what came meanwhile shows", e.other(q, p, SIDEBAR) > 0.3 and a.has("While covered"), e.other(q, p, SIDEBAR))
    rate(a, "uncovered", 24, 36)

    # Home finds its place by what it lists when it opens, and stands still while threads come. So once more, as it is now
    for page in ("thread", "home"):
        if page == "thread": a.click("Hello project", where=lambda n: n.x < 220); a.one("Echo: Hello project", role="")
        else: home(a); p = e.see("home-with-all")
    a.click("Hello project", where=lambda n: n.x < 220)
    a.one("Echo: Hello project", role="")
    hand("scroll", *EMPTY, 0)
    time.sleep(1.2)
    q = e.see("thread")
    time.sleep(1)
    r = e.see("thread-later")
    a.check("a thread at rest: nothing of the ribbon is left, and nothing moves", e.other(q, r, (240, 62, 1190, 740)) < 0.05, e.other(q, r, (240, 62, 1190, 740)))
    home(a)
    q = e.settled("home-again")
    a.check("Home again as it was", max(e.other(p, q, SIDEBAR, TOP, TEXT)) < 0.6, e.other(p, q, SIDEBAR, TOP, TEXT))

    for name in ("Aurora", "Starfield"):
        a.themes()
        choice = lambda: a.one(name, "RadioButton", exact=True)
        for _ in range(12):
            if choice().y < 760: break
            hand("scroll", 830, 500, 120)
            time.sleep(0.3)
        a.click(choice())
        time.sleep(0.6)
        a.check(f"{name} is chosen", choice().value.strip("'") == "1", choice())
        home(a)
        time.sleep(3)
        c = a.composer()
        words = (c.x + 2, c.y, 300, 36)
        p = e.settled(name.lower())
        a.click(a.composer())
        a.type("Words over " + name)
        hand("scroll", *EMPTY, 0)
        q = e.settled(name.lower() + "-typed")
        a.check(f"{name}: words show in the composer", e.other(p, q, words) > 2, e.other(p, q, words))
        a.key("Cmd+A", "Backspace")
        rate(a, name, 24, 62)


COVER = """#import <AppKit/AppKit.h>
int main(int c, char **v) { @autoreleasepool {
    [NSApplication sharedApplication]; [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    NSWindow *w = [[NSWindow alloc] initWithContentRect:NSScreen.mainScreen.frame styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
    w.backgroundColor = NSColor.systemGreenColor; w.level = NSFloatingWindowLevel; [w orderFrontRegardless];
    [NSTimer scheduledTimerWithTimeInterval:c > 1 ? atof(v[1]) : 5 repeats:NO block:^(NSTimer *t) { (void)t; exit(0); }];
    [NSApp run]; } }
"""

PARTS = (home_alone, home_window)
