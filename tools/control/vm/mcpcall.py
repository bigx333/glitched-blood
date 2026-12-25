"""In the VM: mcpcall.py OUT THREAD PROJECT TOOL JSON: calls a tool of `nova mcp` as an agent does. The tool may wait for the
user; OUT gets its answer when it comes."""
import json, os, subprocess, sys
out, thread, project, tool, args = sys.argv[1:]
env = {"HOME": os.getcwd() + "/home", "PATH": os.getcwd() + "/bin:/usr/bin:/bin", "NOVA_DISABLE_KEYCHAIN": "1", "TMPDIR": os.getcwd() + "/home"}
p = subprocess.Popen(["./Glitched Nova Blood.app/Contents/MacOS/nova", "mcp", "--data-dir", os.getcwd() + "/home/.nova-blood", "--thread", thread, "--project", project], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env)


def ask(n, method, params):
    p.stdin.write(json.dumps({"jsonrpc": "2.0", "id": n, "method": method, "params": params}) + "\n")
    p.stdin.flush()
    for l in p.stdout:
        r = json.loads(l) if l.startswith("{") else {}
        if r.get("id") == n: return r


ask(1, "initialize", {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "check", "version": "1.0"}})
r = ask(2, "tools/call", {"name": "tool_call", "arguments": {"name": tool, "arguments": json.loads(args)}})
with open(out + ".new", "w") as f: json.dump(r, f)
os.rename(out + ".new", out)
p.stdin.close()
p.wait(5)
