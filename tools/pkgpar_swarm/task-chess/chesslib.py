"""Independent chess rules for the chess task's oracle (no third-party code).

Squares are 0..63 with a1 = 0, h1 = 7, a8 = 56. A piece is a letter, uppercase for
White ("PNBRQK"), lowercase for Black. Castling rights are rook squares, so the same
code covers standard chess and Chess960. A move is (from, to, promo, castle_rook):
for a castle, `to` is the king's destination and castle_rook the rook's square.

Validated by `oracle.py selftest` against published perft counts.
"""

FILES = "abcdefgh"
KNIGHT = [(1, 2), (2, 1), (2, -1), (1, -2), (-1, -2), (-2, -1), (-2, 1), (-1, 2)]
KING = [(1, 0), (1, 1), (0, 1), (-1, 1), (-1, 0), (-1, -1), (0, -1), (1, -1)]
ROOK_DIRS = [(1, 0), (-1, 0), (0, 1), (0, -1)]
BISHOP_DIRS = [(1, 1), (1, -1), (-1, 1), (-1, -1)]


def sq(f, r):
    return r * 8 + f


def name(s):
    return FILES[s % 8] + str(s // 8 + 1)


def parse_sq(t):
    return sq(FILES.index(t[0]), int(t[1]) - 1)


def white(p):
    return p.isupper()


class Position:
    __slots__ = ("board", "turn", "rights", "ep", "half", "full", "chess960", "variant", "checks")

    def __init__(self):
        self.variant, self.checks = "standard", (0, 0)  # request 5: checks given by (white, black)

    def copy(self):
        q = Position()
        q.board = self.board[:]
        q.turn, q.rights, q.ep = self.turn, set(self.rights), self.ep
        q.half, q.full, q.chess960 = self.half, self.full, self.chess960
        q.variant, q.checks = self.variant, self.checks
        return q

    def king(self, w):
        return self.board.index("K" if w else "k")


def parse_fen(fen, chess960=False, variant="standard"):
    f = fen.split()
    if len(f) != 6:
        raise ValueError("fen needs six fields")
    p = Position()
    p.board = [None] * 64
    ranks = f[0].split("/")
    if len(ranks) != 8:
        raise ValueError("fen needs eight ranks")
    for i, row in enumerate(ranks):
        r, c = 7 - i, 0
        for ch in row:
            if ch.isdigit():
                c += int(ch)
            else:
                if ch not in "PNBRQKpnbrqk" or c > 7:
                    raise ValueError("bad rank")
                p.board[sq(c, r)] = ch
                c += 1
        if c != 8:
            raise ValueError("bad rank width")
    p.turn = f[1] == "w"
    p.chess960 = chess960
    p.rights = set()
    if f[2] != "-":
        for ch in f[2]:
            w = ch.isupper()
            r = 0 if w else 7
            k = p.king(w)
            rook = "R" if w else "r"
            u = ch.upper()
            if u in "KQ":  # outermost rook on that side (X-FEN)
                files = range(7, k % 8, -1) if u == "K" else range(0, k % 8)
                rs = [x for x in files if p.board[sq(x, r)] == rook]
                if not rs:
                    raise ValueError("castling right without a rook")
                p.rights.add(sq(rs[0], r))
            else:  # Shredder-FEN file letter
                p.rights.add(sq(FILES.index(ch.lower()), r))
    p.ep = None if f[3] == "-" else parse_sq(f[3])
    p.half, p.full = int(f[4]), int(f[5])
    p.variant = variant
    if variant == "antichess":  # no castling in antichess: the field is ignored
        p.rights = set()
    return p


def attacked(p, s, by_white):
    b = p.board
    f0, r0 = s % 8, s // 8
    pawn = "P" if by_white else "p"
    dr = -1 if by_white else 1
    for df in (-1, 1):
        f, r = f0 + df, r0 + dr
        if 0 <= f < 8 and 0 <= r < 8 and b[sq(f, r)] == pawn:
            return True
    for dirs, pcs, slide in ((KNIGHT, "N", False), (KING, "K", False),
                             (ROOK_DIRS, "RQ", True), (BISHOP_DIRS, "BQ", True)):
        targets = pcs if by_white else pcs.lower()
        for df, dr2 in dirs:
            f, r = f0 + df, r0 + dr2
            while 0 <= f < 8 and 0 <= r < 8:
                x = b[sq(f, r)]
                if x is not None:
                    if x in targets:
                        return True
                    break
                if not slide:
                    break
                f, r = f + df, r + dr2
    return False


def in_check(p, w=None):
    w = p.turn if w is None else w
    return attacked(p, p.king(w), not w)


def pseudo(p):
    b, w, out = p.board, p.turn, []
    for s in range(64):
        x = b[s]
        if x is None or white(x) != w:
            continue
        f0, r0, k = s % 8, s // 8, x.upper()
        if k == "P":
            d, start, last = (1, 1, 7) if w else (-1, 6, 0)
            t = sq(f0, r0 + d)
            if b[t] is None:
                if r0 + d == last:
                    out += [(s, t, pr, None) for pr in promos(p)]
                else:
                    out.append((s, t, None, None))
                    if r0 == start and b[sq(f0, r0 + 2 * d)] is None:
                        out.append((s, sq(f0, r0 + 2 * d), None, None))
            for df in (-1, 1):
                f = f0 + df
                if not 0 <= f < 8:
                    continue
                t = sq(f, r0 + d)
                if (b[t] is not None and white(b[t]) != w) or t == p.ep:
                    if r0 + d == last:
                        out += [(s, t, pr, None) for pr in promos(p)]
                    else:
                        out.append((s, t, None, None))
            continue
        dirs = {"N": KNIGHT, "K": KING, "R": ROOK_DIRS, "B": BISHOP_DIRS, "Q": ROOK_DIRS + BISHOP_DIRS}[k]
        slide = k in "RBQ"
        for df, dr in dirs:
            f, r = f0 + df, r0 + dr
            while 0 <= f < 8 and 0 <= r < 8:
                t = sq(f, r)
                if b[t] is not None:
                    if white(b[t]) != w:
                        out.append((s, t, None, None))
                    break
                out.append((s, t, None, None))
                if not slide:
                    break
                f, r = f + df, r + dr
    out += castles(p)
    return out


def promos(p):
    return "QRBNK" if p.variant == "antichess" else "QRBN"


def castles(p):
    w, out = p.turn, []
    if not p.rights:
        return out
    k = p.king(w)
    r = 0 if w else 7
    if k // 8 != r or in_check(p, w):
        return out
    for rook in sorted(p.rights):
        if (rook // 8) != r or p.board[rook] != ("R" if w else "r"):
            continue
        short = rook % 8 > k % 8
        kd, rd = sq(6 if short else 2, r), sq(5 if short else 3, r)
        span = set(range(min(k, kd, rook, rd), max(k, kd, rook, rd) + 1))
        if any(p.board[x] is not None for x in span - {k, rook}):
            continue
        path = range(min(k, kd), max(k, kd) + 1)
        if any(attacked(p, x, not w) for x in path if x != k):
            continue
        out.append((k, kd, None, rook))
    return out


def make(p, m):
    s, t, pr, rook = m
    q = p.copy()
    b, w = q.board, p.turn
    x = b[s]
    capture = b[t] is not None and rook is None
    q.ep = None
    if rook is not None:
        rp = b[rook]
        b[s] = b[rook] = None
        b[t] = x
        b[sq(5 if t % 8 == 6 else 3, t // 8)] = rp
    else:
        if x.upper() == "P" and t == p.ep:
            b[sq(t % 8, s // 8)] = None
            capture = True
        b[t] = (pr if w else pr.lower()) if pr else x
        b[s] = None
        if x.upper() == "P" and abs(t - s) == 16:
            q.ep = (s + t) // 2
    if x.upper() == "K":
        q.rights = {r for r in q.rights if (r // 8) != (0 if w else 7)}
    q.rights.discard(s)
    q.rights.discard(t)
    q.half = 0 if (x.upper() == "P" or capture) else p.half + 1
    if not w:
        q.full += 1
    q.turn = not w
    if p.variant == "threecheck" and in_check(q):
        q.checks = (p.checks[0] + 1, p.checks[1]) if w else (p.checks[0], p.checks[1] + 1)
    return q


CENTRE = {27, 28, 35, 36}  # d4 e4 d5 e5


def variant_winner(p):
    """King of the hill and three-check: True/False for the side that has won, None if neither has."""
    if p.variant == "kingofthehill":
        for w in (True, False):
            if any(p.board[s] == ("K" if w else "k") for s in CENTRE):
                return w
    if p.variant == "threecheck":
        for w, n in ((True, p.checks[0]), (False, p.checks[1])):
            if n >= 3:
                return w
    return None


def is_capture(p, m):
    s, t, _, rook = m
    return rook is None and (p.board[t] is not None or (p.board[s].upper() == "P" and t == p.ep))


def legal(p):
    if p.variant == "antichess":  # the king is an ordinary piece; capturing is compulsory
        ms = pseudo(p)
        caps = [m for m in ms if is_capture(p, m)]
        return caps or ms
    if variant_winner(p) is not None:
        return []
    out = []
    for m in pseudo(p):
        q = make(p, m)
        if not in_check(q, p.turn):
            out.append(m)
    return out


def perft(p, d):
    if d == 0:
        return 1
    ms = legal(p)
    if d == 1:
        return len(ms)
    return sum(perft(make(p, m), d - 1) for m in ms)


def uci(p, m):
    s, t, pr, rook = m
    if rook is not None and p.chess960:
        t = rook  # Chess960 UCI: the king takes its own rook
    return name(s) + name(t) + (pr.lower() if pr else "")


def ep_matters(p):
    """The en-passant square counts only if a legal en-passant capture exists."""
    if p.ep is None:
        return False
    return any(m[1] == p.ep and p.board[m[0]].upper() == "P" for m in legal(p))


def key(p):
    """Repetition identity: placement, side, castling rights, a usable en-passant square
    (and, in three-check, the checks each side has given)."""
    return (tuple(p.board), p.turn, frozenset(p.rights), p.ep if ep_matters(p) else None,
            p.checks if p.variant == "threecheck" else None)


def fen(p):
    rows = []
    for r in range(7, -1, -1):
        row, e = "", 0
        for f in range(8):
            x = p.board[sq(f, r)]
            if x is None:
                e += 1
            else:
                row += (str(e) if e else "") + x
                e = 0
        rows.append(row + (str(e) if e else ""))
    if not p.rights:
        cr = "-"
    elif p.chess960:  # Shredder-FEN: White's rook files, then Black's; within a side, h-file first
        ws = sorted((r for r in p.rights if r < 8), reverse=True)
        bs = sorted((r for r in p.rights if r >= 56), reverse=True)
        cr = "".join(FILES[r % 8].upper() for r in ws) + "".join(FILES[r % 8] for r in bs)
    else:
        cr = "".join(c for c, r in (("K", 7), ("Q", 0), ("k", 63), ("q", 56)) if r in p.rights)
    return f"{'/'.join(rows)} {'w' if p.turn else 'b'} {cr} {name(p.ep) if p.ep is not None else '-'} {p.half} {p.full}"


def san(p, m):
    s, t, pr, rook = m
    if rook is not None:
        out = "O-O" if t % 8 == 6 else "O-O-O"
    else:
        x = p.board[s].upper()
        capture = p.board[t] is not None or (x == "P" and t == p.ep)
        if x == "P":
            out = (FILES[s % 8] + "x" if capture else "") + name(t) + ("=" + pr if pr else "")
        else:
            rivals = [o for o in legal(p) if o[1] == t and o[0] != s and o[3] is None
                      and p.board[o[0]] == p.board[s]]
            dis = ""
            if rivals:
                if all(o[0] % 8 != s % 8 for o in rivals):
                    dis = FILES[s % 8]
                elif all(o[0] // 8 != s // 8 for o in rivals):
                    dis = str(s // 8 + 1)
                else:
                    dis = name(s)
            out = x + dis + ("x" if capture else "") + name(t)
    if p.variant == "antichess":  # no check in antichess: no suffix
        return out
    q = make(p, m)
    if variant_winner(q) is not None:
        out += "#"
    elif in_check(q):
        out += "#" if not legal(q) else "+"
    return out


def insufficient(p):
    """FIDE dead positions the task asks for: K v K, K+minor v K, K+B v K+B same colour."""
    rest = [(i, x) for i, x in enumerate(p.board) if x is not None and x.upper() != "K"]
    if not rest:
        return True
    if len(rest) == 1 and rest[0][1].upper() in "NB":
        return True
    if all(x.upper() == "B" for _, x in rest):
        colours = {((i % 8) + (i // 8)) % 2 for i, _ in rest}
        return len(colours) == 1
    return False


# ---------------------------------------------------------------- request 4: tools

VALUE = {"P": 1, "N": 3, "B": 3, "R": 5, "Q": 9, "K": 0}


def attacks_from(p, s):
    """Squares the piece on s attacks (pawns: the two forward diagonals), sliders up to and
    including the first occupied square. Sorted, empty if s is empty."""
    x = p.board[s]
    if x is None:
        return []
    f0, r0, k, out = s % 8, s // 8, x.upper(), []
    if k == "P":
        d = 1 if white(x) else -1
        for df in (-1, 1):
            f, r = f0 + df, r0 + d
            if 0 <= f < 8 and 0 <= r < 8:
                out.append(sq(f, r))
        return sorted(out)
    dirs = {"N": KNIGHT, "K": KING, "R": ROOK_DIRS, "B": BISHOP_DIRS, "Q": ROOK_DIRS + BISHOP_DIRS}[k]
    for df, dr in dirs:
        f, r = f0 + df, r0 + dr
        while 0 <= f < 8 and 0 <= r < 8:
            out.append(sq(f, r))
            if p.board[sq(f, r)] is not None or k in "NK":
                break
            f, r = f + df, r + dr
    return sorted(out)


def attackers(p, by_white, s):
    return [a for a in range(64) if p.board[a] is not None and white(p.board[a]) == by_white
            and s in attacks_from(p, a)]


def pinned(p):
    """Squares of the side to move's pieces that stand alone between their king and an enemy
    slider moving along that line."""
    w = p.turn
    k = p.king(w)
    out = []
    for df, dr in ROOK_DIRS + BISHOP_DIRS:
        f, r, between = k % 8 + df, k // 8 + dr, []
        while 0 <= f < 8 and 0 <= r < 8:
            x = p.board[sq(f, r)]
            if x is not None:
                if white(x) == w:
                    if between:
                        break
                    between.append(sq(f, r))
                else:
                    sliders = "RQ" if (df == 0 or dr == 0) else "BQ"
                    if between and x.upper() in sliders:
                        out += between
                    break
            f, r = f + df, r + dr
    return sorted(out)


def lan(p, m):
    s, t, pr, rook = m
    if rook is not None:
        out = "O-O" if t % 8 == 6 else "O-O-O"
    else:
        x = p.board[s].upper()
        capture = p.board[t] is not None or (x == "P" and t == p.ep)
        out = ("" if x == "P" else x) + name(s) + ("x" if capture else "-") + name(t) + ("=" + pr if pr else "")
    q = make(p, m)
    if in_check(q):
        out += "#" if not legal(q) else "+"
    return out


def epd(p):
    """FEN's first four fields; the en-passant square only if an en-passant capture is legal."""
    f = fen(p).split()
    f[3] = name(p.ep) if ep_matters(p) else "-"
    return " ".join(f[:4])


def material(p):
    w = sum(VALUE[x.upper()] for x in p.board if x and white(x))
    b = sum(VALUE[x.upper()] for x in p.board if x and not white(x))
    return w, b


def divide(p, d):
    return sorted(f"{uci(p, m)}:{perft(make(p, m), d - 1)}" for m in legal(p))
