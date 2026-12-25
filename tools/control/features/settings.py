"""Settings, and what of them survives a restart."""
import json, os, signal, subprocess, time

from journeys_runner import journey


def prefs(j): return j.run.sql("SELECT * FROM settings")


@journey("Settings")
def settings_survive_a_restart(j):
    w = j.ui
    w.press("button:Settings (⌘,)")
    before = str(prefs(j))
    w.press("switch:Toggle Suggest next prompt")
    w.press("button:Split")
    j.until("they are stored by the daemon", lambda: str(prefs(j)) != before)
    w.press("button:Appearance")
    j.check("the page for the theme opens", w.has("button:Light") and w.has("button:Dark"))
    w.press("button:Light")
    j.picture("light")
    j.restart()
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:General")
    j.check("the switch stays off", "checked" not in w.one("switch:Toggle Suggest next prompt").flags)
    j.check("the sidebar stays split", "selected" in w.one("button:Split").flags)
    w.press("button:Appearance")
    j.check("the window stays light", "selected" in w.one("button:Light").flags, w.one("button:Light").line())


@journey("Settings")
def every_settings_page_opens(j):
    w = j.ui
    w.press("button:Settings (⌘,)")
    for page in ("General", "Appearance", "Profile", "Notifications", "Shortcuts", "Models & providers", "Account pool", "Projects & setup", "Machines & sandboxes", "Import sessions",
                 "Instructions", "Threads", "Git & pull requests", "Issue states", "Usage & cost"):
        w.press("button:" + page)
        text = [n.label for n in w.tree().nodes if n.role in ("text", "heading") and n.x > 300 and n.y > 90]
        j.check(f"{page} shows something", len(text) > 3, text)
        j.picture("page " + page)
    w.fill("field:Search settings...", "worktree")
    j.check("the search narrows the list", not w.has("button:Shortcuts") or w.has("button:General"))
    w.press("button:Back to Workspace")
    j.check("and one gets back", w.has("What should we build?"))


@journey("Settings", daemons=("ours",))
def a_theme_of_ones_own_after_a_restart(j):
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:Appearance")
    w.press("button:Custom")
    w.fill("field:Custom theme name", "Deep Sea")
    w.fill("field:Accent hex", "#00aaff")
    w.fill("field:Background hex", "#001122")
    w.press("button:Apply & Save")
    j.until("the daemon has the theme", lambda: "Deep Sea" in str(prefs(j)))
    w.press("button:Rose Quartz")
    j.until("another one is in use", lambda: "rose-quartz" in str(prefs(j)))
    j.restart()
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:Appearance")
    w.press("button:Custom")
    j.equal("its name is there again", w.one("field:Custom theme name").value, "Deep Sea")
    j.equal("and its colors", (w.one("field:Accent hex").value, w.one("field:Background hex").value), ("#00aaff", "#001122"))
    w.press("button:Apply & Save")
    j.until("it is in use again", lambda: "custom-deep-sea" in str([x for x in prefs(j) if "activeThemeId" in str(x)]))
    j.picture("deep sea")


@journey("Settings", daemons=("ours",))
def boats_organization_survives_a_restart(j):
    def org(): return json.load(open(j.run.data + "/sandbox-secrets.json"))["boat"].get("org")
    j.run.call("sandbox.setCredentials", providerId="boat", extra={"org": "acme-team"})
    j.restart()
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:Machines & sandboxes")
    w.press("button:Sign in to boat.dev")
    w.press("button:Advanced")
    j.equal("the organization shows", w.one("field:boat.dev organization").value, "acme-team")
    w.fill("field:boat.dev base URL", "https://boat.invalid")
    w.press("button:Save boat.dev settings")
    j.shows("Boat settings saved")
    j.equal("saving another setting keeps it", org(), "acme-team")
    j.picture("boat")


