"""The office's AI gateway: chat completions in the usual shape. The answers are made from the words of the question, so the
same question always gets the same answer."""
import hashlib
import json
import re
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def words(text, n):
    text = re.sub(r"[#*_>\[\]()`]|https?://\S+", " ", text)
    return " ".join(text.split()[:n]).strip(" .,:;!?")


def answer(system, user):
    if '"title"' in system:
        lines = [l for l in user.splitlines() if l.strip() and not l.rstrip().endswith(":")]
        return json.dumps({"title": (words(lines[0], 9) if lines else "") or "New request"}, ensure_ascii=False)
    if '"actions"' in system:
        last = re.findall(r"^\[agent\]: (.*)", user, re.M)
        about = words(last[-1], 3) if last else "this"
        return json.dumps({"actions": [{"label": f"Tell me more about {about}", "primary": True},
                                       {"label": "Create an issue for it", "primary": False},
                                       {"label": "What could go wrong", "primary": False}]}, ensure_ascii=False)
    if "title" in system.lower()[:400]:
        return words(user, 6).capitalize() or "New chat"
    return "Summary: " + words(user, 60)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        text = {"system": "", "user": ""}
        for m in body.get("messages", []):
            content = m.get("content")
            if isinstance(content, list):
                content = "\n".join(p.get("text", "") for p in content)
            text["user" if m.get("role") == "user" else "system"] += (content or "") + "\n"
        out = answer(text["system"], text["user"])
        time.sleep(0.15)
        used = len(text["system"] + text["user"]) // 4
        raw = json.dumps({"id": "chatcmpl-" + hashlib.sha256((text["system"] + text["user"]).encode()).hexdigest()[:24],
                          "object": "chat.completion", "created": int(time.time()), "model": body.get("model"),
                          "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": out}}],
                          "usage": {"prompt_tokens": used, "completion_tokens": len(out) // 4 + 1, "total_tokens": used + len(out) // 4 + 1}}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def log_message(self, fmt, *args):
        print(self.command, self.path, args[1] if len(args) > 1 else "", flush=True)


ThreadingHTTPServer(("0.0.0.0", 8000), Handler).serve_forever()
