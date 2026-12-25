"""The window, through the driven app's socket: what it shows, and the pointer and keys."""
import collections, json, os, re, socket, subprocess, time

ROLES = ["group", "grid", "scroll", "list", "item", "heading", "text", "button", "field", "switch", "dialog", "embed"]
CONTROLS = {"button", "field", "switch"}
FLAGS = [(1, "checked"), (2, "expanded"), (4, "selected"), (8, "disabled"), (32, "read-only"), (64, "secure")]
M64 = (1 << 64) - 1
KEYS = {"tab": 9, "enter": 13, "return": 13, "escape": 27, "esc": 27, "space": 32, "backspace": 127, "up": 63232, "down": 63233, "left": 63234, "right": 63235,
        "delete": 63272, "home": 63273, "end": 63275, "pageup": 63276, "pagedown": 63277, **{f"f{i}": 63235 + i for i in range(1, 13)}}
MODS = {"cmd": 1, "cmdorctrl": 1, "command": 1, "shift": 2, "alt": 4, "option": 4, "opt": 4, "ctrl": 8, "control": 8}


class Failed(Exception):
    """Something isn't on the screen, or can't be used."""


# --- Keys. `pkg/ui/ui.blood` makes a box's id from the one around it and a hash of its key. ---

def _rotl(x, k): return ((x << k) | (x >> (64 - k))) & M64


def _fold(a, b, n):
    x, y = a ^ 0xA0761D6478BD642F, (b ^ n) ^ 0xA0761D6478BD642F
    return ((x * y) >> 64) ^ ((x * y) & M64)


def _hash(s):
    b = s.encode()
    n = len(b)
    at = lambda i: int.from_bytes(b[i:i + 8], "little")
    if n >= 8:
        if n <= 16: return _fold(at(0), at(n - 8), n)
        h, i = _fold(at(0), at(8), n), 16
        while i <= n - 8:
            h = _fold(h ^ at(i), i, n)
            i += 8
        return _fold(h ^ at(n - 8), i, n) if i < n else h
    if n >= 4:
        lo, hi = int.from_bytes(b[:4], "little"), int.from_bytes(b[-4:], "little")
        return ((hi << 32) ^ (lo + hi + n)) & M64
    return 0 if n == 0 else b[0] | b[n >> 1] << 8 | b[n - 1] << 16 | n << 24


def _mix(tag, h):
    z = ((h ^ (tag * 11400714819323198485 & M64)) + 11400714819323198485) & M64
    z = (z ^ z >> 30) * 13787848793156543929 & M64
    z = (z ^ z >> 27) * 10723151780598845931 & M64
    return z ^ z >> 31


def key_hash(name): return _mix(1, _hash(name))


class Node:
    def __init__(self, raw, tree):
        self.tree, self.id, self.parent = tree, int(raw["id"]), int(raw["parent"])
        self.role = ROLES[raw.get("role", 0)]
        self.label, self.value = raw.get("label", ""), raw.get("value", "")
        self.flags = {name for bit, name in FLAGS if raw.get("flags", 0) & bit}
        self.x, self.y, self.w, self.h = (float(raw.get(k, 0)) for k in "xywh")
        self.pos, self.of = raw.get("pos", 0), raw.get("of", 0)
        self.ref = "@" + format(self.id, "016x")[:7]

    @property
    def middle(self): return self.x + self.w / 2, self.y + self.h / 2

    def holds(self, x, y): return self.x <= x < self.x + self.w and self.y <= y < self.y + self.h

    def shows_at(self, x, y):
        """Whether a click there would meet it: rows scrolled out of their list keep a place outside of it."""
        return self.holds(x, y) and all(u.holds(x, y) for u in self.above() if u.role in ("scroll", "list"))

    def above(self):
        n = self.tree.by_id.get(self.parent)
        while n:
            yield n
            n = self.tree.by_id.get(n.parent)

    def line(self):
        out = f'{self.role} "{self.label}"' if self.label else self.role
        if self.value: out += f" = {self.value!r}"
        if self.flags: out += " (" + ", ".join(sorted(self.flags)) + ")"
        return out