@journey("Settings", daemons=("ours",))
def an_import_that_takes_long(j):
    n, lines = 4, 12000
    d = j.run.home + "/.claude/projects/-work-long"
    os.makedirs(d)
    for i in range(n):
        with open(f"{d}/long-{i}.jsonl", "w") as f:
            for k in range(lines):
                who = "assistant" if k % 2 else "user"
                f.write(json.dumps({"type": who, "uuid": f"m-{i}-{k}", "sessionId": f"long-{i}", "cwd": "/work/long", "timestamp": "2026-11-28T10:00:00Z", "message": {"role": who, "content": f"Long session {i}, line {k}. " + "words " * 40}}) + "\n")
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:Import sessions")
    j.shows(f"Long session {n - 1}, line 0.", limit=60)
    for i in range(n): w.press(f"key=row-claude:long-{i}/what/pick")
    w.press(f"button:Import Selected ({n})")
    daemon = j.run.state["daemon_pid"]
    time.sleep(0.5)
    os.kill(daemon, signal.SIGSTOP)  # so that it takes longer than the 15 s that used to end it, however fast the Mac is
    try: time.sleep(16)
    finally: os.kill(daemon, signal.SIGCONT)
    j.check("after 16 s it is still under way", not w.has("Import complete") and not w.has("Import failed"))
    j.shows("Import complete", limit=240)
    j.check("nothing says that it failed", not w.has("Import failed"))
    j.equal("each session is one thread", len(j.run.sql("SELECT id FROM threads")), n)
    j.equal("with all its messages", j.run.sql("SELECT count(*) AS n FROM messages")[0]["n"], n * lines)
    w.press("button:Scan Disk")
    j.shows("Imported", limit=60)


def answers(j, leave, title, still, nothing, stored, again):
    """Leaves edits with `leave` and answers Cancel, Discard and Save. `still` holds while they are there, `nothing`
    is what the daemon has before Save, `stored` holds after it, and `again` types them anew."""
    w = j.ui
    leave()
    j.shows(title, called=f"{title} is asked")
    j.picture(title)
    w.press("button:Cancel")
    w.wait("Save changes to", gone=True)
    j.check("Cancel stays, with what was typed", still() and nothing())
    leave()
    w.wait("Save changes to")
    w.press("button:Discard")
    w.wait("Save changes to", gone=True)
    j.check("Discard goes on and stores nothing", not still() and nothing())
    again()
    leave()
    w.wait("Save changes to")
    w.key("Enter")  # Save has the focus
    j.until("Save stores it", stored)
    w.wait("Save changes to", gone=True)
    j.check("and goes on", not still())


