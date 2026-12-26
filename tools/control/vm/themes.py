"""A part of check.py: the theme Vampire with its logo, its icon in the Dock and the change into it and back, as the
display shows them."""
import os, time
from vm import AREA, Missing, run, vm
from start import ENV, quit_app, tool

PLACES = ("dock", "sidebar", "corner")


def places(a):
    """The icon in the Dock, an empty place in the sidebar, one in the window's lower right corner, and the logo, which
    Settings don't show."""
    dock = run("pgrep -x Dock").split()[0]
    was, a.pid = a.pid, dock
    icon = a.one("Glitched Nova Blood", "DockItem")
    a.pid = was
    x, y, w, h = a.box()
    cx, cy = icon.x + icon.w / 2, icon.y + icon.h / 2 - 4
    return [(cx - 18, cy - 18, 36, 36), (x + 60, y + 725, 100, 20), (x + w - 60, y + h - 40, 30, 20), (x + 21, y + 52, 20, 20)]


def rgb(s): return tuple(int(s[i:i + 2], 16) for i in (0, 2, 4))
def red(c): return c[0] > max(c[1], c[2]) + 15  # Vampire's G is white, with a red stripe.
def near(c, d, by=1): return max(abs(p - q) for p, q in zip(c, d)) <= by


def watch(a, name, do, at, secs=5):
    """What the display shows in our places while `do` happens: a list of (ms since it began, colors), the first as before. With a
    `name` it keeps pictures of it."""
    run("rm -rf tint.d; mkdir tint.d; rm -f tint.txt")
    spots = " ".join(str(round(v)) for p in at for v in p)
    run(f"nohup ./tint {secs} {'tint.d' if name else '-'} {spots} > tint.txt 2> tint.err < /dev/null &")
    time.sleep(0.8)
    began = float(run("python3 -c 'import time; print(time.time() * 1000)'"))
    do()
    time.sleep(secs + 1)
    lines = [(float(l.split()[0]) - began, [rgb(c) for c in l.split()[1:]]) for l in run("cat tint.txt").splitlines()]
    if not lines: raise Missing("the display's stream gave nothing: " + run("cat tint.err"))
    if not name: return lines
    run("tar cf tint.tar tint.d")
    out = f"{a.pictures}/{a.name}-{name}"
    vm("get", AREA, "tint.tar", out + ".tar")
    os.makedirs(out, exist_ok=True)
    os.system(f"/usr/bin/tar xf '{out}.tar' -C '{out}' --strip-components 1 && rm '{out}.tar'")
    return lines


def turned(lines, i):
    """When place `i` began to change and when it had its last color, in ms. None if it never changed."""
    first, last = lines[0][1][i], lines[-1][1][i]
    if near(first, last): return None
    begins = next(t for t, c in lines if not near(c[i], first))
    ends = next(lines[k][0] for k in range(len(lines)) if all(near(c[i], last) for _, c in lines[k:]))
    return round(begins), round(ends)


def back(lines, i):
    """How long after place `i` first changed it had its first color again, in ms; 0 if it never had."""
    first = lines[0][1][i]
    gone = next((t for t, c in lines if not near(c[i], first)), None)
    return next((round(t - gone) for t, c in lines if gone is not None and t > gone and near(c[i], first)), 0)


def change(a, name, how, longest):
    """Changes to a theme and says how long the window took. `longest` in ms from the first place to the last."""
    a.themes()
    card = a.one("Vampire", "Button", exact=True)
    mark = (card.x + card.w - 70, card.y + card.h - 24, 60, 14)  # "Active", while it is
    pine = a.one("Forest Pine", "Button", exact=True)
    reset = (pine.x + pine.w - 115, pine.y - 56, 95, 14)  # "Reset to default", which every theme has but the default ones
    got = watch(a, how.replace(" ", "-"), lambda: a.theme(name), a.at + [mark, reset])
    a.check(f"{how}: the Dock's icon changes once", not back(got, 0), f"back to the old one {back(got, 0)} ms after it began to change")
    if name != "Vampire": a.check(f"{how}: the old look doesn't come back once it's gone", not back(got, 4), f"back {back(got, 4)} ms after it was gone")
    a.check(f"{how}: the new state doesn't show before the front", not back(got, 5), f"it did, and the old one was back {back(got, 5)} ms later")
    t = {p: turned(got, i) for i, p in enumerate(PLACES)}
    if not a.check(f"{how}: Dock, sidebar and corner change", all(t.values()), t): return got[-1][1], t
    window = [t[p] for p in ("sidebar", "corner")]
    took = max(e for _, e in window) - min(b for b, _ in window)
    a.say(f"{how}: {took} ms in the window; ms since the click was asked for: {t}")
    a.check(f"{how}: over within {longest} ms", took <= longest, took)
    return got[-1][1], t


