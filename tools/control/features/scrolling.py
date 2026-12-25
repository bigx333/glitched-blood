"""Scrolling by keyboard: a chat, the sidebar and a page's list."""
import time
from collections import Counter
from journeys_runner import journey

LINE = 40  # what an arrow scrolls by; a page leaves as much of the last one in view


def places(j, box):
    """Where the words in the box are."""
    x, y, w, h = box
    return {n.id: round(n.y) for n in j.ui.settle().nodes if n.role in ("text", "button", "group") and n.label and n.h < 60 and x <= n.x < x + w and y - 40 <= n.y < y + h}


def went(j, box, key):
    """How far down the box has gone by the key, going by what shows before and after; None if nothing does."""
    before = places(j, box)
    j.ui.key(key)
    after = places(j, box)
    if before == after: return 0
    by = Counter(before[i] - after[i] for i in before if i in after and before[i] != after[i])  # some of it stands still
    return by.most_common(1)[0][0] if by else None


def keys_scroll(j, name, box):
    """Goes through all keys that scroll. The box starts at its top and is a good deal longer than a page."""
    page = box[3] - LINE
    j.equal(f"{name}: ↓ goes down a line", went(j, box, "Down"), LINE)
    j.equal(f"{name}: ↑ goes back up", went(j, box, "Up"), -LINE)
    top = places(j, box)
    for down, up in (("PageDown", "PageUp"), ("Space", "Shift+Space"), ("End", "Home"), ("Cmd+Down", "Cmd+Up")):
        by = went(j, box, down)
        j.check(f"{name}: {down} goes down" + (" most of a page" if "Page" in down or down == "Space" else ""), by is None or (by > LINE if down in ("End", "Cmd+Down") else page * 0.6 < by < page * 1.15), f"{by} of about {page:.0f}")
        j.check(f"{name}: {down} shows something else", places(j, box) != top)
        went(j, box, up)
        j.equal(f"{name}: {up} goes back to the top", places(j, box), top)


@journey("Scrolling by keyboard", daemons=("ours",))
def keys_scroll_a_chat(j):
    w = j.ui
    t = j.thread("Hello")
    j.turn(t["id"])
    for i in range(14):
        w.press(j.COMPOSER)
        w.type(f"Message number {i}")
        w.settle()
        w.key("Enter")
        j.until(f"answer {i}", lambda: w.has(f"~Echo: Message number {i}"), limit=12) if i in (0, 13) else j.turn(t["id"])
    j.results = [r for r in j.results if not r[0].startswith("the run is stored")]
    chat = next(n for n in w.settle().nodes if "Echo: Message number 13" in n.label)
    w.click(chat.x + 300, chat.y + chat.h + 60)  # beside the words: the composer no longer has the focus
    composer = w.one(j.COMPOSER)
    box = (chat.x, 160, 600, composer.y - 180)
    w.key("Home")
    j.shows("Echo: Hello", called="Home goes to the first message")
    keys_scroll(j, "a chat", box)
    w.press(j.COMPOSER)
    j.equal("in the composer they scroll nothing", went(j, box, "PageDown"), 0)


def many(j, n=60):
    for i in range(n): j.run.call("thread.create", title=f"Thread {i:02}")
    j.until("they are listed", lambda: len([x for x in j.ui.tree().nodes if x.label.startswith("Thread ")]) > 10)


@journey("Scrolling by keyboard", daemons=("ours",))
def keys_scroll_the_sidebar_and_a_page(j):
    w = j.ui
    many(j)
    side = next(n for n in w.settle().nodes if n.role == "list" and n.x < 240)
    w.move(120, side.y + 200)  # with the focus nowhere, the box under the pointer goes
    keys_scroll(j, "the sidebar", (0, side.y, 240, side.h))
    w.press(next(n for n in w.tree().find("button:Threads") if n.x < 20))
    page = max((n for n in w.settle().nodes if n.role in ("list", "scroll") and n.x > 240), key=lambda n: n.h)
    w.click(700, 40)  # beside the title: a button that has the focus would take Space
    w.move(800, page.y + 200)
    keys_scroll(j, "the page Threads", (page.x, page.y, page.w, page.h))
