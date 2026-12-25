"""Threads in the sidebar, their tabs, and the page that lists them all."""
from journeys_runner import journey


def row(j, title, limit=5): return next(n for n in j.ui.tree().find("button:" + title) if n.x < 100)
def page(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.x < 20))


def two(j):
    a = j.thread("Alpha task")
    j.turn(a["id"])
    page(j, "New thread")
    b = j.thread("Beta task")
    j.turn(b["id"])
    return a, b


def stored(j, t): return j.run.sql("SELECT * FROM threads WHERE id = ?", t["id"])[0]


@journey("Sidebar and tabs")
def pin_settle_and_archive(j):
    a, b = two(j)
    j.ui.press(row(j, "Alpha task"), button=1)
    j.ui.press("button:Pin Thread")
    j.until("the pin is stored", lambda: stored(j, a)["pinned"])
    j.check("pinned threads have their section", j.ui.has("button:Pinned"), j.ui.tree().text()[:400])
    j.ui.press(row(j, "Beta task"), button=1)
    j.ui.press("button:Archive")
    j.until("the archive is stored", lambda: stored(j, b)["archived"])
    j.ui.settle()
    j.check("the archived one leaves the sidebar", not [n for n in j.ui.tree().find("button:Beta task") if n.x < 100])
    j.restart()
    j.check("so it is after a restart", j.ui.has("button:Pinned") and row(j, "Alpha task") and not [n for n in j.ui.tree().find("button:Beta task") if n.x < 100])


@journey("Sidebar and tabs")
def filter_and_switch(j):
    a, b = two(j)
    j.ui.fill("field:Filter threads...", "alp")
    j.check("the filter keeps what matches", [n for n in j.ui.tree().find("button:Alpha task") if n.x < 100] and not [n for n in j.ui.tree().find("button:Beta task") if n.x < 100])
    j.ui.press(row(j, "Alpha task"))
    j.shows("Echo: Alpha task", called="a thread of the filtered list opens")
    j.ui.fill("field:Filter threads...", "")
    j.check("without it both are back", row(j, "Beta task"))


@journey("Sidebar and tabs")
def tabs(j):
    a, b = two(j)
    j.ui.press(row(j, "Alpha task"), button=1)
    j.ui.press("button:Open in New Tab")
    j.check("a second tab opens", j.ui.has("button:Close Alpha task") and j.ui.has("button:Close Beta task"))
    j.shows("Echo: Alpha task", called="and shows its thread")
    j.ui.key("CmdOrCtrl+1")
    j.shows("Echo: Beta task", called="⌘1 goes to the first")
    j.ui.press("button:Close Beta task")
    j.check("closing it leaves the other", not j.ui.has("button:Close Beta task") and "Echo: Alpha task" in j.ui.tree().text())
    j.ui.key("CmdOrCtrl+Shift+T")
    j.check("⇧⌘T brings it back", j.ui.has("button:Close Beta task"))


@journey("Sidebar and tabs")
def clicks_on_what_can_be_dragged(j):
    """A box that can be dragged gets no click from the engine by itself, so each kind is clicked here."""
    w = j.ui
    a, b = two(j)
    j.shows("Echo: Beta task")
    w.press(row(j, "Alpha task"))
    j.shows("Echo: Alpha task", called="a click on a thread's row opens it")
    w.press(row(j, "Beta task"), button=1)
    w.press("button:Open in New Tab")
    j.shows("Echo: Beta task")
    w.press(next(n for n in w.tree().find("button:Alpha task") if n.x >= 240 and n.y < 16))
    j.shows("Echo: Alpha task", called="a click on a window tab shows it")
    for name in ("Diffs", "Files", "Overview"):
        w.press(next(n for n in w.tree().find("button:" + name) if n.y < 80 and n.x > 880))
        j.check(f"a click on the pane's tab {name} shows it", any("selected" in n.flags for n in w.settle().find("button:" + name) if n.y < 80 and n.x > 880))


@journey("Sidebar and tabs")
def toggle_the_sidebar(j):
    j.ui.key("CmdOrCtrl+B")
    j.check("⌘B hides it", not j.ui.has("field:Filter threads..."))
    j.ui.key("CmdOrCtrl+B")
    j.check("and shows it", j.ui.has("field:Filter threads..."))


@journey("Threads page")
def threads_page(j):
    a, b = two(j)
    page(j, "Threads")
    t = j.ui.settle()
    j.check("it lists both", all([n for n in t.find("~" + x) if n.x > 240 and n.y > 160] for x in ("Alpha task", "Beta task")), t.text()[-500:])
    j.ui.fill("field:~Search threads by title", "beta")
    t = j.ui.settle()
    j.check("the search narrows it", [n for n in t.find("~Beta task") if n.x > 240 and n.y > 160] and not [n for n in t.find("~Alpha task") if n.x > 240 and n.y > 160])
    j.ui.press(next(n for n in j.ui.tree().nodes if n.role == "button" and "Beta task" in n.label and n.x > 240 and n.y > 160))
    j.shows("Echo: Beta task", called="a row opens its thread")
