"""In the VM: nvcall.py METHOD [JSON]: one call to the daemon in home/.nova-blood, as the app makes it; prints the answer."""
import base64, json, os, socket, struct, sys
data = "home/.nova-blood"
info = json.load(open(data + "/daemon.json"))
port = info.get("port") or int(str(info.get("address", info.get("addr", ":0"))).rsplit(":", 1)[-1])
token = open(data + "/ipc-token").read().strip()
with socket.create_connection(("127.0.0.1", port), timeout=30) as c:
    f = c.makefile("rb")
    c.sendall(f"GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n".encode())
    if b" 101 " not in f.readline(): sys.exit("the daemon refused the connection")
    while f.readline().strip(): pass
    d, k = json.dumps({"id": 1, "method": sys.argv[1], "params": json.loads(sys.argv[2]) if len(sys.argv) > 2 else {}}).encode(), os.urandom(4)
    size = bytes([128 | len(d)]) if len(d) < 126 else b"\xfe" + struct.pack(">H", len(d))
    c.sendall(b"\x81" + size + k + bytes(b ^ k[i % 4] for i, b in enumerate(d)))
    text = b""
    while True:
        a, n = f.read(2)
        n &= 127
        if n == 126: n = struct.unpack(">H", f.read(2))[0]
        elif n == 127: n = struct.unpack(">Q", f.read(8))[0]
        part = f.read(n)
        if a & 15 in (9, 10): continue
        text += part
        if not a & 128: continue
        r, text = json.loads(text), b""
        if r.get("id") == 1: print(json.dumps(r.get("err") or r.get("ok"))); break
