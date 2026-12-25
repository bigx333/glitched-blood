"""Drive: files with versions, memory, skills and MCP servers."""
import glob, json
from journeys_runner import journey
from features.panes import LINES, try_editor


@journey("Drive")
def memory_topic(j):
    w = j.ui
    w.press("button:Drive")
    w.press("button:~Memory (")
    w.press("button:New Topic")
    w.fill("field:Title", "Deployment rules")
    w.fill("field:Description", "Production release checklist")
    w.press("field:~Write memory notes") if w.has("field:~Write memory notes") else w.press("box=source")
    w.key("CmdOrCtrl+A")
    w.type("## Release Gate\n\n- Run race tests before tagging.\n")
    j.shows("Release Gate", called="the preview follows")
    j.check("nothing is on the disk yet", not glob.glob(j.run.data + "/memory/**/*.md", recursive=True))
    w.press("button:Save")
    files = j.until("Save writes a file", lambda: [f for f in glob.glob(j.run.data + "/memory/**/*.md", recursive=True) if "Deployment rules" in open(f).read()])
    if files: j.check("with its text", "Run race tests before tagging." in open(files[0]).read(), open(files[0]).read())
    j.check("an agent finds it over MCP", "Deployment rules" in json.dumps(j.run.mcp("memory_list")))
    w.press("button:Forget")
    j.shows("Undo / Restore", called="a topic just forgotten offers to come back")
    forgotten = lambda: [t for t in json.loads(j.run.mcp("memory_list", {"includeForgotten": True})["result"]["content"][0]["text"])["result"]["topics"] if t.get("forgotten")]
    j.until("the daemon has it as forgotten", forgotten)
    j.check("agents no longer see it", "Deployment rules" not in json.dumps(j.run.mcp("memory_list")))
    j.restart()
    w = j.ui
    w.press("button:Drive")
    w.press("button:~Memory (")
    j.check("after a restart it stays out of the list", not w.has("~Deployment rules"))
    w.press("button:Show forgotten") if w.has("button:Show forgotten") else w.press("button:Toggle selection")
    j.shows("Deployment rules", called="Show forgotten lists it")
    w.press("~Deployment rules")
    w.press("button:Undo / Restore")
    j.shows("=button:Forget", called="and it can be restored")
    j.until("for the daemon too", lambda: not forgotten())


@journey("Drive")
def volume_and_versions(j):
    w = j.ui
    w.press("button:Drive")
    w.press("button:New Volume")
    j.picture("new volume")
    name = next((n for n in w.settle().nodes if n.role == "field" and n.x > 300), None)
    if not j.check("the dialog has a field for the name", name): return
    w.fill(name, "notes")
    w.press("button:Create")
    j.until("the volume is stored", lambda: [v for v in j.run.sql("SELECT * FROM drive_volumes") if "notes" in str(v)])
    w.press("button:New File")
    w.fill("field:path/to/file.md", "long.txt")
    w.press("button:Create File")
    j.until("the file is stored", lambda: j.run.sql("SELECT * FROM drive_entries WHERE path LIKE '%long.txt'"))
    j.picture("new file")
    editor = max((n for n in w.settle().nodes if n.label == "Code editor" and n.h > 200), key=lambda n: n.w * n.h, default=None)
    if not j.check("its editor is there", editor): return
    w.click(editor.x + 80, editor.y + 20)
    w.copy(LINES.decode())
    w.key("Cmd+A")
    w.key("Cmd+V")
    w.press("button:Save Version")
    j.until("Save Version stores the text", lambda: any(v["size"] == len(LINES) for v in j.run.sql("SELECT size FROM drive_entries WHERE path LIKE '%long.txt'")))
    try_editor(j, editor)


def drive_with(j, **files):
    """A volume with these files, open in Drive."""
    v = j.run.call("drive.volumeCreate", scope="user", name="Notes")["id"]
    for name, text in files.items(): j.run.call("drive.write", volumeId=v, path=name + ".md", content=text)
    j.ui.press("button:Drive")
    j.ui.wait("Save Version")
    return v


def write_at_end(j, text):
    editor = max((n for n in j.ui.settle().nodes if n.label == "Code editor" and n.h > 200), key=lambda n: n.w * n.h)
    j.ui.click(editor.x + 80, editor.y + 20)
    j.ui.key("Cmd+Down")
    j.ui.type(text)
    j.ui.wait("Modified")