class Tree:
    def __init__(self, raw):
        self.idle, self.size = raw.get("idle", False), (raw.get("width", 0), raw.get("height", 0))
        self.focus = int(raw.get("focus") or 0)
        self.nodes = [Node(n, self) for n in raw.get("nodes") or []]
        self.by_id = {n.id: n for n in self.nodes}
        for n in self.nodes:  # a box's place is told from the corner of the one around it
            up = self.by_id.get(n.parent)
            if up: n.x, n.y = n.x + up.x, n.y + up.y
        self.boxes = [tuple(map(int, p.split())) for p in (raw.get("boxes") or "").split(",") if p]
        self.place = {b[0]: i for i, b in enumerate(self.boxes)}
        self.sign = hash(tuple((n.id, n.label, n.value, tuple(sorted(n.flags)), round(n.x), round(n.y), round(n.w), round(n.h)) for n in self.nodes))

    def around(self, id):
        i = self.place.get(id, -1)
        while i >= 0:
            i = self.boxes[i][1]
            if i >= 0: yield self.boxes[i][0]

    def is_named(self, id, name):
        """Whether `id` has the key `name` in any of the boxes around it."""
        want = key_hash(name)
        return any(id ^ _rotl(up, 13) == want for up in self.around(id)) or id ^ _rotl(14695981039346656037, 13) == want

    def with_key(self, path):
        names = path.split("/")
        found = []
        for n in self.nodes:
            if not self.is_named(n.id, names[-1]): continue
            rest = names[:-1]
            for up in self.around(n.id):
                if rest and self.is_named(up, rest[-1]): rest.pop()
            if not rest: found.append(n)
        return found

    def box(self, path):
        """The boxes with a key that aren't in the accessibility tree, as nodes without a label."""
        names, found = path.split("/"), []
        for id, _, x, y, w, h in self.boxes:
            if not self.is_named(id, names[-1]): continue
            rest = names[:-1]
            for up in self.around(id):
                if rest and self.is_named(up, rest[-1]): rest.pop()
            if not rest: found.append(Node({"id": id, "parent": 0, "x": x, "y": y, "w": w, "h": h}, self))
        return found

    def names(self, ids, known):
        """The key path of each id, as far as the words of `known` can tell it."""
        out = {}
        for id in ids:
            path = []
            chain = [id, *self.around(id)]
            for i, box in enumerate(chain):
                word = next((known[h] for up in [*chain[i + 1:], 14695981039346656037] if (h := box ^ _rotl(up, 13)) in known), None)
                if word: path.append(word)
            out[id] = "/".join(reversed(path))
        return out

    def find(self, what):
        """All that match: `@ref`, `key=a/b`, `box=a/b` for what has no accessible element, `role:label`, `role:~part of a label`, `label`, `~part`."""
        if isinstance(what, Node): return [n for n in self.nodes if n.id == what.id] or [what]
        if what.startswith("@"): return [n for n in self.nodes if n.ref == what]
        if what.startswith("key="): return self.with_key(what[4:])
        if what.startswith("box="): return self.box(what[4:])
        role, label = None, what
        m = re.match(r"([a-z]+):(.*)$", what, re.S)
        if m and m[1] in ROLES: role, label = m[1], m[2]
        if label.startswith("~"): ok = lambda n: label[1:] in n.label
        elif label == "": ok = lambda n: True
        else: ok = lambda n: n.label == label
        found = [n for n in self.nodes if (role is None or n.role == role) and ok(n)]
        if role is None: found.sort(key=lambda n: n.role not in CONTROLS)
        return found

    def text(self):
        return "\n".join(t for n in self.nodes for t in (n.label, n.value) if t)

    def cover(self, node):
        """What lies over the middle of `node` and would take the click instead."""
        x, y = node.middle
        top = None
        for n in self.nodes:
            if n.role in CONTROLS | {"dialog"} and n.shows_at(x, y): top = n
        if top is None or top.id == node.id or node in top.above(): return None
        return None if top in node.above() else top


