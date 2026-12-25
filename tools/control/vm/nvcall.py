"""In the VM: makes threads through the daemon's own calls, for a long sidebar."""
import base64, json, os, socket, struct, sys, glob
data = os.path.expanduser(sys.argv[1]); info = json.load(open(data + "/daemon.json")); port = info.get("port") or int(str(info.get("address", info.get("addr", ":0"))).rsplit(":", 1)[-1])
token = open(data + "/ipc-token").read().strip()
def call(method, **params):
    with socket.create_connection(("127.0.0.1", port), timeout=20) as c:
        f = c.makefile("rb")
        c.sendall(f"GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n".encode())
        f.readline()
        while f.readline().strip(): pass
        d, k = json.dumps({"id": 1, "method": method, "params": params}).encode(), os.urandom(4)
        size = bytes([128 | len(d)]) if len(d) < 126 else b"\xfe" + struct.pack(">H", len(d))
        c.sendall(b"\x81" + size + k + bytes(b ^ k[i % 4] for i, b in enumerate(d)))
        a, n = f.read(2); n &= 127
        if n == 126: n = struct.unpack(">H", f.read(2))[0]
        elif n == 127: n = struct.unpack(">Q", f.read(8))[0]
        return json.loads(f.read(n))
for i in range(60): r = call("thread.create", title=f"Thread {i:02}")
print("made 60", str(r)[:80])
