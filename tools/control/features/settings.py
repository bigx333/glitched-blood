"""Settings, and what of them survives a restart."""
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
