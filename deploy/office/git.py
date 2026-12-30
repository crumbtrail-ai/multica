"""The office's git server, as far as this app calls it: Gitea's /api/v1 for a token's owner and repositories,
and the community theme list."""
import json
import re
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

BASE = "http://git:8000"
NAMES = ["storefront", "api-gateway", "mobile-app", "design-tokens", "infra", "billing-worker", "docs-site", "data-pipeline",
         "search-indexer", "mail-templates", "support-bot", "status-page"]


def repos(owner):
    out = []
    for n in range(57):
        name = NAMES[n % len(NAMES)] + ("" if n < len(NAMES) else f"-{n // len(NAMES) + 1}")
        out.append({"id": 1000 + n, "name": name, "full_name": f"{owner}/{name}", "clone_url": f"{BASE}/{owner}/{name}.git",
                    "description": "" if n % 5 == 4 else f"{name.replace('-', ' ').capitalize()} of {owner}",
                    "private": n % 3 != 0, "archived": n % 19 == 18, "default_branch": "main"})
    return out


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def send(self, status, body, **headers):
        raw = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json;charset=utf-8")
        self.send_header("Content-Length", str(len(raw)))
        for k, v in headers.items():
            self.send_header(k.replace("_", "-"), v)
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        url = urlparse(self.path)
        if url.path == "/themes/index.json":
            return self.send(200, {"schemaVersion": 1, "themes": []})
        token = self.headers.get("Authorization", "").removeprefix("token ").strip()
        owner = re.fullmatch(r"tok-([a-z]+)-[a-z0-9]+", token)
        if not owner:
            return self.send(401, {"message": "token does not exist"})
        owner = owner[1]
        if url.path == "/api/v1/user":
            return self.send(200, {"id": 7, "login": owner, "username": owner, "full_name": owner.capitalize(), "email": f"{owner}@example.com"})
        if url.path == "/api/v1/user/repos":
            q = parse_qs(url.query)
            page, limit = int(q.get("page", ["1"])[0]), min(int(q.get("limit", ["30"])[0]), 50)
            rows = repos(owner)
            return self.send(200, rows[(page - 1) * limit:page * limit], X_Total_Count=str(len(rows)))
        return self.send(404, {"message": "The target couldn't be found."})

    def log_message(self, fmt, *args):
        print(self.command, self.path, args[1] if len(args) > 1 else "", flush=True)


ThreadingHTTPServer(("0.0.0.0", 8000), Handler).serve_forever()
