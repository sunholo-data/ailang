from math import sqrt


def value(i, k):
    return ((i * 7919 + k * 104729 + i * k * 31) % 2003 - 1001) / 1001.0


def dot(a, b):
    s = 0.0
    for x, y in zip(a, b):
        s += x * y
    return s


def vector(i, dim):
    v = [value(i, k) for k in range(dim)]
    s = 1.0 / sqrt(dot(v, v))
    return [x * s for x in v]


def top(docs, q, k):
    scored = [(-dot(d, q), i) for i, d in docs]
    return [i for _, i in sorted(scored)[:k]]


def main():
    dim = 128
    docs = [(i, vector(i, dim)) for i in range(5000)]
    acc = 7
    for q in range(20):
        for i in top(docs, vector(100000 + q, dim), 5):
            acc = (acc * 31 + i) % 1000000007
    print(acc)


main()
