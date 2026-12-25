"""Two threads whose agents count alike: each process numbers its questions and its steps from the start."""
from journeys_runner import journey

CODEX = dict(provider="OpenAI", name="GPT-6 Codex")


def open_thread(j, t):
    row = next(n for n in j.ui.settle().nodes if n.role == "button" and n.label == t["title"] and n.x < 240 and n.y > 300)
    j.ui.press(row)


def questions(j): return {x["thread_id"]: x["status"] for x in j.run.sql("SELECT thread_id, status FROM runtime_requests ORDER BY created_at")}


@journey("Two threads at once", daemons=("ours",))
def asking_in_turn_from_two_threads(j):
    """In the original the second question never shows, and its turn hangs (docs/original-bugs.md, 223)."""
    a = j.thread("[ask] First thread", **CODEX)
    j.ui.press("button:Allow")
    j.turn(a["id"])
    j.ui.key("Cmd+N")
    b = j.thread("[ask] Second thread", **CODEX)
    j.until("the second thread's question shows", lambda: j.ui.has("button:Allow"), limit=10)
    j.equal("and is stored for that thread", questions(j).get(b["id"]), "pending")
    if j.ui.has("button:Deny"): j.ui.press("button:Deny")
    j.turn(b["id"])
    j.equal("both are answered", questions(j), {a["id"]: "resolved", b["id"]: "resolved"})


@journey("Two threads at once", daemons=("ours",))
def asking_at_once_from_two_threads(j):
    a = j.thread("[ask] Allow this one", **CODEX)
    j.shows("Allow", limit=10)
    j.ui.key("Cmd+N")
    b = j.thread("[ask] Deny this one", **CODEX)
    j.until("both questions wait", lambda: questions(j) == {a["id"]: "pending", b["id"]: "pending"}, limit=10)
    if j.ui.has("button:Deny"): j.ui.press("button:Deny")
    j.turn(b["id"])
    j.equal("the other still waits", questions(j).get(a["id"]), "pending")
    open_thread(j, a)
    j.ui.press("button:Allow")
    j.turn(a["id"])
    heard = [x["in"].get("result") for x in j.run.heard("codex") if "decision" in str(x.get("in", {}).get("result"))]
    j.check("each agent hears its own answer", len(heard) == 2 and heard[0] != heard[1], heard)


@journey("Two threads at once", daemons=("ours",))
def same_steps_in_two_threads(j):
    """In the original a step takes the place of another thread's with the same name (docs/original-bugs.md, 283)."""
    said = lambda t: j.run.sql("SELECT count(*) n FROM turn_items WHERE thread_id = ?", t["id"])[0]["n"]
    a = j.thread("[tool] First thread", **CODEX)
    j.turn(a["id"])
    j.shows("tool action", limit=10)
    line = next(n.label for n in j.ui.settle().nodes if "tool action" in n.label)
    before = said(a)
    j.ui.key("Cmd+N")
    b = j.thread("[tool] Second thread", **CODEX)
    j.turn(b["id"])
    j.shows("tool action", limit=10, called="the second thread has its steps")
    j.equal("and as many are stored", said(b), before)
    j.equal("the first keeps its own", said(a), before)
    open_thread(j, a)
    j.shows(line.split(" · ")[0], called="and shows them")
    j.restart()
    open_thread(j, a)
    j.shows(line.split(" · ")[0], called="also after a restart")
