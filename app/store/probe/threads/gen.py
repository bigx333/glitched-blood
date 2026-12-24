"""Writes a random script of thread calls. usage: gen.py SEED STEPS > script"""
import json
import random
import sys

rnd = random.Random(int(sys.argv[1]))
steps = int(sys.argv[2])
kinds = {}  # kind -> names of results
owner = {}  # id -> the thread it was made in
count = 0


def some(kind, missing=0.03):
    """The id of an earlier result, or now and then one that doesn't exist."""
    known = kinds.get(kind, [])
    if not known or rnd.random() < missing:
        return "gone"
    # The first ones are made before anything can fail, the last one is where things happen.
    return "{%s}" % rnd.choice([known[-1], rnd.choice(known), rnd.choice(known[:5]), rnd.choice(known[:5])])


def pair(kind):
    """An earlier result and its thread, or now and then another one."""
    x = some(kind)
    return x, owner.get(x, "gone") if rnd.random() < 0.9 else some("thread")


def emit(op, p=None, kind=None):
    global count
    count += 1
    line = {"op": op, "p": p or {}}
    if kind:
        for k in kind.split():
            kinds.setdefault(k, []).append("v%d" % count)
        line["as"] = "v%d" % count
        owner["{v%d}" % count] = (p or {}).get("threadId") or (p or {}).get("id")
    print(json.dumps(line, ensure_ascii=False))
    return "{v%d}" % count


def maybe(p, **fields):
    for k, v in fields.items():
        if rnd.random() < 0.4:
            p[k] = v() if callable(v) else v
    return p


def text():
    return rnd.choice(["", " ", "plain", "  padded\t", "naïve ☃ 日本", "50%_\\", "<b>&\"q\"", "\u00a0nbsp\u2003", "line\nbreak", "x" * 90])


def when():
    return "2027-0%d-15T08:00:0%d.%d" % (rnd.randint(1, 9), rnd.randint(0, 9), rnd.randint(1, 999)) + rnd.choice(["Z", "+02:00"])


PROVIDERS = ["claude", "codex", "antigravity", ""]
MODES = ["supervised", "auto_edit", "full_access", "plan", "", "future_mode"]
USAGE = lambda: {"inputTokens": rnd.randint(0, 9), "outputTokens": 2, "totalTokens": 5, "estimatedCostUsd": rnd.choice([0, 0.1, 1e-7, 12.5])}
META = lambda: maybe({}, alias=text, description=text, avatarEmoji="🧭", color="#fff", crewIds=lambda: ["x"])
STAT = lambda: {"filesChanged": rnd.randint(0, 3), "additions": rnd.randint(0, 99), "deletions": 1}
TODOS = lambda: [{"id": str(i), "title": text(), "status": "pending"} for i in range(rnd.randint(1, 3))]
ATTACH = lambda: [{"id": "att", "filename": text(), "mimeType": "image/png", "size": 3}]
PULL = lambda: {"number": rnd.randint(1, 9), "title": text(), "url": "https://x/1", "state": "open", "createdAt": when()}


def workspace():
    return maybe({}, title=text, providerId=lambda: rnd.choice(PROVIDERS), modelId="m1", effort=lambda: rnd.choice(["low", "xhigh", "odd"]),
                 speed=lambda: rnd.choice(["fast", "ultrafast"]), permissionMode=lambda: rnd.choice(MODES), worktreePath="/w", worktreeMode=lambda: rnd.choice(["worktree", "scratch", "checkout"]))


def create_thread():
    p = maybe(workspace(), projectId=lambda: rnd.choice(["p1", "p2", "p3"]), folderId=lambda: some("folder"), tags=lambda: [some("tag", 0), some("tag", 0), ""] if kinds.get("tag") else [],
              hostId=lambda: rnd.choice(["local", " h1 ", "h2"]), baseBranch="main", kind=lambda: rnd.choice(["thread", "side_thread", "automation", "captain"]))
    if rnd.random() < 0.2:
        p["parentThreadId"] = some("thread")
    if rnd.random() < 0.1:
        p.update(kind="subagent", parentThreadId=some("thread"), captainId=some("captain"))
    emit("create_thread", p, "thread" + (" captain" if p.get("kind") == "captain" else "") + (" projectthread" if "projectId" in p else ""))


