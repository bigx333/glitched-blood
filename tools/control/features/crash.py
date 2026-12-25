"""The daemon crashes: it is killed, as when the system runs out of memory, and gets no chance to tidy up."""
import os, signal, time
import run as runs
from journeys_runner import journey


@journey("Conversation", daemons=("ours",))
def the_daemon_is_killed_while_a_reply_streams(j):
    """The app went on dialling the dead daemon, whose files said where it had been, until the app was started again (original bug 138)."""
    t = j.thread("[hang] Tell me a long story")
    j.shows("Working on it")
    old, app = j.run.status().get("pid"), j.run.state["gui_pid"]
    # Only this run's own: the number is checked again just before.
    if not (old and old == j.run.state["daemon_pid"] and runs.alive(old, j.run.data)): raise runs.Error(f"the daemon isn't this run's own: {old}")
    os.kill(old, signal.SIGKILL)
    began = time.time()

    def another():
        s = j.run.status()
        return s.get("ready") and s.get("pid") not in (None, old) and s["pid"]
    new = j.until("another daemon runs, without a restart of the app", another, limit=25)
    if not new: return
    # The run stops the one it knows at the end.
    j.run.state["daemon_pid"] = new
    j.run.save()
    j.check("within seconds", time.time() - began < 15, f"{time.time() - began:.1f} s")
    j.check("the app is the same", runs.alive(app, j.run.data) and j.run.state["gui_pid"] == app)

    j.turn(t["id"], "aborted")
    # Nothing came after it, so nothing but the pause itself had it stored (original bug 139).
    j.equal("what was on the screen is still there", j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'assistant'", t["id"])[0]["text"].strip(), "Working on it")
    j.shows("Stopped", limit=15, called="the chat says that the reply was stopped")
    j.shows("Reconnecting", gone=True, limit=15, called="and no longer that it is reconnecting")
    row = j.run.sql("SELECT status, active_run_id FROM threads WHERE id = ?", t["id"])[0]
    j.equal("the thread waits for nothing", (row["status"], row["active_run_id"]), ("idle", ""))

    j.say("Are you there?")
    j.shows("Echo: Are you there?", limit=15, called="the next message is answered")
    j.turn(t["id"])
    j.equal("one daemon runs", j.run.status().get("pid"), new)
