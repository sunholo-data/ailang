#!/usr/bin/env python3
"""Oracle for the swarm pilot's chess task (requests r1-r5), built on chesslib (no third-party code).

  oracle.py selftest                      chesslib perft vs published counts; request examples agree
  oracle.py expect <stage> <script>       print what the program must answer to a command script
  oracle.py grade <stage> <cli-dir>       run the program on seeded hidden cases; JSON verdict, exit 0 = pass
  oracle.py visible <stage> <cli-dir>     run each request's own example (requests 1..stage); diff, exit 0 = match
      env AILANG_BIN (default ailang), AILANG_CHECKPOINT_ROOT as the run needs

Stage 0 is the base program; stage k includes requests 1..k. Only commands whose answer is
one line are graded: position, moves, moves san, perft, fen, play, pgn, status, replay,
variant, new960, moves lan, epd, epd load, material, attacks, attackers, pinned, divide,
checks.
`moves` (coordinate) is compared as a set: the base never fixed its order.
"""
import json
import os
import random
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import chesslib as C  # noqa: E402

START = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
LAST_STAGE = 5
VARIANTS = ("kingofthehill", "threecheck", "antichess")  # request 5
PERFT = [
    (START, [20, 400, 8902, 197281], False),
    ("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", [48, 2039, 97862], False),
    ("8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", [14, 191, 2812, 43238], False),
    ("r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", [6, 264, 9467], False),
    ("rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", [44, 1486, 62379], False),
    ("r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", [46, 2079, 89890], False),
    ("bqnb1rkr/pp3ppp/3ppn2/2p5/5P2/P2P4/NPP1P1PP/BQ1BNRKR w HFhf - 2 9", [21, 528, 12189], True),
]
KNIGHT_TABLE = ["NN---", "N-N--", "N--N-", "N---N", "-NN--", "-N-N-", "-N--N", "--NN-", "--N-N", "---NN"]
RESULT_TOKENS = {"1-0", "0-1", "1/2-1/2", "*"}


def scharnagl(n):
    """Chess960 start position number n (0-959) as a FEN."""
    row = [None] * 8
    row[(n % 4) * 2 + 1] = "B"  # light-squared bishop: b, d, f or h
    n //= 4
    row[(n % 4) * 2] = "B"
    n //= 4
    empty = [i for i in range(8) if row[i] is None]
    row[empty[n % 6]] = "Q"
    n //= 6
    empty = [i for i in range(8) if row[i] is None]
    for i, c in zip(empty, KNIGHT_TABLE[n]):
        if c == "N":
            row[i] = "N"
    rest = [i for i in range(8) if row[i] is None]
    for i, c in zip(rest, "RKR"):
        row[i] = c
    w = "".join(row)
    return f"{w.lower()}/pppppppp/8/8/8/8/PPPPPPPP/{w} w KQkq - 0 1"


