### Added — chess web board keeps a games log

- `examples/chess/web/server.py` appends one JSON line per engine move (moves so far, depth, `info` line, `bestmove`, seconds) to `~/Library/Logs/ailang-chess-games.jsonl`, or the path given with `--games-log`. Before this, a game played in the browser left no record.
