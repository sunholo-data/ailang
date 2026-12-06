#!/usr/bin/env python3
"""Cross-check the chess oracle against python-chess, an independent implementation.

  uv run --with chess python -I crosscheck.py

Replays every hidden case and request example of every stage through two models of the
command-line program: oracle.Game (built on chesslib) and the one below (built only on
python-chess). Every answer must agree. Grading itself never needs python-chess.
"""
import os
import re
import sys

import chess

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import oracle  # noqa: E402

RESULT = {"1-0", "0-1", "1/2-1/2", "*"}


class PcGame:
    def __init__(self, stage):
        self.stage, self.c960 = stage, False
        self.load(chess.STARTING_FEN)

    def load(self, fen):
        b = chess.Board(fen, chess960=self.c960)
        self.start, self.board = b.copy(stack=False), b

    def find(self, text):
        for m in self.board.legal_moves:
            s = self.board.san(m)
            if text == self.board.uci(m, chess960=self.c960) or (self.stage >= 1 and text in (s, s.rstrip("+#"))):
                return m
        return None

    def status(self):
        b = self.board
        if b.is_checkmate():
            return "checkmate: black wins" if b.turn else "checkmate: white wins"
        if b.is_stalemate():
            return "stalemate"
        pcs = [p for p in b.piece_map().values() if p.piece_type != chess.KING]
        minor = all(p.piece_type in (chess.KNIGHT, chess.BISHOP) for p in pcs)
        bishops = [sq for sq, p in b.piece_map().items() if p.piece_type == chess.BISHOP]
        if minor and (len(pcs) <= 1 or (len(bishops) == len(pcs) and
                                        len({chess.square_file(s) + chess.square_rank(s) & 1 for s in bishops}) == 1)):
            return "draw: insufficient material"
        if b.is_repetition(3):
            return "draw: threefold repetition"
        if b.halfmove_clock >= 100:
            return "draw: fifty-move rule"
        return "ongoing"

    def pgn(self):
        b, out = self.start.copy(), []
        for i, m in enumerate(self.board.move_stack):
            if b.turn:
                out.append(f"{b.fullmove_number}.")
            elif i == 0:
                out.append(f"{b.fullmove_number}...")
            out.append(b.san(m))
            b.push(m)
        st = self.status()
        return " ".join(out + [{"checkmate: white wins": "1-0", "checkmate: black wins": "0-1",
                                "ongoing": "*"}.get(st, "1/2-1/2")])

    def perft(self, d):
        if d == 0:
            return 1
        n = 0
        for m in list(self.board.legal_moves):
            self.board.push(m)
            n += self.perft(d - 1)
            self.board.pop()
        return n

    def fen(self):
        return self.board.fen(shredder=self.c960, en_passant="fen")

    def command(self, line):
        t = line.split()
        b = self.board
        if t[0] == "position":
            self.load(" ".join(t[1:]))
            return "ok"
        if t == ["moves"]:
            return ("set", sorted(b.uci(m, chess960=self.c960) for m in b.legal_moves))
        if t == ["moves", "san"]:
            return " ".join(sorted(b.san(m) for m in b.legal_moves))
        if t[0] == "perft":
            return str(self.perft(int(t[1])))
        if t == ["fen"]:
            return self.fen()
        if t[0] == "play":
            m = self.find(t[1])
            if m is None:
                return f"error: {t[1]} is not a legal move here"
            s = b.san(m)
            b.push(m)
            return "ok " + s
        if t == ["pgn"]:
            return self.pgn()
        if t == ["status"]:
            return self.status()
        if t[0] == "replay":
            saved = (self.start, self.board)
            self.load(chess.STARTING_FEN)
            n = 0
            for tok in t[1:]:
                if tok in RESULT or re.fullmatch(r"[0-9]+\.(\.\.)?", tok):
                    continue
                m = self.find(tok)
                if m is None:
                    self.start, self.board = saved
                    return f"error: move {n + 1} ({tok}) is not legal"
                self.board.push(m)
                n += 1
            return f"ok {n}"
        if t[0] == "variant":
            self.c960 = t[1] == "chess960"
            self.load(chess.STARTING_FEN)
            return "ok"
        if t[0] == "new960":
            self.c960 = True
            self.board = chess.Board.from_chess960_pos(int(t[1]))
            self.start = self.board.copy(stack=False)
            return "ok"
        raise ValueError(line)


def main():
    bad = total = 0
    scripts = []
    for st in range(4):
        scripts += [(st, name, s) for name, s in oracle.cases(st)]
        for k in range(1, st + 1):
            scripts.append((st, f"request-{k}-example", oracle.request_example(k)))
    for st, name, script in scripts:
        mine, theirs = oracle.Game(st), PcGame(st)
        for line in script:
            a, b = mine.command(line), theirs.command(line)
            total += 1
            if a != b:
                bad += 1
                if bad <= 25:
                    print(f"DIFF stage {st} {name}: {line!r}\n  oracle      {a}\n  python-chess {b}")
    print(f"{total} answers compared across {len(scripts)} scripts, {bad} differences")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
