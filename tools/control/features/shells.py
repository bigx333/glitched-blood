"""Shells take the keys at once, end with their tab, and come back when they were left
(docs/original-bugs.md, 180 and 264). What a shell shows isn't in the accessibility tree, so its commands leave files."""
import os
from journeys_runner import journey
from features.panes import folder, in_project


def said(j, t, name):
    try:
        with open(f"{folder(t, j)}/{name}") as f: return f.read().strip()
    except FileNotFoundError: return ""


def runs(pid):
    try: os.kill(int(pid), 0); return True
    except ProcessLookupError: return False


def command(j, text):
    j.ui.type(text)
    j.ui.key("Enter")


def shell(j, t, name, called="a shell takes the keys"):
    """Has the shell with the keys write its process, and gives that."""
    command(j, f"echo $$ > {name}")
    return j.until(called, lambda: said(j, t, name), limit=12)


def sleeper(j, t):
    command(j, "sh -c 'echo $$ > job; exec sleep 300'")
    return j.until("a command runs in it", lambda: said(j, t, "job"))


@journey("Shells", daemons=("ours",))
def closing_a_tab_ends_its_shell(j):
    _, t = in_project(j, "Hello")
    j.ui.key("Cmd+J")
    pid = shell(j, t, "first", "what is typed right after Command J reaches the shell")
    job = pid and sleeper(j, t)
    if not job: return
    j.ui.press("button:Close Shell")
    j.shows("Close the shell?", called="closing the tab asks first")
    j.shows("sleep is still running in this shell and ends too.", called="and names what runs")
    j.ui.press("button:Cancel")
    j.ui.settle()
    j.check("Cancel leaves the shell and its tab", runs(pid) and runs(job) and j.ui.has("button:Close Shell"))
    j.ui.press("button:Close Shell")
    j.ui.press("button:End it")
    j.until("then both end", lambda: not runs(pid) and not runs(job))
    j.shows("button:Close Shell", gone=True, called="and the tab goes")
    j.ui.key("Cmd+J")
    idle = shell(j, t, "second", "the next one is a new shell")
    if not idle: return
    j.check("and not the old one", idle != pid)
    j.ui.press("button:Close Shell")
    j.until("where nothing runs, it ends without a question", lambda: not runs(idle))
    j.check("really without one", not j.ui.has("Close the shell?"))


@journey("Shells", daemons=("ours",))
def program_that_ignores_a_hangup(j):
    """Some servers take a hangup for a wish to read their settings again."""
    _, t = in_project(j, "Hello")
    j.ui.key("Cmd+J")
    pid = shell(j, t, "first")
    if not pid: return
    command(j, "/bin/sh -c 'trap \"\" HUP; echo $$ > job; sleep 500; :'")
    job = j.until("it runs in front", lambda: said(j, t, "job"))
    if not job: return
    j.ui.press("button:Close Shell")
    j.shows("Close the shell?")
    j.ui.press("button:End it")
    j.until("it ends all the same, and the shell too", lambda: not runs(pid) and not runs(job))


@journey("Shells", daemons=("ours",))
def restarting_a_shell(j):
    _, t = in_project(j, "Hello")
    j.ui.key("Cmd+J")
    pid = shell(j, t, "first")
    job = pid and sleeper(j, t)
    if not job: return
    j.ui.press("button:Restart")
    j.shows("Restart the shell?", called="Restart asks when something runs")
    j.ui.press("button:End it")
    j.until("the old one ends", lambda: not runs(pid) and not runs(job))
    j.shows("Connected")
    j.ui.click(1150, 500)
    new = shell(j, t, "second", "a new one is in the same tab")
    j.check("with a process of its own", new and new != pid)


@journey("Shells", daemons=("ours",))
def shell_left_by_quitting_comes_back(j):
    _, t = in_project(j, "Hello")
    j.ui.key("Cmd+J")
    pid = shell(j, t, "first")
    if not pid: return
    command(j, "KEPT=yes")
    j.restart()
    j.check("quitting the app leaves the shell running", runs(pid))
    j.ui.press("button:" + t["title"])
    j.ui.settle()
    j.ui.key("Cmd+J")
    j.shows("Connected")
    j.ui.click(1150, 500)
    command(j, "echo $$ $KEPT > back")
    j.until("the thread's next Shell tab goes on with it", lambda: said(j, t, "back"))
    j.equal("with all it had", said(j, t, "back"), f"{pid} yes")


@journey("Shells", daemons=("ours",))
def deleting_a_thread_ends_its_shell(j):
    _, t = in_project(j, "Hello")
    j.ui.key("Cmd+J")
    pid = shell(j, t, "first")
    job = pid and sleeper(j, t)
    if not job: return
    j.run.call("thread.delete", id=t["id"])
    j.until("the shell and what ran in it end", lambda: not runs(pid) and not runs(job))
