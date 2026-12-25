"""The menu bar's shortcuts. The menu gets them before the window does, so they take another way than a click."""
import time
from journeys_runner import journey
from ui import Failed

FIELD = "field:~Search threads, issues"


def tabs(j): return [n.label for n in j.ui.settle().nodes if n.role == "button" and n.y < 16 and n.x >= 240 and 60 < n.w < 260 and n.label != "Local" and not n.label.startswith("Close ")]


@journey("Menu bar and shortcuts", daemons=("ours",))
def menu_shortcuts(j):
    w = j.ui
    w.key("Cmd+K")
    j.check("⌘K opens the palette", w.has(FIELD))
    w.type("shortcuts")
    w.settle()
    j.check("and one can type at once", w.has(FIELD) and w.one(FIELD).value == "shortcuts", w.has(FIELD) and w.one(FIELD).line())
    w.key("Escape")
    if w.has(FIELD): w.key("Escape")
    w.key("Cmd+,")
    j.check("⌘, opens Settings", w.has("button:Back to Workspace"))
    w.key("Cmd+N")
    j.check("⌘N goes to a new thread", w.has("What should we build?"))
    t = j.thread("One")
    j.turn(t["id"])
    before = tabs(j)
    w.key("Cmd+T")
    j.equal("⌘T opens a tab", len(tabs(j)), len(before) + 1)
    w.key("Cmd+W")
    j.equal("⌘W closes it", tabs(j), before)
    w.key("Cmd+Shift+T")
    j.equal("⇧⌘T brings it back", len(tabs(j)), len(before) + 1)
    w.key("Cmd+W")
    w.key("Cmd+B")
    j.check("⌘B hides the sidebar", not w.has("field:Filter threads..."))
    w.key("Cmd+B")
    shown = w.has("button:Diffs")
    w.key("Cmd+\\")
    j.check("⌘\\ turns the side panel", w.has("button:Diffs") != shown)


def focus(j):
    t = j.ui.settle()
    n = t.by_id.get(t.focus)
    return n.line() if n else "nothing"


def tab_to(j, name, most=70):
    """Goes on with Tab until the control has the focus."""
    for _ in range(most):
        t = j.ui.tree()
        n = t.by_id.get(t.focus)
        if n and n.role == "button" and n.label.startswith(name): return n
        j.ui.key("Tab", settle=False)
        end = time.time() + 1.0  # on a busy computer it takes a while, and another press would go past it
        while j.ui.tree().focus == t.focus and time.time() < end: time.sleep(0.01)
    raise Failed(f"Tab never came to {name!r}")


def open_and_leave(j, name):
    """Opens what a button opens with Space and closes it with Escape: it has the keyboard while it is open, and then the button has."""
    w = j.ui
    button = tab_to(j, name)
    what = button.label.split(":")[0]
    before = len(w.settle().nodes)
    w.key("Space")
    if not j.until(f"{what}: Space opens it", lambda: len(w.settle().nodes) > before + 1, limit=2.0): return
    for _ in range(2):  # the first may only close the tip of what has the focus
        w.key("Escape")
        if len(w.settle().nodes) <= before + 1: break
    j.until(f"{what}: Escape closes it", lambda: len(w.settle().nodes) <= before + 1, limit=2.0)
    j.until(f"{what}: the button has the focus again", lambda: f'"{button.label}"' in focus(j), limit=2.0)


@journey("Menu bar and shortcuts", daemons=("ours",))
def the_focus_comes_back(j):
    """What opens over the window takes the focus and gives it back as it closes, as MyGo's do, so one writes on after a look at the palette."""
    w = j.ui
    text = lambda: next(n.value for n in w.settle().nodes if n.label.startswith("Ask anything"))
    w.press(j.COMPOSER)
    w.type("abc")
    w.settle()  # a shortcut of the menu bar takes another way and may overtake them
    w.key("Cmd+K")
    j.check("the palette's field has the focus", "Search threads" in focus(j), focus(j))
    w.key("Escape")
    j.until("after the palette the composer has it", lambda: "Ask anything" in focus(j), limit=2.0)
    w.type("def")
    j.equal("and one writes on", text(), "abcdef")
    tab_to(j, "New Captain")
    w.key("Space")
    # Its first control is the close button, as in the original.
    j.until("New Captain has the focus on its first control as it opens", lambda: focus(j) == 'button "Close New Captain"', limit=2.0)
    w.key("Tab")
    j.check("Tab leads to the name", "Captain name" in focus(j), focus(j))
    w.type("Ada")
    j.equal("which takes what one types", w.settle().find("field:Captain name")[0].value, "Ada")
    for _ in range(2):
        w.key("Escape")
        if not w.has("field:Captain name"): break
    j.until("Escape closes it", lambda: not w.has("field:Captain name"), limit=2.0)
    j.until("and its button has the focus", lambda: focus(j) == 'button "New Captain"', limit=2.0)


@journey("Menu bar and shortcuts", daemons=("ours",))
def menus_and_pickers_by_keyboard(j):
    for name in ("Sidebar display options", "Claude Code usage limits", "Model: ", "Permissions: ", "Host: ", "Project: "): open_and_leave(j, name)


@journey("Menu bar and shortcuts", daemons=("ours",))
def menus_of_a_chat_by_keyboard(j):
    t = j.thread("One")
    j.turn(t["id"])
    for name in ("Open pane tab", "Model: ", "Context ", "Workspace ", "Branch "): open_and_leave(j, name)


@journey("Menu bar and shortcuts", daemons=("ours",))
def writing_goes_on_after_a_right_click(j):
    """Only the primary button moves the focus, so the menu at the pointer gives it back to the composer."""
    w = j.ui
    text = lambda: next(n.value for n in w.settle().nodes if n.label.startswith("Ask anything"))
    t = j.thread("Hello")
    j.turn(t["id"])
    w.press(j.COMPOSER)
    w.type("one")
    message = next(n for n in w.settle().nodes if "Echo: Hello" in n.label)
    row = next(n for n in w.tree().find("button:~Hello") if n.x < 240 and n.y > 300)
    for what, x, y, more in (("a message", message.x + 20, message.y + message.h / 2, " two"), ("a thread", *row.middle, " three")):
        before, had = text(), len(w.tree().nodes)
        w.click(x, y, button=1)
        j.until(f"a right click on {what} opens its menu", lambda: len(w.settle().nodes) > had, limit=2.0)
        w.key("Escape")
        j.until("Escape closes it", lambda: len(w.settle().nodes) <= had, limit=2.0)
        w.type(more)
        j.equal(f"and one writes on after the menu of {what}", text(), before + more)


@journey("Menu bar and shortcuts", daemons=("ours",))
def letters_around_a_shortcut_stay_in_order(j):
    w = j.ui
    value = lambda name: next((n.value for n in w.settle().nodes if n.role == "field" and n.label.startswith(name)), None)
    w.press(j.COMPOSER)
    w.type("abc")
    w.key("Cmd+K", settle=False)
    w.type("ghijkl")
    j.equal("what comes after the shortcut is in the palette", value("Search threads"), "ghijkl")
    w.key("Escape")
    j.equal("and what came before in the composer", value("Ask anything"), "abc")
