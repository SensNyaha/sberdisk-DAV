#!/usr/bin/env python3
"""Loopback-only bounded HTTP Range webseed for isolated Transmission tests."""

from __future__ import annotations

import argparse
import http.server
import pathlib
import re
import threading
from urllib.parse import unquote, urlsplit


class BoundedHTTPServer(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address, handler, root: pathlib.Path, max_bytes: int):
        super().__init__(address, handler)
        self.root = root.resolve(strict=True)
        self.max_bytes = max_bytes
        self.reserved_bytes = 0
        self.request_count = 0
        self._budget_lock = threading.Lock()

    def reserve(self, size: int) -> bool:
        with self._budget_lock:
            if size < 0 or self.reserved_bytes + size > self.max_bytes:
                return False
            self.request_count += 1
            self.reserved_bytes += size
            return True


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, _format, *_args):
        pass

    def resolve_file(self):
        raw_path = unquote(urlsplit(self.path).path)
        parts = pathlib.PurePosixPath(raw_path).parts
        if not raw_path.startswith("/") or any(p in ("..", ".") for p in parts):
            return None
        relative = pathlib.Path(*[p for p in parts if p not in ("/", "")])
        candidate = self.server.root / relative
        try:
            current = self.server.root
            for part in relative.parts:
                current = current / part
                if current.is_symlink():
                    return None
            resolved = candidate.resolve(strict=True)
            resolved.relative_to(self.server.root)
            if not resolved.is_file():
                return None
            return resolved
        except (OSError, RuntimeError, ValueError):
            return None

    def reply(self, body: bool):
        target = self.resolve_file()
        if target is None:
            self.send_error(404)
            return
        size = target.stat().st_size
        start, end, status = 0, size - 1, 200
        requested = self.headers.get("Range", "")
        if requested:
            match = re.fullmatch(r"bytes=(\d+)-(\d*)", requested.strip())
            if not match:
                self.send_response(416)
                self.send_header("Content-Range", f"bytes */{size}")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            start = int(match.group(1))
            end = int(match.group(2)) if match.group(2) else size - 1
            if start >= size or end < start:
                self.send_response(416)
                self.send_header("Content-Range", f"bytes */{size}")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            end = min(end, size - 1)
            status = 206
        length = max(0, end - start + 1)
        if body and not self.server.reserve(length):
            self.send_response(429)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        self.send_response(status)
        self.send_header("Accept-Ranges", "bytes")
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", str(length))
        self.send_header("Connection", "close")
        if status == 206:
            self.send_header("Content-Range", f"bytes {start}-{end}/{size}")
        self.end_headers()
        self.close_connection = True
        if not body or length == 0:
            return
        try:
            with target.open("rb", buffering=0) as source:
                source.seek(start)
                remaining = length
                while remaining:
                    block = source.read(min(1 << 20, remaining))
                    if not block:
                        raise OSError("unexpected source EOF")
                    self.wfile.write(block)
                    remaining -= len(block)
        except (BrokenPipeError, ConnectionResetError, TimeoutError, OSError):
            pass

    def do_HEAD(self):
        self.reply(False)

    def do_GET(self):
        self.reply(True)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", required=True, type=pathlib.Path)
    parser.add_argument("--port", required=True, type=int)
    parser.add_argument("--max-bytes", required=True, type=int)
    args = parser.parse_args()
    root = args.root
    if not root.is_absolute() or args.port < 1 or args.port > 65535 or args.max_bytes < 1:
        parser.error("root must be absolute; port and byte limit must be positive")
    if root.is_symlink() or not root.is_dir():
        parser.error("root must be a real existing directory")
    server = BoundedHTTPServer(("127.0.0.1", args.port), Handler, root, args.max_bytes)
    print(f"RANGE_WEBSEED_READY port={args.port} max_bytes={args.max_bytes}", flush=True)
    try:
        server.serve_forever(poll_interval=0.25)
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
        print(
            f"RANGE_WEBSEED_STOP requests={server.request_count} "
            f"reserved_bytes={server.reserved_bytes} max_bytes={server.max_bytes}",
            flush=True,
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
