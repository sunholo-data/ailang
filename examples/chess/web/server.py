#!/usr/bin/env python3
"""Web chess board for the AILANG UCI engine.

The page is a small UCI GUI: chess.js in the browser checks your moves and
detects the end of the game, and this server passes each position to
examples/chess/uci.sh as `position startpos moves ...` then `go depth N`, and
returns the engine's `bestmove`. The engine sees only UCI, as it would from
Cute Chess or Arena.

    uv run --no-project examples/chess/web/server.py [--port 8981]

Every engine move is appended as one JSON line to the games log (default
~/Library/Logs/ailang-chess-games.jsonl): the moves so far, the depth, the
engine's info line and bestmove, and the seconds it took. A game is the run of
lines whose move lists extend each other.

Binds 127.0.0.1 only. Standard library only.
"""

import argparse
import json
import queue
import re
import subprocess
import threading
import time
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

HERE = Path(__file__).resolve().parent
ENGINE = HERE.parent / "uci.sh"
LOGO = HERE.parents[2] / "docs" / "static" / "img" / "ailang-logo.svg"
MOVE = re.compile(r"^[a-h][1-8][a-h][1-8][qrbn]?$")
TIMEOUT_S = 120
GAMES_LOG = Path.home() / "Library" / "Logs" / "ailang-chess-games.jsonl"


class EngineError(Exception):
    pass


class Engine:
    """One long-lived UCI engine process, used by one request at a time."""

    def __init__(self):
        self.proc = None
        self.lines = None
        self.lock = threading.Lock()
        self.transcript = []

    def _reader(self, proc, lines):
        for line in proc.stdout:
            lines.put(line.rstrip("\n"))
        lines.put(None)

    def _start(self):
        self.proc = subprocess.Popen(
            [str(ENGINE)], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL, text=True, bufsize=1)
        self.lines = queue.Queue()
        threading.Thread(target=self._reader, args=(self.proc, self.lines), daemon=True).start()
        self._send("uci")
        self._until("uciok")
        self._send("isready")
        self._until("readyok")

    def _stop(self):
        if self.proc is not None:
            self.proc.kill()
            self.proc.wait()
        self.proc = None

    def _send(self, line):
        self.transcript.append("> " + line)
        self.proc.stdin.write(line + "\n")
        self.proc.stdin.flush()

    def _until(self, prefix):
        while True:
            try:
                line = self.lines.get(timeout=TIMEOUT_S)
            except queue.Empty:
                self._stop()
                raise EngineError(f"engine sent no '{prefix}' within {TIMEOUT_S}s")
            if line is None:
                self._stop()
                raise EngineError(f"engine exited before '{prefix}'")
            self.transcript.append("< " + line)
            if line.split(" ", 1)[0] == prefix:
                return line

    def bestmove(self, moves, depth):
        with self.lock:
            self.transcript = []
            if self.proc is None or self.proc.poll() is not None:
                self._start()
            self._send("position startpos" + (" moves " + " ".join(moves) if moves else ""))
            self._send(f"go depth {depth}")
            started = time.monotonic()
            line = self._until("bestmove")
            seconds = round(time.monotonic() - started, 3)
            info = [t[2:] for t in self.transcript if t.startswith("< info ")]
            record = {"at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
                      "moves": moves, "depth": depth, "info": info[-1] if info else "",
                      "bestmove": line.split()[1], "seconds": seconds}
            with GAMES_LOG.open("a") as f:
                f.write(json.dumps(record) + "\n")
            return {"bestmove": record["bestmove"], "transcript": self.transcript}


ENGINE_PROCESS = Engine()


class Handler(BaseHTTPRequestHandler):
    def _reply(self, code, body, content_type="application/json"):
        data = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path in ("/", "/index.html"):
            self._reply(200, (HERE / "index.html").read_bytes(), "text/html; charset=utf-8")
        elif self.path == "/logo.svg":
            self._reply(200, LOGO.read_bytes(), "image/svg+xml")
        else:
            self._reply(404, {"error": "not found"})

    def do_POST(self):
        if self.path != "/api/bestmove":
            self._reply(404, {"error": "not found"})
            return
        try:
            req = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
            moves, depth = req["moves"], int(req["depth"])
        except (ValueError, KeyError, TypeError):
            self._reply(400, {"error": "expected JSON {moves: [uci...], depth: 1-4}"})
            return
        if not isinstance(moves, list) or len(moves) > 600 or not all(isinstance(m, str) and MOVE.match(m) for m in moves):
            self._reply(400, {"error": "moves must be coordinate moves such as e2e4 or a7a8q"})
            return
        if not 1 <= depth <= 4:
            self._reply(400, {"error": "depth must be 1-4"})
            return
        try:
            self._reply(200, ENGINE_PROCESS.bestmove(moves, depth))
        except EngineError as e:
            self._reply(502, {"error": str(e), "transcript": ENGINE_PROCESS.transcript})

    def log_message(self, fmt, *args):
        pass


def main():
    global GAMES_LOG
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--port", type=int, default=8981)
    parser.add_argument("--games-log", type=Path, default=GAMES_LOG)
    args = parser.parse_args()
    GAMES_LOG = args.games_log
    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    print(f"AILANG chess on http://127.0.0.1:{args.port}/ (engine: {ENGINE}; games log: {GAMES_LOG})", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
