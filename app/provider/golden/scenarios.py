#!/usr/bin/env python3
"""Writes the scenarios both packages play: scenarios.py claude|codex|acp > FILE. See README.md."""
import json, sys

# Every fake CLI logs its arguments and what it's told.
HEAD = r'''#!/bin/sh
for a in "$@"; do printf '%s\n' "[$a]"; done >> "$LOG.args"; echo -- >> "$LOG.args"
say() { printf '%s\n' "$1"; }
hear() { IFS= read -r line || exit "${1:-0}"; printf '%s\n' "$line" >> "$LOG.in"; }
'''

def J(v): return json.dumps(v, separators=(",", ":"), ensure_ascii=False)
def q(s): return "'" + s.replace("'", "'\\''") + "'"
def say(v): return "say " + q(v if isinstance(v, str) else J(v))

# --- Claude Code ---

MODELS = [
    {"value": "default", "resolvedModel": "claude-opus-5-5", "displayName": "Default (recommended)", "description": "Use the default model (currently Opus 5.5) · $4/$20 per Mtok", "supportsEffort": True, "supportedEffortLevels": ["low", "high"]},
    {"value": "opus", "resolvedModel": "claude-opus-5-5", "displayName": "Opus", "description": "Opus 5.5 · Best for everyday, complex tasks · $4/$20 per Mtok"},
    {"value": "fable", "resolvedModel": "claude-fable-5-2", "displayName": "Fable", "description": "Fable 5.2 · Most capable for hardest tasks", "supportsEffort": True},
    {"value": "sonnet", "resolvedModel": "claude-sonnet-5-5", "displayName": "Sonnet", "description": "Sonnet 5.5 · Efficient · $0.10/$0.50, per Mtok"},
    {"value": "claude-haiku-5-5", "displayName": "Haiku 5.5 <fast>", "description": ""},
    {"value": "haiku", "description": "no resolved model"},
]
CONTEXT = {"isAutoCompactEnabled": True, "autoCompactThreshold": 967000, "autoWindowAhead": 400000, "totalTokens": 31000, "categories": [
    {"id": "system_prompt", "name": "System prompt", "tokens": 3000, "kind": "used"}, {"id": "mcp_tools", "name": "MCP tools", "tokens": 7000, "kind": "used"},
    {"id": "system_tools", "name": "System tools", "tokens": 8000, "kind": "used"}, {"id": "x", "name": "Custom agents", "tokens": 500}, {"id": "messages", "name": "Messages", "tokens": 9000},
    {"id": "new_thing", "name": "New", "tokens": 40}, {"id": "free_space", "name": "Free space", "tokens": 900000}, {"id": "mcp_deferred", "name": "MCP (deferred)", "tokens": 5000}],
    "messageBreakdown": {"toolCallTokens": 1000, "toolResultTokens": 3000}, "apiUsage": {"input_tokens": 10, "cache_creation_input_tokens": 20, "cache_read_input_tokens": 30000}}
USAGE = {"subscription_type": "max", "rate_limits_available": True, "rate_limits": {"five_hour": {"utilization": 42, "resets_at": "2099-01-01T00:00:00Z"}, "seven_day": {"utilization": 18.5, "resets_at": "2099-01-05T10:00:00+02:00"}}}

def init(model="claude-opus-5-5", **more): return {"type": "system", "subtype": "init", "session_id": "sess-1", "model": model, "tools": ["Bash", "Read"], "cwd": "/w", **more}
def stream(ev, **more): return {"type": "stream_event", "event": ev, "session_id": "sess-1", **more}
def delta(i, **d): return stream({"type": "content_block_delta", "index": i, "delta": d})
def result(subtype="success", **more): return {"type": "result", "subtype": subtype, "session_id": "sess-1", **more}
def answer(body): return r'''{"type":"control_response","response":{"subtype":"success","request_id":"@ID@","response":%s}}''' % J(body)
def ask(rid, **r): return {"type": "control_request", "request_id": rid, "request": r}

def claude(turns, model="claude-opus-5-5", hello=None, models=MODELS, context=CONTEXT, usage=USAGE, before=""):
    """A CLI that answers control requests, and plays turns[prompt] for each user message."""
    s = HEAD + r'''
[ -n "$AUTH_EXIT" ] || AUTH='{"loggedIn":true,"email":"dev@nova.local","subscriptionType":"max"}'
case "$*" in
*--version) echo "2.1.12 (Claude Code)"; echo more; exit 0;;
*"auth status --json") say "$AUTH"; exit "${AUTH_EXIT:-0}";;
esac
reply() { say "$(printf '%s' "$1" | sed "s/@ID@/$id/g")"; }
common() {
  id=$(printf '%s' "$line" | sed -n 's/.*"request_id":"\([^"]*\)".*/\1/p')
  uuid=$(printf '%s' "$line" | sed -n 's/.*"uuid":"\([^"]*\)".*/\1/p')
  case "$line" in
''' 
    s += "  *'\"subtype\":\"initialize\"'*) reply " + q(answer({"models": models})) + ";;\n"
    if context is not None: s += "  *'\"subtype\":\"get_context_usage\"'*) reply " + q(answer(context)) + ";;\n"
    if usage is not None: s += "  *'\"subtype\":\"get_usage\"'*) reply " + q(answer(usage) if usage != "error" else '{"type":"control_response","response":{"subtype":"error","request_id":"@ID@","error":"Unknown subtype"}}') + ";;\n"
    s += r'''  *) return 1;;
  esac
}
# Waits for a line that matches, answering control requests meanwhile.
until_line() { while :; do hear; case "$line" in *"$1"*) common; return 0;; esac; common; done; }
command() { say "{\"type\":\"command_lifecycle\",\"command_uuid\":\"$1\",\"state\":\"$2\"}"; }
''' + before + "\n" + (say(hello if hello is not None else init(model)) if hello is not False else "") + "\nwhile :; do\nhear\ncommon && continue\ncase \"$line\" in\n"
    for prompt, body in turns.items():
        s += "*'\"text\":\"" + prompt + "\"'*)\n" + "\n".join(b if isinstance(b, str) and not b.startswith("{") else say(b) for b in body) + "\n;;\n"
    return s + "esac\ndone\n"

ASK_APPROVAL = [
    stream({"type": "message_start", "message": {"id": "msg_1", "usage": {"input_tokens": 120, "cache_read_input_tokens": 30, "cache_creation_input_tokens": 250000, "cache_creation": {"ephemeral_1h_input_tokens": 250000}}}}),
    delta(0, type="thinking_delta", thinking="Checking <tests>..."), delta(1, type="text_delta", text="Running "), delta(1, type="text_delta", text=""), delta(1, type="text_delta", text="go test."),
    stream({"type": "content_block_start", "index": 2, "content_block": {"type": "tool_use", "id": "toolu_1", "name": "Bash"}}),
    delta(2, type="input_json_delta", partial_json='{"command":'), delta(2, type="input_json_delta", partial_json='"go test ./..."}'), delta(9, type="input_json_delta", partial_json="lost"),
    stream({"type": "content_block_stop", "index": 2}), stream({"type": "message_delta", "delta": {"stop_reason": "tool_use"}, "usage": {"output_tokens": 45}}),
    ask("perm_1", subtype="can_use_tool", tool_name="Bash", tool_use_id="toolu_1", input={"command": "go test ./..."}, description="Run unit tests"),
    "until_line perm_1",
    {"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "toolu_1", "content": "PASS\nok 0.12s\n", "is_error": False}, {"type": "text", "text": "x"}]}},
    {"type": "assistant", "message": {"id": "msg_1", "content": [{"type": "text", "text": "Running go test."}, {"type": "thinking", "thinking": "Checking"}], "usage": {"input_tokens": 5, "output_tokens": 50, "cache_read_input_tokens": 250100}}},
    {"type": "assistant", "parent_tool_use_id": "toolu_9", "message": {"id": "msg_sub", "content": [{"type": "tool_use", "id": "t_read", "name": "Read", "input": {"file_path": "/w/a & b.go", "limit": 5.0}}], "usage": {"input_tokens": 7, "output_tokens": 1}}},
    {"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t_read", "content": [{"type": "text", "text": "one"}, {"type": "image"}, {"type": "text", "text": "two"}], "is_error": True}]}},
    result(is_error=False, total_cost_usd=0.0125, usage={"input_tokens": 1200, "output_tokens": 450, "cache_read_input_tokens": 500000, "iterations": [{"input_tokens": 1}, {"input_tokens": 9, "cache_read_input_tokens": 251000}]},
           modelUsage={"claude-opus-5-5": {"contextWindow": 1000000}, "claude-haiku-5-5": {"contextWindow": 200000}}),
]
QUESTIONS = {"questions": [{"header": "Choice", "question": "Pick DB?", "options": [{"label": "SQLite", "description": "Local"}, "Postgres", {"value": "Other"}, 7], "multiSelect": False},
                           {"id": "many", "prompt": "Which?", "multi_select": True, "isOther": False, "options": [{"id": "a", "label": "A"}, {"id": "b", "label": "B"}]}, {"text": "Why?"}]}
PERM = [
    ask("req_ask", subtype="can_use_tool", tool_name="AskUserQuestion", tool_use_id="tu_ask", input=QUESTIONS), "until_line req_ask",
    ask("req_b1", subtype="can_use_tool", tool_name="Bash", display_name="Shell", tool_use_id="b1", input={"command": "echo first"}), "until_line req_b1",
    ask("req_b2", subtype="can_use_tool", tool_name="Bash", tool_use_id="b2", input={"command": "echo <second>", "n": 1.50, "z": None, "a": [1, 2e3]}), "until_line req_b2",
    ask("req_w", subtype="can_use_tool", tool_name="Write", tool_use_id="w", input={"file_path": "/tmp/a.txt", "content": "hi"}, permission_suggestions=[{"type": "x"}]), "until_line req_w",
    ask("req_e", subtype="can_use_tool", tool_name="Edit", tool_use_id="e", input={"path": "/tmp/b", "description": "Change it"}, permission_suggestions=[{"type": "addRules", "rules": [{"toolName": "Edit"}]}]), "until_line req_e",
    ask("req_plan", subtype="can_use_tool", tool_name="ExitPlanMode", tool_use_id="p", input={"plan": "Do X"}), "until_line req_plan",
    ask("req_env", subtype="env_request", title="Need a key", description="For the API"), "until_line req_env",
    ask("req_odd", subtype="hook_callback", callback_id="x"), "until_line req_odd",
    ask("req_none", tool_name="Task", input={"prompt": "x"}), "until_line req_none",
    ask("req_g", subtype="can_use_tool", tool_name="Grep", input={"pattern": "TODO"}), "until_line req_g",
    result(result="done"),
]
WORKING = delta(0, type="text_delta", text="working...")
PNG = "\x89PNG"
CRED = {"env": {"A": "from config", "NOVA_HUB_TOKEN": ""}}
REQ = {"threadId": "thr", "runId": "run", "model": "claude-opus-5-5"}
def sc(name, script, steps, request=REQ, files=None, config=None, driver="claude"):
    out = {"name": name, "driver": driver, "script": script, "steps": steps, "request": request}
    if files: out["files"] = files
    if config: out["config"] = config
    return out
