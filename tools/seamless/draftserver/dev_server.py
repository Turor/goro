#!/usr/bin/env python3
"""Tiny stand-alone server for the draft store, used by the tests (and handy for trying the editors
on a laptop): serves the editors' static files and GET / PUT /api/seamless/draft on 127.0.0.1.

    python3 dev_server.py <store dir> <static dir> [port]     # port 0 = pick one; prints "PORT <n>"
"""
import os, sys
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import seamless_draft as sd

store = sd.Store(sys.argv[1])
static = os.path.abspath(sys.argv[2])


class H(SimpleHTTPRequestHandler):
    def __init__(self, *a, **k):
        super().__init__(*a, directory=static, **k)

    def log_message(self, *a):
        pass

    def _send(self, code, body, extra):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.send_header("Cache-Control", "no-store")
        for k, v in extra.items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        if self.path.split("?")[0] == sd.PATH:
            return self._send(*sd.get_response(store, self.headers))
        return super().do_GET()

    def do_PUT(self):
        if self.path.split("?")[0] != sd.PATH:
            return self.send_error(404)
        n = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(min(n, sd.MAX_BODY + 1))
        return self._send(*sd.put_response(store, self.headers, raw))


srv = ThreadingHTTPServer(("127.0.0.1", int(sys.argv[3]) if len(sys.argv) > 3 else 0), H)
print("PORT", srv.server_address[1], flush=True)
srv.serve_forever()
