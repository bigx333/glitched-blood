"""Two parts of check.py: Home stands still from its first frame on, and the Mac says rightly whether a window is seen."""
import json, os, statistics, subprocess, time
from vm import AREA, DIR, HERE, Missing, hand, run, vm

ENV = ("HOME=$PWD/home TMPDIR=$PWD/home PATH=$PWD/bin:/usr/bin:/bin:/usr/sbin:/sbin SHELL=/bin/sh NOVA_DISABLE_KEYCHAIN=1 NOVA_SKIP_SHELL_PATH=1 "
       "NOVA_DISABLE_TAILSCALE_LISTEN=1 GIT_CONFIG_NOSYSTEM=1")


def tool(name, *frameworks):
    """Builds one of our small programs for the VM's macOS and puts it there."""
    out = f"/tmp/nova-port/vm/{name}"
    subprocess.run(["/usr/bin/clang", "-fobjc-arc", "-mmacosx-version-min=13.0", *(x for f in ("AppKit", *frameworks) for x in ("-framework", f)), "-o", out, f"{HERE}/{name}.m"], check=True)
    vm("put", AREA, out)


def quit_app(a):
    was = a.pid
    a.key("Cmd+Q")
    a.until("the app quits", lambda: not a.alive(was))


def first_frames(a):
    """Every frame the display shows while the app opens: Home's title and composer are where they stay."""
    a.clear()
    tool("frames", "IOSurface")
    times = []

    def opening(what, look=True, secs=6):
        run("rm -rf frames.d; mkdir frames.d")
        o = json.loads(run(f'{ENV} ./frames take frames.d {secs} "$PWD/Glitched Nova Blood.app/Contents/MacOS/Glitched Nova Blood"') or "{}")
        if not o.get("pid"): raise Missing(f"the window didn't come: {o} " + run("tail -5 app.log"))
        a.pid = o["pid"]
        times.append(o["listed"])
        if not look: return
        for name, n in (("title", a.one("What should we build?", role="")), ("composer", a.composer())):
            seen = [(int(t), int(d), float(s)) for t, d, s in (l.split() for l in run(f"./frames find frames.d {n.x:.0f} {n.y:.0f} {n.w:.0f} {n.h:.0f}").splitlines())]
            # From the first frame in which it is there as a whole; before that the window still comes up.
            first = next((i for i, (_, _, s) in enumerate(seen) if s >= 0.8), None)
            if not a.check(f"{what}: the {name} is there", first is not None, seen[-3:]): continue
            moved = [(t, d, s) for t, d, s in seen[first:] if abs(d) > 1 or s < 0.8]
            if not a.check(f"{what}: the {name} stands still from its first frame at {seen[first][0]} ms on, in {len(seen) - first} frames", not moved, f"ms, points down, share: {moved[:6]}"):
                run(f"./frames png frames.d/{moved[0][0]:05d}.gray moved.png")
                vm("get", AREA, "moved.png", f"{a.pictures}/{a.name}-{what.replace(' ', '-').replace(',', '')}-{name}.png")

    opening("the first start of all")
    quit_app(a)
    opening("no project, as the last time")
    a.project()
    for t in ("Second talk", "Third talk"): a.thread(t)
    quit_app(a)
    opening("a project and threads, and none the last time")
    quit_app(a)
    opening("a project and threads, as the last time")
    quit_app(a)
    run("p=$(python3 -c \"import json; print(json.load(open('home/.nova-blood/daemon.json'))['pid'])\"); ps -p $p -o command= | grep -q t/control/ && kill $p; sleep 2")
    opening("without a daemon that runs")
    quit_app(a)
    run("""python3 -c "
import glob, json
for p in glob.glob('home/Library/Application Support/*/preferences.json'):
    v = json.load(open(p)); v.pop('nova.home.v1', None); json.dump(v, open(p, 'w'))" """)
    opening("a project and threads, and nothing known of the last time")
    del times[:]
    for _ in range(5):
        quit_app(a)
        time.sleep(1)
        opening("", look=False, secs=3)
    a.say(f"the window is there after {min(times):.0f}, {statistics.median(times):.0f}, {max(times):.0f} ms (least, middle, most of {len(times)})")


def seen(a):
    """Whether the user can see the window, which decides if "Turn completed" may stay away. A small window with the same code."""
    a.stop()
    tool("seen", "ApplicationServices", "UniformTypeIdentifiers", "UserNotifications", "AVFoundation")
    vm("app", AREA, "seen")
    time.sleep(3)
    pid = run("pgrep -x seen").strip()

    def says(what, wanted):
        a.until(f"{what}: {'seen' if wanted else 'not seen'}", lambda: run("cat /tmp/seen.now").startswith("1" if wanted else "0"), limit=8)
        a.say("   " + run("cat /tmp/seen.now").strip())

    try:
        says("in front", True)
        hand("window", pid, "minimise"); says("minimised", False)
        hand("window", pid, "restore"); hand("window", pid, "front"); says("back from the Dock", True)
        run("open -a TextEdit"); says("another app in front", False)
        hand("window", pid, "front"); says("in front again", True)
        hand("window", pid, "fullscreen"); time.sleep(3); says("in full screen", True)
        run("open -a TextEdit"); time.sleep(2); says("in full screen, with another Space in front", False)
        # A window can't bring its own Space to the front; the user does, with a click there.
        a.key("Ctrl+Right"); time.sleep(2); hand("click", 700, 500); says("in full screen again", True)
        hand("window", pid, "window"); time.sleep(3); says("a window again", True)
        run("open -a ScreenSaverEngine"); time.sleep(2); says("behind the screen saver", False)
        a.key("Escape"); time.sleep(2); says("after the screen saver", True)
    finally:
        # The desktop as it was, whatever went wrong: a window in full screen takes its Space along as it goes.
        run("pkill -x ScreenSaverEngine; pkill -x TextEdit; pkill -x seen; sleep 2; pkill -9 -x seen; rm -f /tmp/seen.now; true")
        a.key("Escape")
        a.until("the desktop is as it was", lambda: run("pgrep -x ScreenSaverEngine; pgrep -x TextEdit; pgrep -x seen").strip() == "")


PARTS = (first_frames, seen)  # The last of all: it changes Spaces and starts the screen saver.
