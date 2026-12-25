"""Solve a dense system of linear equations A x = b by Gaussian elimination
with partial pivoting, then check the answer against the original system.

A row is a list of coefficients with the right-hand side as its last entry.
"""
from math import log


def make_system(n, seed):
    """n rows of n + 1 entries between -10 and 10."""
    rows = []
    for _ in range(n):
        row = []
        for _ in range(n + 1):
            seed = (seed * 1103515245 + 12345) % 2147483648
            row.append((seed // 65536 % 20001 - 10000) / 1000.0)
        rows.append(row)
    return rows


def dot(xs, ys):
    total = 0.0
    for x, y in zip(xs, ys):
        total += x * y
    return total


def eliminate(pivot, row):
    """Subtract a multiple of the pivot row so that the leading coefficient
    vanishes, and drop that column."""
    factor = row[0] / pivot[0]
    return [a - factor * p for a, p in zip(row[1:], pivot[1:])]


def solve(system):
    rows = list(system)
    pivots = []
    while rows:
        best = max(range(len(rows)), key=lambda i: abs(rows[i][0]))
        pivot = rows.pop(best)
        pivots.append(pivot)
        rows = [eliminate(pivot, row) for row in rows]

    # Each pivot row gives one unknown once the unknowns after it are known.
    xs = []
    log_det = 0.0
    for pivot in reversed(pivots):
        xs.insert(0, (pivot[-1] - dot(pivot[1:], xs)) / pivot[0])
        log_det += log(abs(pivot[0]))
    return xs, log_det


def main():
    system = make_system(360, 99)
    xs, log_det = solve(system)
    largest_error = max(abs(dot(row, xs) - row[-1]) for row in system)
    print(f"sum of x: {sum(xs):.6f}")
    print(f"largest |x|: {max(abs(x) for x in xs):.6f}")
    print(f"log |det A|: {log_det:.6f}")
    print(f"solved: {str(largest_error < 0.000001).lower()}")


if __name__ == "__main__":
    main()
