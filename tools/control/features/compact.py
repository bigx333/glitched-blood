"""Compact: the agent compacts its own conversation, and the chat says so only once it has
(docs/original-bugs.md, 110)."""
from journeys_runner import journey

CODEX = dict(provider="OpenAI", name="GPT-6 Codex")
NOTE = "Context compacted"


def notes(j, t): return [x["text"] for x in j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'system' ORDER BY created_at", t["id"])]
def used(j, t): return j.run.sql("SELECT json_extract(context_usage_json, '$.usedTokens') n FROM threads WHERE id = ?", t["id"])[0]["n"]
def runs(j, t): return [x["status"] for x in j.run.sql("SELECT status FROM runs WHERE thread_id = ? ORDER BY rowid", t["id"])]


@journey("Compact", daemons=("ours",))
def claude_compacts_its_conversation(j):
    t = j.thread("Remember these names")
    j.turn(t["id"])
    before = used(j, t)
    j.say("/compact keep the names")
    j.shows("Compacting the context", called="it says that the agent is asked")
    j.until("the note is stored once the agent has done it", lambda: notes(j, t) == [NOTE + ": keep the names"])
    j.shows(NOTE, called="and its card stands in the chat")
    j.ui.press("button:" + NOTE)
    j.shows(NOTE + ": keep the names", called="opened, it has the words")
    j.until("the usage is the agent's own", lambda: used(j, t) == 300 and before != 300)
    j.equal("the run is over", runs(j, t), ["completed", "completed"])
    j.check("the CLI got the command", any("/compact keep the names" in str(x.get("in")) for x in j.run.heard()))
    j.say("Go on")
    j.shows("Echo: Go on", called="the next message is answered")
    j.restart()
    j.ui.press("button:" + t["title"])
    j.shows(NOTE, called="the card is there after a restart")


@journey("Compact", daemons=("ours",))
def openai_compacts_its_conversation(j):
    t = j.thread("Remember these names", **CODEX)
    j.turn(t["id"])
    j.say("/compact keep the names")
    j.shows("takes no instructions", called="Codex refuses words it can't pass on")
    j.equal("and nothing is noted", notes(j, t), [])
    j.say("/compact")
    j.until("without them it compacts", lambda: notes(j, t) == [NOTE])
    j.shows(NOTE, called="the note stands in the chat")
    j.until("the usage is the agent's own", lambda: used(j, t) == 300)
    j.say("Go on")
    j.shows("Echo: Go on", called="the next message is answered")


@journey("Compact", daemons=("ours",))
def failed_compaction_is_said(j):
    t = j.thread("Remember this")
    j.turn(t["id"])
    before = used(j, t)
    j.say("/compact [error]")
    j.shows("Not enough messages to compact", called="the agent's reason is on the screen")
    j.until("the run is stored as failed", lambda: runs(j, t) == ["completed", "failed"])
    j.equal("nothing says it was compacted", notes(j, t), [])
    j.equal("the usage stays", used(j, t), before)
    j.say("Go on")
    j.shows("Echo: Go on", called="the next message is answered")


@journey("Compact", daemons=("ours",))
def stopped_compaction_leaves_no_note(j):
    t = j.thread("Remember this")
    j.turn(t["id"])
    j.say("/compact [hang]")
    j.until("the agent compacts", lambda: runs(j, t)[1:] == ["running"])
    j.ui.wait("=button:Stop")
    j.say("And then?")
    j.until("a message waits meanwhile", lambda: len(j.run.sql("SELECT id FROM queued_messages WHERE thread_id = ?", t["id"])) == 1)
    j.ui.press("button:Stop")
    j.until("Stop ends it", lambda: runs(j, t)[1] == "interrupted")
    j.equal("nothing says it was compacted", notes(j, t), [])
    j.shows(NOTE, gone=True, called="nor does the chat")


@journey("Compact", daemons=("ours",))
def antigravity_refuses_to_compact(j):
    t = j.thread("Remember this", provider="Google", name="Gemini 4 Pro")
    j.turn(t["id"])
    j.say("/compact")
    j.shows("Antigravity can't compact a conversation on request")
    j.equal("nothing is noted", notes(j, t), [])
    j.equal("and nothing ran", runs(j, t), ["completed"])


@journey("Compact", daemons=("ours",))
def meter_has_the_agent_compact(j):
    t = j.thread("Remember this")
    j.turn(t["id"])
    j.ui.press(next(n for n in j.ui.settle().nodes if n.role == "button" and n.label.startswith("Context ") and n.label != NOTE))
    j.ui.press("button:Compact")
    j.until("the note is stored once the agent has done it", lambda: notes(j, t) == [NOTE])
    j.until("the usage is the agent's own", lambda: used(j, t) == 300)
