"""Puzzle: the N-queens problem.

Finds every way to place N queens on an N x N board so that none attacks
another, and counts how many solutions remain when boards that are rotations
or reflections of each other are treated as the same one.
"""


def attacks(col, placed):
    """placed lists the columns of earlier rows, nearest row first."""
    for distance, c in enumerate(placed, start=1):
        if c == col or abs(c - col) == distance:
            return True
    return False


def place(n, left, placed):
    if left == 0:
        yield placed
        return
    for c in range(n):
        if not attacks(c, placed):
            yield from place(n, left - 1, [c] + placed)


def solve(n):
    return place(n, n, [])


def mirror(board):
    n = len(board)
    return [n - 1 - c for c in board]


def transpose(board):
    return [board.index(col) for col in range(len(board))]


def symmetries(board):
    turned = transpose(board)
    half = [board, mirror(board), turned, mirror(turned)]
    return half + [b[::-1] for b in half]


def is_representative(board):
    """One board stands for its family when no symmetry of it is smaller."""
    return all(other >= board for other in symmetries(board))


def main():
    print("N-queens")
    for n in range(4, 12):
        boards = list(solve(n))
        distinct = [b for b in boards if is_representative(b)]
        print(f"n={n} solutions {len(boards):4d} distinct {len(distinct):3d}")
    print("a solution for n=8:")
    for col in next(solve(8)):
        print("." * col + "Q" + "." * (7 - col))


if __name__ == "__main__":
    main()
