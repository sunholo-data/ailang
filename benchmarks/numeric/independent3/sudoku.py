seed = 31337


def shuffle(items):
    global seed
    keyed = []
    for item in items:
        seed = seed * 48271 % 2147483647
        keyed.append((seed, item))
    return [i for _, i in sorted(keyed, key=lambda k: k[0])]


def shuffle_lines():
    bands = shuffle([0, 1, 2])
    return [l for b in bands for l in shuffle([b * 3, b * 3 + 1, b * 3 + 2])]


def make_puzzle(blanks):
    rows, columns, digits = shuffle_lines(), shuffle_lines(), shuffle(range(1, 10))
    grid = [digits[(r * 3 + r // 3 + c) % 9] for r in rows for c in columns]
    for cell in shuffle(range(81))[:blanks]:
        grid[cell] = 0
    return grid


def peers_of(cell):
    row, col = divmod(cell, 9)
    return [o for o in range(81) if o != cell and
            (o // 9 == row or o % 9 == col or (o // 27 == row // 3 and o % 9 // 3 == col // 3))]


PEERS = [peers_of(c) for c in range(81)]


def possible(grid, cell):
    used = [grid[p] for p in PEERS[cell]]
    return [d for d in range(1, 10) if d not in used]


def solve(grid, tries):
    choices = [(cell, possible(grid, cell)) for cell in range(81) if grid[cell] == 0]
    if not choices:
        return grid, tries
    cell, digits = min(choices, key=lambda c: len(c[1]))
    for d in digits:
        attempt = grid[:]
        attempt[cell] = d
        solution, tries = solve(attempt, tries + 1)
        if solution:
            return solution, tries
    return None, tries


def is_valid(grid):
    return all(grid[c] > 0 and grid[c] not in [grid[p] for p in PEERS[c]] for c in range(81))


puzzles = [make_puzzle(58) for _ in range(40)]
outcomes = [solve(p, 0) for p in puzzles]
solved = sum(1 for g, _ in outcomes if g and is_valid(g))
print(f"puzzles {len(puzzles)}, solved {solved}, digits tried {sum(t for _, t in outcomes)}")
for g, t in outcomes:
    if g:
        print(t, "/".join("".join(map(str, g[r * 9:r * 9 + 9])) for r in range(9)))
    else:
        print(t, "no solution")
