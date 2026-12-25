def sequence(n, seed):
    out = []
    for _ in range(n):
        seed = (seed * 1103515245 + 12345) % 2147483648
        out.append((seed >> 16) % 4)
    return out


def score(a, b):
    above, best = [0] * len(b), 0
    for c in a:
        diag = left = 0
        row = []
        for d, up in zip(b, above):
            hit = diag + (3 if c == d else -3)
            left = max(0, hit, up - 2, left - 2)
            row.append(left)
            diag = up
            if left > best:
                best = left
        above = row
    return best


print(score(sequence(1500, 1), sequence(1500, 2)))