def tour(a, name):
    """Pictures of what the theme draws."""
    a.key("Cmd+N"); a.one("What should we build?", role=""); time.sleep(1); a.shot(name + "-home")
    a.click("Model: "); time.sleep(0.6); a.shot(name + "-menu"); a.key("Escape"); time.sleep(0.4)
    a.key("Cmd+K"); time.sleep(0.6); a.shot(name + "-palette"); a.key("Escape"); time.sleep(0.4)
    a.click("Hello project", where=lambda n: n.x < 220); time.sleep(1); a.shot(name + "-thread")
    a.click("Hello project", "right", where=lambda n: n.x < 220); time.sleep(0.6); a.shot(name + "-context-menu"); a.key("Escape"); time.sleep(0.4)
    a.send("[hang] Work on"); a.one("Working on it", role="", limit=15); time.sleep(1); a.shot(name + "-working")
    a.key("Cmd+Q"); a.one("Keep Running in Background", role=""); time.sleep(0.5); a.shot(name + "-dialog"); a.key("Escape"); time.sleep(0.6)
    a.click("Stop", exact=True); time.sleep(0.5)
    a.click("Settings (")
    for p in ("Shortcuts", "Models & providers", "Appearance"):
        a.click(p, exact=True); time.sleep(0.7); a.shot(name + "-" + p.split()[0].lower())


def logo(a):
    """The logo's color in the sidebar, from Home."""
    a.key("Cmd+N")
    a.one("What should we build?", role="")
    time.sleep(1)
    return watch(a, "", lambda: None, a.at, 2)[-1][1][3]