def update_thread():
    emit("update_thread", maybe(workspace(), id=lambda: some("thread"), titleCustom=lambda: rnd.random() < 0.5, folderId=lambda: rnd.choice(["", some("folder")]), projectId=lambda: rnd.choice(["", "p1", " p2 "]),
                                branch=text, disposition=lambda: rnd.choice(["open", "snoozed", "settled", "", "odd"]), snoozedUntil=when, clearSnooze=True, compactAt=7,
                                todos=lambda: rnd.choice([[], TODOS()]), paneLayoutJson=lambda: rnd.choice([{"a": [1, 2.50, None]}, [], "s", None])) | {"id": some("thread")})


def create_message():
    parent, thread = pair("message") if rnd.random() < 0.6 else ("", some("thread"))
    emit("create_message", maybe({"threadId": thread, "parentMessageId": parent, "role": rnd.choice(["user", "assistant", "assistant", "system"]), "text": text()}, runId=lambda: some("run"), status=lambda: rnd.choice(["streaming", "error"]),
                                 reasoning=text, parts=lambda: [{"type": "text", "text": text()}], attachments=ATTACH, modelId="m", usage=USAGE, createdAt=when, updatedAt=when, branchId="b"), "message")


def edit_message():
    message, thread = pair("message")
    emit("edit_message_version", {"threadId": thread, "messageId": message, "text": text()}, "message")


def switch_message():
    message, thread = pair("message")
    emit("switch_message_version", {"threadId": thread, "messageId": message, "version": rnd.choice([0, 1, 1, 1, 2, 2, 3])})


def list_messages():
    before, thread = pair("message")
    emit("list_messages", maybe({"threadId": thread}, limit=lambda: rnd.randint(1, 4), beforeId=before))


def in_thread(op, kind, **more):
    x, thread = pair(kind)
    emit(op, {"id": thread, "other": x, **more})


crew = []


def add_crew():
    crew.append((some("captain"), some("thread")))
    emit("add_captain_crew", {"id": crew[-1][0], "other": crew[-1][1]})


def remove_crew():
    captain, thread = rnd.choice(crew or [("gone", "gone")])
    emit("remove_captain_crew", {"id": captain, "other": thread})


def move_crew():
    captain, thread = rnd.choice(crew or [("", "gone")])
    to = some("captain")
    crew.append((to, thread))
    emit("move_captain_crew", {"fromCaptainId": rnd.choice(["", captain]), "toCaptainId": to, "threadId": thread})


def create_draft():
    parent = some(rnd.choice(["thread", "started", "started", "root"]))
    draft = emit("create_subagent_draft", maybe({"parentThreadId": parent, "initialPrompt": text()}, title=text, projectId="p1", permissionMode="plan"), "thread draft")
    owner[draft] = parent


def find_subagent():
    draft, parent = pair("draft")
    emit("find_subagent", {"id": parent, "other": rnd.choice([draft, "gone"]), "text": rnd.choice(["1", "1.1", "2", ""])})


def list_threads():
    emit("list_threads", maybe({}, hostId=lambda: rnd.choice(["local", "h1", " "]), projectId=lambda: rnd.choice(["p1", "p2"]), folderId=lambda: some("folder"), tagId=lambda: some("tag"), captainId=lambda: some("captain"),
                               kind=lambda: rnd.choice(["thread", "captain", "subagent"]), status=lambda: rnd.choice(["idle", "working", "error"]), query=lambda: rnd.choice(["%", "a", "P-", "☃", "_", "\\"]), includeArchived=True,
                               includeSubagents=True, limit=lambda: rnd.randint(1, 5), offset=lambda: rnd.randint(1, 5)) if rnd.random() < 0.8 else {"includeArchived": True, "includeSubagents": True})


def run_status():
    emit("update_run_status", maybe({"id": some("run"), "text": rnd.choice(["running", "waiting", "completed", "completed", "failed", "failed", "interrupted", "aborted"])}, other="sess", text2=text, usage=USAGE, at=when))


def start_subagent():
    d = some("draft")
    emit("start_subagent", {"thread": {"id": d, "worktreePath": "/s", "worktreeMode": "worktree", "branch": "sub"}, "at": when(),
                            "state": {"Placement": rnd.choice(["shared", "fresh"]), "SharedWorkspaceThreadID": "ws", "StackOnThreadID": "st", "BaseBranch": "main", "RepoFullName": rnd.choice(["", "o/r"])}})
    if rnd.random() < 0.8:
        emit("create_run", {"threadId": d, "providerId": "mock", "modelId": "m", "status": "running"}, "run")
        kinds.setdefault("started", []).append(d[1:-1])


