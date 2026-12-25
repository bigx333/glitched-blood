#!/usr/bin/env python3
"""Writes inputs for the pure functions, made up from a fixed seed: pure.py > FILE. See README.md."""
import json, random
r = random.Random(20261224)
def J(v): return json.dumps(v, separators=(",", ":"), ensure_ascii=False)
MODELS = ["claude-opus-5-5", "claude-opus-5-5[1m]", "Claude-Sonnet-5-5-20260901", "claude-haiku-5-5", "claude-fable-5-2", "opus", "gpt-5.5", "", "claude-opus-5-5-2026090", "claude-x-12345678", "gateway/claude-opus-5"]
WINDOWS = [400000, "400k", "1m", "auto", " AUTO ", "300K", 50000, "50k", 0, -1, "x", "", None, True, "2.5e5", 1e19, "1.5m", "120000.9", "k", "nan", "inf"]
def window(): return r.choice(WINDOWS)
def table(v): return {m: v() for m in r.sample(MODELS, r.randint(0, 3))}
def settings():
    s = {}
    if r.random() < .5: s["autoCompactWindow"] = window()
    if r.random() < .5: s["modelSettings"] = table(lambda: {"autoCompactWindow": window()})
    if r.random() < .15: s["idleCompaction"] = r.random() < .5
    if r.random() < .15: s["autoCompactEnabled"] = r.random() < .7
    if r.random() < .3: s["env"] = env()
    if r.random() < .05: s["env"] = 5
    return s
