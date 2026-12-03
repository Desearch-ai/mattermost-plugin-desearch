"""TLS Search API fixture. Run only on the isolated QA network."""

import hashlib
import json
import ssl
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

DIGEST = Path("/tmp/fixture-authorization.sha256")
EXPECTED = {"mode": "fast", "count": 10, "highlights": True, "page_text": False, "summary": False}
RESULTS = [
    {
        "title": "Mattermost plugin developer workflow",
        "url": "https://docs.mattermost.com/developers/integrate/plugins/developer-workflow",
        "highlights": ["Build and bundle a plugin for a self-hosted Mattermost server."],
    },
    {
        "title": "Mattermost plugin manifest reference",
        "url": "https://docs.mattermost.com/developers/integrate/plugins/manifest-reference",
        "highlights": ["Define the plugin ID, version and server executable in the manifest."],
    },
]


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, status, value, location=None):
        body = json.dumps(value).encode() if not isinstance(value, bytes) else value
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        if location:
            self.send_header("Location", location)
        self.end_headers()
        try:
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError, ssl.SSLError):
            pass

    def do_GET(self):
        print("UNEXPECTED fixture GET or redirect", flush=True)
        self.reply(400, {})

    def do_POST(self):
        if self.path != "/search" or self.headers.get("Host") != "api.desearch.ai":
            print("UNEXPECTED fixture path or host", flush=True)
            self.reply(400, {})
            return
        key = self.headers.get("Authorization", "")
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        query = request.get("query")
        expected_digest = DIGEST.read_text().strip() if DIGEST.exists() else ""
        if (
            not isinstance(query, str)
            or not query.strip()
            or request != {"query": query, **EXPECTED}
            or set(request) != {"query", *EXPECTED}
            or self.headers.get("Content-Type") != "application/json"
            or self.headers.get("Accept") != "application/json"
            or any(self.headers.get(h) for h in ("Cookie", "X-CSRF-Token", "Mattermost-User-ID"))
            or hashlib.sha256(key.encode()).hexdigest() != expected_digest
        ):
            print("UNEXPECTED fixture request contract", flush=True)
            self.reply(400, {})
            return

        print("PASS fixture POST, exact authorization, JSON fields, and no Mattermost identifiers", flush=True)
        match query:
            case "fixture empty":
                self.reply(200, {"results": []})
            case "fixture invalid":
                self.reply(401, {"error": key})
            case "fixture throttled":
                self.reply(429, {"error": key})
            case "fixture malformed":
                self.reply(200, b'{"results":')
            case "fixture oversized":
                self.reply(200, b" " * (256 * 1024 + 1))
            case "fixture redirect":
                self.reply(307, {}, "https://api.desearch.ai/redirected")
            case "fixture timeout":
                time.sleep(9)
                self.reply(200, {"results": RESULTS})
            case "fixture unsafe":
                self.reply(200, {"results": [
                    {"title": "Wrong scheme", "url": "javascript:void(0)"},
                    {"title": "Credentials in URL", "url": "https://fake@example.org/"},
                    {"title": "Leaked key", "url": f"https://example.org/{key}"},
                    {"title": "Literal [label] <img> @channel", "url": "https://example.org/a_(b)?x=1&y=2",
                     "highlights": [key, "Literal ![image](https://example.org/) and **text**."]},
                ]})
            case _:
                self.reply(200, {"results": RESULTS})


context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/qa/fixture.pem", "/qa/fixture.key")
with ThreadingHTTPServer(("", 443), Handler) as server:
    server.socket = context.wrap_socket(server.socket, server_side=True)
    server.serve_forever()