@journey("Settings", daemons=("ours",))
def typed_text_is_asked_about(j):
    w = j.ui
    def value(field):
        found = w.tree().find("field:" + field)
        return found[0].value if found else ""

    # A server that is being added, and another page.
    servers = lambda: [x["name"] for x in j.run.call("mcp.list")["servers"]]
    def half_a_server():
        j.page("Drive")
        w.press("button:~MCP Servers")
        w.fill("field:MCP Server name", "local-docs")
        w.fill("field:MCP Command", "npx")
    half_a_server()
    answers(j, lambda: j.page("Threads"), 'Save changes to "local-docs"?', lambda: value("MCP Command") == "npx", lambda: servers() == [], lambda: servers() == ["local-docs"], half_a_server)
    j.page("Drive")
    w.press("button:~MCP Servers")
    w.press("button:Delete")
    j.shows('Delete MCP server "local-docs"?', called="deleting it asks as well")
    j.picture("delete a server")
    w.press("button:Cancel")
    j.check("Cancel keeps it", servers() == ["local-docs"])
    w.press("button:Delete")
    w.wait("Delete MCP server")
    w.key("Enter")
    w.wait("Delete MCP server", gone=True)
    j.check("so does Return, as Cancel has the focus", servers() == ["local-docs"])
    w.press("button:Delete")
    w.wait("Delete MCP server")
    w.press("button:Delete")  # only the dialog can be reached now
    j.until("Delete deletes it", lambda: servers() == [])

    # A new file's dialog, closed with Escape.
    volume = j.run.call("drive.volumeCreate", scope="user", name="Notes")["id"]
    files = lambda: [e["path"] for e in j.run.call("drive.tree", volumeId=volume)["entries"]]
    w.press("button:~Files")
    def half_a_file():
        w.press("button:New File")
        w.fill("field:path/to/file.md", "plan.md")
    half_a_file()
    answers(j, lambda: w.key("Escape"), 'Save changes to "plan.md"?', lambda: value("path/to/file.md") == "plan.md", lambda: files() == [], lambda: files() == ["plan.md"], half_a_file)

    # A project's variable, and another page of Settings.
    project = j.run.call("project.create", name="alpha", rootPath=j.run.seed_repo("alpha"))["id"]
    keys = lambda: [x["key"] for x in j.run.call("project.envList", scope="project", scopeId=project)["vars"]]
    w.press("button:Settings (⌘,)")
    def half_a_variable():
        w.press("button:Projects & setup")
        if not w.has("field:Environment variable key"): w.press("button:alpha")
        w.fill("field:Environment variable key", "API_URL")
        w.fill("field:Environment variable value", "https://example.com")
    half_a_variable()
    answers(j, lambda: w.press("button:Appearance"), 'Save changes to "API_URL"?', lambda: value("Environment variable key") == "API_URL", lambda: keys() == [], lambda: keys() == ["API_URL"], half_a_variable)

    # Boat's dialog, closed with Escape.
    def org():
        try: return json.load(open(j.run.data + "/sandbox-secrets.json"))["boat"].get("org", "")
        except (FileNotFoundError, KeyError): return ""
    def half_an_organization():
        w.press("button:Machines & sandboxes")
        w.press("button:Sign in to boat.dev")
        w.press("button:Advanced")
        w.fill("field:boat.dev organization", "acme-team")
    half_an_organization()
    answers(j, lambda: w.key("Escape"), 'Save changes to "boat.dev settings"?', lambda: value("boat.dev organization") == "acme-team", lambda: org() == "", lambda: org() == "acme-team", half_an_organization)

    # Quitting.
    name = lambda: j.run.call("settings.get").get("userName", "")
    w.press("button:Profile")
    before = name()
    w.fill("field:Display / Git Name", "Ada")
    w.event(10)
    j.shows('Save changes to "Profile"?', called="quitting asks")
    j.picture("quitting")
    w.press("button:Cancel")
    j.check("Cancel doesn't quit", value("Display / Git Name") == "Ada" and name() == before and not j.run.has_quit())
    w.event(10)
    w.wait("Save changes to")
    try: w.press("button:Discard", settle=False)
    except OSError: pass
    j.until("Discard quits", lambda: j.run.has_quit())
    j.equal("and stores nothing", name(), before)
    j.restart()
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:Profile")
    w.fill("field:Display / Git Name", "Ada")
    w.event(10)
    w.wait("Save changes to")
    try: w.key("Enter", settle=False)
    except OSError: pass
    j.until("Save stores it", lambda: name() == "Ada")
    j.until("and then quits", lambda: j.run.has_quit())
    j.restart()
    j.check("it opens again without a question", not j.ui.has("text:~Save changes to"))

    # A new issue whose dialog was closed.
    w = j.ui
    issues = lambda: [r["title"] for r in j.run.sql("SELECT title FROM issues")]
    j.page("Issues")
    w.press("button:New Issue")
    w.fill("field:Assignee (optional)", "Ada")
    w.key("Escape")
    w.event(10)
    j.shows('Discard "New issue"?', called="quitting asks about a new issue as well")
    j.check("without a title it can't be saved", not w.has("button:Save") and w.has("button:Discard"))
    j.picture("only discard")
    w.press("button:Cancel")
    w.press("button:New Issue")
    w.fill("field:Issue title...", "Half an issue")
    w.key("Escape")
    w.event(10)
    w.wait('Save changes to "Half an issue"?')
    try: w.key("Enter", settle=False)
    except OSError: pass
    j.until("with one, Save makes it", lambda: issues() == ["Half an issue"])
    j.until("and then quits", lambda: j.run.has_quit())
    j.restart()
    j.page("Issues")
    j.shows("Half an issue", called="it is there the next time")


