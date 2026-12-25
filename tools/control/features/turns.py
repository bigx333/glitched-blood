"""Talking to an agent: a first turn, steering, stopping, approvals, questions, errors."""
import time
from journeys_runner import journey


@journey("Conversation")
def home_to_finished_turn(j):
    t = j.thread("Say hello [think]")
    j.turn(t["id"])
    j.shows("Echo: Say hello", called="the answer is on the screen")
    j.check("the thread's tab is open", j.ui.has("button:Close " + t["title"]))
    m = j.run.sql("SELECT role, status, text, reasoning, model_id FROM messages WHERE thread_id = ? ORDER BY created_at", t["id"])
    j.equal("both messages are stored", [(x["role"], x["status"]) for x in m], [("user", "complete"), ("assistant", "complete")])
    j.check("with their text", len(m) == 2 and m[0]["text"] == "Say hello [think]" and m[1]["text"].startswith("Echo: Say hello"), m)
    j.check("and the reasoning", len(m) == 2 and "Done thinking." in m[1]["reasoning"], m)
    sent = [x for x in j.run.heard() if x.get("prompt")]
    j.equal("the CLI got the prompt once", len(sent), 1)
    start = next(x["start"]["argv"] for x in j.run.heard() if "start" in x and "--print" in x["start"]["argv"])
    asked = start[start.index("--model") + 1] if "--model" in start else "default"  # Sonnet is the default
    j.check("the CLI runs the chosen model", asked in ("default", "sonnet", "claude-sonnet-5-6"), start)
    j.equal("the messages name it", {x["model_id"] for x in m}, {"claude-sonnet-5-6"})
    j.shows("1.2K", called="the context meter counts")
    j.restart()
    j.ui.press("button:" + t["title"])
    j.shows("Echo: Say hello", called="the thread is there after a restart")


@journey("Conversation")
def tools_and_their_details(j):
    t = j.thread("[tool] Change the notes")
    j.turn(t["id"])
    j.shows("3 tool actions · 1 failed")
    j.ui.press("button:~3 tool actions")
    j.shows("echo hello", called="opened, the group names the command")
    stored = j.run.sql("SELECT * FROM turn_items WHERE thread_id = ?", t["id"])
    j.check("the three actions are stored", len(stored) >= 3, stored)
    j.ui.press("button:~Open diff for")
    j.check("View diff opens the diffs", [n for n in j.ui.tree().find("button:Diffs") if "selected" in n.flags])


@journey("Conversation")
def steer_a_running_turn(j):
    t = j.thread("[until-steer] Start")
    j.shows("Waiting for a steer.")
    j.say("Go on now")
    j.shows("Echo: Go on now", limit=12, called="the steer is answered")
    j.turn(t["id"])
    m = j.run.sql("SELECT role, text FROM messages WHERE thread_id = ? ORDER BY created_at", t["id"])
    j.equal("the steer is stored once", [x["text"] for x in m if x["role"] == "user"], ["[until-steer] Start", "Go on now"])
    j.shows("working", gone=True, called="nothing says it still works")


@journey("Conversation")
def stop_a_turn(j):
    t = j.thread("[hang] Wait")
    j.shows("Working on it")
    j.check("the thread counts as working", j.ui.has("button:Working"))
    j.ui.press("button:Stop")
    j.turn(t["id"], "interrupted")
    j.shows("Stopped", called="the message says it was stopped")
    j.shows("Working on it", called="what was said until then stays")
    j.ui.wait("=button:Stop", gone=True)
    j.say("And again")
    j.shows("Echo: And again", called="the next turn runs")
    j.turn(t["id"])


@journey("Conversation")
def queue_after_stop(j):
    """What was sent while a turn ran, and wasn't taken, waits; it can be sent or cancelled."""
    t = j.thread("[hang] Wait")
    j.shows("Working on it")
    j.say("Later one")
    j.shows("Waiting for the agent's current step to finish")
    j.ui.press("button:Stop")
    j.turn(t["id"], "interrupted")
    j.shows("Queued follow-ups (1)")
    j.until("the message waits in the queue", lambda: [q for q in j.run.sql("SELECT * FROM queued_messages") if "Later one" in str(q)])
    j.ui.press("button:Send now")
    j.shows("Echo: Later one", called="Send now runs it")
    j.until("the queue is empty", lambda: not j.run.sql("SELECT * FROM queued_messages"))


@journey("Conversation")
def stop_by_keyboard(j):
    t = j.thread("[hang] Wait")
    j.shows("Working on it")
    j.ui.press(j.COMPOSER)
    j.ui.key("Escape")
    j.turn(t["id"], "interrupted", limit=5)


@journey("Conversation")
def failed_and_crashed_turns(j):
    t = j.thread("[error] Try")
    j.turn(t["id"], "failed")
    j.shows("The fake provider failed.", called="the reason is on the screen")
    j.say("[crash] Again")
    j.until("the crash ends the run", lambda: j.run.sql("SELECT status FROM runs WHERE thread_id = ? ORDER BY rowid", t["id"])[-1]["status"] == "failed")
    j.say("Still there?")
    j.shows("Echo: Still there?", called="the thread goes on after a crash")