@journey("Drive")
def unsaved_edits_are_asked_about(j):
    w = j.ui
    v = drive_with(j, a="one", b="two")
    stored = lambda name: j.run.call("drive.read", volumeId=v, path=name + ".md")["content"]
    w.press("a.md")
    w.press("b.md")
    j.check("without edits nothing asks", not w.has("text:~Save changes to"))
    w.press("a.md")
    write_at_end(j, " more")
    w.press("b.md")
    j.shows('Save changes to "a.md"?', called="another file asks first")
    j.picture("the question")
    w.press("button:Cancel")
    j.check("Cancel stays at the file, with what was typed", w.has("Modified") and not w.has("text:~Save changes to") and stored("a") == "one")
    w.press("b.md")
    w.wait("Save changes to")
    w.key("Enter")
    j.until("Return saves it", lambda: stored("a") == "one more")
    w.wait("Save changes to", gone=True)
    write_at_end(j, " less")
    w.press("button:Threads")
    j.shows('Save changes to "b.md"?', called="another page asks, about the file that was chosen")
    w.press("button:Discard")
    w.wait("Save changes to", gone=True)
    j.check("Discard goes there and saves nothing", not w.has("Save Version") and stored("b") == "two")
    w.press("button:Drive")
    w.press("b.md")
    j.check("the edits are gone", not w.has("Modified"))
    write_at_end(j, " last")
    w.event(10)
    j.shows('Save changes to "b.md"?', called="quitting asks")
    w.press("button:Cancel")
    j.check("Cancel doesn't quit", w.has("Modified"))
    w.event(10)
    w.wait("Save changes to")
    try: w.press("button:Save", settle=False)
    except OSError: pass
    j.until("Save saves it", lambda: stored("b") == "two last")
    j.until("and then the app quits", lambda: j.run.has_quit())
    j.restart()
    j.check("it opens again without a question", not j.ui.has("text:~Save changes to"))


@journey("Drive")
def somebody_else_changed_it_too(j):
    w = j.ui
    v = drive_with(j, a="one")
    read = lambda name: j.run.call("drive.read", volumeId=v, path=name)["content"]
    theirs = lambda text: j.run.call("drive.write", volumeId=v, path="a.md", content=text, message="Drive sync from thread thr_none turn 1")
    write_at_end(j, " mine")
    theirs("theirs")
    w.press("button:Save Version")
    j.shows('"a.md" has changed since you opened it', called="Save asks when somebody else has saved the file")
    j.shows("An agent saved it", called="and says who")
    j.picture("changed meanwhile")
    j.check("nothing is replaced yet", read("a.md") == "theirs")
    w.press("button:Keep Both")
    j.until("Keep Both saves the text beside the other", lambda: "a-2.md" in [e["path"] for e in j.run.call("drive.tree", volumeId=v)["entries"]])
    j.check("both are there", (read("a.md"), read("a-2.md")) == ("theirs", "one mine"), (read("a.md"), read("a-2.md")))
    w.press("a.md")
    write_at_end(j, " and mine")
    theirs("theirs again")
    w.press("button:Save Version")
    w.wait("has changed since")
    w.press("button:Replace")
    j.until("Replace puts the text in its place", lambda: read("a.md") == "theirs and mine")
    j.check("and the history keeps the other", "theirs again" in [j.run.call("drive.read", volumeId=v, path="a.md", version=n["version"])["content"] for n in j.run.call("drive.versions", id=v)["versions"] if n["version"] > 3])

    t = j.run.call("memory.save", scope="user", file="rules.md", title="Rules", body="one")
    w.press("button:~Memory (")
    w.press("~Rules")
    w.fill("field:Description", "Mine")
    j.run.call("memory.save", id=t["id"], scope="user", file="rules.md", title="Rules", description="Theirs", body="two")
    w.press("button:Save")
    j.shows('"Rules" has changed since you opened it', called="so does a topic")
    w.press("button:Keep Both")
    about = lambda: sorted((x["title"], x.get("description")) for x in j.run.call("memory.list")["topics"])
    j.until("both topics are kept", lambda: about() == [("Rules", "Theirs"), ("Rules (my version)", "Mine")])


@journey("Drive")
def a_new_topic_is_for_the_project_the_user_chooses(j):
    ids = {n: j.run.call("project.create", name=n, rootPath=j.run.seed_repo(n))["id"] for n in ("alpha", "beta")}
    w = j.ui
    w.press("button:Drive")
    w.press("button:~Memory (")
    w.press("button:Project")
    w.press("button:New Topic")
    now = next((n.label for n in w.settle().nodes if n.label.startswith("Project: ")), "")
    if not j.check("a new topic says for which project it is", now in ("Project: alpha", "Project: beta"), now): return
    other = "beta" if now.endswith("alpha") else "alpha"
    w.press("button:" + now)
    j.picture("choosing a project")
    w.press("button:" + other)
    j.shows(f"=button:Project: {other}", called="another one can be chosen")
    w.fill("field:Title", "Release rules")
    w.press("button:Save")
    j.until("it is saved for that project", lambda: [t for t in j.run.call("memory.list")["topics"] if t["title"] == "Release rules" and t.get("projectId") == ids[other]])
    j.shows(f"Project ({other})", called="then the page says whose it is")
    j.check("and it stays there", not w.has("button:~Project: "))