@journey("Settings", daemons=("ours",))
def quitting_with_agents_at_work(j):
    alerts = lambda: [a for a in j.run.asked("alert") if "still in progress" in a["title"]]
    j.thread("[hang] Wait")
    j.shows("Working")
    j.ui.reply(16 + 1)  # the second button, with the box checked
    j.ui.event(10)
    j.until("the app quits", lambda: j.run.has_quit())
    j.check("the question says where to change it", alerts() and "Settings > General" in alerts()[-1]["detail"], alerts())
    j.restart()
    w = j.ui
    switch = "switch:Toggle Keep running in background"
    w.press("button:Settings (⌘,)")
    w.press("button:General")
    j.check("the switch shows it", "checked" in w.one(switch).flags, w.one(switch).line())
    j.picture("keep running")
    n = len(alerts())
    w.event(10)
    j.until("now it quits without asking", lambda: j.run.has_quit())
    j.equal("nothing was asked", len(alerts()), n)
    j.equal("the agent goes on", j.run.sql("SELECT status FROM runs ORDER BY rowid")[-1]["status"], "running")
    j.restart()
    w = j.ui
    w.press("button:Settings (⌘,)")
    w.press("button:General")
    w.press(switch)
    j.check("it is off", "checked" not in w.one(switch).flags, w.one(switch).line())
    w.reply(2)
    w.event(10)
    j.until("quitting asks again", lambda: len(alerts()) == n + 1)
    j.check("and Cancel stays", not j.run.has_quit())


@journey("Settings", daemons=("ours",))
def a_prefix_and_an_author_of_ones_own(j):
    w = j.ui
    repo = j.run.seed_repo("alpha")
    j.run.git(repo, "branch", "ada")
    config = j.run.home + "/.gitconfig"
    text = open(config).read()
    with open(config, "w") as f: f.write(text.replace("\tname = Nova Tester\n\temail = tester@example.com\n", ""))
    project = j.run.call("project.create", name="alpha", rootPath=repo)["id"]
    def prefix(text):
        w.press("button:Settings (⌘,)") if w.has("button:Settings (⌘,)") else None
        w.press("button:Git & pull requests")
        w.fill("field:Branch prefix", text)
        w.press("button:Save Git Settings")
    def branch(title): return j.run.call("thread.create", projectId=project, title=title, worktreeMode="worktree")["branch"]
    j.equal("as it was", branch("one"), "glitched-nova/one")
    prefix("my feat/")
    j.shows("A branch name can't have spaces.", called="an impossible prefix is refused in the field")
    j.picture("an impossible prefix")
    j.equal("and nothing is saved", j.run.call("settings.get").get("branchPrefix", ""), "")
    prefix("feat/")
    j.until("one that can be is saved", lambda: j.run.call("settings.get").get("branchPrefix") == "feat/")
    j.equal("new branches begin with it", branch("two"), "feat/two")
    prefix("ada/")
    j.until("another is saved", lambda: j.run.call("settings.get").get("branchPrefix") == "ada/")
    j.equal("one that clashes with a branch falls back", branch("three"), "glitched-nova/three")

    w.press("button:Profile")
    w.fill("field:Display / Git Name", "Ada Lovelace")
    w.fill("field:Git Email", "ada@example.com")
    w.press("button:Save")
    j.until("name and address are saved", lambda: j.run.call("settings.get").get("userEmail") == "ada@example.com")
    def author(name):
        at = j.run.sql("SELECT path FROM worktrees WHERE path LIKE ?", "%/" + name)[0]["path"]
        with open(at + "/new.txt", "a") as f: f.write("x\n")
        j.run.call("git.commit", worktreePath=at, message="Mine")
        return j.run.git(at, "log", "-n1", "--format=%an <%ae>").strip()
    j.equal("a commit is theirs where git knows nobody", author("one"), "Ada Lovelace <ada@example.com>")
    with open(config, "w") as f: f.write(text)
    j.equal("and git's own where it does", author("two"), "Nova Tester <tester@example.com>")