ANN = '{"kind":"browser-annotation","version":1,"page":"Shop","comment":"Make it red","screenshot":{"file":"shot.png","crop":{"x":0,"y":0,"width":1,"height":1}}}'

def claude_scenarios():
    yield sc("a turn with an approval", claude({"ask_approval": ASK_APPROVAL, "again": [{"type": "assistant", "message": {"id": "m2", "content": [{"type": "text", "text": "echo"}, {"type": "thinking", "thinking": "hm"}]}}, result(total_cost_usd=0.5)]}), [
        ["start"], ["wait", "session_started"], ["session"], ["settle"], ["send", {"text": "ask_approval", "turnId": "T1", "messageId": "M1", "runId": " run-2 "}], ["wait", "runtime_request"],
        ["respond", "nope", {"decision": "allow"}], ["respond", "perm_1", {"decision": "allow"}], ["respond", "perm_1", {"decision": "allow"}], ["wait", "turn_completed"], ["settle"],
        ["send", {"text": "again", "turnId": "T2"}], ["wait", "turn_completed"], ["settle"], ["limits"], ["models"], ["close"], ["end"], ["send", {"text": "late"}], ["steer", "s", "late"], ["stop"], ["respond", "x", {}]],
        files={".claude/settings.json": J({"env": {"CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS": "150000"}})})
    yield sc("questions and permissions", claude({"perm": PERM}), [
        ["start"], ["wait", "session_started"], ["send", {"text": "perm", "turnId": "T"}],
        ["wait", "runtime_request"], ["respond", "req_ask", {"decision": "submit", "answers": {"q_1": ["opt_2"], "Which?": ["a", "b", "free text"], "q_3": "because"}}],
        ["wait", "runtime_request"], ["respond", "req_b1", {"decision": "always", "rulePattern": "Glob"}],
        ["wait", "runtime_request"], ["respond", "req_w", {"decision": "later"}],
        ["wait", "runtime_request"], ["respond", "req_e", {"decision": "Always", "updatedInput": {"path": "/tmp/c"}}],
        ["wait", "runtime_request"], ["respond", "req_plan", {"decision": "allow"}],
        ["wait", "runtime_request"], ["respond", "req_env", {"decision": "deny", "note": "not now"}],
        ["wait", "runtime_request"], ["respond", "req_none", {"decision": "deny"}],
        ["wait", "runtime_request"], ["respond", "req_g", {}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]],
        request={**REQ, "permissionMode": "supervised"})
    yield sc("a question that's dismissed, and plan mode under full access", claude({"go": [
        ask("a", subtype="ask_user_question", questions=[{"question": "Q?", "title": "Head"}]), "until_line '\"a\"'", ask("b", subtype="clarify", title="T"), "until_line '\"b\"'",
        ask("p", subtype="can_use_tool", tool_name="ExitPlanMode"), "until_line '\"p\"'", result("error_during_execution", is_error=True, result="it broke")]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "runtime_request"], ["respond", "a", {"decision": "dismiss"}], ["wait", "runtime_request"], ["respond", "b", {"answers": {"x": {"answers": ["1"]}, "y": ["1", "2"]}}],
        ["wait", "runtime_request"], ["respond", "p", {"decision": "allow"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]], request={**REQ, "permissionMode": "full_access"})
    yield sc("steers followed by command_lifecycle, and a stop", claude({"go": [WORKING, 'until_line steer_id; one=$uuid; command "$one" queued; command "$one" started', 'until_line steer_id; two=$uuid; command "$two" queued',
        'until_line interrupt; command "$two" cancelled', result("interrupted"), 'command "$one" cancelled'], "next": [result()]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "text_delta"], ["steer", "steer_folded", "first"], ["wait", "steered"],
        ["steer", "11111111-2222-4333-8444-555555555555", "second", [{"id": "att_1", "filename": "a.txt", "mimeType": "text/plain"}]], ["settle"], ["stop"], ["wait", "turn_completed"], ["settle"], ["drain"],
        ["send", {"text": "next", "turnId": "T2"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    yield sc("steers confirmed in older ways", claude({"go": [WORKING, "until_line steer_id", {"type": "system", "subtype": "steer_ack", "steer_id": "s1"}, "until_line steer_id", {"type": "user", "steer_id": "s2", "message": {"content": "text"}},
        {"type": "system", "subtype": "steered", "steer_id": "unknown", "text": "who?"}, {"type": "user", "steer_id": "s9"}, result()]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "text_delta"], ["steer", "s1", "one"], ["wait", "steered"], ["steer", "s2", "two"], ["wait", "turn_completed"], ["drain"], ["settle"], ["cancel"], ["end"]])
    yield sc("steers still queued at the result", claude({"go": [WORKING, 'until_line steer_id; command "$uuid" queued', "until_line steer_id", result()], "next": [result()]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "text_delta"], ["steer", "s1", "one"], ["settle"], ["steer", "s2", "two"], ["wait", "turn_completed"], ["settle"],
        ["send", {"text": "next", "turnId": "T2"}], ["wait", "turn_completed"], ["drain"], ["settle"], ["cancel"], ["end"]])
    yield sc("a crash with an open tool and an open question", claude({"go": [{"type": "assistant", "message": {"id": "m", "content": [{"type": "tool_use", "id": "open", "name": "Bash", "input": {"command": "sleep 999"}}]}},
        ask("r", subtype="can_use_tool", tool_name="Bash", input={"command": "x"}), "until_line steer_id", "echo 'simulated  crash' >&2; exit 3"]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "runtime_request"], ["settle"], ["steer", "lost", "do not lose me"], ["end"], ["drain"]])
    yield sc("an exit in the middle of a turn, without a failure", claude({"go": [WORKING, "exit 0"]}), [["start"], ["send", {"text": "go", "turnId": "T"}], ["end"]])
    yield sc("an exit after a stop", claude({"go": [WORKING, "until_line interrupt; exit 1"]}), [["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "text_delta"], ["stop"], ["end"]])
    yield sc("killed by a signal", claude({"go": [WORKING, "kill -9 $$"]}), [["start"], ["send", {"text": "go", "turnId": "T"}], ["end"]])
    yield sc("cancelled in the middle of a turn", claude({"go": [WORKING, "until_line never"]}), [["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "text_delta"], ["settle"], ["cancel"], ["end"]])
    yield sc("attachments", claude({"look": [result()], "": [result()]}), [
        ["start"], ["wait", "session_started"], ["send", {"text": "look", "turnId": "T", "attachments": [
            {"id": "1", "path": "@HOME@/shot.png", "filename": "shot.png", "mimeType": "image/png"}, {"id": "2", "path": "@HOME@/notes.txt", "mimeType": "text/plain"}, {"id": "3", "path": "@HOME@/a.annotation.json", "mimeType": "application/vnd.glitched-nova.annotation+json"},
            {"id": "4", "path": "@HOME@/photo", "filename": " me.JPG "}, {"id": "5", "filename": "ghost.pdf"}, {"id": "6"}, {"id": "7", "path": "@HOME@/none.png", "mimeType": "image/png; x=1"}, {"id": "8", "path": "@HOME@/gif"}, {"id": "9", "path": "@HOME@/empty.png"}]}],
        ["settle"], ["steer", "s", "", [{"path": "@HOME@/shot.png", "mimeType": "image/jpg"}]], ["settle"], ["cancel"], ["end"]],
        files={"shot.png": "not really a png", "notes.txt": "hello", "a.annotation.json": ANN, "photo": "jpeg?", "gif": "GIF89a....", "empty.png": ""})
    yield sc("predictions", claude({"go": [{"type": "prompt_suggestion", "suggestion": "too early"}, result(), {"type": "prompt_suggestion", "suggestion": " \"Run the tests\" "}, {"type": "prompt_suggestion", "suggestion": "none"}],
        "bad": [result("error_max_turns"), {"type": "prompt_suggestion", "suggestion": "not after a failure"}], "off": [result(), "until_line paused", {"type": "prompt_suggestion", "suggestion": "Not now"}, "until_line '\"paused\":false'", {"type": "prompt_suggestion", "suggestion": "Now"}]}), [
        ["start"], ["send", {"text": "go", "turnId": "T", "runId": "r9"}], ["wait", "prompt_suggestion"], ["send", {"text": "bad", "turnId": "T2"}], ["wait", "turn_completed"], ["settle"],
        ["send", {"text": "off", "turnId": "T3"}], ["wait", "turn_completed"], ["suggest", False], ["settle"], ["suggest", True], ["wait", "prompt_suggestion"], ["settle"], ["cancel"], ["end"]],
        request={**REQ, "promptSuggestions": True})
    yield sc("the context: windows, compaction, another model", claude({
        "one": [stream({"type": "message_start", "message": {"id": "a", "usage": {"input_tokens": 1000}}}), result(usage={"input_tokens": 5000}, modelUsage={"claude-sonnet-5-5": {"contextWindow": 200000}, "claude-haiku-5-5": {"contextWindow": 9}})],
        "two": [{"type": "system", "subtype": "compact_boundary", "compact_metadata": {"post_tokens": 700}}, {"type": "system", "subtype": "compact_boundary", "compact_metadata": {}}, {"type": "system", "subtype": "compact_boundary", "parent_tool_use_id": "x", "compact_metadata": {"post_tokens": 5}}, result()],
        "three": [init("claude-opus-5-5[1m]"), stream({"type": "message_start", "message": {"usage": {"input_tokens": 2000, "cache_read_input_tokens": 300000}}}), result()]}, model="claude-sonnet-5-5", context={**CONTEXT, "autoCompactThreshold": 150000, "autoWindowAhead": 0, "apiUsage": None}), [
        ["start"], ["wait", "session_started"], ["settle"], ["send", {"text": "one", "turnId": "T1"}], ["wait", "turn_completed"], ["settle"], ["send", {"text": "two", "turnId": "T2"}], ["wait", "turn_completed"], ["settle"],
        ["send", {"text": "three", "turnId": "T3"}], ["wait", "turn_completed"], ["settle"], ["models"], ["cancel"], ["end"]], request={"threadId": "thr", "model": "sonnet"})
    yield sc("the context without the CLI's own word", claude({"one": [stream({"type": "message_start", "message": {"id": "a", "usage": {"input_tokens": 1000}}}), result(modelUsage={"claude-opus-5-5-20261010": {"contextWindow": 1000000}})],
        "two": [stream({"type": "message_start", "message": {"id": "a", "usage": {"input_tokens": 1001}}}), result()]}, model="claude-opus-5-5-20261010", context={"totalTokens": 5}, usage="error"), [
        ["start"], ["send", {"text": "one", "turnId": "T1"}], ["wait", "turn_completed"], ["send", {"text": "two", "turnId": "T1"}], ["wait", "turn_completed"], ["settle"], ["limits"], ["cancel"], ["end"]],
        files={".claude.json": J({"cachedFeatureFlags": {"tengu_glimmering_blanket": {"windows": {"default": 500000}}}}), "ws/.claude/settings.json": J({"modelSettings": {"opus": {"autoCompactWindow": "300k"}}}), "ws/.claude/settings.local.json": J({"env": {"CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "50"}})},
        request={**REQ, "cwd": "@HOME@/ws"})
    yield sc("limits in passing", claude({"go": [{"type": "rate_limit_event", "rate_limit_info": {"status": "allowed_warning", "rateLimitType": "seven_day", "utilization": 0.83, "resetsAt": 4102444800}}, {"type": "rate_limit_event", "rate_limit_info": {"status": "rejected", "rateLimitType": "five_hour", "isUsingOverage": True}},
        stream({"type": "message_start", "message": {"id": "a", "usage": {"input_tokens": 250000, "cache_creation": {"ephemeral_1h_input_tokens": 1}}}}), {"type": "rate_limit_event", "status": "allowed"},
        stream({"type": "message_start", "message": {"id": "a", "usage": {"input_tokens": 250001, "cache_read_input_tokens": 1}}}), result()]}, usage=None), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "turn_completed"], ["settle"], ["limits"], ["cancel"], ["end"]])
    yield sc("lines that aren't what they should be", claude({"go": ["echo 'plain text'; echo; echo '[1]'; echo '{\"type\":5}'", r"printf '{\"type\":\"assistant\",\"message\":{\"id\":\"u\",\"content\":[{\"type\":\"text\",\"text\":\"a\377\302b\"}]}}\n'",
        {"type": "assistant", "message": {"id": "v", "content": "text"}}, {"type": "assistant", "message": {"id": "w", "content": [{"type": "text", "text": 5}, {"type": "text", "text": "é\u2028<&>"}]}}, {"type": "stream_event"}, {"type": "user"}, {"type": "unknown"},
        {"TYPE": "assistant", "Message": {"ID": "x", "content": [{"type": "tool_use", "id": "t", "name": "mcp__a__b", "input": "str"}]}}, {"type": "result", "result": {"an": "object"}},
        "printf '%s' '" + J(result("success", is_error=True, error="why")) + "'; exit 0"]}, hello=False), [["start"], ["send", {"text": "go", "turnId": "T"}], ["end"]])
    long = "x" * 700 + "é" * 300
    yield sc("long output", claude({"go": [{"type": "assistant", "message": {"id": "m", "content": [{"type": "tool_use", "id": "t", "name": "Bash", "input": {"command": long}}]}}, {"type": "user", "message": {"content": [{"type": "tool_result", "tool_use_id": "t", "is_error": True, "content": long + "y" * 200000}]}}, result()]}), [
        ["start"], ["send", {"text": "go", "turnId": "T"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    quiet = [["start"], ["wait", "session_started"], ["settle"], ["cancel"], ["end"]]
    yield sc("arguments: everything", claude({}), quiet, request={**REQ, "providerSessionId": " old ", "model": " claude-fable-5-2 ", "effort": "XHigh", "speed": "ultrafast", "permissionMode": "full_access", "mcpConfigPath": "/mcp.json",
        "skills": {"root": "/skills", "list": [{"name": "a", "path": "/x"}]}, "systemPrompt": " be\nbrief ", "extraArgs": ["--x", ""], "cwd": "@HOME@/ws", "env": {"A": "from request", "B": "b"}}, files={"ws/f": ""}, config={"extraArgs": ["--first"], "env": {"A": "from config"}})
    yield sc("arguments: no tools", claude({}), quiet, request={"disableTools": True, "permissionMode": "full_access", "mcpConfigPath": "/mcp.json", "skills": {"root": "/skills"}, "model": "CLI Default", "effort": "minimal", "speed": "fast"})
    yield sc("arguments: nothing", claude({}), quiet, request={})
    yield sc("arguments: plan", claude({}), quiet, request={"permissionMode": "plan", "effort": "max"})
    yield sc("arguments: edits", claude({}), quiet, request={"permissionMode": "auto_edit", "model": "auto"})
    yield sc("compacting only: no session", claude({}), [["start"]], request={"resumeOnly": True})
    yield sc("compacting only: switched off", claude({}), [["start"]], request={"resumeOnly": True, "providerSessionId": "s", "cwd": "@HOME@/ws"}, files={"ws/.claude/settings.json": J({"idleCompaction": False})})
    yield sc("compacting only: allowed", claude({}), quiet, request={"resumeOnly": True, "providerSessionId": "s"})
    yield sc("no CLI", claude({}), [["start"], ["probe"], ["models"]], config={"binary": "@HOME@/missing"})
    yield sc("a CLI that can't run", claude({}), [["start"]], config={"binary": "@HOME@/plain"}, files={"plain": "x"})
    yield sc("a directory that isn't there", claude({}), [["start"]], request={"cwd": "@HOME@/gone"})
    yield sc("probe", claude({}, usage=None), [["models"], ["probe"], ["models"], ["limits"]])
    yield sc("probe: configured models", claude({}), [["probe"], ["settle"], ["limits"]], files={".claude/settings.json": J({"model": "Fable", "env": {"ANTHROPIC_DEFAULT_OPUS_MODEL": "gateway/custom-opus", "ANTHROPIC_MODEL": "opus", "ANTHROPIC_SMALL_FAST_MODEL": "claude-haiku-5-5"}})})
    yield sc("probe: a model of one's own", claude({}, models=[]), [["probe"], ["settle"]], files={"cfg/settings.json": J({"model": "my-model"})}, config={"env": {"CLAUDE_CONFIG_DIR": "~/cfg"}})
    yield sc("probe: signed out", claude({}), [["probe"], ["models"]], config={"env": {"AUTH": '{"loggedIn":false,"account":{"email":"x@y"},"orgName":"Org","planType":" team "}', "AUTH_EXIT": "1"}})
    yield sc("probe: plain text", claude({}), [["probe"], ["settle"]], config={"env": {"AUTH": "You are Logged In as me", "AUTH_EXIT": "0"}})
    yield sc("probe: broken", HEAD + 'echo "no luck" >&2; exit 7\n', [["probe"], ["ask_limits", True]])
    yield sc("usage without a session", claude({}), [["ask_limits", False], ["limits"], ["ask_limits", True], ["limits"]])
    yield sc("usage refused", claude({}, usage="error"), [["ask_limits", True], ["limits"]])
    yield sc("usage through a session", claude({"go": [result()]}), [["start"], ["wait", "session_started"], ["ask_limits", False], ["limits"], ["settle"], ["cancel"], ["end"]])

# --- Codex ---

def ok(result): return '{"id":@ID@,"result":%s}' % J(result)
def bad(code, message): return '{"id":@ID@,"error":{"code":%d,"message":%s}}' % (code, J(message))
def note(method, **params): return {"method": method, "params": params}
def req(rid, method, **params): return {"id": rid, "method": method, "params": params}
CMODELS = {"data": [
    {"id": "gpt-5.5-codex", "displayName": "GPT-5.5 Codex", "isDefault": True, "inputModalities": ["text", "image"], "supportedReasoningEfforts": [{"reasoningEffort": "low"}], "serviceTiers": [{"id": "priority"}, {"id": "superfast"}, {"id": "Fast"}]},
    {"id": "x", "model": "gpt-5.5", "displayName": " ", "inputModalities": ["text"], "supportedReasoningEfforts": [], "additionalSpeedTiers": []}, {"id": "secret", "hidden": True}, {"displayName": "none"}, {"id": "o4-mini", "contextWindow": 1234, "speeds": ["fast"]}], "nextCursor": "p2"}
CMODELS2 = {"models": [{"id": "gpt-5.5"}, {"id": "gpt"}, {"id": "gpt-4.1-nano", "isDefault": True}], "nextCursor": "p2"}
CLIMITS = {"rateLimits": {"limitId": "codex", "planType": "plus", "primary": {"usedPercent": 64, "windowDurationMins": 300, "resetsAt": 4102444800}, "secondary": {"usedPercent": 12, "windowDurationMins": 10080}}}

def codex(turns, start=None, resume=None, skills=ok({}), limits=ok(CLIMITS), interrupt=ok({}), steer=ok({"turnId": "T1"}), hello=ok({"userAgent": "x"}), sample=ok({"text": "Next: \"run it\""}), pages=None, quirks=""):
    """An app-server that answers requests, and plays turns[prompt] for each turn/start."""
    pages = pages or {"\"cursor\":\"p2\"": ok(CMODELS2), "model/list": ok(CMODELS)}
    s = HEAD + r'''
case "$*" in
*--version) echo "codex-cli 0.99.0"; exit 0;;
*"login status") [ -n "$AUTH" ] || AUTH="Logged in using ChatGPT (dev@nova.local)"; say "$AUTH" >&2; exit "${AUTH_EXIT:-0}";;
esac
# The pause lets the original's caller see an answer before the lines that follow it.
reply() { say "$(printf '%s' "$1" | sed "s/@ID@/$id/g")"; sleep 0.05; }
common() {
  id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\),"jsonrpc".*/\1/p')
  case "$line" in
''' + quirks
    for key, r in [("initialize\"", hello), ("skills/extraRoots/set", skills), ("thread/start", start or ok({"thread": {"id": "th-1", "model": "gpt-5.5-codex", "cwd": "/w"}})), ("thread/resume", resume or ok({"threadId": "th-old", "model": "gpt-5.5"})),
                   *pages.items(), ("account/rateLimits/read", limits), ("turn/interrupt", interrupt), ("turn/steer", steer), ("thread/sample", sample)]:
        if r is not None: s += "  *'" + key + "'*) " + ("reply " + q(r) if r.startswith("{") else r) + ";;\n"
    s += "  *) return 1;;\n  esac\n}\nuntil_line() { while :; do hear; case \"$line\" in *\"$1\"*) common; return 0;; esac; common; done; }\nwhile :; do\nhear\ncommon && continue\ncase \"$line\" in\n"
    for prompt, body in turns.items():
        s += "*'\"text\":\"" + (prompt[:-1] if prompt.endswith("*") else prompt + "\"") + "'*)\n" + "\n".join(("reply " + q(b)) if isinstance(b, str) and b.startswith('{"id":@ID@') else b if isinstance(b, str) else say(b) for b in body) + "\n;;\n"
    return s + "esac\ndone\n"

T1 = ok({"turn": {"id": "T1"}})
def done(status="completed", tid="T1", **more): return note("turn/completed", threadId="th-1", turn={"id": tid, "status": status, **more})
def tok(total, last, tid="T1", window=200000): return note("thread/tokenUsage/updated", threadId="th-1", turnId=tid, tokenUsage={k: v for k, v in {"total": total, "last": last, "modelContextWindow": window}.items() if v is not None})
def tk(i, o=0, c=0, r=0, t=None): return {"inputTokens": i, "cachedInputTokens": c, "outputTokens": o, "reasoningOutputTokens": r, "totalTokens": i + o if t is None else t}
CREQ = {"threadId": "thr", "runId": "run", "model": "gpt-5.5-codex", "cwd": "@HOME@/ws"}
WS = {"ws/f": ""}
CWORK = [T1, note("turn/started", turn={"id": "T1"}), note("item/agentMessage/delta", itemId="m1", delta="working...")]

def codex_scenarios():
    def cs(name, script, steps, request=CREQ, files=None, config=None): return sc(name, script, steps, request, {**WS, **(files or {})}, config, "codex")
    yield cs("a turn", codex({"go": [*CWORK, note("item/reasoning/summaryTextDelta", itemId="r", delta="hm"), note("item/reasoning/textDelta", itemId="r", delta=""),
        note("item/started", item={"id": "c1", "type": "commandExecution", "command": ["ls", "-la", 5], "status": "inProgress"}), note("item/commandExecution/outputDelta", itemId="c1", delta="é1\n"), note("item/commandExecution/outputDelta", itemId="c1", delta="two", stream="stderr"),
        note("item/completed", item={"id": "c1", "type": "commandExecution", "command": "ls -la", "status": "completed", "aggregatedOutput": "é1\ntwo", "exitCode": 0, "durationMs": 12}),
        note("item/started", item={"id": "f1", "type": "fileChange", "changes": [{"path": "a.go", "kind": "add"}, {"path": ""}, {"path": "b & c.go"}]}), note("item/fileChange/outputDelta", itemId="f1", delta="patched"),
        note("item/completed", item={"id": "f1", "type": "fileChange", "status": "declined"}), note("item/completed", item={"id": "c2", "type": "commandExecution", "command": "false", "status": "failed", "aggregatedOutput": "nope", "exitCode": 2}),
        note("item/started", item={"id": "x1", "type": "mcpToolCall", "server": "linear", "tool": "get", "error": None}), note("item/started", item={"id": "x2", "type": "mcpToolCall", "error": {"message": "typed wrong"}}), note("item/started", item={"id": "w1", "type": "webSearch", "query": "go"}),
        note("item/completed", item={"id": "o1", "type": "todoList"}), note("item/completed", item={"id": "m1", "type": "agentMessage", "text": "working..."}), note("item/completed", item={"id": "m2", "type": "agentMessage", "text": "All done"}),
        note("item/completed", item={"id": "u", "type": "userMessage", "text": "go"}), note("error", message="careful", code="warn", retryable=True), note("error", error={"message": "inner"}), note("error", odd=1), note("nobody/knows", x=1), done()]}), [
        ["start"], ["wait", "session_started"], ["session"], ["send", {"text": "go", "turnId": "mine", "messageId": "M1", "runId": "r2", "effort": "high", "speed": "fast", "model": "gpt-5.5"}], ["wait", "turn_completed"], ["settle"], ["limits"], ["models"], ["close"], ["end"],
        ["send", {"text": "late"}], ["steer", "s", "late"], ["stop"], ["respond", "x", {}]], files={"home/f": ""})
    yield cs("usage", codex({"one": [T1, tok(tk(1000, 100, 50), tk(1000, 100, 50)), tok(tk(1500, 150, 60, 5), tk(500, 50, 10, 5)), tok(tk(1500, 150, 60, 5), None), tok(None, tk(7, 1)), done(), tok(tk(1600, 160, 60, 5), tk(100, 10))],
        "two": [ok({"turnId": "T2"}), tok(tk(1700, 170, 60, 5), tk(1, 1), "T1"), tok(tk(2000, 200, 60, 5), tk(300, 30), "T2"), tok(tk(5, 5), tk(5, 5), "T2"), tok(tk(1, 1), None, "T2"), tok(tk(2, 2, t=0), tk(1, 1, t=0), "T2", 0), note("turn/usage", inputTokens=4, outputTokens=2), done(tid="T2")],
        "three": [ok({}), note("turn/usage", inputTokens=4, outputTokens=2, totalTokens=9, turnId="other"), note("turn/usage", inputTokens="4"), note("turn/completed", turnId="", status="weird")]}), [
        ["start"], ["send", {"text": "one"}], ["wait", "turn_completed"], ["settle"], ["send", {"text": "two"}], ["wait", "turn_completed"], ["send", {"text": "three", "turnId": "mine"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    asks = [("c", "item/commandExecution/requestApproval", {"itemId": "i1", "command": "rm <x>", "reason": " why ", "cwd": "/w"}), ("f", "item/fileChange/requestApproval", {"itemId": "i2", "changes": [{"path": "a"}, {"path": "b"}]}),
        ("p", "item/permissions/requestApproval", {"itemId": "i3", "reason": "need", "permissions": {"network": {"enabled": True}, "fileSystem": {"read": ["/r"], "write": ["/a", "/b"], "entries": [{"access": "read", "path": {"path": "/e"}}, {"access": "deny", "path": {"path": "/no"}}, {"access": "write", "path": {"pattern": "*.x"}}]}}}),
        ("u", "item/tool/requestUserInput", {"itemId": "i4", "questions": [{"id": "q1", "header": "H", "question": "Which?", "isOther": True, "options": [{"label": "A", "description": "d"}, {"label": "B"}]}, {"question": "Why?"}]}),
        ("e", "execCommandApproval", {"callId": "i5", "command": ["ls", "-l"], "filePath": "/f"}), ("a", "applyPatchApproval", {"callId": "i6", "fileChanges": {"z.go": {}, "a.go": {}}, "grantRoot": ""}),
        ("m", "mcpServer/elicitation/request", {"serverName": " linear ", "message": "Pick", "url": "http://x", "requestedSchema": {"properties": {"team": {"title": "Team", "description": "Your team", "enum": ["Core", "Web"]}, "name": {"type": "string"}}}}), ("n", "mcpServer/elicitation/request", {"mode": "url", "url": "http://y"})]
    decisions = [{"decision": "allow"}, {"decision": "Always"}, {"decision": "cancel"}, {"decision": "later", "note": "no <b>"}, {"decision": "submit"}]
    answers = {"q1": ["opt_2", "own"], "q_2": "text", "team": ["opt_2"], "name": ["Nel"]}
    for d in decisions:
        body = [T1]
        steps = [["start"], ["send", {"text": "go"}]]
        for i, (k, method, params) in enumerate(asks):
            rid = i + 100 if i % 2 else "req-" + k
            body += [req(rid, method, **params), "until_line '\"id\":" + J(rid) + "'"]
            steps += [["wait", "runtime_request"], ["respond", "codex_req_" + str(rid), {**d, "answers": answers}]]
        yield cs("requests answered with " + d["decision"], codex({"go": [*body, req("odd", "item/unknown/request", x=1), "until_line odd", done()]}), [*steps, ["wait", "turn_completed"], ["settle"], ["respond", "codex_req_100", {}], ["cancel"], ["end"]])
    yield cs("steers", codex({"go": [*CWORK, "until_line turn/steer", "until_line turn/steer", done()]}, quirks="  *turn/steer*refuse*) reply " + q(bad(-32600, "turn is over")) + ";;\n"), [
        ["start"], ["steer", "s0", "no turn yet"], ["wait", "steered"], ["send", {"text": "go"}], ["wait", "text_delta"], ["steer", "s1", "look", [{"path": "@HOME@/a.png", "mimeType": "image/png"}, {"path": "@HOME@/n.txt", "filename": "n.txt", "mimeType": "text/plain"}, {"filename": "ghost"}]], ["steer", "s2", "refuse"], ["wait", "turn_completed"], ["drain"], ["settle"], ["cancel"], ["end"]])
    yield cs("a stop", codex({"go": [*CWORK, note("item/started", item={"id": "c1", "type": "commandExecution", "command": "sleep 9"}), "until_line turn/interrupt", done("interrupted")], "next": [ok({"turn": {"id": "T2"}}), done(tid="T2")]}), [
        ["start"], ["send", {"text": "go"}], ["wait", "tool_call_update"], ["stop"], ["wait", "turn_completed"], ["send", {"text": "next"}], ["wait", "turn_completed"], ["settle"], ["interrupt"], ["settle"], ["cancel"], ["end"]])
    yield cs("a stop that is refused", codex({"go": [*CWORK, "until_line turn/interrupt", done()]}, interrupt=bad(-32000, "nothing to stop")), [["start"], ["send", {"text": "go"}], ["wait", "text_delta"], ["stop"], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    yield cs("a turn that is refused", codex({"go": [bad(-32001, "no <credit>")], "then": [T1, done("failed", error={"message": "out of credit"})]}), [["start"], ["send", {"text": "go"}], ["send", {"text": "then"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    yield cs("a turn that's over before its answer", codex({"go": [note("turn/started", turn={"id": "T1"}), note("item/completed", item={"id": "m", "type": "agentMessage", "text": "quick"}), done(), T1]}), [["start"], ["send", {"text": "go"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]])
    yield cs("predictions", codex({"warm": [T1, done()], "go": [ok({"turn": {"id": "T2"}}), done(tid="T2")], "off": [ok({"turn": {"id": "T3"}}), done(tid="T3")]}), [["start"], ["send", {"text": "warm"}], ["wait", "turn_completed"], ["settle"], ["suggest", True], ["send", {"text": "go", "runId": "r7"}], ["wait", "prompt_suggestion"],
        ["suggest", False], ["send", {"text": "off"}], ["wait", "turn_completed"], ["settle"], ["cancel"], ["end"]], request={**CREQ, "isCaptain": True})
    yield cs("a crash", codex({"go": [*CWORK, note("item/started", item={"id": "c1", "type": "commandExecution", "command": "sleep 9"}), req(5, "execCommandApproval", command="x"), "until_line turn/steer", "echo '  boom ' >&2; exit 2"]}, steer=None), [["start"], ["send", {"text": "go"}], ["wait", "runtime_request"], ["settle"], ["steer", "lost", "keep me"], ["end"], ["drain"]])
    yield cs("cancelled", codex({"go": CWORK}), [["start"], ["send", {"text": "go"}], ["wait", "text_delta"], ["cancel"], ["end"]])
    yield cs("attachments", codex({"look*": [T1, done()], "": [T1, done()]}, quirks="  *'\"input\":[{\"path\"'*) reply " + q(T1) + "; " + say(done()) + ";;\n"), [["start"], ["send", {"text": "look", "attachments": [{"path": "@HOME@/a.annotation.json", "mimeType": "application/vnd.glitched-nova.annotation+json"}, {"path": "@HOME@/shot.png", "mimeType": "image/png"}, {"path": "@HOME@/x", "filename": "x"}]}], ["wait", "turn_completed"],
        ["send", {"text": ""}], ["wait", "turn_completed"], ["send", {"text": "", "attachments": [{"path": "@HOME@/shot.png", "mimeType": "image/png"}]}], ["settle"], ["cancel"], ["end"]], files={"a.annotation.json": ANN})
    quiet = [["start"], ["wait", "session_started"], ["settle"], ["cancel"], ["end"]]
    yield cs("starting: everything", codex({}), quiet, request={**CREQ, "permissionMode": "full_access", "systemPrompt": " be brief ", "codexMcpArgs": ["-c", "mcp_servers.x.url=\"http://y\""], "extraArgs": ["--y"], "skills": {"root": "/skills", "list": [{"name": "a", "path": "/x", "description": "d"}]}, "env": {"A": "b"}}, config={"extraArgs": ["--first"]})
    yield cs("starting: skills refused", codex({}, skills=bad(-32601, "unknown method")), quiet, request={**CREQ, "permissionMode": "plan", "systemPrompt": "be brief", "skills": {"root": "/skills", "list": [{"name": "a", "path": "/x", "description": "d"}]}})
    yield cs("starting: nothing", codex({}, start=ok({})), quiet, request={})
    yield cs("resuming", codex({}), quiet, request={**CREQ, "providerSessionId": " th-old ", "permissionMode": "auto_edit", "systemPrompt": "not repeated"})
    yield cs("resuming: skills refused", codex({}, skills=bad(1, "no"), resume=ok({"thread": {}})), quiet, request={"providerSessionId": "th-old", "model": "auto", "skills": {"root": "/skills", "list": [{"name": "a", "path": "/x"}]}})
    yield cs("resuming: gone", codex({}, resume=bad(-32600, "no rollout found")), [["start"]], request={"providerSessionId": "th-old"})
    yield cs("starting: refused", codex({}, start=bad(-32603, "bad config")), [["start"]])
    yield cs("starting: no hello", codex({}, hello=bad(1, "go away")), [["start"]])
    yield cs("starting: an exit", codex({}, start="exit 4"), [["start"]])
    yield cs("starting: without tools", codex({}), [["start"]], request={"disableTools": True})
    yield cs("no CLI", codex({}), [["start"], ["probe"], ["models"]], config={"binary": "@HOME@/missing"})
    toml = "# model = \"no\"\n\nmodel_provider = \"x\"\nmodel = 'gpt-6 # high' # c\n[profiles.x]\nmodel = \"other\"\n"
    cache = J({"models": [{"slug": "gpt-5.5", "display_name": "GPT-5.5", "context_window": 272000, "supported_reasoning_levels": []}, {"slug": "o4-mini", "context_window": 9}, {"slug": "hid", "visibility": "HIDE", "context_window": 5}, {"slug": "gpt-5.5"}, {"slug": "txt", "input_modalities": ["text"]}, {}]})
    yield cs("probe", codex({}), [["probe"], ["settle"], ["limits"], ["models"]], files={".codex/models_cache.json": cache, ".codex/config.toml": toml})
    one = {"model/list": ok({"data": [{"id": "gpt-5.5"}, {"id": "hid"}]})}
    yield cs("probe: the default from the config", codex({}, pages=one, limits=bad(1, "no")), [["probe"], ["settle"], ["limits"]], files={"c/config.toml": "model=hid\n", "c/models_cache.json": cache}, config={"env": {"CODEX_HOME": "~/c"}})
    yield cs("probe: only files", codex({}, hello="exit 1"), [["probe"], ["limits"]], files={".codex/models_cache.json": cache, ".codex/config.toml": toml})
    yield cs("probe: a list that's broken", codex({}, pages={"model/list": ok({"data": "x"})}), [["probe"]], files={".codex/config.toml": "model = \"gpt-5.5\"\n", ".codex/models_cache.json": cache})
    for name, said in {"signed out": "Not logged in", "an API key": "Logged in using an API key - sk-***", "JSON": '{"authenticated":true,"user":" me ","authMode":"chatgpt"}', "JSON that's broken": '{"x" logged in', "nothing": " "}.items():
        yield cs("probe: " + name, codex({}, pages=one), [["probe"], ["settle"]], config={"env": {"AUTH": said, "AUTH_EXIT": "0" if name != "signed out" else "1"}})
    yield cs("usage without a session", codex({}), [["ask_limits", False], ["limits"], ["ask_limits", True], ["limits"]])
    yield cs("usage through a session", codex({}, limits=ok({"rateLimits": None, "rateLimitsByLimitId": {"codex": {"primary": {"usedPercent": 5}}}})), [["start"], ["ask_limits", False], ["limits"], ["cancel"], ["end"]])
    yield cs("usage refused by a session", codex({}, limits=bad(-32601, "unknown")), [["start"], ["ask_limits", False], ["limits"], ["cancel"], ["end"]])

# --- Antigravity ---

AOPTS = [{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": "gemini-2.5-pro", "options": [{"group": "Gemini", "name": "Gemini Models", "options": [{"value": "gemini-2.5-flash", "name": "Gemini 2.5 Flash", "description": "Fast"}, {"value": "gemini-2.5-pro", "name": "Gemini 2.5 Pro"}]}, {"value": "claude-sonnet-4-5", "name": "Claude Sonnet 4.5"}, {"value": " ", "name": "blank"}, {"value": "gpt-9"}, {"value": "odd"}]},
    {"id": "mode", "name": "Mode", "category": "mode", "type": "select", "currentValue": "default", "options": [{"value": "default", "name": "Default"}, {"value": "plan", "name": "Plan"}, {"value": "accept_edits", "name": "Accept Edits"}, {"value": "bypass_permissions", "name": "Bypass Permissions"}]},
    {"id": "thought_level", "name": "Thinking", "category": "thought_level", "type": "select", "currentValue": "medium", "options": [{"value": "low", "name": "Low"}, {"value": "medium", "name": "Medium"}, {"value": "high", "name": "High"}, {"value": "max", "name": "Max"}]}]
AOLD = {"sessionId": "s-old-style", "models": {"currentModelId": "gemini-2.5-pro", "availableModels": [{"modelId": "gemini-2.5-flash", "name": "Gemini 2.5 Flash"}, {"modelId": "gemini-2.5-pro", "name": "Gemini 2.5 Pro"}, {"modelId": "gemini-2.5-pro"}]}, "modes": {"currentModeId": "default", "availableModes": [{"id": "default", "name": "Default"}, {"id": "plan-mode", "name": "Plan"}, {"id": "x", "name": "Full Access"}]}}
AHELLO = {"protocolVersion": 1, "agentCapabilities": {"loadSession": True, "promptCapabilities": {"image": True}, "mcpCapabilities": {"http": True, "sse": False}}, "agentInfo": {"name": "antigravity", "version": "1.5.18"}}
def ajson(result): return '{"jsonrpc":"2.0","id":@ID@,"result":%s}' % J(result)
def abad(code, message, **more): return '{"jsonrpc":"2.0","id":@ID@,"error":%s}' % J({"code": code, "message": message, **more})
def upd(kind, /, **u): return {"jsonrpc": "2.0", "method": "session/update", "params": {"sessionId": "s-1", "update": {"sessionUpdate": kind, **u}}}
def areq(rid, method, **params): return {"jsonrpc": "2.0", "id": rid, "method": method, "params": params}
def chunk(t): return upd("agent_message_chunk", content={"type": "text", "text": t})
def over(reason="end_turn", **more): return "end_prompt " + q(J({"stopReason": reason, **more}))
def tool(news="tool_call", tid="t1", /, **u): return upd(news, toolCallId=tid, **u)

def acp(turns, new=None, load=None, resume=abad(-32601, "no such method"), hello=AHELLO, opt=None, model=ajson({}), mode=ajson({}), before="", version="agy 1.5.18 (abc)", quirks=""):
    """An agent that answers requests, and plays turns[text] for each session/prompt."""
    s = HEAD + "case \"$*\" in *--version) " + version_line(version) + ";; esac\n" + before + r'''
reply() { say "$(printf '%s' "$1" | sed "s/@ID@/$id/g")"; sleep 0.05; }
end_prompt() { say "{\"jsonrpc\":\"2.0\",\"id\":$pid,\"result\":$1}"; }
fail_prompt() { say "{\"jsonrpc\":\"2.0\",\"id\":$pid,\"error\":$1}"; }
common() {
  id=$(printf '%s' "$line" | sed -n 's/^{"id":\([0-9]*\),"jsonrpc".*/\1/p')
  case "$line" in
''' + quirks
    for key, r in [("initialize\"", ajson(hello) if isinstance(hello, dict) else hello), ("session/new", new or ajson({"sessionId": "s-1", "configOptions": AOPTS})), ("session/load", load or ajson({"configOptions": AOPTS})), ("session/resume", resume),
                   ("session/set_config_option", opt or ajson({})), ("session/set_model", model), ("session/set_mode", mode)]:
        s += "  *'\"method\":\"" + key + "'*) " + "\n".join(("reply " + q(r)) if r.startswith("{") and "@ID@" in r else say(r) if r.startswith("{") else r for r in (r if isinstance(r, list) else [r])) + ";;\n"
    s += "  *) return 1;;\n  esac\n}\nuntil_line() { while :; do hear; case \"$line\" in *\"$1\"*) common; return 0;; esac; common; done; }\nwhile :; do\nhear\ncommon && continue\npid=$id\ncase \"$line\" in\n"
    for prompt, body in turns.items():
        s += "*'\"method\":\"session/prompt\"'*'\"text\":\"" + (prompt[:-1] if prompt.endswith("*") else prompt + "\"") + "'*)\n" + "\n".join(b if isinstance(b, str) else say(b) for b in body) + "\n;;\n"
    return s + "esac\ndone\n"
def version_line(v): return v if "exit" in v else "echo " + q(v) + "; exit 0"

AREQ = {"threadId": "thr", "runId": "run", "cwd": "@HOME@/ws"}
CHOICES = [{"optionId": "o1", "name": "Allow once", "kind": "allow_once"}, {"optionId": "oA", "name": "Always", "kind": "allow_always"}, {"optionId": "n1", "name": "Deny", "kind": "reject_once"}, {"optionId": "nA", "name": "Never", "kind": "reject_always"}]
AWORK = [chunk("working...")]

def acp_scenarios():
    def a(name, script, steps, request=AREQ, files=None, config=None): return sc(name, script, steps, request, {**WS, **(files or {})}, config, "antigravity")
    tail = [["settle"], ["cancel"], ["end"]]
    quiet = [["start"], ["wait", "session_started"], ["session"], *tail]
    turn = [["send", {"text": "go"}], ["wait", "turn_completed"]]
    yield a("a turn", acp({"go": [upd("user_message_chunk", content={"type": "text", "text": "go"}), upd("agent_thought_chunk", content={"type": "text", "text": "hm <b>"}), upd("agent_thought_chunk", content=None), upd("plan", entries=[{"content": "Look", "status": "completed"}, {"content": " Test ", "status": "in_progress"}, {"content": "Ship", "priority": "high"}, {"content": " "}]), upd("plan", entries=[]),
        tool(title="Run go test", kind="execute", status="in_progress", rawInput={"command": "go test ./..."}, locations=[{"path": "a.go", "line": 3}, {"path": ""}]), tool("tool_call_update", status="completed", rawOutput={"output": "ok é"}),
        tool("tool_call", "t2", title="Edit", kind="edit", status="pending"), tool("tool_call_update", "t2", rawInput={"TargetFile": "/x/b.go", "path": "c"}), tool("tool_call_update", "t2", status="failed", content=[{"type": "content", "content": {"type": "text", "text": "no "}}, {"type": "diff", "path": "z.go", "newText": "x"}]),
        tool("tool_call_update", "t3", status="cancelled"), tool("tool_call_update", "t4", title="web_search", status="done", rawOutput="plain"), tool("tool_call_update", "t5", kind="fetch", status="done", rawOutput={"odd": [1, "<x>"]}), tool("tool_call_update", "t6", kind="mcp", title="srv", status="error", error=" why "),
        tool("tool_call", " ", title="nothing"), chunk("All "), upd("agent_message_chunk", content=[{"type": "text", "text": "do"}, "ne"]), upd("agent_message_chunk", text="!"), upd("agent_message_chunk", delta="?"), upd("agent_message_chunk", content={"type": "image"}),
        upd("usage_update", used=4200, size=100000, inputTokens=3000, outputTokens=1200, cost={"amount": 0.015, "currency": "USD"}), upd("usage_update", used=900, size=100, cost={"amount": 2, "currency": "EUR"}), upd("usage_update"), upd("nobody_knows"), "echo not json", {"jsonrpc": "2.0", "method": "other"}, {"jsonrpc": "2.0", "id": 999, "result": {}},
        over(_meta={"usage": {"inputTokens": 3000, "outputTokens": 1200, "totalTokens": 4200, "thoughtTokens": 7, "cachedReadTokens": 5, "cachedWriteTokens": 2}})]}), [
        ["start"], ["wait", "session_started"], ["session"], ["send", {"text": "go", "turnId": "mine", "messageId": "M1", "runId": "r2"}], ["steer", "s", "look"], ["send", {"text": "too soon"}], ["wait", "turn_completed"], ["drain"], ["settle"], ["limits"], ["models"], ["close"], ["end"],
        ["send", {"text": "late"}], ["steer", "s", "late"], ["stop"], ["interrupt"], ["respond", "x", {}]])
    ends = {"usage": over(usage={"inputTokens": 1, "outputTokens": 2, "reasoningTokens": 3, "size": 100}), "reason": over(" max_tokens "), "cancelled": over("Canceled"), "nothing": over(""), "odd": 'end_prompt \'{"stopReason":5,"usage":{"inputTokens":"x","outputTokens":4}}\'', "null": "end_prompt null",
        "error": "fail_prompt " + q(J({"code": -32603, "message": "no <credit>", "data": {"x": 1}})), "cancel": "fail_prompt " + q(J({"code": 5, "message": "Request Cancelled"})), "auth": "fail_prompt " + q(J({"code": -32000, "message": "Sign in"}))}
    yield a("how turns end", acp({k: [chunk(k), v] for k, v in ends.items()}), [["start"], *[s for k in ends for s in [["send", {"text": k}], ["wait", "turn_completed"]]], *tail])
    asks = [("a", {"toolCallId": "t1", "title": "Run shell", "kind": "execute", "rawInput": {"command": "rm -rf <x>"}, "locations": [{"path": "build/tmp"}, {"path": "b"}]}), (7, {"toolCallId": "t2", "title": " ", "kind": "", "rawInput": "text"}), ("c", {"title": "Look", "rawInput": {"CommandLine": "ls", "SearchPath": "/s", "Path": "/s"}}), (9, {"kind": "read", "rawInput": {"path": "/r"}})]
    for d in [{"decision": "allow"}, {"decision": "Always"}, {"decision": "cancel"}, {"decision": "later"}, {"decision": "deny_always"}, {"optionId": " mine ", "decision": "cancel"}, {}]:
        for few in [False, True] if d.get("decision") in ("allow", "Always", "later", "deny_always") else [False]:
            body, steps = [], [["start"], ["send", {"text": "go"}]]
            for i, (rid, call) in enumerate(asks):
                body += [areq(rid, "session/request_permission", sessionId="s-1", toolCall=call, options=([[], [{"optionId": "z", "kind": "other"}], CHOICES[1:2], CHOICES[3:]][i] if few else CHOICES)), "until_line '\"id\":" + J(rid) + "'"]
                steps += [["wait", "runtime_request"], ["respond", "acp_req_" + str(rid), d]]
            yield a("requests answered with " + J(d) + (" among few" if few else ""), acp({"go": [*body, over()]}), [*steps, ["wait", "turn_completed"], ["settle"], ["respond", "acp_req_a", {}], ["cancel"], ["end"]])
    yield a("full access", acp({"go": [areq("p", "session/request_permission", toolCall={"title": "x"}, options=CHOICES), "until_line '\"id\":\"p\"'", areq(4, "session/request_permission", options=[]), "until_line '\"id\":4'", over()]}), [["start"], *turn, *tail], request={**AREQ, "permissionMode": "full_access", "extraArgs": ["--y"], "env": {"A": "b"}}, config={"extraArgs": ["--first"]})
    yield a("requests nobody serves", acp({"go": [areq("f", "fs/read_text_file", path="/x"), "until_line '\"id\":\"f\"'", areq(5, "terminal/<create>"), "until_line '\"id\":5'", over()]}), [["start"], *turn, *tail])
    yield a("a stop", acp({"go": [*AWORK, tool(title="sleep", kind="execute", status="in_progress"), areq("a", "session/request_permission", toolCall={"title": "Run"}, options=CHOICES), "until_line session/cancel", over("cancelled")], "next": [over()]}), [["start"], ["send", {"text": "go"}], ["wait", "runtime_request"], ["stop"], ["wait", "turn_completed"], ["send", {"text": "next"}], ["wait", "turn_completed"], ["interrupt"], ["settle"], ["stop"], *tail])
    yield a("a stop, then an error", acp({"go": [*AWORK, "until_line session/cancel", "fail_prompt " + q(J({"code": -1, "message": "gave up"}))]}), [["start"], ["send", {"text": "go"}], ["wait", "text_delta"], ["stop"], ["wait", "turn_completed"], *tail])
    for code in ["0", "2"]:
        yield a("a crash with " + code, acp({"go": [*AWORK, tool(title="sleep", kind="execute", status="in_progress"), tool("tool_call", "t2", title="more"), areq("a", "session/request_permission", toolCall={"title": "Run"}), "echo '  boom ' >&2; exit " + code]}), [["start"], ["send", {"text": "go"}], ["end"], ["drain"]])
    yield a("cancelled", acp({"go": AWORK}), [["start"], ["send", {"text": "go"}], ["wait", "text_delta"], ["cancel"], ["end"]])
    # The first turn's extras, attachments
    skills = {"root": "/skills", "list": [{"name": "deploy", "path": "/x/SKILL.md", "description": "Ship"}]}
    yield a("instructions and skills", acp({"go": [over()], "more": [over()]}), [["start"], *turn, ["send", {"text": "more"}], ["wait", "turn_completed"], *tail], request={**AREQ, "systemPrompt": " be brief ", "skills": skills})
    yield a("instructions of a resumed session", acp({"go": [over()]}), [["start"], *turn, *tail], request={**AREQ, "providerSessionId": " old ", "systemPrompt": "be brief", "skills": skills})
    files = [{"path": "@HOME@/shot.png", "mimeType": "image/png"}, {"path": "@HOME@/a.annotation.json", "mimeType": "application/vnd.glitched-nova.annotation+json"}, {"path": "@HOME@/shot.png"}, {"path": "@HOME@/n.txt", "filename": "n.txt", "mimeType": "text/plain"}, {"path": "@HOME@/gone.png", "mimeType": "image/png"}, {"filename": "ghost"}, {}, {"data": "iVBORw0KGgo=", "filename": "d"}, {"data": "R0lGODlhAQ==", "mimeType": "IMAGE/GIF"}]
    looks = [["start"], ["send", {"text": "look", "attachments": files}], ["wait", "turn_completed"], ["send", {"text": ""}], ["wait", "turn_completed"], ["send", {"text": "", "attachments": files[3:4]}], ["wait", "turn_completed"], *tail]
    some = {"shot.png": PNG + "\r\n\x1a\n", "n.txt": "hi", "a.annotation.json": ANN}
    look = {"look*": [over()], "*": [over()], "[Att*": [over()]}
    yield a("attachments", acp(look), looks, files=some)
    yield a("attachments without images", acp(look, hello={**AHELLO, "agentCapabilities": {"promptCapabilities": {"image": False}}}), looks, files=some)
    # The start
    mcp = J({"mcpServers": {"nova": {"command": "/bin/nova", "args": ["mcp", "--x"], "env": {"Z": "2", "A": "1"}}, "far": {"type": "http", "url": " https://x ", "headers": {"X-B": "2", "Auth": "t"}}, "bare": {"url": "https://y"}, "ev": {"type": "sse", "url": "https://z"}, "no": {"type": "http"}, "empty": {}, "std": {"type": "stdio", "command": " c "}}})
    full = {**AREQ, "model": "gemini-2.5-flash", "effort": "high", "permissionMode": "plan", "mcpConfigPath": "@HOME@/mcp.json"}
    new_opts = json.loads(J(AOPTS)); new_opts[0]["currentValue"] = "from-the-answer"; new_opts[2]["currentValue"] = "high"
    yield a("starting: everything", acp({"go": [over()]}), [["start"], ["session"], ["send", {"text": "go", "model": "Claude Sonnet 4.5", "effort": "max"}], ["wait", "turn_completed"], ["send", {"text": "go", "model": "auto", "effort": "max"}], ["wait", "turn_completed"], ["models"], *tail], request=full, files={"mcp.json": mcp})
    yield a("starting: with sse only", acp({}, hello={"agentCapabilities": {"mcpCapabilities": {"sse": True}}}), quiet, request=full, files={"mcp.json": mcp})
    yield a("starting: a broken MCP file", acp({}), quiet, request=full, files={"mcp.json": "{\"mcpServers\": 5}"})
    yield a("starting: options in the answer", acp({"go": [upd("config_option_update", configOptions=AOPTS), upd("current_mode_update", currentModeId="plan"), over()]}, opt=ajson({"configOptions": new_opts})), [["start"], ["send", {"text": "go", "model": "gemini-2.5-pro", "effort": "low"}], ["wait", "turn_completed"], ["send", {"text": "go", "model": "gemini-2.5-pro", "effort": "high"}], ["wait", "turn_completed"], *tail], request=full)
    yield a("starting: options refused", acp({"go": [over()]}, opt=abad(-32602, "no such value")), [["start"], ["send", {"text": "go", "model": "gpt-9", "effort": "max"}], ["wait", "turn_completed"], *tail], request=full)
    yield a("starting: the old style", acp({"go": [over()]}, new=ajson(AOLD)), [["start"], ["session"], ["send", {"text": "go", "model": "unheard-of"}], ["wait", "turn_completed"], *tail], request=full)
    yield a("starting: the old style, refused", acp({}, new=ajson(AOLD), model=abad(1, "no"), mode=abad(1, "no")), quiet, request=full)
    for m in ["supervised", "auto_edit", "full_access", "plan"]:
        yield a("starting: %s in the old style" % m, acp({}, new=ajson({**AOLD, "modes": {"currentModeId": "zz", "availableModes": AOLD["modes"]["availableModes"] + [{"id": "code", "name": "Code"}, {"id": "ask-first", "name": "Ask"}]}})), quiet, request={**AREQ, "permissionMode": m})
        yield a("starting: %s as an option" % m, acp({}), quiet, request={**AREQ, "permissionMode": m, "effort": {"supervised": "minimal", "auto_edit": "xhigh", "full_access": "medium", "plan": "low"}[m]})
    yield a("starting: nothing", acp({"go": [over()]}, new=ajson({}), hello={}), [["start"], ["send", {"text": "go", "model": "m", "effort": "low"}], ["wait", "turn_completed"], *tail], request={})
    yield a("starting: a bad session", acp({}, new='{"id":@ID@,"result":{"sessionId":5,"configOptions":"x"}}'), quiet)
    yield a("starting: refused", acp({}, new=abad(-32603, "bad config", data="more"), before="echo ' oops ' >&2; sleep 0.1\n"), [["start"]])
    yield a("starting: signed out", acp({}, new=abad(-32000, "Authentication required")), [["start"]])
    yield a("starting: signed out in words", acp({}, new=abad(7, "Bad Credentials")), [["start"]])
    yield a("starting: no hello", acp({}, hello=abad(1, "go away")), [["start"]])
    yield a("starting: an exit", acp({}, new="echo bad >&2; exit 4"), [["start"]])
    yield a("starting: an exit at once", acp({}, before="echo bad >&2; hear; exit 4\n"), [["start"]])
    yield a("starting: without tools", acp({}), [["start"]], request={"disableTools": True})
    yield a("starting: no such directory", acp({}), [["start"]], request={"cwd": "@HOME@/nowhere"})
    # Old sessions
    old = {**AREQ, "providerSessionId": " old ", "model": "gemini-2.5-pro"}
    replay = [chunk("OLD"), tool(title="old", status="in_progress"), upd("available_commands_update", availableCommands=[{"name": "/Compact"}, {"name": "help"}])]
    yield a("resuming", acp({"go": [chunk("new"), over()]}, load=[J(x) for x in replay] + [ajson({"configOptions": AOPTS})]), [["start"], ["session"], *turn, *tail], request=old)
    yield a("resuming: gone", acp({"go": [chunk("new"), over()]}, load=[J(chunk("OLD")), abad(-32002, "session not found")]), [["start"], ["session"], *turn, *tail], request=old)
    no_load = {"agentCapabilities": {}}
    yield a("resuming: can't load", acp({}, hello=no_load, resume=ajson({"sessionId": "s-r"})), quiet, request=old)
    only = {**old, "resumeOnly": True}
    commands = lambda names: J(upd("available_commands_update", availableCommands=[{"name": n} for n in names]))
    loaded = ajson({"configOptions": AOPTS})
    yield a("compacting", acp({"/compact": [chunk("ok"), over()]}, load=[commands(["/compact"]), loaded]), [["start"], ["send", {"text": "/compact"}], ["wait", "turn_completed"], *tail], request=only)
    yield a("compacting: commands in the answer", acp({}, load=ajson({"configOptions": AOPTS, "availableCommands": [{"name": "Compact"}]})), quiet, request=only)
    yield a("compacting: no word of commands", acp({}), quiet, request=only)
    yield a("compacting: not offered", acp({}, load=[commands(["help"]), loaded]), [["start"]], request=only)
    yield a("compacting: another model", acp({}, load=[commands(["compact"]), loaded]), [["start"]], request={**only, "model": "claude-sonnet-4-5"})
    yield a("compacting: no id", acp({}), [["start"]], request={**only, "providerSessionId": " "})
    yield a("compacting: gone", acp({}, load=abad(-32002, "gone")), [["start"]], request={**only, "providerSessionId": "o\"ld\n"})
    yield a("compacting: only resumes", acp({}, hello=no_load, resume=ajson({"models": AOLD["models"]})), quiet, request=only)
    # Probes
    yield a("probe", acp({}), [["models"], ["probe"], ["settle"], ["limits"], ["models"]])
    yield a("probe: the old style", acp({}, new=ajson(AOLD), version="exit 3"), [["probe"], ["models"]], config={"extraArgs": ["--first"]})
    yield a("probe: no images, no version", acp({}, version="echo; exit 0", hello={"agentCapabilities": {"promptCapabilities": {"image": False}}, "agentInfo": {"version": " 9 "}}, new=ajson({"sessionId": "x"})), [["probe"], ["models"]])
    yield a("probe: questions back", acp({}, new=[J(areq("w", "fs/<read>")), "until_line '\"id\":\"w\"'", J(areq(8, "x/y", a=1)), "until_line '\"id\":8'", '{"jsonrpc":"2.0","id":3,"result":{}}', '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"q"}}']), [["probe"]])
    for name, how in {"signed out": dict(new=abad(-32000, "Authentication required")), "signed out by the methods": dict(new=abad(-32603, "Session refused"), hello={**AHELLO, "authMethods": [{"id": "google"}]}), "a refusal": dict(new=abad(-32603, "Session refused")), "no hello": dict(hello=abad(3, "go away")), "no hello, signed out": dict(hello=abad(3, "please LOGIN")),
                      "an exit": dict(hello="echo ' broken pipe ' >&2; exit 4"), "an exit, signed out": dict(hello="echo 'Error: Not logged in' >&2; exit 4"), "a silent exit": dict(new="exit 0")}.items():
        yield a("probe: " + name, acp({}, **how), [["probe"], ["models"], ["probe"]])
    yield a("no CLI", acp({}), [["start"], ["probe"], ["models"]], config={"binary": "@HOME@/missing"})
    yield a("usage", acp({}), [["probe"], ["limits"]])

# --- Random lines ---

import os, random

def claude_fuzz():
    r = random.Random(int(os.environ.get("SEED", "1")))
    pick = r.choice
    ids = ["t1", "t2", "t3", ""]
    msgs = ["m1", "m2", "m3", ""]
    odd = [None, 5, "x", [], {}, True]
    def maybe(d, p=.85): return {k: v for k, v in d.items() if r.random() < p}
    def spoil(d):
        "Now and then a value of the wrong type."
        if r.random() < .06 and d: d[pick(list(d))] = pick(odd)
        return d
    def usage(): return pick([None, spoil(maybe({"input_tokens": pick([0, 10, 90000]), "output_tokens": pick([0, 5, 70]), "cache_read_input_tokens": pick([0, 100000, 250000]), "cache_creation_input_tokens": pick([0, 7]), "cache_creation": pick([None, {"ephemeral_1h_input_tokens": 5}, {"ephemeral_5m_input_tokens": 5}])}, .7))])
    def tool_input(): return pick([{}, {"command": "ls -la"}, {"file_path": "/w/a.go", "x": 1}, {"path": " p ", "paths": ["q", 3]}, "text", None, {"description": "Do <it>"}, {"questions": QUESTIONS["questions"]}, {"command": 5, "notebook_path": "/n"}])
    names = ["Bash", "Read", "Edit", "mcp__a__b", "AskUserQuestion", "ExitPlanMode", "", "Task"]
    models = ["claude-opus-5-5", "claude-opus-5-5[1m]", "claude-sonnet-5-5", "opus", ""]
    def block(): return spoil(pick([{"type": "text", "text": pick(["", "hello", "é\n"])}, {"type": "thinking", "thinking": pick(["", "hm"])}, {"type": "tool_use", "id": pick(ids), "name": pick(names), "input": tool_input()}, {"type": "image"}]))
    def content(): return pick(["plain", None, "", [{"type": "text", "text": "a"}, {"type": "x"}, {"type": "text", "text": "b"}], [{"type": "text", "text": 5}], {"k": "<v>"}, "out " * 200])
    def event():
        i = pick([0, 1, 2])
        return spoil(pick([
            {"type": "message_start", "message": maybe({"id": pick(msgs), "usage": usage()})}, {"type": "message_delta", "delta": {"stop_reason": "x"}, "usage": usage()}, {"type": "message_stop"},
            {"type": "content_block_start", "index": i, "content_block": maybe({"type": pick(["tool_use", "tool_use", "text"]), "id": pick(ids), "name": pick(names)}, .95)},
            {"type": "content_block_delta", "index": i, "delta": pick([{"type": "text_delta", "text": pick(["", "chunk "])}, {"type": "thinking_delta", "thinking": pick(["", "think "])}, {"type": "input_json_delta", "partial_json": pick(["{\"command\":", "\"ls\"}", "{}", "\\"])}, {"type": "signature_delta"}])},
            {"type": "content_block_stop", "index": i}]))
    def line():
        k = r.random()
        if k < .36: d = {"type": "stream_event", "event": event()}
        elif k < .50: d = {"type": "assistant", "message": spoil(maybe({"id": pick(msgs), "content": pick([[block() for _ in range(r.randint(0, 3))], "text"]) if r.random() < .1 else [block() for _ in range(r.randint(0, 3))], "usage": usage()}, .92))}
        elif k < .62: d = {"type": "user", "message": spoil({"role": "user", "content": pick([[spoil(maybe({"type": "tool_result", "tool_use_id": pick(ids), "content": content(), "is_error": pick([True, False])}, .93)) for _ in range(r.randint(0, 2))], "said"])})}
        elif k < .68: d = {"type": "control_request", "request_id": pick(["r1", "r2", "r3"]), "request": spoil(maybe({"subtype": pick(["can_use_tool", "can_use_tool", "clarify", "env_request", "odd", ""]), "tool_name": pick(names), "display_name": pick(["", "Nice"]), "tool_use_id": "tu", "input": tool_input(), "title": pick(["", " Title "]), "description": pick(["", "Why"]), "questions": pick([None, [{"question": "Q", "header": pick(["", "H"])}, 5]])}, .8))}
        elif k < .72: d = {"type": "system", "subtype": pick(["init", "", "status"]), "model": pick(models), "tools": pick([None, ["A"]]), "cwd": pick(["", "/w"])}
        elif k < .78: d = {"type": "system", "subtype": "compact_boundary", "compact_metadata": pick([{"post_tokens": pick([0, 900, 150000])}, None])}
        elif k < .82: d = {"type": "rate_limit_event", "rate_limit_info": {"status": pick(["allowed", "rejected", "allowed_warning", "x"]), "rateLimitType": pick(["five_hour", "x"]), "utilization": .5}}
        elif k < .85: d = {"type": "prompt_suggestion", "suggestion": pick(["Do it", "none", 5])}
        elif k < .87: d = {"type": "command_lifecycle", "command_uuid": pick(["x", ""]), "state": pick(["queued", "started", "cancelled"])}
        elif k < .92:
            c = json.loads(J(CONTEXT)); c = maybe(c, .85); c["autoWindowAhead"] = pick([0, 400000, 900000]); c["autoCompactThreshold"] = pick([0, 167000, 967000]); c["isAutoCompactEnabled"] = pick([True, True, False, None])
            d = {"type": "control_response", "response": {"subtype": pick(["success", "success", "error"]), "request_id": pick(["ctx_1", "ctx_2", "other", ""]), "response": c}}
        else: d = result(pick(["success", "success", "interrupted", "error_max_turns"]), **spoil(maybe({"is_error": pick([True, False]), "result": pick(["", "done"]), "error": pick(["", "bad"]), "total_cost_usd": pick([0, .25]), "usage": usage(), "modelUsage": pick([None, {"claude-opus-5-5": {"contextWindow": 200000}}, {"claude-opus-5-5": {"contextWindow": 1000000}, "claude-sonnet-5-5": {"contextWindow": 200000}}])}, .7)))
        if r.random() < .12: d["parent_tool_use_id"] = "sub"
        if r.random() < .1: d["session_id"] = pick(["s1", "s2", ""])
        return J(spoil(d) if r.random() < .3 else d)
    for n in range(int(os.environ.get("COUNT", "24"))):
        body = HEAD + "say " + q(J(init(pick(models)))) + "\nuntil=1\nwhile :; do hear; case \"$line\" in *'\"type\":\"user\"'*) break;; esac; done\ncat <<'EOF_LINES'\n" + "\n".join(line() for _ in range(int(os.environ.get("LINES_EACH", "70")))) + "\nEOF_LINES\nexit " + pick(["0", "3"]) + "\n"
        yield sc("random lines %d" % n, body, [["start"], ["wait", "session_started"], ["send", {"text": "go", "turnId": "T", "messageId": "M"}], ["end"], ["limits"], ["models"]],
                 request=maybe({**REQ, "promptSuggestions": True, "permissionMode": "supervised"}), files={".claude/settings.json": J(pick([{}, {"autoCompactWindow": "300k"}, {"env": {"CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "60"}}]))})

def codex_fuzz():
    r = random.Random(int(os.environ.get("SEED", "1")))
    pick = r.choice
    odd = [None, 5, "x", [], {}, True]
    def maybe(d, p=.85): return {k: v for k, v in d.items() if r.random() < p}
    def spoil(d, p=.05):
        if r.random() < p and d: d[pick(list(d))] = pick(odd)
        return d
    ids = ["i1", "i2", "i3", ""]
    turns = ["T1", "T1", "T1", "T2", ""]
    def item(): return spoil(maybe({"id": pick(ids), "type": pick(["commandExecution", "commandExecution", "fileChange", "mcpToolCall", "webSearch", "agentMessage", "reasoning", "userMessage", "Bash", ""]), "status": pick(["completed", "FAILED", "declined", "inProgress"]), "text": pick(["", "said"]),
        "command": pick(["ls <x>", ["a", 5, "b"], None, 7]), "aggregatedOutput": pick(["", "out " * 200, "é"]), "exitCode": pick([None, 0, 1, -1]), "durationMs": pick([0, 3]), "server": pick(["", "s"]), "tool": "t", "query": "q " * 150, "error": pick(["", "bad"]), "changes": pick([[], [{"path": "a"}, {"kind": "x"}, {"path": "b"}]])}))
    def tk2(): return pick([None, spoil(maybe({"inputTokens": pick([0, 100, 5000]), "cachedInputTokens": pick([0, 50]), "cacheWriteInputTokens": pick([0, 2]), "outputTokens": pick([0, 10, 900]), "reasoningOutputTokens": pick([0, 4]), "totalTokens": pick([0, 110, 9000])}))])
    def question(): return pick([5, spoil(maybe({"id": pick(["q", ""]), "question": "Q?", "header": "h", "isOther": pick([True, False]), "options": pick([None, ["a", {"label": "b"}, {"value": "c", "id": " z "}, 5]])}))])
    def line():
        k = r.random()
        if k < .18: d = note(pick(["item/started", "item/completed"]), item=item())
        elif k < .3: d = note("item/completed", item=item())
        elif k < .5: d = note(pick(["item/agentMessage/delta", "item/reasoning/textDelta", "item/reasoning/summaryTextDelta", "item/commandExecution/outputDelta", "item/fileChange/outputDelta"]), **spoil(maybe({"itemId": pick(ids), "delta": pick(["", "d é", "x" * 600]), "stream": pick(["", "stderr"])})))
        elif k < .64: d = note("thread/tokenUsage/updated", **spoil(maybe({"turnId": pick(turns), "tokenUsage": maybe({"total": tk2(), "last": tk2(), "modelContextWindow": pick([0, 200000])})})))
        elif k < .67: d = note("turn/usage", **(tk2() or {}))
        elif k < .72: d = note("turn/started", **spoil(maybe({"turn": pick([{"id": pick(turns)}, None, 5]), "turnId": pick(turns)})))
        elif k < .77: d = note("turn/completed", **spoil(maybe({"turn": pick([maybe({"id": pick(turns), "status": pick(["completed", "failed", "interrupted", "Canceled", "error", ""]), "error": pick([None, {"message": "why"}, "text"])}), 5]), "turnId": pick(turns), "status": pick(["", "failed"])})))
        elif k < .81: d = note("error", **spoil(maybe({"message": pick(["", "m"]), "code": pick(["", "c", 5]), "retryable": pick([True, "yes"]), "error": pick([{"message": "in"}, "text", None])})))
        elif k < .83: d = {"id": pick([900, "x", None]), "result": {}}
        elif k < .85: d = note("account/rateLimits/updated", rateLimits=pick([None, {"primary": {"usedPercent": pick([5, 50])}}, {"limitId": "z", "primary": {"usedPercent": 1}}]))
        else:
            d = req(pick([1, 2, "r", "\"q\"", 7.5]), pick(["item/commandExecution/requestApproval", "execCommandApproval", "item/fileChange/requestApproval", "item/permissions/requestApproval", "item/tool/requestUserInput", "mcpServer/elicitation/request", "strange"]), **spoil(maybe({
                "itemId": pick(ids), "callId": "call", "command": pick(["x", ["y", "z"], 5]), "reason": pick(["", " r "]), "description": "D", "message": "M", "serverName": pick(["", " srv "]), "url": pick(["", "http://u"]), "filePath": pick(["", "/f"]), "grantRoot": pick(["", "/g"]),
                "paths": pick([[], ["/p", "/q"]]), "changes": pick([[], [{"path": "c1"}, {}, {"path": "c2"}]]), "fileChanges": pick([None, {"b": 1, "a": 2}]), "questions": pick([None, [question(), question()]]),
                "permissions": pick([None, {"network": pick([None, {"enabled": pick([True, False, None])}]), "fileSystem": pick([None, maybe({"read": ["/r"], "write": ["/w", "/v"], "entries": [{"access": pick(["", "deny", "read"]), "path": pick([{"path": "/e"}, {"pattern": "*"}, {}])}]})])}]),
                "requestedSchema": pick([None, {"properties": {"b": {"title": pick(["", "T"]), "description": pick(["", " d "]), "enum": pick([None, ["1", "2"]])}, "a": {}}}])}, .45), .08))
        return J(d)
    for n in range(int(os.environ.get("COUNT", "24"))):
        body = "cat <<'EOF_LINES'\n" + "\n".join(line() for _ in range(int(os.environ.get("LINES_EACH", "70")))) + "\nEOF_LINES\nexit " + pick(["0", "3"])
        yield sc("random lines %d" % n, codex({"go": [T1, body]}), [["start"], ["send", {"text": "go", "turnId": "T", "messageId": "M"}], ["end"], ["limits"]], maybe(CREQ), WS, None, "codex")

def acp_fuzz():
    r = random.Random(int(os.environ.get("SEED", "1")))
    pick = r.choice
    odd = [None, 5, "x", [], {}, True]
    def maybe(d, p=.85): return {k: v for k, v in d.items() if r.random() < p}
    def spoil(d, p=.05):
        if r.random() < p and d: d[pick(list(d))] = pick(odd)
        return d
    def raw_input(): return pick([{}, None, {"command": "ls <x>"}, {"cmd": " a "}, {"path": " p ", "paths": ["q", 3]}, "text", 5, ["a"], {"TargetFile": "/t", "AbsolutePath": "/t", "Path": 5}, {"description": "Do é"}, {"CommandLine": "c", "DirectoryPath": "/d"}])
    def content(d=0): return pick(["plain", None, "", 5, {"type": "text", "text": pick(["", "said é"])}, {"type": "diff", "path": "d.go"}, {"type": "content", "content": content(d + 1) if d < 3 else "deep"}, [content(d + 1), content(d + 1)] if d < 3 else [], "out " * 200])
    def raw_output(): return pick([None, "", "s", 5, {"output": "o"}, {"stdout": " ", "text": "t"}, {"error": "bad"}, {"odd": "<v>"}, [], {}, "y " * 300])
    def usage(): return spoil(maybe({"used": pick([0, 10, 900]), "size": pick([0, 100, 1000]), "inputTokens": pick([0, 5]), "outputTokens": pick([0, 7]), "cachedReadTokens": pick([0, 3]), "cachedWriteTokens": pick([0, 2]), "thoughtTokens": pick([0, 4]), "reasoningTokens": pick([0, 6]), "totalTokens": pick([0, 50]), "cost": pick([None, {"amount": .5}, {"amount": 1.25, "currency": pick(["usd", "EUR"])}, 5])}, .6), .08)
    def update():
        k = r.random()
        if k < .2: return upd(pick(["agent_message_chunk", "agent_thought_chunk"]), **spoil(maybe({"content": content(), "text": pick(["", "t"]), "delta": pick(["", "d"])}, .6)))
        if k < .7: return upd(pick(["tool_call", "tool_call_update"]), **spoil(maybe({"toolCallId": pick(["a", "b", "c", " a ", ""]), "title": pick(["", "Run <it>", "read_file", "Edit"]), "kind": pick(["", "execute", "edit", "delete", "move", "read", "search", "fetch", "mcp", "think", "Other"]), "status": pick(["pending", "in_progress", "Completed", "done", "failed", "cancelled", "", "odd"]),
            "rawInput": raw_input(), "rawOutput": raw_output(), "content": content(), "locations": pick([[], [{"path": "l", "line": 4}], [{"path": "l", "line": "x"}], [{"path": ""}, {"path": "m"}]]), "error": pick(["", " e "])}, .6), .04))
        if k < .76: return upd("plan", **spoil({"entries": pick([[], [spoil(maybe({"content": pick(["c", " "]), "priority": "p", "status": pick(["done", "in_progress", "x"])})) for _ in range(3)], 5])}))
        if k < .86: return upd("usage_update", **usage())
        if k < .9: return upd("current_mode_update", currentModeId=pick(["plan", "", 5]))
        if k < .94: return upd("config_option_update", configOptions=pick([AOPTS, [], None, 5]))
        return upd(pick(["available_commands_update", "odd", ""]), availableCommands=pick([[{"name": "/x"}], 5]))
    def line():
        k = r.random()
        if k < .84: d = update()
        elif k < .86: d = {"jsonrpc": "2.0", "method": "session/update", "params": pick([None, 5, {}, {"update": 5}, {"update": None}])}
        elif k < .88: d = {"jsonrpc": "2.0", "id": pick([900, "x", None]), pick(["result", "error"]): pick([{}, None, {"code": 1, "message": "m"}])}
        else: d = areq(pick([1, 2, "r", "\"q\"", 7.5]), pick(["session/request_permission"] * 5 + ["strange"]), **spoil(maybe({"toolCall": spoil(maybe({"toolCallId": "tc", "title": pick(["", " Title ", "execute"]), "kind": pick(["", "execute", "read"]), "rawInput": raw_input(), "locations": pick([[], [{"path": "l"}, {"path": "m"}], None])})), "options": pick([CHOICES, [], None, [5]])}), .08))
        return J(d)
    for n in range(int(os.environ.get("COUNT", "24"))):
        end = pick([over(), over(pick(["", "cancelled"]), usage=usage()), over(_meta={"usage": usage()}), "fail_prompt " + q(J({"code": 9, "message": "m"})), ":"])
        body = "cat <<'EOF_LINES'\n" + "\n".join(line() for _ in range(int(os.environ.get("LINES_EACH", "70")))) + "\nEOF_LINES\n" + end + "\nexit " + pick(["0", "3"])
        yield sc("random lines %d" % n, acp({"go": [body]}), [["start"], ["send", {"text": "go", "turnId": "T", "messageId": "M"}], ["end"]], maybe({**AREQ, "permissionMode": pick(["supervised", "full_access"])}), WS, None, "antigravity")

if __name__ == "__main__":
    which = {"claude": claude_scenarios, "claude_fuzz": claude_fuzz, "codex": codex_scenarios, "codex_fuzz": codex_fuzz, "acp": acp_scenarios, "acp_fuzz": acp_fuzz}
    print("[")
    print(",\n".join(J(s) for s in which[sys.argv[1]]()))
    print("]")