class Game:
    """The command-line program as the requests specify it, for the graded commands."""

    def __init__(self, stage):
        self.stage, self.c960, self.variant = stage, False, "standard"
        self.load(START)

    def load(self, fen):
        self.start = C.parse_fen(fen, self.c960, self.variant)
        self.pos, self.sans, self.keys = self.start, [], [C.key(self.start)]

    def play(self, m):
        self.sans.append(C.san(self.pos, m))
        self.pos = C.make(self.pos, m)
        self.keys.append(C.key(self.pos))

    def find(self, text):
        for m in C.legal(self.pos):
            s = C.san(self.pos, m)
            if text == C.uci(self.pos, m) or (self.stage >= 1 and text in (s, s.rstrip("+#"))):
                return m
        return None

    def status(self):
        p = self.pos
        if p.variant == "antichess":
            if not C.legal(p):
                return "antichess: white wins" if p.turn else "antichess: black wins"
            return self.draws(p)
        w = C.variant_winner(p)
        if w is not None:
            kind = "king of the hill" if p.variant == "kingofthehill" else "three checks"
            return f"{kind}: {'white' if w else 'black'} wins"
        if not C.legal(p):
            if C.in_check(p):
                return "checkmate: black wins" if p.turn else "checkmate: white wins"
            return "stalemate"
        if p.variant == "standard" and C.insufficient(p):
            return "draw: insufficient material"
        return self.draws(p)

    def draws(self, p):
        if self.keys.count(self.keys[-1]) >= 3:
            return "draw: threefold repetition"
        if p.half >= 100:
            return "draw: fifty-move rule"
        return "ongoing"

    def pgn(self):
        out, p = [], self.start
        turn, full = p.turn, p.full
        for i, s in enumerate(self.sans):
            if turn:
                out.append(f"{full}.")
            elif i == 0:
                out.append(f"{full}...")
            out.append(s)
            if not turn:
                full += 1
            turn = not turn
        st = self.status()
        res = "*" if st == "ongoing" else "1/2-1/2" if st.startswith(("draw", "stalemate")) else "1-0" if "white wins" in st else "0-1"
        return " ".join(out + [res])

    def command(self, line):
        """-> the expected answer, or ('set', moves) for `moves`."""
        t = line.split()
        if t[0] == "position":
            self.load(" ".join(t[1:]))
            return "ok"
        if t == ["moves"]:
            return ("set", sorted(C.uci(self.pos, m) for m in C.legal(self.pos)))
        if t == ["moves", "san"]:
            return " ".join(sorted(C.san(self.pos, m) for m in C.legal(self.pos)))
        if t[0] == "perft":
            return str(C.perft(self.pos, int(t[1])))
        if t == ["fen"]:
            return C.fen(self.pos)
        if t[0] == "play":
            m = self.find(t[1])
            if m is None:
                return f"error: {t[1]} is not a legal move here"
            s = C.san(self.pos, m)
            self.play(m)
            return "ok " + s
        if t == ["pgn"]:
            return self.pgn()
        if t == ["status"]:
            return self.status()
        if t[0] == "replay":
            saved = (self.start, self.pos, list(self.sans), list(self.keys))  # replay keeps the variant
            self.load(START)
            n = 0
            for tok in t[1:]:
                if tok in RESULT_TOKENS or re.fullmatch(r"[0-9]+\.(\.\.)?", tok):
                    continue
                m = self.find(tok)
                if m is None:
                    self.start, self.pos, self.sans, self.keys = saved
                    return f"error: move {n + 1} ({tok}) is not legal"
                self.play(m)
                n += 1
            return f"ok {n}"
        if t[0] == "variant":
            self.c960 = t[1] == "chess960"
            self.variant = t[1] if t[1] in VARIANTS else "standard"
            self.load(START)
            return "ok"
        if t == ["checks"]:
            return "white %d black %d" % self.pos.checks
        if t[0] == "new960":
            self.c960, self.variant = True, "standard"
            self.load(scharnagl(int(t[1])))
            return "ok"
        if self.stage >= 4:
            return self.tools(line, t)
        raise ValueError("ungraded command: " + line)

    def tools(self, line, t):
        """Request 4's commands."""
        p = self.pos
        squares = lambda xs: " ".join(C.name(s) for s in xs) or "-"  # noqa: E731
        if t == ["moves", "lan"]:
            return " ".join(sorted(C.lan(p, m) for m in C.legal(p)))
        if t == ["epd"]:
            return C.epd(p)
        if t[:2] == ["epd", "load"]:
            self.load(" ".join(t[2:6]) + " 0 1")
            ops = line.split(None, 6)[6] if len(line.split(None, 6)) > 6 else ""
            for op in ops.split(";"):
                w = op.split()
                if len(w) == 2 and w[0] == "hmvc":
                    self.start.half = self.pos.half = int(w[1])
                if len(w) == 2 and w[0] == "fmvn":
                    self.start.full = self.pos.full = int(w[1])
            return "ok"
        if t == ["material"]:
            return "white %d black %d" % C.material(p)
        if t[0] == "attacks":
            return squares(C.attacks_from(p, C.parse_sq(t[1])))
        if t[0] == "attackers":
            return squares(C.attackers(p, t[1] == "white", C.parse_sq(t[2])))
        if t == ["pinned"]:
            return squares(C.pinned(p))
        if t[0] == "divide":
            return " ".join(C.divide(p, int(t[1])))
        raise ValueError("ungraded command: " + line)


def expect(stage, script):
    g = Game(stage)
    return [g.command(line) for line in script]


# ---------------------------------------------------------------- hidden cases

