"""A chat that outgrows its page, loses its hub or gets an answer it can't show at once."""
import json, os, re, select, socket, sqlite3, threading, time
from journeys_runner import journey


class Line:
    """Stands between the app and its daemon, and can be cut. The daemon goes on meanwhile."""

    def __init__(self, run):
        self.file = run.data + "/daemon.json"
        self.to = run.state["port"]
        self.whole, self.open, self.here = True, [], socket.create_server(("127.0.0.1", 0))
        with open(self.file) as f: self.was = f.read()
        now = self.was.replace(str(self.to), str(self.here.getsockname()[1]))
        with open(self.file, "w") as f: f.write(now)
        threading.Thread(target=self._take, daemon=True).start()

    def _take(self):
        while True:
            try: a, _ = self.here.accept()
            except OSError: return
            if not self.whole: a.close(); continue
            b = socket.create_connection(("127.0.0.1", self.to))
            self.open.append((a, b))
            threading.Thread(target=self._carry, args=(a, b), daemon=True).start()

    def _carry(self, a, b):
        try:
            while True:
                for s in select.select([a, b], [], [])[0]:
                    got = s.recv(1 << 16)
                    if not got: return
                    (b if s is a else a).sendall(got)
        except (OSError, ValueError): pass
        finally: self._end(a, b)

    def _end(self, *all):
        for s in all:
            try: s.shutdown(socket.SHUT_RDWR)
            except OSError: pass
            s.close()

    def cut(self):
        self.whole = False
        for pair in self.open: self._end(*pair)
        self.open = []

    def mend(self): self.whole = True

    def gone(self):
        self.cut()
        self.here.close()
        with open(self.file, "w") as f: f.write(self.was)


def through_a_line(j):
    """Opens the app again, now with a line that can be cut."""
    j.run.stop_gui()
    line = Line(j.run)
    before = j.ui
    j.run.start_gui()
    j.ui = j.run.ui
    j.ui.compare, j.ui.late = before.compare, before.late
    return line


def seen(j, *texts):
    """How often the chat has each of these, from the top down."""
    return [n.label for n in sorted(j.ui.settle().nodes, key=lambda n: n.y) if n.role == "group" and n.label in texts]


def told(j, perl):
    """Changes the lines of the fake Claude on their way to the hub, for what no tag makes it say."""
    fake, bin = os.readlink(j.run.dir + "/bin/claude"), j.run.dir + "/bin"
    os.mkdir(bin + "/real")
    os.symlink(fake, bin + "/real/claude")
    os.unlink(bin + "/claude")
    with open(j.run.dir + "/told.pl", "w") as f: f.write("$| = 1;\nwhile (<STDIN>) {\n" + perl + "\nprint; }\n")
    with open(bin + "/claude", "w") as f: f.write(f"#!/bin/sh\n{bin}/real/claude \"$@\" | /usr/bin/perl {j.run.dir}/told.pl\n")
    os.chmod(bin + "/claude", 0o755)


