"""OpenAI-compatible embeddings endpoint for approval runs: 64-dim hashed bag of words, no model, no network.
Usage: fake-embed.py <port>   Prints each request line (model, count, Authorization present) to stderr."""
import hashlib, json, math, re, sys
from http.server import BaseHTTPRequestHandler, HTTPServer

def vec(text, dim=64):
    v = [0.0] * dim
    for w in re.findall(r"\w+", text.lower()):
        v[int(hashlib.md5(w.encode()).hexdigest(), 16) % dim] += 1.0
    n = math.sqrt(sum(x * x for x in v)) or 1.0
    return [x / n for x in v]

class H(BaseHTTPRequestHandler):
    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        texts = req["input"] if isinstance(req["input"], list) else [req["input"]]
        print(f"POST {self.path} model={req.get('model')} inputs={len(texts)} auth={'yes' if self.headers.get('Authorization') else 'no'}", file=sys.stderr, flush=True)
        body = json.dumps({"data": [{"index": i, "embedding": vec(t)} for i, t in enumerate(texts)]}).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
    def log_message(self, *a): pass

HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
