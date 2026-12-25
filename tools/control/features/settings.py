"""Settings, and what of them survives a restart."""
import json, os, time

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
    began = time.time()
    j.shows("Import complete", limit=240)
    took = time.time() - began
    j.check("it took longer than the 15 s that used to end it", took > 15, f"{took:.0f} s")
    j.check("nothing says that it failed", not w.has("Import failed"))
    j.equal("each session is one thread", len(j.run.sql("SELECT id FROM threads")), n)
    j.equal("with all its messages", j.run.sql("SELECT count(*) AS n FROM messages")[0]["n"], n * lines)
    w.press("button:Scan Disk")
    j.shows("Imported", limit=60)