def env():
    e = {}
    if r.random() < .15: e["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] = str(window())
    if r.random() < .25: e["CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"] = r.choice(["50", " 80 ", "0", "101", "x", "33.3", "100", "0.001"])
    if r.random() < .05: e[r.choice(["DISABLE_AUTO_COMPACT", "DISABLE_COMPACT"])] = r.choice(["1", "true", "0", " YES ", "no"])
    if r.random() < .3: e["DISABLE_TELEMETRY"] = r.choice(["1", "T", "off"])
    if r.random() < .2: e["CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS"] = r.choice(["150000", "5", "x", "999999", " 120000 ", "-3"])
    return e
def policy():
    files = {}
    g = settings()
    if r.random() < .3: g["autoCompactWindowsCache"] = table(lambda: r.choice([250000, 99999, 700000, "x"]))
    for k in ["cachedFeatureFlags", "cachedGrowthBookFeatures"]:
        if r.random() < .3: g[k] = {"tengu_glimmering_blanket": {"windows": {**table(lambda: r.choice([300000, 350000])), **({"default": 450000} if r.random() < .5 else {})}}}
    conf = r.random() < .2
    base = "cfg/" if conf else ".claude/"
    if r.random() < .7: files["cfg/.claude.json" if conf else ".claude.json"] = J(g)
    for p in [base + "settings.json", "ws/.claude/settings.json", "ws/.claude/settings.local.json"]:
        if r.random() < .4: files[p] = J(settings()) if r.random() < .95 else "{broken"
    args = []
    if r.random() < .3: args += ["--settings", J(settings())]
    if r.random() < .1: args += ["--settings=extra.json"]; files["ws/extra.json"] = J(settings())
    if r.random() < .15: args += r.choice([["--autocompact", str(window())], ["--autocompact=" + str(window())], ["--autocompact"]])
    e = env()
    if conf: e["CLAUDE_CONFIG_DIR"] = r.choice(["~/cfg", "@HOME@/cfg"])
    return {"files": files, "args": args, "env": e, "ws": r.choice(["@HOME@/ws", "@HOME@/ws", ""]), "limit": r.choice([0, 200000, 1000000, 40000, 20000]), "model": r.choice(MODELS)}
WORDS = ["Run", "the tests", "`", "```", "\"", "'", "“", "”", "‘", "’", "- ", "* ", "User:", "Next prompt:", "suggested PROMPT:", "none", "N/A", "[Captain", "delegated task", "\n", "  ", "é", "fix it", "no suggestion", "İ"]
def words(n): return "".join(r.choice(WORDS) + r.choice(["", " "]) for _ in range(r.randint(0, n)))
def descr(): return r.choice(["", "Use the default model · x", "Default · y", "Opus 5.5 · Best $4/$20 per Mtok", "$0.10/$0.50, per", "$ 3 / $ 4", "$1/2).", "costs $/5", "a very long head that goes on and on for more than 48 bytes · z", "$5", "·", "x $4/$x"])
def wire_model(): return {k: v for k, v in {"value": r.choice(MODELS + ["default", "Default", "sonnet"]), "resolvedModel": r.choice(MODELS + ["", ""]), "displayName": r.choice(["", "Opus", "Default (x)", " Sonnet 5.5 "]), "description": descr(), "supportsEffort": r.random() < .5, "supportedEffortLevels": r.choice([[], ["low"], None])}.items() if r.random() < .9}
def num(*v): return r.choice([None, *v])
def limits():
    return {"status": r.choice(["", "allowed", "Rejected ", "allowed_warning"]), "rate_limit_info": {k: v for k, v in {"status": r.choice(["", "allowed", "REJECTED"]), "rateLimitType": r.choice(["five_hour", "seven_day", "Seven_Day_opus", "seven_day_overage_included", "overage", "Overage", "seven_day_", "x", ""]), "utilization": num(0, .5, 1, 1.7, -2, .123456), "resetsAt": num(0, 1796983200, 1796983200.75, -5), "overageStatus": r.choice(["", "allowed", "rejected"]), "isUsingOverage": num(True, False)}.items() if v is not None}}
def bucket(): return r.choice([None, 5, {"utilization": num(0, 54, 250, 3.3), "resets_at": num("2026-12-05T14:39:00Z", "2026-12-05T14:39:00", "2026-12-05T14:39:00.123456789+05:30", "soon", "")}])
def usage():
    return r.choice([None, [], {"subscription_type": r.choice(["max", "PRO", "", "my_plan"]), "rate_limits_available": num(True, False), "rate_limits": {k: v for k, v in {"five_hour": bucket(), "seven_day": bucket(), "seven_day_opus": bucket(), "zzz": bucket(), "model_scoped": r.choice([[], 5, [{"display_name": "Fable X", "utilization": 5}, {"display_name": " ", "utilization": 5}, {"display_name": "Y"}]]), "extra_usage": r.choice([None, {"is_enabled": r.random() < .8, "monthly_limit": num(0, 50, 5000), "used_credits": num(0, 77), "utilization": num(9.5)}])}.items() if r.random() < .6}}])
def cwin(): return {k: v for k, v in {"usedPercent": num(0, 60, 100, 130), "resetsAt": num(1796482800, 0), "windowDurationMins": num(300, 60, 90, 10080, 43200, 0, 299.9)}.items() if v is not None}
def codex(): return {k: v for k, v in {"limitId": num("codex", "", "other"), "planType": num("plus", "FREE", "go", ""), "rateLimitReachedType": num("x", " "), "primary": num(cwin(), cwin()), "secondary": num(cwin())}.items() if v is not None}
def tool():
    vals = ["", " ", "go test ./...", "/w/a.go", 5, 1.5, 1e21, 1e-7, None, True, ["x", 2], {"b": 1, "a": None}, "é" * 150, " padded "]
    return {k: r.choice(vals) for k in r.sample(["command", "cmd", "file_path", "filePath", "path", "pattern", "query", "url", "description", "target_path", "targetPath", "notebook_path", "other"], r.randint(0, 5))} | ({"paths": [r.choice(vals) for _ in range(3)]} if r.random() < .3 else {})
NAMES = ["Bash", " shell ", "EDIT", "mcp__a__b", "mcp:x", "str_replace_editor", "View", "LS", "WebFetch", "Agent", "", "Foo", "commandExecution"]
def image(): return [r.choice(["", "image/png", "IMAGE/JPG; q=1", "image/bmp", "text/plain", " image/webp "]), r.choice(["", "a.png", "b.JPeG ", "c.gif", "d.txt", ".webp", "x.png/y", "noext"]), r.choice(["", "\u0089PNG", "GIF89a", "GIF87a..", "RIFF1234WEBPVP8 ", "RIFF1234WEBP", "BM", "text"])]
def segments():
    ids = ["system_prompt", "system_tools", "mcp_tools", "mcp_instructions", "memory_files", "skills", "custom_agents", "messages", "free_space", "autocompact_buffer", "x_deferred", "new", ""]
    names = ["System prompt", "MCP tools", "Memory files", "Custom agents", "Messages", "Free space", "Tools (deferred)", "Skills", "?"]
    return {"isAutoCompactEnabled": True, "categories": [{"id": r.choice(ids), "name": r.choice(names), "tokens": r.choice([0, -5, 10, 700, 12345]), "kind": r.choice(["", "", "used", "free", "deferred"]), "isDeferred": r.random() < .1} for _ in range(r.randint(0, 8))], "messageBreakdown": num({"toolCallTokens": r.choice([0, 5, 9000]), "toolResultTokens": r.choice([-9, 7])})}
def tokens(): return {k: v for k, v in {"input_tokens": num(0, 5), "output_tokens": num(0, 7), "cache_read_input_tokens": num(11), "cache_creation_input_tokens": num(13), "cache_creation": num({"ephemeral_1h_input_tokens": r.choice([0, 5]), "ephemeral_5m_input_tokens": r.choice([0, 5, 6])}), "service_tier": "x"}.items() if v is not None or r.random() < .1}
# Sessions as Claude Code and Codex keep them, now and then with a wrong or missing part.
# None has lines of a subagent: the port leaves those out, which the original takes for the session's.
def some(d, p=.85):
    d = {k: v for k, v in d.items() if r.random() < p}
    if r.random() < .04 and d: d[r.choice(list(d))] = r.choice([None, 5, "x", [], {}, True])
    return d
def stamp(): return r.choice(["2026-11-28T10:%02d:%02d%s" % (r.randint(0, 59), r.randint(0, 59), r.choice(["Z", "Z", ".5Z", ".123456789Z", "+05:30", "", ".25"])), "", "soon"] if r.random() < .3 else ["2026-11-28T1%d:00:0%dZ" % (r.randint(0, 9), r.randint(0, 9))])
SAID = ["Fix the race", "  spaced\t out \n second line", "", " ", "é" * 60, "long " * 30, "<b> & c", "\n\n"]
def tool_name(): return r.choice(["Bash", "Read", "shell_command", "mcp__a__b", "", "apply_patch"])
def tool_in(): return r.choice([{"command": "go test ./..."}, {"file_path": "/a.go", "paths": ["b", 5]}, {}, None, "text", ["x"]])
def claude_line():
    content = lambda parts: r.choice([r.choice(SAID), r.choice(SAID), None, 5, *[[some(p()) if r.random() < .95 else 7 for p in r.choices(parts, k=r.randint(0, 4))] for _ in range(6)]])
    user = [lambda: {"type": "text", "text": r.choice(SAID)}, lambda: {"type": "tool_result", "tool_use_id": r.choice(["t1", "t2", "t9"]), "content": r.choice(["PASS\nok", "out " * 200, [{"type": "text", "text": "a"}, {"type": "text", "text": "b"}], None, {"k": 1}]), "is_error": r.random() < .3}, lambda: {"type": "image"}]
    reply = [user[0], lambda: {"type": "thinking", "thinking": r.choice(SAID)}, lambda: {"type": "tool_use", "id": r.choice(["t1", "t2", ""]), "name": tool_name(), "input": tool_in()}]
    usage = lambda: r.choice([None, some({"input_tokens": r.choice([0, 100]), "output_tokens": r.choice([0, 40]), "cache_read_input_tokens": 7, "cache_creation_input_tokens": r.choice([0, 3])}, .6)])
    kind = r.choice(["summary", "user", "user", "assistant", "assistant", "assistant", "system"])
    m = some({"role": kind, "content": content(user)}) if kind == "user" else some({"model": r.choice(["claude-opus-5-5", "claude-sonnet-5-5", ""]), "content": content(reply), "usage": usage()})
    return some({"type": kind, "uuid": r.choice(["", "u%d" % r.randint(1, 99)]), "sessionId": r.choice(["s-1", "s-2", ""]), "cwd": r.choice(["/w/repo", ""]), "gitBranch": r.choice(["main", ""]), "timestamp": stamp(), "summary": r.choice(SAID), "isSidechain": r.random() < 0, "message": m}, .93)
def codex_line():
    parts = lambda: r.choice([r.choice(SAID), None, 5, *[[some({"type": "input_text", "text": r.choice(SAID)}) for _ in range(r.randint(0, 3))] for _ in range(5)]])
    kind = r.choice(["session_meta", "turn_context", "response_item", "response_item", "response_item", "response_item", "event_msg", "event_msg", "", "old"])
    if kind == "session_meta": p = {"id": r.choice(["c-1", "c-2", ""]), "timestamp": stamp(), "cwd": r.choice(["/w/app", "/w/b", ""]), "model": r.choice(["gpt-5.5", ""]), "git": r.choice([None, {"branch": "feat/x"}, {}])}
    elif kind == "turn_context": p = {"cwd": "/w/ctx", "model": r.choice(["gpt-6", ""])}
    elif kind == "response_item": p = r.choice([lambda: {"type": "message", "id": r.choice(["m1", ""]), "role": r.choice(["user", "User", "assistant", "assistant", "system", "Developer", ""]), "content": parts()}, lambda: {"type": "reasoning", "summary": [some({"type": "summary_text", "text": r.choice(SAID)}) for _ in range(2)]},
        lambda: {"type": r.choice(["function_call", "custom_tool_call"]), "id": r.choice(["f1", ""]), "call_id": r.choice(["k1", "k2", ""]), "name": tool_name(), "arguments": r.choice(["", J(tool_in())]), "input": r.choice(["", "*** patch", J(tool_in())])}, lambda: {"type": r.choice(["function_call_output", "custom_tool_call_output"]), "call_id": r.choice(["k1", "k2", "k9"]), "output": r.choice(["ok", "out " * 200, ""])}])()
    else: p = {"type": r.choice(["user_message", "agent_message", "agent_reasoning", "token_count"]), "message": r.choice(SAID), "text": r.choice(SAID)}
    return some({"timestamp": stamp(), "type": kind, "role": r.choice(["user", "assistant", "User", ""]) if kind in ("", "old") else None, "content": parts(), "payload": some(p)}, .95)
def session(line):
    lines = [J(line()) for _ in range(r.randint(0, 14))]
    if r.random() < .2: lines.insert(r.randint(0, len(lines)), r.choice(["{corrupt", "", "  ", "5", "null", "[]"]))
    return "\n".join(lines) + r.choice(["", "\n", "\r\n"])
def imports():
    files = [["claude/" + n, session(claude_line)] for n in r.sample(["-w-my-repo/s-1.jsonl", "-w-my-repo/agent-7.jsonl", "plain/x.JSONL", "-w/deep/er/y.z.jsonl", "-w/note.txt", "top.jsonl"], r.randint(0, 5))]
    files += [["codex/" + n, session(codex_line)] for n in r.sample(["2026/11/28/rollout-1.jsonl", "2026/11/29/rollout-2.jsonl", "a.jsonl", "b.json"], r.randint(0, 4))]
    links = [["claude/link.jsonl", files[0][0]], ["claude/-dir.jsonl", "codex"]] if files and r.random() < .15 else []
    return {"files": files, "links": links, "sources": r.choice([[], [], [], [" Claude "], ["codex"], ["codex", "claude"], ["x"]]), "imported": r.sample(["claude:s-1", "codex:c-1", "@HOME@/claude/top.jsonl"], r.randint(0, 2)), "limit": r.choice([0, 0, 0, 2])}
out = []
def add(fn, make, n): out.extend([fn, make()] for _ in range(n))
add("policy", policy, 500); add("suggestion", lambda: words(6), 300); add("models", lambda: [wire_model() for _ in range(r.randint(0, 5))], 200)
add("claude_event", limits, 200); add("claude_usage", usage, 200); add("codex_updated", lambda: {"rateLimits": codex()}, 200)
add("codex_read", lambda: {"rateLimits": num(codex(), codex()), **({"rateLimitsByLimitId": {"codex": codex()}} if r.random() < .4 else {})}, 100)
add("tool", lambda: [r.choice(NAMES), tool()], 300); add("image", image, 150); add("segments", segments, 150); add("tokens", tokens, 100)
add("uuid", lambda: r.choice(["11111111-2222-4333-8444-555555555555", "11111111222243338444555555555555", "{11111111-2222-4333-8444-555555555555}", "urn:uuid:11111111-2222-4333-8444-55555555555A", "11111111-2222-4333-8444-55555555555g", "11111111-2222-4333-8444_555555555555", "steer_1", ""]), 20)
add("import", imports, 120)
print("[\n" + ",\n".join(J(x) for x in out) + "\n]")
