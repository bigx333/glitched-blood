"""Minimal WebSocket RPC client for a nova daemon: rpc.Client(data_dir).call(method, params)."""
import base64, json, os, socket, struct, sys, urllib.request


class Client:
    def __init__(self, data_dir):
        info = json.load(open(os.path.join(data_dir, "daemon.json")))
        self.base = info["httpUrl"]
        self.token = open(os.path.join(data_dir, "ipc-token")).read().strip()
        req = urllib.request.Request(self.base + "/api/ws-ticket", method="POST",
                                     headers={"Authorization": "Bearer " + self.token})
        ticket = json.load(urllib.request.urlopen(req))["ticket"]
        host, port = self.base.removeprefix("http://").split(":")
        self.s = socket.create_connection((host, int(port)), timeout=30)
        key = base64.b64encode(os.urandom(16)).decode()
        self.s.sendall((f"GET /ws?ticket={ticket} HTTP/1.1\r\nHost: {host}:{port}\r\nUpgrade: websocket\r\n"
                        f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n"
                        f"Authorization: Bearer {self.token}\r\n\r\n").encode())
        self.buf = b""
        while b"\r\n\r\n" not in self.buf:
            d = self.s.recv(4096)
            if not d:
                raise SystemExit("ws closed: " + self.buf.decode(errors="replace"))
            self.buf += d
        head, self.buf = self.buf.split(b"\r\n\r\n", 1)
        if b"101" not in head.split(b"\r\n")[0]:
            raise SystemExit(head.decode())
        self.id = 0

    def _need(self, n):
        while len(self.buf) < n:
            d = self.s.recv(65536)
            if not d:
                raise EOFError("closed")
            self.buf += d
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def _send(self, op, data):
        mask = os.urandom(4)
        n = len(data)
        h = bytes([0x80 | op])
        if n < 126:
            h += bytes([0x80 | n])
        elif n < 65536:
            h += bytes([0x80 | 126]) + struct.pack(">H", n)
        else:
            h += bytes([0x80 | 127]) + struct.pack(">Q", n)
        self.s.sendall(h + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))

    def _recv(self):
        msg = b""
        while True:
            a, b = self._need(2)
            n = b & 127
            if n == 126:
                n = struct.unpack(">H", self._need(2))[0]
            elif n == 127:
                n = struct.unpack(">Q", self._need(8))[0]
            data = self._need(n)
            op = a & 15
            if op == 9:
                self._send(10, data)
                continue
            if op == 8:
                raise EOFError("close " + repr(data))
            msg += data
            if a & 0x80:
                return msg

    def call(self, method, params=None, ok=True):
        self.id += 1
        self._send(1, json.dumps({"id": self.id, "method": method, "params": params or {}}).encode())
        while True:
            for line in self._recv().decode().splitlines():
                r = json.loads(line)
                if r.get("id") == self.id:
                    if "err" in r:
                        if ok:
                            raise RuntimeError(f"{method}: {r['err']}")
                        return r["err"]
                    return r.get("ok")


if __name__ == "__main__":
    c = Client(sys.argv[1])
    print(json.dumps(c.call(sys.argv[2], json.loads(sys.argv[3]) if len(sys.argv) > 3 else {}, ok=False), indent=1))
