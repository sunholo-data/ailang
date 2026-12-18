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
import chess.variant

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import oracle  # noqa: E402

RESULT = {"1-0", "0-1", "1/2-1/2", "*"}
BOARDS = {"kingofthehill": chess.variant.KingOfTheHillBoard, "threecheck": chess.variant.ThreeCheckBoard,
          "antichess": chess.variant.AntichessBoard}


class PcGame:
    def __init__(self, stage):
        self.stage, self.c960, self.variant = stage, False, "standard"
        self.load(chess.STARTING_FEN)

    def load(self, fen):
        if self.variant in BOARDS:
            b = BOARDS[self.variant](fen)
            if self.variant == "antichess":
                b.castling_rights = chess.BB_EMPTY
        else:
            b = chess.Board(fen, chess960=self.c960)
        self.start, self.board = b.copy(stack=False), b

    def san(self, b, m):
        s = b.san(m)
        return s.rstrip("+#") if self.variant == "antichess" else s

    def find(self, text):
        for m in self.board.legal_moves:
            s = self.san(self.board, m)
            if text == self.board.uci(m, chess960=self.c960) or (self.stage >= 1 and text in (s, s.rstrip("+#"))):
                return m
        return None

    def status(self):
        b = self.board
        if self.variant == "antichess":
            if not any(b.legal_moves):
                return "antichess: white wins" if b.turn else "antichess: black wins"
            return self.draws(b)
        if self.variant in BOARDS and b.is_variant_end():
            w = b.turn if b.is_variant_win() else not b.turn
            kind = "king of the hill" if self.variant == "kingofthehill" else "three checks"
            return f"{kind}: {'white' if w else 'black'} wins"
        if b.is_checkmate():
            return "checkmate: black wins" if b.turn else "checkmate: white wins"
        if b.is_stalemate():
            return "stalemate"
        pcs = [p for p in b.piece_map().values() if p.piece_type != chess.KING]
        minor = all(p.piece_type in (chess.KNIGHT, chess.BISHOP) for p in pcs)
        bishops = [sq for sq, p in b.piece_map().items() if p.piece_type == chess.BISHOP]
        if self.variant == "standard" and minor and (len(pcs) <= 1 or (len(bishops) == len(pcs) and
                                        len({chess.square_file(s) + chess.square_rank(s) & 1 for s in bishops}) == 1)):
            return "draw: insufficient material"
        return self.draws(b)

    def draws(self, b):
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
            out.append(self.san(b, m))
            b.push(m)
        st = self.status()
        res = "*" if st == "ongoing" else "1/2-1/2" if st.startswith(("draw", "stalemate")) else "1-0" if "white wins" in st else "0-1"
        return " ".join(out + [res])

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
        f = self.board.fen(shredder=self.c960, en_passant="fen").split()
        if self.variant == "threecheck":  # python-chess adds the remaining checks; the task's fen does not
            del f[4]
        return " ".join(f)

    def command(self, line):
        t = line.split()
        b = self.board
        if t[0] == "position":
            self.load(" ".join(t[1:]))
            return "ok"
        if t == ["moves"]:
            return ("set", sorted(b.uci(m, chess960=self.c960) for m in b.legal_moves))
        if t == ["moves", "san"]:
            return " ".join(sorted(self.san(b, m) for m in b.legal_moves))
        if t[0] == "perft":
            return str(self.perft(int(t[1])))
        if t == ["fen"]:
            return self.fen()
        if t[0] == "play":
            m = self.find(t[1])
            if m is None:
                return f"error: {t[1]} is not a legal move here"
            s = self.san(b, m)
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
            self.variant = t[1] if t[1] in BOARDS else "standard"
            self.load(chess.STARTING_FEN)
            return "ok"
        if t == ["checks"]:
            rc = b.remaining_checks
            return f"white {3 - rc[chess.WHITE]} black {3 - rc[chess.BLACK]}"
        if t[0] == "new960":
            self.c960, self.variant = True, "standard"
            self.board = chess.Board.from_chess960_pos(int(t[1]))
            self.start = self.board.copy(stack=False)
            return "ok"
        if self.stage >= 4:
            return self.tools(line, t)
        raise ValueError(line)

    def tools(self, line, t):
        """Request 4, from python-chess only."""
        b = self.board
        sqs = lambda ss: " ".join(chess.square_name(x) for x in sorted(ss)) or "-"  # noqa: E731
        if t == ["moves", "lan"]:
            return " ".join(sorted(b.lan(m) for m in b.legal_moves))
        if t == ["epd"]:
            return b.epd(shredder=self.c960, en_passant="legal")
        if t[:2] == ["epd", "load"]:
            nb = chess.Board(None, chess960=self.c960)
            nb.set_epd(line.split(None, 2)[2])
            self.board, self.start = nb, nb.copy(stack=False)
            return "ok"
        if t == ["material"]:
            v = {chess.PAWN: 1, chess.KNIGHT: 3, chess.BISHOP: 3, chess.ROOK: 5, chess.QUEEN: 9, chess.KING: 0}
            w = sum(v[p.piece_type] for p in b.piece_map().values() if p.color)
            k = sum(v[p.piece_type] for p in b.piece_map().values() if not p.color)
            return f"white {w} black {k}"
        if t[0] == "attacks":
            s = chess.parse_square(t[1])
            return sqs(b.attacks(s)) if b.piece_at(s) else "-"
        if t[0] == "attackers":
            return sqs(b.attackers(t[1] == "white", chess.parse_square(t[2])))
        if t == ["pinned"]:
            return sqs([s for s, p in b.piece_map().items()
                        if p.color == b.turn and p.piece_type != chess.KING and b.is_pinned(b.turn, s)])
        if t[0] == "divide":
            n, out = int(t[1]), []
            for m in list(b.legal_moves):
                b.push(m)
                b.pop()
                u = b.uci(m, chess960=self.c960)
                b.push(m)
                out.append(f"{u}:{self.perft(n - 1)}")
                b.pop()
            return " ".join(sorted(out))
        raise ValueError(line)


def main():
    bad = total = 0
    scripts = []
    for st in range(oracle.LAST_STAGE + 1):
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
