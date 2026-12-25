#!/usr/bin/env python3
"""Checks that a program is a static Linux one: linux-check.py amd64|arm64 FILE"""
import struct
import sys

cpu, path = sys.argv[1:]
data = open(path, "rb").read()


def die(why):
    sys.exit(f"{path}: {why}")


if data[:6] != b"\x7fELF\x02\x01":
    die("not a 64-bit ELF file")
kind, machine = struct.unpack_from("<HH", data, 16)
if machine != {"amd64": 62, "arm64": 183}[cpu]:
    die(f"not for {cpu}")
if kind not in (2, 3):
    die("not a program")
at, = struct.unpack_from("<Q", data, 32)
size, count = struct.unpack_from("<HH", data, 54)
for i in range(count):
    segment, flags = struct.unpack_from("<II", data, at + i * size)
    offset, _, _, length = struct.unpack_from("<QQQQ", data, at + i * size + 8)
    if segment == 3:
        die("needs the loader " + data[offset:offset + length].rstrip(b"\0").decode())
    if segment == 2:
        for tag, _ in struct.iter_unpack("<qQ", data[offset:offset + length]):
            if tag == 1:
                die("needs a shared library")
    if segment == 0x6474E551 and flags & 1:
        die("has an executable stack")
