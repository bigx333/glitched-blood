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
out = []
def add(fn, make, n): out.extend([fn, make()] for _ in range(n))
add("policy", policy, 500); add("suggestion", lambda: words(6), 300); add("models", lambda: [wire_model() for _ in range(r.randint(0, 5))], 200)
add("claude_event", limits, 200); add("claude_usage", usage, 200); add("codex_updated", lambda: {"rateLimits": codex()}, 200)
add("codex_read", lambda: {"rateLimits": num(codex(), codex()), **({"rateLimitsByLimitId": {"codex": codex()}} if r.random() < .4 else {})}, 100)
add("tool", lambda: [r.choice(NAMES), tool()], 300); add("image", image, 150); add("segments", segments, 150); add("tokens", tokens, 100)
add("uuid", lambda: r.choice(["11111111-2222-4333-8444-555555555555", "11111111222243338444555555555555", "{11111111-2222-4333-8444-555555555555}", "urn:uuid:11111111-2222-4333-8444-55555555555A", "11111111-2222-4333-8444-55555555555g", "11111111-2222-4333-8444_555555555555", "steer_1", ""]), 20)
print("[\n" + ",\n".join(J(x) for x in out) + "\n]")