def sync_peer():
    a = maybe({"path": "1.9", "status": rnd.choice(["working", "waiting", "idle", "done", "failed"]), "pushed": rnd.random() < 0.5, "subagentCount": rnd.randint(0, 2)},
              placement="fresh", prompt=text, baseBranch="far", branch="far-b", stackOnThreadId="s", reportAt=when, pullRequest=PULL)
    s = maybe({"RestState": rnd.choice(["idle", "done"])}, StartedAt=when, DeferredReportAt=when, ReportRunID="rr", ReportReleasedByRunID="rb", ReportError=text, ReportStatus="completed",
              ReportAt=lambda: rnd.choice(["2027-02-01T00:00:00Z", "2027-02-02T00:00:00Z"]))
    emit("sync_peer_subagent", {"thread": {"id": some("peer"), "status": rnd.choice(["idle", "working", "error"]), "activeRunId": rnd.choice(["", "far"]), "permissionMode": "plan", "branch": "pb", "subagent": a}, "state": s, "text": text()})


def inputs():
    return [{"label": rnd.choice(["go", " a \n b\u2003c ", "é" * 80, "é" * 81, " "]) if rnd.random() < 0.3 else "ok", "prompt": rnd.choice(["do", " do\n"]), "target": rnd.choice(["thread", "subagent", "tab"]) if rnd.random() < 0.2 else "thread",
             "modelId": " m ", "cwd": " /c "} for _ in range(rnd.randint(1, 3))]


def flag(op, kind):
    return lambda: emit(op, {"id": some(kind), "flag": rnd.random() < 0.5})


def on(op, kind, **more):
    return lambda: emit(op, {"id": some(kind), **{k: v() for k, v in more.items()}})


def ids(kind, n=3):
    return [some(kind) for _ in range(rnd.randint(0, n))]


def damage():
    """Stores JSON that can't be read. Not a pull request's: that fails with the text of the JSON parser."""
    table, column = rnd.choice(["threads todos_json", "threads context_usage_json", "threads diff_stat_json", "threads captain_meta_json", "messages parts_json", "messages usage_json", "turn_items touched_paths_json",
                                "runs usage_json", "checkpoints stats_json", "queued_messages attachments_json", "runtime_requests resolution_json", "threads snoozed_until"]).split()
    emit("sql", {"text": "UPDATE %s SET %s = '%s' WHERE rowid %% 5 = %d" % (table, column, rnd.choice(["", "{", "[1", "not json", "7 "]), rnd.randint(0, 4))})


