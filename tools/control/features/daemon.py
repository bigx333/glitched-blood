"""The daemon by itself: `nova status`, pairing, hubs and MCP."""
import json, urllib.error, urllib.request
from journeys_runner import journey


def post(url, body):
    q = urllib.request.Request(url, json.dumps(body).encode(), {"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(q, timeout=5) as a: return a.status, json.load(a)
    except urllib.error.HTTPError as e: return e.code, {}


@journey("Daemon, CLI and MCP", gui=False)
def cli_pairing_and_mcp(j):
    s = json.loads(j.run.cli("status", "--json").stdout)
    j.check("status says running and ready", s["running"] and s["ready"] and s["protocolVersion"] == 1 and s["dataDir"] == j.run.data, s)
    hubs = json.loads(j.run.cli("hub", "list", "--json").stdout)
    j.equal("the local hub is the active one", hubs.get("activeHubId"), "local")
    p = json.loads(j.run.cli("pair", "--json").stdout)
    code, got = post(p["localAddress"] + "/api/pair/redeem", {"code": p["code"]})
    j.check("a pairing code works", code == 200 and got.get("token") and got.get("hostId"), (code, sorted(got)))
    j.check("and only once", post(p["localAddress"] + "/api/pair/redeem", {"code": p["code"]})[0] == 409)
    j.check("the database holds no token as it is", got.get("token", "?") not in str(j.run.sql("SELECT * FROM remote_tokens")))
    tools = [t["name"] for t in j.run.mcp("list")["result"]["tools"]]
    j.equal("the tools an agent sees at once", sorted(tools), ["clarify_questions", "html_preview", "html_render", "reply_actions", "request_credentials", "show_image", "show_visual", "thread_get", "thread_read_item", "todos_set", "tool_call", "tool_search"])
    j.check("others are found by searching", "issue_create" in json.dumps(j.run.mcp("tool_search", {"query": "issue"})))
    j.check("and work", not j.run.mcp("issue_list").get("result", {}).get("isError"))
    r = j.run.cli("status", ours=False)
    j.check("status in words", r.returncode == 0 and str(s["port"]) in r.stdout, r.stdout + r.stderr)