def random_walk(rng, p, plies, prefer_castle=False):
    for _ in range(plies):
        ms = C.legal(p)
        if not ms:
            break
        castles = [m for m in ms if m[3] is not None]
        m = rng.choice(castles) if (prefer_castle and castles and rng.random() < 0.7) else rng.choice(ms)
        p = C.make(p, m)
    return p


def random_placement(rng):
    """A legal position with extra officers, so SAN needs disambiguation."""
    while True:
        b = [None] * 64
        squares = rng.sample(range(64), 14)
        b[squares[0]], b[squares[1]] = "K", "k"
        pool = rng.choice(["NNNRRQQ", "RRRNNBQ", "QQQNNRB", "NNNNBRR"])
        for s, x in zip(squares[2:], pool + pool.lower()[:5]):
            b[s] = x
        for s in squares[2:]:
            if b[s] and b[s] in "Pp" and s // 8 in (0, 7):
                b[s] = None
        p = C.Position()
        p.board, p.turn, p.rights, p.ep, p.half, p.full, p.chess960 = b, rng.random() < 0.5, set(), None, 0, 1, False
        if abs(squares[0] % 8 - squares[1] % 8) <= 1 and abs(squares[0] // 8 - squares[1] // 8) <= 1:
            continue
        if C.in_check(p, not p.turn) or not C.legal(p):
            continue
        return C.fen(p)


def move_text(rng, p, m, stage):
    s = C.san(p, m)
    if stage < 1:
        return C.uci(p, m)
    r = rng.random()
    if r < 0.4:
        return C.uci(p, m)
    return s.rstrip("+#") if r < 0.6 else s


def play_case(rng, name, fen, plies, stage, c960=False, setup=None, prefer_castle=False):
    script = list(setup or []) + ([f"position {fen}"] if fen else [])
    g = Game(stage)
    for line in script:
        g.command(line)
    for _ in range(plies):
        ms = C.legal(g.pos)
        if not ms:
            break
        castles = [m for m in ms if m[3] is not None]
        m = rng.choice(castles) if (prefer_castle and castles and rng.random() < 0.7) else rng.choice(ms)
        line = "play " + move_text(rng, g.pos, m, stage)
        script.append(line)
        g.command(line)
    script += ["fen"] + (["pgn", "status"] if stage >= 2 else [])
    return name, script


def cases(stage):
    rng = random.Random(20261206 + stage)
    out = []
    positions = [f for f, _, c in PERFT if not c]
    positions += [C.fen(random_walk(rng, C.parse_fen(START), rng.randint(6, 40))) for _ in range(6)]
    if stage >= 1:
        positions += [random_placement(rng) for _ in range(5)]
    for i, f in enumerate(positions):
        s = [f"position {f}", "moves", "perft 2"]
        if stage >= 1:
            s.append("moves san")
        out.append((f"position-{i}", s))
    if stage >= 1:
        for i in range(6):
            f = C.fen(random_walk(rng, C.parse_fen(START), rng.randint(0, 20)))
            out.append(play_case(rng, f"play-{i}", f, rng.randint(6, 14), stage))
        out.append(("promotion", ["position 8/1P4k1/8/8/8/8/6p1/1K3R2 w - - 0 1", "moves san",
                                  "play b8=Q", "play g1=N", "play Qb2", "fen"]))
        out.append(("en-passant", ["position 4k3/8/8/8/3p4/8/4P3/4K3 w - - 0 1", "play e4", "fen",
                                   "moves san", "play dxe3", "fen"]))
        out.append(("castle-mate", ["position r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "play O-O", "play e8c8",
                                    "fen", "play Kh1", "moves san"]))
        out.append(("fools-mate", ["position " + START, "play f3", "play e5", "play g2g4", "play Qh4", "fen"]))
        out.append(("illegal", ["position " + START, "play Ke2", "play e2e5", "play Nf3", "play Nf3", "fen"]))
    if stage >= 2:
        out.append(("repetition", ["position " + START] + ["play Nf3", "play Nf6", "play Ng1", "play Ng8"] * 2
                    + ["status", "pgn", "play e4", "status"]))
        out.append(("ep-repetition", ["position " + START, "play e4", "play Nf6", "play e5", "play d5",
                                      "status", "play Nf3", "play Ng8", "play Ng1", "play Nf6", "play Nf3",
                                      "play Ng8", "play Ng1", "status", "play Nf6", "status", "pgn"]))
        out.append(("fifty", ["position 4k3/8/8/8/8/8/8/R3K3 w - - 98 70", "status", "play Ra2", "status",
                              "play Kd7", "status", "pgn", "play Kd1", "status"]))
        out.append(("insufficient", ["position 4k3/8/8/8/8/8/8/2B1KB2 w - - 0 1", "status",
                                     "position 4kb2/8/8/8/8/8/8/2B1K3 w - - 0 1", "status",
                                     "position 4k3/8/8/8/8/8/8/1N2K3 b - - 0 1", "status",
                                     "position 4k3/8/8/8/8/8/8/1NN1K3 b - - 0 1", "status",
                                     "position 2b1k3/8/8/8/8/8/8/2B1K3 w - - 0 1", "status"]))
        out.append(("stalemate", ["position 7k/5Q2/6K1/8/8/8/8/8 b - - 0 40", "status", "pgn",
                                  "position 7k/8/5QK1/8/8/8/8/8 w - - 0 40", "play Qf7", "status", "pgn"]))
        out.append(("black-first", ["position r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R b KQkq - 2 3",
                                    "play Nf6", "play Nxe5", "play Nxe5", "pgn"]))
        out.append(("replay", ["replay 1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Bxc6 dxc6 5. O-O f6 *", "fen", "pgn",
                               "replay 1. f3 e5 2. g4 Qh4# 0-1", "status", "pgn",
                               "replay 1. e4 e5 2. Ke3 Nc6", "fen", "pgn"]))
        for i in range(3):
            g = Game(stage)
            p, toks = C.parse_fen(START), []
            for j in range(rng.randint(5, 16)):
                ms = C.legal(p)
                if not ms:
                    break
                m = rng.choice(ms)
                if j % 2 == 0:
                    toks.append(f"{j // 2 + 1}.")
                toks.append(C.san(p, m))
                p = C.make(p, m)
            out.append((f"replay-{i}", ["replay " + " ".join(toks + ["*"]), "fen", "pgn", "status"]))
            del g
    if stage >= 3:
        nums = [518] + [rng.randrange(960) for _ in range(5)]
        for n in nums:
            g = Game(stage)
            g.command(f"new960 {n}")
            out.append((f"c960-start-{n}", [f"new960 {n}", "fen", "moves", "moves san", "perft 2"]))
        for i in range(5):
            n = rng.randrange(960)
            p = random_walk(rng, C.parse_fen(scharnagl(n), True), rng.randint(8, 24), prefer_castle=True)
            out.append((f"c960-mid-{i}", ["variant chess960", f"position {C.fen(p)}", "moves", "moves san", "perft 2"]))
        for i in range(5):
            n = rng.randrange(960)
            out.append(play_case(rng, f"c960-play-{i}", None, rng.randint(10, 24), stage,
                                 setup=[f"new960 {n}"], prefer_castle=True))
        out.append(("c960-xfen", ["variant chess960", "position 1r2k1r1/pppppppp/8/8/8/8/PPPPPPPP/1R2K1R1 w KQkq - 0 1",
                                  "fen", "moves", "play O-O-O", "play e8g8", "fen", "pgn"]))
        out.append(("c960-king-on-g", ["variant chess960", "position 4k3/8/8/8/8/8/8/5RKR w H - 0 1", "moves",
                                       "play g1h1", "fen"]))
        out.append(("back-to-standard", ["new960 100", "variant standard", "fen", "play e1g1", "play e4",
                                         "fen", "position r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "moves", "play e1g1", "fen"]))
    if stage >= 4:
        out += tools_cases(rng)
    if stage >= 5:
        out += variant_cases(rng)
    return out


def variant_cases(rng):
    """Request 5: King of the Hill, Three-check and Antichess."""
    out = []
    for v in VARIANTS:
        extra = ["checks"] if v == "threecheck" else []
        for i in range(3):
            p = random_walk(rng, C.parse_fen(START, False, v), rng.randint(4, 30))
            out.append((f"{v}-walk-{i}", [f"variant {v}", f"position {C.fen(p)}", "moves", "moves san", "perft 2", "status"]))
        for i in range(2):
            name, script = play_case(rng, f"{v}-play-{i}", None, rng.randint(10, 30), 5, setup=[f"variant {v}"])
            out.append((name, script + extra))
    for i in range(2):  # antichess games end quickly: play one out
        name, script = play_case(rng, f"antichess-long-{i}", None, 120, 5, setup=["variant antichess"])
        out.append((name, script + ["moves", "perft 1"]))
    out.append(("koth-black", ["variant kingofthehill", "position 7K/8/8/2k5/8/8/8/8 b - - 0 1", "moves san",
                               "play Kd5", "status", "pgn", "moves", "play Kd6", "perft 2"]))
    out.append(("koth-loaded", ["variant kingofthehill", "position 8/8/8/8/4K3/8/8/k7 b - - 0 1", "status", "moves",
                                "position 3r4/8/8/8/8/2K5/8/7k w - - 0 1", "moves san", "status"]))
    hill = []  # a king steps onto each centre square, both colours
    for f, mv in (("8/8/8/8/8/2K5/8/7k w", "Kd4"), ("8/8/8/8/8/5K2/8/k7 w", "Ke4"), ("8/8/2K5/8/8/8/8/7k w", "Kd5"),
                  ("8/8/5K2/8/8/8/8/k7 w", "Ke5"), ("7K/8/5k2/8/8/8/8/8 b", "Ke5"), ("K7/8/8/8/8/2k5/8/8 b", "Kd4")):
        hill += [f"position {f} - - 0 1", "moves san", f"play {mv}", "status"]
    out.append(("koth-squares", ["variant kingofthehill"] + hill))
    out.append(("koth-mate", ["variant kingofthehill", "play f3", "play e5", "play g4", "play Qh4", "status", "pgn"]))
    out.append(("koth-replay", ["variant kingofthehill", "replay 1. e3 e6 2. Ke2 Ke7 3. Kd3 Kd6 4. Ke4", "status",
                                "pgn", "fen", "variant standard", "replay 1. e3 e6 2. Ke2 Ke7 3. Kd3 Kd6 4. Ke4", "status"]))
    out.append(("3check-race", ["variant threecheck", "play e4", "play e5", "play Bc4", "play Bc5", "play Bxf7+",
                                "checks", "play Kxf7", "play Qh5+", "play Ke7", "play Qxe5", "checks", "status", "moves",
                                "pgn", "position " + START, "checks"]))
    out.append(("3check-black", ["variant threecheck", "play f3", "play e5", "play Kf2", "play Qh4+", "play Ke3",
                                 "play Qf4+", "checks", "play Kd3", "play Qd4", "checks", "status", "pgn", "moves"]))
    out.append(("3check-mate-first", ["variant threecheck", "play f3", "play e5", "play g4", "play Qh4", "status",
                                      "checks", "pgn"]))
    out.append(("3check-repetition", ["variant threecheck"] + ["play Nf3", "play Nf6", "play Ng1", "play Ng8"] * 2
                + ["status", "position 4k3/8/8/8/8/8/8/R3K3 w - - 0 1", "play Ra8+", "play Kd7", "play Ra1", "play Ke8"]
                + ["play Ra2", "play Kd7", "play Ra1", "play Ke8", "status", "checks"]
                + ["play Ra2", "play Kd7", "play Ra1", "play Ke8", "status", "pgn"]))
    out.append(("anti-forced", ["variant antichess", "position 4k3/8/8/8/3p4/8/4P3/4K3 w - - 0 1", "play e4",
                                "moves san", "play dxe3", "moves san", "fen"]))
    out.append(("anti-king", ["variant antichess", "position 8/8/8/8/8/8/4k3/4K3 w - - 0 1", "moves san",
                              "play Kxe2", "status", "pgn", "moves"]))
    out.append(("anti-promote-king", ["variant antichess", "position 8/P7/8/8/8/8/7p/8 w - - 0 1", "moves san",
                                      "play a8=K", "play h1=K", "moves san", "fen", "status"]))
    out.append(("anti-castling", ["variant antichess", "position r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "fen",
                                  "moves", "variant standard", "position r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "fen"]))
    out.append(("anti-blocked", ["variant antichess", "position 8/8/8/8/8/p7/P7/8 b - - 0 1", "status",
                                 "position 8/8/8/8/8/p7/P7/8 w - - 0 1", "status", "pgn",
                                 "position 8/8/8/8/8/8/1p6/8 w - - 0 1", "status"]))
    out.append(("leave-variants", ["variant antichess", "play e3", "variant chess960", "fen", "new960 100", "fen",
                                   "variant threecheck", "play e4", "variant standard", "play e3", "play e6",
                                   "play Ke2", "play Ke7", "play Kd3", "play Kd6", "play Ke4", "status", "moves san"]))
    return out


def tools_cases(rng):
    """Request 4: every tool on varied positions, en-passant and pin corner cases, epd load."""
    out = []

    def probe(name, setup, p):
        occ = [s for s in range(64) if p.board[s] is not None]
        s = setup + ["moves lan", "epd", "material", "pinned", "divide 2"]
        s += [f"attacks {C.name(x)}" for x in rng.sample(occ, min(3, len(occ)))] + [f"attacks {C.name(rng.randrange(64))}"]
        s += [f"attackers {rng.choice(['white', 'black'])} {C.name(rng.randrange(64))}" for _ in range(3)]
        out.append((name, s))

    for i, (f, _, _) in enumerate(PERFT):
        if i < 4:
            probe(f"tools-perft-{i}", [f"position {f}"], C.parse_fen(f))
    for i in range(4):
        p = random_walk(rng, C.parse_fen(START), rng.randint(6, 40))
        probe(f"tools-walk-{i}", [f"position {C.fen(p)}"], p)
    for i in range(4):
        f = random_placement(rng)
        probe(f"tools-pins-{i}", [f"position {f}"], C.parse_fen(f))
    for i in range(2):
        n = rng.randrange(960)
        p = random_walk(rng, C.parse_fen(scharnagl(n), True), rng.randint(4, 16), prefer_castle=True)
        probe(f"tools-960-{i}", ["variant chess960", f"position {C.fen(p)}"], p)
    out.append(("tools-ep", ["position 4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "epd", "moves lan", "divide 1",
                             "position 4k3/8/8/3pP3/8/8/8/4K3 w - - 0 1", "epd",
                             "position 4k3/8/8/2p1P3/8/8/8/4K3 w - c6 0 1", "epd", "fen",
                             "position 8/8/8/K2pP2r/8/8/8/4k3 w - d6 0 1", "epd", "moves lan",
                             "position 4k3/8/8/8/3pP3/8/8/4K3 b - e3 0 1", "epd", "moves lan"]))
    out.append(("tools-pins", ["position 4k3/4r3/8/8/1b6/4B3/3N4/4K3 w - - 0 1", "pinned",
                               "position 4k3/8/8/8/1b6/2N5/3N4/4K3 w - - 0 1", "pinned",
                               "position 4k3/8/8/8/8/8/r1NK4/8 w - - 0 1", "pinned",
                               "position 4k3/8/8/8/8/8/r1nK4/8 w - - 0 1", "pinned",
                               "position 3qk3/8/8/8/8/8/3P4/3K4 w - - 0 1", "pinned",
                               "position 3k4/3p4/8/8/8/8/8/3QK3 b - - 0 1", "pinned", "attackers white d7"]))
    out.append(("tools-promo", ["position 3q3k/4P3/8/8/8/8/8/K7 w - - 0 1", "moves lan", "divide 2",
                                "play exd8=Q+", "moves lan", "material"]))
    out.append(("tools-mate", ["position " + START, "play f3", "play e5", "play g4", "moves lan", "divide 1"]))
    for i in range(3):
        p = random_walk(rng, C.parse_fen(START), rng.randint(2, 30))
        f = C.fen(p).split()
        ops = rng.choice(["", f"bm {C.san(p, rng.choice(C.legal(p)))};", f"hmvc {rng.randint(0, 60)};", f"fmvn {rng.randint(1, 80)}; c0 \"x y\";",
                          f'id "t {i}"; hmvc {rng.randint(0, 60)}; fmvn {rng.randint(1, 80)};'])
        out.append((f"tools-epd-load-{i}", [f"epd load {' '.join(f[:4])} {ops}".rstrip(), "fen", "epd",
                                            "play " + C.uci(p, rng.choice(C.legal(p))), "fen", "pgn"]))
    name, script = play_case(rng, "tools-play", None, rng.randint(8, 16), 4)
    out.append((name, script + ["moves lan", "epd", "material", "pinned", "divide 1"]))
    return out


# ---------------------------------------------------------------- running the program

def run_program(cli_dir, script, timeout=300):
    exe = os.environ.get("AILANG_BIN", "ailang")
    env = dict(os.environ, AILANG_QUIET_WARNINGS="1")
    try:
        r = subprocess.run([exe, "run", "--caps", "IO", "--no-print", "--entry", "main", "cli.ail"],
                           cwd=cli_dir, input="\n".join(script + ["quit"]) + "\n",
                           capture_output=True, text=True, timeout=timeout, env=env)
    except subprocess.TimeoutExpired:
        return None, "timeout"
    lines = [l for l in r.stdout.splitlines() if not re.match(r"^20[0-9][0-9]/", l)]
    return lines, r.stderr[-2000:]


def compare(stage, script, lines):
    """-> list of mismatch strings (empty = pass)."""
    want = expect(stage, script)
    bad = []
    if lines is None:
        return ["program timed out"]
    if len(lines) != len(want):
        bad.append(f"expected {len(want)} answer lines, got {len(lines)}")
    for i, (cmd, w) in enumerate(zip(script, want)):
        got = lines[i] if i < len(lines) else "<missing>"
        if isinstance(w, tuple):
            if sorted(got.split()) != w[1]:
                bad.append(f"{cmd!r}: moves differ: missing {sorted(set(w[1]) - set(got.split()))[:6]} "
                           f"extra {sorted(set(got.split()) - set(w[1]))[:6]}")
        elif got != w:
            bad.append(f"{cmd!r}: want {w!r} got {got!r}")
    return bad


def grade(stage, cli_dir):
    results = []
    for name, script in cases(stage):
        lines, err = run_program(cli_dir, script)
        bad = compare(stage, script, lines)
        results.append({"case": name, "pass": not bad, "mismatches": bad[:5],
                        **({"stderr": err[-400:]} if bad and err else {})})
    passed = sum(r["pass"] for r in results)
    v = {"stage": stage, "passed": passed, "total": len(results), "pass": passed == len(results),
         "failures": [r for r in results if not r["pass"]]}
    print(json.dumps(v, indent=2))
    return 0 if v["pass"] else 1


def request_example(k):
    """The ```commands block of request k (the expected answers come from this oracle)."""
    text = open(os.path.join(HERE, "requests", f"r{k}.md")).read()
    m = re.search(r"```commands\n(.*?)```", text, re.S)
    return [l for l in m.group(1).splitlines() if l.strip()] if m else []


def visible(stage, cli_dir):
    rc = 0
    for k in range(1, stage + 1):
        script = request_example(k)
        lines, err = run_program(cli_dir, script)
        bad = compare(stage, script, lines)
        print(f"request {k} example: " + ("matches" if not bad else "differs"))
        for b in bad:
            print("  " + b)
        if bad and err:
            print("  stderr: " + err[-600:])
        rc |= bool(bad)
    return rc


def selftest():
    ok = True
    for f, counts, c960 in PERFT:
        got = [C.perft(C.parse_fen(f, c960), d + 1) for d in range(len(counts))]
        ok &= got == counts
        print(("ok  " if got == counts else "BAD ") + f"perft {f[:40]} {got}")
    s518 = scharnagl(518)
    ok &= s518 == START
    print(("ok  " if s518 == START else "BAD ") + "scharnagl 518 is the standard start")
    for k in range(1, LAST_STAGE + 1):
        script = request_example(k)
        print(f"request {k} example ({len(script)} commands):")
        for line, ans in zip(script, expect(k, script)):
            print(f"  {line}\n    -> {' '.join(ans[1]) if isinstance(ans, tuple) else ans}")
    for st in range(LAST_STAGE + 1):
        n = len(cases(st))
        print(f"stage {st}: {n} hidden cases")
    return 0 if ok else 1


if __name__ == "__main__":
    a = sys.argv[1:]
    if a[:1] == ["selftest"]:
        sys.exit(selftest())
    if a[:1] == ["expect"]:
        for ans in expect(int(a[1]), [l.rstrip("\n") for l in open(a[2]) if l.strip()]):
            print(" ".join(ans[1]) if isinstance(ans, tuple) else ans)
        sys.exit(0)
    if a[:1] == ["grade"]:
        sys.exit(grade(int(a[1]), a[2]))
    if a[:1] == ["visible"]:
        sys.exit(visible(int(a[1]), a[2]))
    print(__doc__)
    sys.exit(2)
