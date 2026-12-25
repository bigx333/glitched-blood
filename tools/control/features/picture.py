"""What the window draws. The tree can be right while the picture isn't: once a shader made half of Home's text vanish."""
from journeys_runner import journey

HOME = ["text:What should we build?", "field:~Ask anything", "button:~Model: ", "button:~Permissions: ", "button:Attach files", "box=action/send", "button:~Project: ", "button:Add a project", "button:Connect a provider",
        "button:Close New thread", "button:Command Palette", "button:Local", "button:Threads", "field:Filter threads...", "text:Local Workspace", "button:Settings (⌘,)"]
CHAT = ["button:Chat", "button:Fork thread", "field:~Ask anything", "button:~Model: ", "button:~Permissions: ", "box=action/send", "button:~Workspace ", "button:Overview", "button:Diffs"]


@journey("Picture")
def everything_is_drawn(j):
    w = j.ui
    j.drawn(*HOME)
    t = j.thread("Hello")
    j.turn(t["id"])
    j.drawn(*CHAT, "text:Todos")
    w.press("button:Diffs")
    j.drawn(*CHAT, "text:No changes")
    w.press("button:Settings (⌘,)")
    w.press("button:Appearance")
    w.press("button:Light")
    w.press("button:Back to Workspace")
    j.drawn(*HOME[:8])  # from two settings pages one gets back to Home, as in the original
    w.press("button:" + t["title"])
    w.press("button:Diffs")
    j.drawn(*CHAT, "text:No changes")