@journey("Approvals and questions")
def approve_and_deny(j):
    t = j.thread("[ask] First")
    j.shows("Delete the build directory", called="the request says what for")
    j.shows("rm -rf build", called="and shows the command")
    j.check("the sidebar says who needs me", j.ui.has("button:Needs you") and j.ui.has("button:1 Needs you"))
    j.equal("it waits in the database", [x["status"] for x in j.run.sql("SELECT status FROM runtime_requests")], ["pending"])
    j.ui.press("button:Allow")
    j.shows("Permission: allow.", called="the agent hears yes")
    j.turn(t["id"])
    j.say("[ask] Second")
    j.ui.press("button:Deny")
    j.shows("Permission: deny.", called="the agent hears no")
    j.equal("both decisions are stored", [x["status"] for x in j.run.sql("SELECT status FROM runtime_requests ORDER BY created_at")], ["resolved", "resolved"])
    said = [x["resolution_json"] for x in j.run.sql("SELECT resolution_json FROM runtime_requests ORDER BY created_at")]
    j.check("as allow and deny", "allow" in said[0] and "deny" in said[1], said)
    j.ui.wait("=button:Needs you", gone=True)


@journey("Approvals and questions")
def approve_by_keyboard_after_restart(j):
    t = j.thread("[ask] First")
    j.shows("rm -rf build")
    j.restart()
    j.ui.press("button:" + t["title"])
    j.shows("rm -rf build", called="the request is there after a restart")
    j.ui.key("CmdOrCtrl+Enter")
    j.shows("Permission: allow.", called="⌘↵ allows it")
    j.turn(t["id"])


@journey("Approvals and questions", daemons=("ours",))
def two_agents_that_count_their_questions_alike(j):
    """Bug 223 of the original: agents number their questions from the start in each process, and the hub took the number for the question's ID."""
    for i in (1, 2):
        if i == 2: j.page("New thread")
        t = j.thread(f"[ask] Codex {i}", provider="OpenAI", name="GPT-6 Codex")
        if not j.shows("=button:Allow", called=f"question {i} shows"): return
        j.ui.press("button:Allow")
        j.turn(t["id"])
    rows = j.run.sql("SELECT thread_id, status FROM runtime_requests")
    j.equal("both are stored, each for its thread, and answered", (len(rows), len({r["thread_id"] for r in rows}), {r["status"] for r in rows}), (2, 2, {"resolved"}))
    # Now at the same time, by two agents who ask for the first time.
    j.page("New thread")
    a = j.thread("[ask] One", name="Sonnet 5.6")
    j.shows("=button:Allow")
    j.page("New thread")
    b = j.thread("[clarify] Two", name="Sonnet 5.6")
    if not j.shows("=button:Blue", called="the second agent's question shows while the first one's waits"): return
    j.ui.press("button:Blue")
    if j.ui.has("button:Confirm"): j.ui.press("button:Confirm")
    j.turn(b["id"])
    j.ui.press("button:" + a["title"])
    j.shows("=button:Allow", called="the first is still there")
    j.ui.press("button:Allow")
    j.turn(a["id"])


@journey("Approvals and questions")
def answer_a_question(j):
    t = j.thread("[clarify] Paint it")
    j.shows("Which color?")
    j.check("Confirm waits for a choice", "disabled" in j.ui.one("button:Confirm").flags)
    j.ui.press("button:Blue")
    j.ui.press("button:Confirm")
    j.shows("Blue", called="the choice reaches the agent")
    j.turn(t["id"])
    m = j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'assistant'", t["id"])
    j.check("the agent answers with it", m and "Blue" in m[-1]["text"], m)
    j.say("[clarify] Again")
    j.ui.press("button:Other")
    t2 = j.ui.settle()
    at = t2.by_id.get(t2.focus)
    if not j.check("Other puts the caret in its field", at and at.role == "field", at and at.line()): j.ui.press("field:Type a custom answer...")
    j.ui.type("Green")
    j.ui.settle()
    j.ui.press("button:Confirm")
    j.until("words of one's own reach the agent too", lambda: "Green" in j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'assistant' ORDER BY created_at", t["id"])[-1]["text"])


@journey("Conversation")
def pictures_and_drafts(j):
    """A draft survives leaving the thread, and a file goes along with the message."""
    t = j.thread("Hello")
    j.turn(t["id"])
    j.write("Half a thought")
    j.ui.press("button:New thread")
    j.ui.press("button:" + t["title"])
    j.ui.key("Enter") if j.ui.press(j.COMPOSER) else None
    j.shows("Echo: Half a thought", called="the draft was still there")
    path = j.run.dir + "/work/list.txt"
    with open(path, "w") as f: f.write("one\ntwo\n")
    j.ui.pick(path)
    j.ui.press("button:Attach files")
    j.shows("list.txt", called="the picked file is attached")
    j.say("Read this")
    j.until("the file is stored", lambda: [a for a in j.run.sql("SELECT * FROM attachments") if "list.txt" in str(a)])
    j.shows("Echo: Read this")