def lengthen(j, thread, turns):
    """Puts earlier turns before those of the thread, as if they had been had. Gives the ids of the questions."""
    j.run.stop_gui()
    j.run.stop_daemon()
    db = sqlite3.connect(j.run.data + "/nova.sqlite")
    db.row_factory = sqlite3.Row
    rows = [dict(r) for r in db.execute("SELECT * FROM messages WHERE thread_id = ? ORDER BY created_at, rowid LIMIT 2", (thread,))]
    start, step, ids = rows[0]["created_at"], 60 * 1000 * (1 if rows[0]["created_at"] < 10 ** 14 else 10 ** 6), []
    for i in range(turns):
        for k, r in enumerate(rows):
            r = {**r, "id": f"{r['id']}_{i:04d}", "run_id": "", "parent_id": "", "text": f"Question {i}" if k == 0 else f"Answer {i}", "created_at": start - (turns - i) * step + k * step // 4}
            r["updated_at"] = r["created_at"]
            if r["version_group_id"]: r["version_group_id"] = r["id"]
            db.execute(f"INSERT INTO messages ({', '.join(r)}) VALUES ({', '.join('?' * len(r))})", list(r.values()))
            if k == 0: ids.append(r["id"])
    db.commit()
    db.close()
    j.run.start_daemon()
    before = j.ui
    j.run.start_gui()
    j.ui = j.run.ui
    j.ui.compare, j.ui.late = before.compare, before.late
    return ids


@journey("Conversation", daemons=("ours",))
def lost_while_a_reply_streams(j):
    """What came while the connection was away was missing when one came back to the chat."""
    line = through_a_line(j)
    try:
        t = j.thread("One")
        j.turn(t["id"])
        j.say("[gate:a] Two")
        j.shows("At gate a.", called="the reply has begun")
        line.cut()
        j.ui.press("button:New thread")
        j.run.open_gate("a")
        j.turn(t["id"])
        j.run.call("message.send", threadId=t["id"], text="Three", delivery="auto")
        j.until("another device's question is answered meanwhile", lambda: [m for m in j.run.sql("SELECT text, status FROM messages WHERE thread_id = ?", t["id"]) if m["text"] == "Echo: Three" and m["status"] == "complete"])
        line.mend()
        j.ui.press("button:" + t["title"])
        j.shows("Echo: Three", limit=25, called="the chat has what came while it was away")
        all = ("One", "Echo: One", "[gate:a] Two", "At gate a. Passed.", "At gate a.", "Three", "Echo: Three")
        j.equal("every message is there, once and in order", seen(j, *all), [x for x in all if x != "At gate a."])
        j.shows("Thinking", gone=True, called="and nothing says that it still works")
        j.say("Four")
        j.shows("Echo: Four", called="the conversation goes on")
    finally: line.gone()


@journey("Conversation", daemons=("ours",))
def lost_and_back_in_the_open_chat(j):
    """The same with the chat open all the time, and a reply that still streams as the connection comes back."""
    line = through_a_line(j)
    try:
        t = j.thread("One")
        j.turn(t["id"])
        j.say("[gate:b] Two")
        j.shows("At gate b.")
        line.cut()
        time.sleep(1)
        j.check("what was said until then stays", "At gate b." in j.ui.tree().text())
        line.mend()
        j.until("the app is back", lambda: line.open, limit=25)
        j.run.open_gate("b")
        j.turn(t["id"])
        j.shows("At gate b. Passed.", limit=12, called="the rest of the reply arrives")
        all = ("One", "Echo: One", "[gate:b] Two", "At gate b. Passed.", "At gate b.")
        j.equal("every message is there, once and in order", seen(j, *all), list(all[:-1]))
    finally: line.gone()


@journey("Conversation", daemons=("ours",))
def a_long_output_in_full(j):
    """Bug 143 of the original: `Load full output` gave the first part and called it all."""
    log = "".join(f"line {i:06d} of the log\\\\n" for i in range(1, 5001))  # 115 KB: the original stopped at 64
    with open(j.run.dir + "/log", "w") as f: f.write(log.replace("\\\\", "\\"))
    told(j, f'''if (/"content":"hello\\\\n"/) {{ open(F, "{j.run.dir}/log"); local $/; my $l = <F>; s/"content":"hello\\\\n"/"content":"$l"/; }}''')
    t = j.thread("[tool] Read the log")
    j.turn(t["id"])
    j.ui.press("button:~3 tool actions")
    j.ui.press("button:Output Bash")
    j.check("a preview shows at first", "line 005000 of the log" in j.ui.settle().text() and "line 000001 of the log" not in j.ui.tree().text())
    j.ui.press("button:Load full output")
    j.shows("=button:Load full output", gone=True, called="nothing more is offered")
    def in_a_row(what, first=None, last=None):
        got = [int(x) for x in re.findall(r"line (\d{6}) of the log", j.ui.settle().text())]
        j.check(what, len(got) > 10 and got == list(range(got[0], got[0] + len(got))) and first in (None, got[0]) and last in (None, got[-1]), f"{len(got)} lines, {got[:2]} to {got[-2:]}")
        return got[0] if got else 0
    in_a_row("the end is there", last=5000)
    text = next(n for n in j.ui.tree().nodes if n.label == "line 005000 of the log")
    j.ui.click(text.x + 300, text.y)
    j.ui.key("Home")
    in_a_row("and the beginning", first=1)
    for _ in range(30): j.ui.event(6, 0, 0, -1200 * 16)
    j.check("and what is between, in order", 500 < in_a_row("no line is missing") < 4500)


@journey("Conversation", daemons=("ours",))
def a_link_far_back(j):
    """Bug 142 of the original: a link to a message from before the first page did nothing."""
    t = j.thread("Last question")
    j.turn(t["id"])
    ids = lengthen(j, t["id"], 260)
    u = j.thread(f"[there](thread:{t['id']}#{ids[7]}) and [nowhere](thread:{t['id']}#msg_gone)")
    j.turn(u["id"])
    link = lambda what: next(n for n in j.ui.settle().nodes if n.role in ("link", "button") and n.label == what)
    j.ui.press(link("there"))
    j.shows("Question 7", limit=12, called="the link loads as far back as its message")
    def on_screen(text): return [n for n in j.ui.settle().nodes if n.role == "group" and n.label == text and n.shows_at(*n.middle)]
    j.check("and goes there", on_screen("Question 7") and not on_screen("Last question"), [n.line() for n in on_screen("Last question")])
    j.ui.press("button:" + u["title"])
    j.ui.press(link("nowhere"))
    j.shows("Message not found", limit=12, called="a message that is gone is said to be")


@journey("Conversation", daemons=("ours",))
def many_messages_in_a_narrow_pane(j):
    """Bug 141 of the original: without the contents at the side, nothing offered the messages before the last 200."""
    t = j.thread("Last question")
    j.turn(t["id"])
    lengthen(j, t["id"], 260)
    j.ui.press("button:" + t["title"])
    j.shows("Echo: Last question")
    edge = j.ui.one("group:Resize tile panes")
    j.ui.drag(*edge.middle, edge.middle[0] - 150, edge.middle[1])
    chat = next(n for n in j.ui.settle().nodes if n.role == "group" and n.label == "Echo: Last question")
    room = next(n for n in chat.above() if n.role == "scroll")
    j.check("the pane is too narrow for the contents at its side", room.w < 600, room.line() + f" {room.w}")
    j.ui.click(chat.x + 200, chat.y + chat.h + 40)
    def at_top(text): j.ui.key("Home"); return j.ui.has("group:" + text)
    j.until("the chat begins with the last 200", lambda: at_top("Question 161"))
    for page, first in (("the second page", 61), ("the third", 0)):
        j.ui.press("button:Load earlier messages")
        j.until(f"{page} comes before them", lambda: at_top(f"Question {first}"), limit=12)
    j.shows("=button:Load earlier messages", gone=True, called="then there is nothing more to load")


@journey("Conversation", daemons=("ours",))
def a_chart_of_a_year(j):
    """A bar for each day: more than one drawing may hold."""
    told(j, f'''if (/echo hello/) {{ s/"name":"Bash"/"name":"mcp__nova__show_visual"/; }}
if (/"content":"hello\\\\n"/) {{ open(F, "{j.run.dir}/shown"); local $/; my $l = <F>; s/"content":"hello\\\\n"/"content":$l/; }}''')
    t = j.thread("Draw the year")
    j.turn(t["id"])
    spec = {"version": 1, "root": {"type": "column", "children": [{"type": "chart", "chartKind": "bar", "title": "Steps of a year", "categories": [f"Day {i}" for i in range(1, 366)], "height": 240, "series": [{"name": "Steps", "tone": "chart1", "values": [100] * 365}]}]}}
    got = j.run.mcp("show_visual", {"title": "A year", "spec": spec}, thread=t["id"])
    j.check("the hub takes it", "result" in got and not got["result"].get("isError"), got)
    with open(j.run.dir + "/shown", "w") as f: json.dump(got["result"]["content"][0]["text"], f)
    j.say("[tool] Show it")
    j.turn(t["id"])
    j.shows("Steps of a year", called="the chart is in the chat")
    title = next(n for n in j.ui.settle().nodes if n.label == "Steps of a year")
    room = next(n for n in title.above() if n.role == "scroll")
    path = f"{j.run.state['evidence']}/year.png"
    j.ui.shot(path)
    # All bars are as high as the first, so a line through them meets as many in every part of its width.
    title.x, title.y, title.w, title.h = room.x + 80, title.y + 140, room.w - 160, 4
    met = inked(j.ui.part(path, title), 8)
    j.check("its bars go on to the end of the year", min(met) > 0.7 * max(met) > 0.1, met)


def inked(bmp, parts):
    """How much of each part of a strip's width stands out from its darkest color."""
    start, wide, high, bits = (int.from_bytes(bmp[a:b], "little", signed=True) for a, b in ((10, 14), (18, 22), (22, 26), (28, 30)))
    step, row = bits // 8, (wide * bits + 31) // 32 * 4
    line = [sum(bmp[start + abs(high) // 2 * row + c * step + k] for k in range(3)) for c in range(wide)]
    ground, n = min(line), wide // parts
    return [round(sum(v > ground + 60 for v in line[i * n:(i + 1) * n]) / n, 2) for i in range(parts)]


@journey("Conversation", daemons=("ours",))
def cancel_refused(j):
    """A run that couldn't be stopped looked stopped."""
    # Cancel stands beside a subagent at work.
    told(j, """if (/Working on it/) { $_ = '{"type":"assistant","session_id":"s","message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_sub","name":"Task","input":{"description":"Look around","prompt":"Look"}}]}}' . "\\n"; }""")
    line = through_a_line(j)
    try:
        t = j.thread("[hang] Wait")
        j.shows("=button:Cancel active run")
        line.cut()
        j.ui.press("button:Cancel active run", settle=False)
        j.shows("The run may still be going", limit=25, called="the app says that it couldn't stop it")
        line.mend()
        j.equal("the run goes on", j.run.sql("SELECT status FROM runs WHERE thread_id = ?", t["id"])[-1]["status"], "running")
        j.shows("=button:Cancel active run", limit=25, called="and can be cancelled again")
        j.until("the app is back", lambda: line.open, limit=25)
        j.ui.settle()
        j.ui.press("button:Cancel active run")
        j.turn(t["id"], "interrupted")
    finally: line.gone()