CALLS = [
    (0.5, damage),
    (8, create_thread), (6, update_thread), (5, list_threads), (10, create_message), (6, run_status), (4, start_subagent), (3, sync_peer),
    (2, on("list_thread_children", "thread")), (1, lambda: emit("list_idle_compact_candidates")), (2, on("get_thread", "thread")),
    (2, on("update_thread_runtime_state", "thread", text=lambda: rnd.choice(["idle", "working", "waiting", "error"]), other=lambda: rnd.choice(["", some("run")]), flag=lambda: rnd.random() < 0.5)),
    (2, on("update_thread_runtime_state_if_run", "thread", text=lambda: rnd.choice(["idle", "waiting"]), other=lambda: some("run"), text2=lambda: "", flag=lambda: True)),
    (1, on("update_thread_worktree", "thread", text=text, text2=lambda: "checkout", other=lambda: "br")), (1, on("update_thread_diff_stat", "thread", stat=lambda: rnd.choice([None, STAT()]))),
    (2, on("update_thread_context_usage", "thread", context=lambda: rnd.choice([None, {"usedTokens": 5, "limitTokens": 200000, "percentUsed": 0.0025, "segments": [{"label": "x", "tokens": 1}], "lastCompactedAt": when()}]))),
    (1, on("update_thread_cache_expires", "thread", at=lambda: rnd.choice([None, when()]))), (1, on("update_thread_last_turn_ended_at", "thread", at=when)), (1, on("update_thread_todos", "thread", todos=TODOS)),
    (2, flag("set_thread_archived", "thread")), (1, flag("set_thread_pinned", "thread")), (1, flag("set_thread_settled", "thread")), (1, flag("mark_thread_read", "thread")), (0.2, on("delete_thread", "thread")),
    (1, lambda: emit("bulk_archive_threads", {"ids": ids("thread"), "flag": rnd.random() < 0.3})), (0.15, lambda: emit("bulk_delete_threads", {"ids": ids("thread", 2)})), (1, lambda: emit("bulk_mark_threads_read", {"ids": ids("thread"), "flag": True})),
    (2, lambda: emit("bulk_assign_folder", {"id": rnd.choice(["", some("folder")]), "ids": ids("thread")})),
    (2, lambda: emit("fork_thread", maybe({"threadId": some("thread")}, title=text, fromMessageId=lambda: some("message")), "thread")),
    (1, lambda: emit("list_captains")), (2, lambda: emit("create_captain", maybe({"meta": META()}, projectId=lambda: rnd.choice(["p1", " p2 ", "p3", "p1"]), **{k: (lambda v=v: v) for k, v in workspace().items()}), "thread captain")),
    (1, lambda: emit("update_captain", maybe({"id": some("captain"), "meta": META()}, title=text))), (1, lambda: emit("promote_thread_to_captain", {"threadId": some("projectthread"), "meta": META()}, "captain")), (0.5, on("demote_captain", "captain")),
    (1, on("list_captain_crew", "captain")), (2, add_crew), (1, remove_crew),
    (1, move_crew),
    (2, lambda: emit("list_folders")), (1, lambda: emit("create_folder", maybe({"name": text()}, icon="i", color="c"), "folder")), (1, lambda: emit("update_folder", maybe({"id": some("folder")}, name=text, icon=text, color=text, collapsed=True))),
    (0.1, on("delete_folder", "folder")), (1, lambda: emit("reorder_folders", {"ids": ids("folder")})), (4, lambda: emit("assign_thread_to_folder", {"folderId": some("folder"), "threadId": some("thread"), "position": rnd.randint(-1, 4)})),
    (1, on("unassign_thread_from_folder", "folder", other=lambda: some("thread"))), (1, lambda: emit("list_tags")), (1, lambda: emit("create_tag", {"name": text() + str(count % 7), "color": "c"}, "tag")),
    (1, lambda: emit("update_tag", maybe({"id": some("tag")}, name=text, color=text))), (0.1, on("delete_tag", "tag")), (2, on("assign_tag_to_thread", "tag", other=lambda: some("thread"))), (1, on("unassign_tag_from_thread", "tag", other=lambda: some("thread"))),
    (5, lambda: emit("create_run", maybe({"threadId": some("thread"), "providerId": "mock", "modelId": "m"}, status=lambda: rnd.choice(["running", "waiting"]), ordinal=lambda: rnd.randint(1, 4), usage=USAGE, startedAt=when, providerSessionId="s"), "run")),
    (1, on("get_run", "run")), (1, on("list_runs", "thread")), (0.3, lambda: emit("abort_active_runs", {"text": rnd.choice(["", "crash"])})),
    (2, lambda: emit("update_message", maybe({"id": some("message"), "status": "complete", "text": text()}, parts=lambda: [{"type": "reasoning", "text": "r"}], attachments=ATTACH, usage=USAGE, modelId="m2"))),
    (3, edit_message), (3, switch_message),
    (6, list_messages),
    (4, lambda: emit("upsert_turn_item", maybe({"threadId": some("thread"), "runId": some("run"), "kind": rnd.choice(["command", "file_edit", "mcp_tool", "odd"]), "ordinal": rnd.randint(0, 5)}, id=lambda: some("item"), phase=lambda: rnd.choice(["running", "done"]), title=text,
                                                 touchedPaths=lambda: ["a", text()], exitCode=lambda: rnd.randint(0, 1), durationMs=5, error=text, meta=lambda: rnd.choice([{"k": 1.0}, None, "x"]), journalOffset=9, journalLength=3, createdAt=when), "item")),
    (1, on("get_turn_item", "item")), (1, on("list_turn_items", "thread", other=lambda: rnd.choice(["", some("run")]))),
    (2, lambda: emit("create_runtime_request", maybe({"threadId": some("thread"), "runId": "r", "kind": rnd.choice(["clarify", "permission", "env_request"]), "title": text()}, questions=lambda: [{"id": "q", "question": text(), "options": [{"id": "o", "label": "l"}]}], envFields=lambda: [{"key": "K", "secret": True}], command=text), "request")),
    (1, lambda: emit("resolve_runtime_request", {"id": some("request"), "resolution": maybe({"decision": "allow"}, answers=lambda: {"q": ["a", text()], "b": []}, envValues=lambda: {"Z": "1", "A": text()}, note=text)})), (0.5, on("dismiss_runtime_request", "request")),
    (1, lambda: emit("list_runtime_requests", maybe({}, threadId=lambda: some("thread"), status=lambda: rnd.choice(["pending", "resolved"])))),
    (4, lambda: emit("enqueue_message", maybe({"threadId": some("thread"), "text": text()}, attachments=ATTACH, mode="steer", id=lambda: rnd.choice(["qx", "qy"])), "queued")), (1, lambda: in_thread("enqueue_message_for_run", "run", text=text())),
    (1, on("list_queued_messages", "thread")), (1, on("dequeue_next_message", "thread")), (1, lambda: in_thread("delete_queued_message", "queued")), (3, lambda: in_thread("promote_queued_message", "queued")),
    (2, lambda: emit("create_checkpoint", maybe({"threadId": some("thread"), "runId": "r", "turnIndex": rnd.randint(0, 4), "treeSha": rnd.choice(["t1", "t2", ""])}, baseSha="b", storePath="/s", stats=STAT, createdAt=when))), (1, on("list_checkpoints", "thread")),
    (0.5, on("delete_checkpoints_after", "thread", n=lambda: rnd.randint(0, 3))), (2, on("create_turn_diff", "thread", diff=lambda: maybe({"turnIndex": rnd.randint(0, 4), "fromSha": "a", "toSha": "b", "stats": STAT()}, changedPaths=lambda: ["p"], summary=text))), (1, on("list_turn_diffs", "thread")),
    (6, create_draft),
    (1, lambda: emit("revise_subagent_draft", {"thread": {"id": some("draft"), "title": text(), "providerId": "codex", "effort": "low", "permissionMode": "plan"}, "text": text()})), (2, on("get_subagent_state", "draft")),
    (1, on("ensure_subagent_publication", "draft", text=lambda: rnd.choice(["", "o/r2"]))), (1, on("record_subagent_publication", "draft", text=lambda: rnd.choice(["", "sha"]), pull=lambda: rnd.choice([None, PULL()]))),
    (2, on("release_subagent_report", "draft", other=lambda: rnd.choice(["", "rel"]))), (1, lambda: emit("recover_subagent_reports")), (2, on("pending_subagent_reports", "started")), (2, on("pending_subagent_reports", "root")), (1, on("wake", "root", at=when)), (2, on("wake", "started", at=when)),
    (2, find_subagent),
    (2, lambda: emit("create_outbound_draft", {"kind": "subagent", "parentThreadId": some("thread"), "hostId": "h1", "initialPrompt": text()}, "thread peer draft")),
    (1, lambda: emit("import_subagent_draft", {"thread": {"id": "thr_far%d" % rnd.randint(1, 3), "parentThreadId": "thr_hub", "title": text(), "permissionMode": "plan", "subagent": {"path": "2.1", "prompt": text(), "status": "draft", "pushed": False, "subagentCount": 0}}}, "draft")),
    (0.5, on("discard_imported_draft", "draft")), (1, on("acknowledge_peer_report", "peer", at=lambda: rnd.choice(["2027-02-01T00:00:00Z", "2027-02-02T00:00:00Z"]))), (0.5, on("peer_project", "peer")), (1, lambda: emit("active_peer_subagents")),
    (1, flag("set_peer_active", "peer")), (1, lambda: emit("peer_subagents_by_host", {"text": rnd.choice(["h1", "h2"])})),
    (4, lambda: emit("create_reply_actions", {"id": some("thread"), "other": rnd.choice(["", "unflushed", some("message")]), "text": rnd.choice(["", some("run")]), "inputs": inputs()}, "action")),
    (1, on("list_reply_actions", "thread", other=lambda: rnd.choice(["", some("message")]))), (1, on("mark_reply_action_started", "action", other=lambda: rnd.choice(["thr_x", ""]), at=when)), (1, on("mark_reply_action_failed", "action", text=lambda: rnd.choice([text(), "é" * 400]))),
]

for i, code in enumerate([" ab ", "", "ünï"], 1):
    emit("sql", {"text": "INSERT INTO projects(id, name, code, root_path, created_at, updated_at) VALUES('p%d', '%s', '%s', '/p%d', 1, 1)" % (i, ["Alpha", "Beta ", " "][i - 1], code, i)})
for _ in range(4):
    emit("create_thread", {"title": "root", "projectId": "p1"}, "thread root projectthread")
for i in range(4):
    emit("create_folder", {"name": "F%d" % i}, "folder")
    emit("create_tag", {"name": "T%d" % i}, "tag")
    emit("create_captain", {"projectId": "p1"}, "thread captain")
while count < steps:
    rnd.choices([c for _, c in CALLS], [w for w, _ in CALLS])[0]()
