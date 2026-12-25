"""Drive: files with versions, memory, skills and MCP servers."""
import glob, json
from journeys_runner import journey


@journey("Drive", original="forgotten topics are never loaded, so they can't be shown or restored")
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
    w.press("button:Show forgotten") if w.has("button:Show forgotten") else w.press("button:Toggle selection")
    j.shows("Forgotten")
    w.press("button:Undo / Restore")
    j.shows("=button:Forget", called="a forgotten topic comes back")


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
    j.picture("new file")
