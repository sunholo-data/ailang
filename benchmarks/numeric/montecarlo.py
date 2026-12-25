from math import cos, exp, floor, log, pi, sqrt
from typing import NamedTuple


class Option(NamedTuple):
    spot: float
    strike: float
    rate: float
    vol: float
    years: float


def next_(s):
    return (s * 1103515245 + 12345) % 2147483648


def unit(s):
    return (s + 1.0) / 2147483648.0


def gauss(a, b):
    return sqrt(-2.0 * log(unit(a))) * cos(2.0 * pi * unit(b))


def payoff(o, z):
    drift = (o.rate - 0.5 * o.vol * o.vol) * o.years
    price = o.spot * exp(drift + o.vol * sqrt(o.years) * z)
    return price - o.strike if price > o.strike else 0.0


def main():
    o, n, seed, total = Option(100.0, 105.0, 0.03, 0.2, 1.0), 1000000, 42, 0.0
    for _ in range(n):
        a = next_(seed)
        b = next_(a)
        total += payoff(o, gauss(a, b))
        seed = b
    print(floor(total / n * exp(0.0 - o.rate * o.years) * 1000000.0 + 0.5))


main()