class Window:
    def __init__(self, path):
        self.path, self.sock, self.rest = path, None, b""
        self.compare, self.late = False, []  # with `compare`, what each step left undrawn is in `late`

    def ask(self, line, limit=25):
        if self.sock is None:
            self.sock = socket.socket(socket.AF_UNIX)
            self.sock.connect(self.path)
        self.sock.settimeout(limit)
        self.sock.sendall(line.encode() + b"\n")
        while b"\n" not in self.rest:
            got = self.sock.recv(1 << 20)
            if not got: raise Failed("the app closed the socket")
            self.rest += got
        out, self.rest = self.rest.split(b"\n", 1)
        a = json.loads(out)
        if a.get("ok") is False: raise Failed(a.get("error") or "refused")
        return a

    def close(self):
        if self.sock: self.sock.close()
        self.sock = None

    def tree(self): return Tree(self.ask("tree"))

    def event(self, kind, mods=0, a=0, b=0):
        for _ in range(200):  # the window's queue holds 255
            try: return self.ask(f"ev {kind} {mods} {a} {b}")
            except Failed as e:
                if "no event" not in str(e): raise
                time.sleep(0.01)
        raise Failed("the window takes no events")

    def settle(self, quiet=0.15, limit=5.0):
        """Waits until nothing changes; something that keeps moving, such as a spinner, doesn't count."""
        end, last, since = time.time() + limit, None, time.time()
        while True:
            t = self.tree()
            now = time.time()
            if t.sign != last: last, since = t.sign, now
            if now - since >= (quiet if t.idle else 3 * quiet) or now > end: return t
            time.sleep(0.03)

    def one(self, what, limit=5.0):
        end = time.time() + limit
        while True:
            found = self.tree().find(what)
            if found: return found[0]
            if time.time() > end: raise Failed(f"nothing on the screen is {what!r}")
            time.sleep(0.05)

    def has(self, what): return bool(self.tree().find(what))

    def wait(self, what, gone=False, limit=10.0):
        """Waits for a text anywhere on the screen, or for what `find` understands after `=`."""
        end = time.time() + limit
        while True:
            t = self.tree()
            here = bool(t.find(what[1:])) if what.startswith("=") else what in t.text()
            if here != gone: return t
            if time.time() > end: raise Failed(f"{what!r} is {'still' if gone else 'not'} on the screen after {limit:g} s")
            time.sleep(0.05)

    def move(self, x, y): self.event(3, 0, round(x * 16), round(y * 16))

    def click(self, x, y, button=0, times=1, mods=0):
        self.move(x, y)
        for _ in range(times):
            self.event(4, mods | button << 16, round(x * 16), round(y * 16))
            self.event(5, mods | button << 16, round(x * 16), round(y * 16))

    def drag(self, x, y, to_x, to_y, steps=16, settle=True):
        self.move(x, y)
        self.event(4, 0, round(x * 16), round(y * 16))
        for i in range(1, steps + 1):
            self.move(x + (to_x - x) * i / steps, y + (to_y - y) * i / steps)
            time.sleep(0.016)
        self.event(5, 0, round(to_x * 16), round(to_y * 16))
        return self.done("a drag") if settle else None

    def press(self, what, limit=5.0, settle=True, **how):
        self.one(what, limit)
        t = self.settle(limit=2.0)  # it may still be sliding in
        found = t.find(what)
        if not found: raise Failed(f"{what!r} went away before it could be pressed")
        n = found[0]
        if n.middle[1] > t.size[1] - 8 or not n.shows_at(*n.middle): t, n = self.reveal(n, t)
        if "disabled" in n.flags: raise Failed(f"{n.line()} is disabled")
        if n.w < 1 or n.h < 1: raise Failed(f"{n.line()} has no size on the screen")
        over = t.cover(n)
        if over: raise Failed(f"{n.line()} is covered by {over.line()}")
        self.click(*n.middle, **how)
        return self.done("a click on " + n.line()) if settle else None

    def type(self, text):
        for c in text:
            if c == "\n": self.event(7, 2, 13)  # Shift+Enter, as Enter often sends
            else: self.event(8, 0, 0, ord(c))

    def fill(self, what, text, settle=True, **how):
        self.press(what, **how)
        self.key("CmdOrCtrl+A", settle=False)
        self.key("Backspace", settle=False)
        self.type(text)
        return self.done("typing") if settle else None

    def key(self, chord, settle=True):
        *mods, name = chord.split("+") if chord != "+" else ["+"]
        bits = 0
        for m in mods: bits |= MODS[m.lower()]
        code = KEYS.get(name.lower())
        # The menu bar has the first look at a key with Cmd, and what it takes never reaches the window.
        if bits & 1 and not code and self.ask(f"menu {bits} {name.lower()}")["took"]: pass
        elif code: self.event(7, bits, code)
        elif bits & ~2: self.event(7, bits, ord(name.lower()))
        else: self.event(8, bits, 0, ord(name.upper() if bits else name))
        return self.done(chord) if settle else None

    def scroll(self, what, dy, settle=True):
        """Positive `dy` shows what is further down."""
        n = self.one(what)
        self.move(*n.middle)
        left = dy
        while left:
            step = max(-120, min(120, left))
            self.event(6, 0, 0, round(-step * 16))
            left -= step
        return self.done(f"the wheel over {n.line()}") if settle else None

    def scroll_to(self, what, inside, step=300, most=40):
        for _ in range(most):
            before = self.tree()
            if before.find(what): return before.find(what)[0]
            if self.scroll(inside, step).sign == before.sign: break
        raise Failed(f"{what!r} isn't in {inside!r}, even after scrolling")

    def drawn(self, n, path):
        """How much of `n`'s place in the picture at `path` stands out from its background, 0 to 1. The tree
        says what should be there; only this says that it was drawn."""
        x, y, w, h = (round(v * 2) for v in (n.x, n.y, n.w, n.h))
        out = f"{path}.{n.ref[1:]}.bmp"
        subprocess.run(["/usr/bin/sips", "-s", "format", "bmp", "-c", str(h), str(w), "--cropOffset", str(y), str(x), path, "--out", out], check=True, capture_output=True)
        with open(out, "rb") as f: b = f.read()
        os.unlink(out)
        start, wide, high, bits = int.from_bytes(b[10:14], "little"), int.from_bytes(b[18:22], "little"), abs(int.from_bytes(b[22:26], "little", signed=True)), int.from_bytes(b[28:30], "little")
        step, row = bits // 8, (wide * bits + 31) // 32 * 4
        light = [sum(b[start + r * row + c * step + k] for k in range(3)) for r in range(high) for c in range(wide)]
        ground = collections.Counter(v // 24 for v in light).most_common(1)[0][0]
        return sum(abs(v // 24 - ground) > 2 for v in light) / max(1, len(light))

    def part(self, path, n):
        """The pixels of `n`'s place in a picture, to compare."""
        out = path + ".part.bmp"
        subprocess.run(["/usr/bin/sips", "-s", "format", "bmp", "-c", str(round(n.h * 2)), str(round(n.w * 2)), "--cropOffset", str(round(n.y * 2)), str(round(n.x * 2)), path, "--out", out], check=True, capture_output=True)
        with open(out, "rb") as f: b = f.read()
        os.unlink(out)
        return b

    def count_color(self, path, rgb, near=12):
        """How many pixels of the picture, at half its size, have about this color."""
        out = path + ".half.bmp"
        subprocess.run(["/usr/bin/sips", "-s", "format", "bmp", "-Z", "1440", path, "--out", out], check=True, capture_output=True)
        with open(out, "rb") as f: b = f.read()
        os.unlink(out)
        start, wide, high, bits = int.from_bytes(b[10:14], "little"), int.from_bytes(b[18:22], "little"), abs(int.from_bytes(b[22:26], "little", signed=True)), int.from_bytes(b[28:30], "little")
        step, row = bits // 8, (wide * bits + 31) // 32 * 4
        return sum(all(abs(b[start + r * row + c * step + 2 - k] - rgb[k]) <= near for k in range(3)) for r in range(high) for c in range(wide))

    def reveal(self, n, t):
        """Turns the wheel over `n`'s own scroll area until its middle shows."""
        for _ in range(60):
            over = next((u for u in n.above() if u.role in ("scroll", "list") and u.h > 40), None)
            top, end = (max(over.y, 0), min(over.y + over.h, t.size[1])) if over else (0, t.size[1])
            self.move(over.middle[0] if over else n.middle[0], (top + end) / 2)
            self.event(6, 0, 0, round((-160 if n.middle[1] > (top + end) / 2 else 160) * 16))
            was, t = n, self.settle(limit=1.0)
            n = next(iter(t.find(n)), n)
            if n.middle[1] <= t.size[1] - 8 and n.shows_at(*n.middle): return t, n
            if abs(n.y - was.y) < 1: break
        raise Failed(f"{n.line()} can't be scrolled into view")

    def undrawn(self):
        """What a redraw changes that no animation does: places that should have been drawn already, as boxes."""
        a = self.ask("stale")
        side, left = a["tile"], {(x, y) for x, y in a["places"]}
        boxes = []
        while left:
            todo = [left.pop()]
            part = list(todo)
            while todo:
                x, y = todo.pop()
                for next in [(x + dx * side, y + dy * side) for dx in (-1, 0, 1) for dy in (-1, 0, 1)]:
                    if next in left: left.remove(next); todo.append(next); part.append(next)
            x, y = min(p[0] for p in part), min(p[1] for p in part)
            boxes.append((x, y, max(p[0] for p in part) + side - x, max(p[1] for p in part) + side - y))
        return sorted(b for b in boxes if b[2] > side or b[3] > 3 * side)  # smaller is a caret that blinks, whose line can touch three tiles

    def done(self, step):
        """The end of a step: waits, and compares if asked to."""
        t = self.settle()
        if self.compare:
            boxes = self.undrawn()
            if boxes: self.late.append((step, boxes))
        return t

    def shot(self, path): self.ask(f"shot {path}")
    def pick(self, *paths): self.ask("pick " + "\x1f".join(paths))
    def reply(self, button): self.ask(f"reply {button}")
    def copy(self, text): self.ask("copy " + text.replace("\n", "\x1f"))
    def clipboard(self): return self.ask("clipboard")["text"]


def words(root):
    """Every text in the views' sources, by the hash it has as a key."""
    known = {}
    for top in ("app/ui", "app/nova", "app/theme", "pkg/ui"):
        for d, _, files in os.walk(os.path.join(root, top)):
            for f in files:
                if not f.endswith(".blood") or f.endswith("_tests.blood"): continue
                for w in re.findall(r'"([^"\\$\n]{1,40})"', open(os.path.join(d, f), encoding="utf-8").read()): known.setdefault(key_hash(w), w)
    return known
