"""The window's tabs: dragging them, and what a deleted thread leaves behind."""
from journeys_runner import journey


def tabs(j):
    """The tabs in their order, by what their close buttons say."""
    closers = [n for n in j.ui.settle().nodes if n.label.startswith("Close ") and n.y < 30]
    return [n.label[6:] for n in sorted(closers, key=lambda n: n.x)]


def tab(j, name): return next(n for n in j.ui.settle().nodes if n.label == name and n.role == "button" and n.y < 30)


def in_a_new_tab(j, name):
    j.ui.key("Cmd+T")
    j.page(name)


@journey("Window tabs", daemons=("ours",))
def a_window_tab_goes_to_where_it_is_dropped(j):
    """The original puts it one place too far to the left on its way to the right (docs/original-bugs.md, 131)."""
    w = j.ui
    j.page("Threads")
    for name in ("Issues", "Automations", "Drive"): in_a_new_tab(j, name)
    names = tabs(j)
    if not j.equal("four tabs", len(names), 4): return
    a, b, c, d = names

    def drag(name, onto, share):
        n, to = tab(j, name), tab(j, onto)
        w.drag(n.x + 30, n.y + n.h / 2, to.x + to.w * share, n.y + n.h / 2)

    drag(a, b, 0.8)
    j.equal("one place to the right", tabs(j), [b, a, c, d])
    drag(b, d, 0.9)
    j.equal("to the end", tabs(j), [a, c, d, b])
    drag(b, a, 0.1)
    j.equal("and back to the start", tabs(j), [b, a, c, d])
    drag(a, a, 0.6)
    j.equal("a short way leaves it where it is", tabs(j), [b, a, c, d])


@journey("Window tabs", daemons=("ours",))
def a_deleted_thread_leaves_nothing_in_view(j):
    w = j.ui
    keep = j.thread("Keep me")
    j.turn(keep["id"])
    in_a_new_tab(j, "New thread")
    gone = j.thread("Seen and deleted")
    j.turn(gone["id"])
    j.equal("both have a tab", tabs(j), ["Keep me", "Seen and deleted"])
    j.run.call("thread.delete", id=gone["id"])  # as from another window, while it is in view
    j.until("a new thread is there in place of the one in view", lambda: tabs(j) == ["Keep me", "New thread"] and w.has("What should we build?"))
    j.check("and so does its chat", not w.has("~Echo: Seen and deleted"), w.tree().text()[:300])
    j.check("and its row in the sidebar", not [n for n in w.tree().find("button:Seen and deleted") if n.x < 240])
    if "disabled" not in w.one("Back (⌘[)").flags: w.press("button:Back (⌘[)")
    j.check("Back doesn't lead to it", not w.has("~Echo: Seen and deleted"))

    # With a New thread tab open, the original keeps the tab of a deleted thread (docs/original-bugs.md, 130).
    j.page("New thread")
    in_a_new_tab(j, "New thread")
    third = j.thread("Beside a new one")
    j.turn(third["id"])
    if "New thread" not in tabs(j):
        in_a_new_tab(j, "New thread")
        w.press(tab(j, "Beside a new one"))
    j.run.call("thread.delete", id=third["id"])
    j.until("its tab goes where a new thread has one", lambda: "Beside a new one" not in tabs(j) and tabs(j).count("New thread") == 1)

    j.page("New thread")
    other = j.thread("Chosen and deleted")
    j.turn(other["id"])
    in_a_new_tab(j, "Threads")
    row = next(n for n in w.settle().find("button:Chosen and deleted") if n.x > 240 and n.y > 100)
    w.press(next(n for n in w.tree().find("button:Toggle selection") if row.y <= n.y + n.h / 2 <= row.y + row.h))
    w.press("button:Delete")
    j.shows("Delete 1 thread(s)?")
    w.press([n for n in w.settle().find("button:Delete")][-1])
    j.until("Delete on the page Threads deletes it", lambda: not j.run.sql("SELECT * FROM threads WHERE id = ?", other["id"]))
    j.until("its tab goes too", lambda: "Chosen and deleted" not in tabs(j))
    j.check("and the page stays", "Threads" in tabs(j), tabs(j))
