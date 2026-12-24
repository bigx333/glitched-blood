#!/usr/bin/env python3
"""icns.py PNG OUT: makes an app icon with the sizes the original's has (MyGo's cmd/mygo/icon.go).

It leaves out icp4 and icp5: macOS reads those as an old format even when they hold a PNG, and draws noise."""
import pathlib
import struct
import subprocess
import sys
import tempfile

SIZES = [(b"ic11", 32), (b"ic12", 64), (b"ic07", 128), (b"ic13", 256), (b"ic08", 256), (b"ic14", 512), (b"ic09", 512), (b"ic10", 1024)]

png, out = sys.argv[1:]
body = b""
with tempfile.TemporaryDirectory() as tmp:
    for kind, size in SIZES:
        one = pathlib.Path(tmp, f"{size}.png")
        if not one.exists():
            subprocess.run(["/usr/bin/sips", "-z", str(size), str(size), png, "--out", str(one)], check=True, stdout=subprocess.DEVNULL)
        data = one.read_bytes()
        body += kind + struct.pack(">I", len(data) + 8) + data
pathlib.Path(out).write_bytes(b"icns" + struct.pack(">I", len(body) + 8) + body)
