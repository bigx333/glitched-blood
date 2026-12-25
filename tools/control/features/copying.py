"""Text that is pasted, copied and linked: what arrives is what was there (270 to 275 in docs/original-bugs.md)."""
import re
from journeys_runner import journey
from features.panes import LINES, in_project


@journey("Conversation")
def text_pasted_copied_and_linked(j):
    w = j.ui
    # The second fence isn't typed: within a block it would be a line of the code.
    _, t = in_project(j, "See [the notes](long.txt:300) and\n\n```sh\necho one", {"long.txt": LINES[:20000]})
    j.shows("Echo: See", called="the answer is there")

    # A `>` pasted within a line is a character, not a quote.
    j.write("echo hi ")
    w.copy("> out.txt")
    w.key("cmd+v")
    w.key("Enter")
    j.until("a pasted > reaches the agent", lambda: "echo hi > out.txt" in [m["text"] for m in j.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'user'", t["id"])])
    j.turn(t["id"])

    # The button gives the command without the Enter after it.
    w.press("button:Copy code")
    j.equal("the Copy button copies the command alone", w.clipboard(), "echo one")

    code = w.one("group:~Code, sh")
    w.click(code.x + 30, code.y + code.h - 14)
    w.key("cmd+a")
    w.key("cmd+c")
    j.equal("Select All takes the whole message", w.clipboard(), "See the notes and\n\necho one")
    w.key("cmd+shift+c")
    j.equal("and as Markdown, with its link and its fences", w.clipboard(), "See [the notes](long.txt:300) and\n\n```sh\necho one\n```")

    w.press("button:the notes")
    j.check("a linked file opens", w.has("button:Close long.txt"))
    text = w.one("field:Code editor")
    w.click(text.x + 200, text.y + text.h / 2)
    w.key("shift+Down")
    w.key("cmd+c")
    line = w.clipboard()
    j.check("at its line", re.search(r"line (2[89]|3[01])\d\b", line), line)