@journey("Settings", daemons=("ours",))
def signed_commits(j):
    w = j.ui
    repo, config = j.run.seed_repo("alpha"), j.run.home + "/.gitconfig"
    plain = open(config).read()
    j.run.call("project.create", name="alpha", rootPath=repo)
    w.press("button:Settings (⌘,)")
    w.press("button:Git & pull requests")
    w.press("switch:Sign commits (GPG / SSH)")
    j.until("the switch is saved", lambda: j.run.call("settings.get").get("gitSign"))
    j.picture("sign commits")
    def commit(text):
        with open(repo + "/notes.txt", "a") as f: f.write(text + "\n")
        try: return j.run.call("git.commit", worktreePath=repo, message=text)["sha"]
        except Exception as e: return str(e)
    head = lambda: j.run.git(repo, "rev-parse", "HEAD")
    was = head()
    said = commit("without GnuPG")
    j.check("without a program or a key it fails, and says so", "Nothing was committed" in said and head() == was, said)
    for name, words in (("open", ""), ("locked", "a secret")): subprocess.run(["/usr/bin/ssh-keygen", "-q", "-t", "ed25519", "-N", words, "-C", "test", "-f", f"{j.run.home}/{name}"], check=True)
    with open(config, "w") as f: f.write(plain + f"[gpg]\n\tformat = ssh\n[user]\n\tsigningkey = {j.run.home}/locked\n")
    said = commit("locked")
    j.check("a passphrase it can't ask for is said", "has a passphrase" in said and head() == was, said)
    with open(config, "w") as f: f.write(plain + f"[gpg]\n\tformat = ssh\n[user]\n\tsigningkey = {j.run.home}/open\n")
    said = commit("signed")
    j.check("with a key it is signed", said == head() and "BEGIN SSH SIGNATURE" in j.run.git(repo, "cat-file", "commit", "HEAD"), said)
    w.press("switch:Sign commits (GPG / SSH)")
    j.until("off again", lambda: not j.run.call("settings.get").get("gitSign"))
    commit("plain")
    j.check("commits are as before", "SIGNATURE" not in j.run.git(repo, "cat-file", "commit", "HEAD") and j.run.git(repo, "log", "-n1", "--format=%s") == "plain")


@journey("Settings", daemons=("ours",))
def a_worktree_folder_of_ones_own(j):
    w = j.ui
    repo, trees = j.run.seed_repo("alpha"), j.run.dir + "/trees"
    project = j.run.call("project.create", name="alpha", rootPath=repo)["id"]
    def thread(title): return j.run.call("thread.create", projectId=project, title=title, worktreeMode="worktree", providerId="claude", modelId="sonnet")
    saved = lambda: j.run.call("settings.get").get("worktreeFolder", "")
    old = thread("one")
    j.check("it began in the usual folder", old["worktreePath"].endswith("/worktrees/alpha/one"), old["worktreePath"])
    w.press("button:Settings (⌘,)")
    w.press("button:Machines & sandboxes")
    w.fill("field:Worktree folder", repo + "/trees")
    w.press("button:Save folders")
    j.shows("is in the repository", called="a folder in a repository is refused")
    j.picture("refused")
    j.check("nothing is saved or made", saved() == "" and not os.path.exists(repo + "/trees"))
    w.fill("field:Worktree folder", trees)
    w.press("button:Save folders")
    j.until("another is saved", lambda: saved() == trees)
    new = thread("two")
    j.check("a new thread works there", os.path.realpath(new["worktreePath"]) == os.path.realpath(trees + "/alpha/two"), new["worktreePath"])
    for t in (old, new):
        j.run.call("message.send", threadId=t["id"], text="[tool] Edit it")
        j.turn(t["id"])
        j.check("its agent changes its own files", "edited by claude" in open(t["worktreePath"] + "/notes.txt").read(), t["worktreePath"])
    j.check("and the project's own stay", "edited by claude" not in open(repo + "/notes.txt").read())
    j.restart()
    j.check("after a restart too", "/trees/alpha/three" in thread("three")["worktreePath"])
    row = j.run.sql("SELECT id FROM worktrees WHERE path LIKE '%/trees/alpha/three'")[0]
    j.run.call("worktree.delete", id=row["id"], force=True)
    j.check("one that is deleted goes alone", not os.path.exists(trees + "/alpha/three") and os.path.exists(trees + "/alpha/two/notes.txt") and os.path.exists(old["worktreePath"] + "/notes.txt"))
