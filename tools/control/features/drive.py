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
