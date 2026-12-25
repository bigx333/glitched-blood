"""Editing a message, going through its versions, and asking again."""
import base64, json, time
from journeys_runner import journey
from ui import Failed


def message(j, text, button):
    """The button that shows under the user's message `text` once the pointer is on it."""
    rows = [n for n in j.ui.settle().nodes if text in (n.label, n.value) and n.shows_at(*n.middle)]
    if not rows: raise Failed(f"no message {text!r} on the screen")
    row = rows[0]
    j.ui.move(*row.middle)
    below = [n for n in j.ui.settle().find("button:" + button) if n.y >= row.y]
    if not below: raise Failed(f"nothing under {text!r} is called {button!r}")
    return min(below, key=lambda n: n.y)


def edit(j, text, to):
    j.ui.press(message(j, text, "Edit"))
    j.ui.fill("field:Message", to)
    j.ui.press("button:Save & Branch")


def said(j, *texts, called):
    """Waits until the chat shows these of the texts the journey knows, and no others."""
    every = ("Echo: One", "Echo: Two", "Echo: Three", "Echo: Uno", "Echo: Dos")
    def seen(): return [x for x in every if x in j.ui.tree().text().split("\n")]
    end = time.time() + 12
    while seen() != sorted(texts, key=every.index) and time.time() < end: time.sleep(0.05)
    j.ui.settle()
    j.equal(called, seen(), sorted(texts, key=every.index))


@journey("Conversation", daemons=("ours",))
def edit_and_go_through_versions(j):
    """Bugs 64 and 65 of the original: an edit takes the place of what followed, with its picture, and each version keeps its own answers."""
    picture = j.run.dir + "/work/dot.png"
    with open(picture, "wb") as f: f.write(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="))
    j.ui.pick(picture)
    j.ui.press("button:Attach files")
    t = j.thread("One")
    j.turn(t["id"])
    j.say("Two")
    said(j, "Echo: One", "Echo: Two", called="two questions are answered")
    j.turn(t["id"])

    edit(j, "One", "Uno")
    said(j, "Echo: Uno", called="the edit takes the place of both")
    j.turn(t["id"])
    j.check("the question that followed is gone", "Two" not in j.ui.tree().text().split("\n"))
    j.shows("2/2")
    files = [x["attachments_json"] or "" for x in j.run.sql("SELECT attachments_json FROM messages WHERE thread_id = ? AND text IN ('One', 'Uno') ORDER BY rowid", t["id"])]
    j.check("the edited message keeps its picture", len(files) == 2 and files[0] == files[1] and "dot" in files[0], files)
    j.say("Dos")
    said(j, "Echo: Uno", "Echo: Dos", called="the conversation goes on from the edit")
    j.turn(t["id"])

    j.ui.press("button:Previous version")
    said(j, "Echo: One", "Echo: Two", called="the first version comes back with all that followed it, and nothing of the other")
    j.shows("1/2")
    j.ui.press("button:Next version")
    said(j, "Echo: Uno", "Echo: Dos", called="and so does the second")
    j.shows("2/2")
    j.restart()
    j.ui.press("button:" + t["title"])
    said(j, "Echo: Uno", "Echo: Dos", called="a restart shows the same version")


@journey("Conversation", daemons=("ours",))
def versions_wait_for_the_turn(j):
    """A change of version while a turn runs is refused, and says so."""
    t = j.thread("One")
    j.turn(t["id"])
    edit(j, "One", "Uno")
    said(j, "Echo: Uno", called="the edit is answered")
    j.turn(t["id"])
    j.say("[hang] Wait")
    j.shows("Working on it")
    j.ui.press("button:Previous version", settle=False)
    j.shows("Failed to switch version", called="the app says that it failed")
    j.shows("he version can be changed when the turn is over", called="and why")
    j.shows("2/2", called="the version stays")
    said(j, "Echo: Uno", called="its answer stays")
    j.check("and so does the running one", "Working on it" in j.ui.tree().text())
    j.equal("the database has the same", [x["text"] for x in j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'user' AND is_active = 1 ORDER BY rowid", t["id"])], ["Uno", "[hang] Wait"])
    j.ui.press("button:Stop")
    j.turn(t["id"], "interrupted")
    j.ui.press("button:Previous version")
    said(j, "Echo: One", called="after the turn it changes")


@journey("Conversation", daemons=("ours",))
def retry_an_older_answer(j):
    """Bug 65 of the original: Retry on an answer that failed asks its own question, not the newest."""
    t = j.thread("[error] One")
    j.turn(t["id"], "failed")
    j.shows("The fake provider failed.")
    j.say("Two")
    j.shows("Echo: Two")
    j.turn(t["id"])
    before = len(j.run.sql("SELECT id FROM runs WHERE thread_id = ?", t["id"]))
    failed = j.ui.settle().find("text:~The fake provider failed.")[0]
    j.ui.press(min(j.ui.tree().find("button:Retry"), key=lambda n: abs(n.middle[1] - failed.middle[1])), settle=False)
    j.until("another run starts", lambda: len(j.run.sql("SELECT id FROM runs WHERE thread_id = ?", t["id"])) > before)
    j.turn(t["id"], "failed")
    asked = [x["text"] for x in j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'user' AND is_active = 1 ORDER BY rowid", t["id"])]
    j.equal("it asked the older question again", asked[-1], "[error] One")
    sent = [json.dumps(x["in"]) for x in j.run.heard() if x.get("prompt")]
    j.check("and the agent got that one", "[error] One" in sent[-1], sent)