def vampire(a):
    """Vampire: chosen with a click, there again after a start, and gone with nothing left of it."""
    tool("tint", "IOSurface")
    a.project()
    time.sleep(6)  # The notification
    a.at = places(a)
    plain = logo(a)
    a.theme("Glitched Dark")
    dark = logo(a)
    a.theme("Glitched Light")
    a.click("Notifications", exact=True)  # Not the page itself, whose cards say which theme is in use
    time.sleep(6)
    light = watch(a, "", lambda: None, a.at, 2)[-1][1]
    a.check("logo and Dock icon aren't red to begin with", not red(plain) and not red(light[0]), (plain, light))
    a.click("Appearance", exact=True)
    time.sleep(0.8)

    now, t = change(a, "Vampire", "into Vampire", 1400)
    a.check("into Vampire: it spreads", t["corner"] and t["sidebar"] and abs(t["corner"][0] - t["sidebar"][0]) > 50, t)
    a.check("the Dock's icon is red", red(now[0]), now)
    worn = logo(a)
    a.check("the logo is red", red(worn), worn)
    tour(a, "vampire")
    a.key("Cmd+N")
    a.one("What should we build?", role="")

    quit_app(a)
    time.sleep(1)
    got = watch(a, "reopened", lambda: run(f'{ENV} nohup "./Glitched Nova Blood.app/Contents/MacOS/Glitched Nova Blood" >> app.log 2>&1 < /dev/null &'), a.at, 6)
    a.pid = run("ps -axo pid=,command= | awk '/t\\/control\\/.*MacOS\\/nova$/ { print $1; exit }'").strip()
    a.one("What should we build?", role="")
    last = got[-1][1]
    a.check("after a start the theme is there again", near(last[0], now[0], 3) and near(last[1], now[1]) and near(last[3], worn, 3), f"{last} instead of {now}, logo {worn}")
    up = next((i for i, (_, c) in enumerate(got) if near(c[1], now[1])), len(got) - 1)
    a.check("at the start nothing changes its color once it's there", all(near(c[1], now[1]) for _, c in got[up:]), [c for _, c in got[up:]][:6])
    a.check("at the start the light theme never shows", not any(near(c[1], light[1], 2) for _, c in got), [c for _, c in got][:8])
    a.say(f"at the start: window's color after {got[up][0]:.0f} ms, Dock icon last changed after {(turned(got, 0) or (0, 0))[1]} ms")
    a.shot("reopened")

    now, _ = change(a, "Glitched Dark", "out to Glitched Dark", 1000)
    a.check("Glitched Dark: the Dock's icon is as before", near(now[0], light[0], 3), f"{now[0]} instead of {light[0]}")
    seen = logo(a)
    a.check("Glitched Dark: the logo is as before", near(seen, dark, 3), f"{seen} instead of {dark}")
    a.shot("dark-again")
    now, _ = change(a, "Vampire", "from Glitched Dark into Vampire", 1400)
    a.check("from Glitched Dark into Vampire: the Dock's icon is red", red(now[0]), now)
    time.sleep(1)
    now, _ = change(a, "Glitched Light", "out to Glitched Light", 1000)
    a.check("Glitched Light: the window and the Dock's icon are as before", all(near(p, q, 3) for p, q in zip(now[:3], light)), f"{now} instead of {light}")
    seen = logo(a)
    a.check("Glitched Light: the logo is as before", near(seen, plain, 3), f"{seen} instead of {plain}")
    a.shot("light-again")

    quit_app(a)
    run("defaults write com.apple.universalaccess reduceMotion -bool true")
    try:
        a.start()
        time.sleep(1)
        now, _ = change(a, "Vampire", "with less motion into Vampire", 300)
        a.check("with less motion: the Dock's icon is red", red(now[0]), now)
        now, _ = change(a, "Glitched Light", "with less motion out", 300)
        a.check("with less motion: the Dock's icon is as before", near(now[0], light[0], 3), now)
    finally: run("defaults delete com.apple.universalaccess reduceMotion")
    out = run('codesign --verify --deep --strict "Glitched Nova Blood.app" 2>&1; echo $?').strip()
    a.check("the bundle's signature still holds", out == "0", out)


PREFS = """import glob, json, sys
for p in glob.glob('home/Library/Application Support/*/preferences.json'):
    v = json.load(open(p))
    for x in v.values():
        if not isinstance(x, dict) or 'themeMode' not in x: continue
        if len(sys.argv) > 1: x.update(json.loads(sys.argv[1]))
        print(json.dumps({k: y for k, y in x.items() if 'accent' in k or 'theme' in k.lower()}))
    if len(sys.argv) > 1: json.dump(v, open(p, 'w'))
"""


def vampire_looks(a):
    """One of the app's own dialogs under Vampire, and that an accent in the saved look gives way to the theme's own, as with
    each built-in theme: no control sets one over them."""
    a.project()
    a.theme("Vampire")
    time.sleep(2)
    a.key("Cmd+N")
    a.one("What should we build?", role="")
    a.key("Cmd+K")
    a.one("Search threads, issues", role="")  # The palette's field; the sidebar has a button "Search ..."
    a.type("Add Project")
    time.sleep(0.6)
    a.click("Add Project", role="")  # Not Return: the first row can be "New thread: Add Project".
    a.one("Folder path", role="")
    time.sleep(0.8)
    a.shot("dialog")
    a.key("Escape")
    time.sleep(0.6)
    a.check("the dialog closes", not a.has("Folder path"))

    quit_app(a)
    run("cat > prefs.py", stdin=PREFS)
    put = run("""python3 prefs.py '{"accent": "Teal", "accentHex": "#14b8a6"}'""").strip()
    if "Teal" not in put: raise Missing("the saved look, to put an accent into")
    a.start()
    a.one("What should we build?", role="")
    time.sleep(1.5)
    a.shot("saved-accent")
    quit_app(a)
    saved = run("python3 prefs.py").strip()
    a.check("an accent in the saved look gives way to Vampire's own", '"vampire"' in saved and "ccent" not in saved, saved)


PARTS = (vampire, vampire_looks)
