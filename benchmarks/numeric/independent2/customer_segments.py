"""Statistics: group customers by age and yearly spend with k-means.

Generates customers around four typical profiles with a small random number
generator, clusters them until no centre moves, and prints each segment.
"""
import math
from typing import NamedTuple


class Customer(NamedTuple):
    age: float
    spend: float


class Random:
    """Linear congruential generator."""

    def __init__(self, seed):
        self.seed = seed

    def uniform(self):
        self.seed = (self.seed * 1103515245 + 12345) % 2147483648
        return self.seed / 2147483648

    def noise(self):
        """Sum of three uniform numbers, centred on zero: roughly bell shaped."""
        return self.uniform() + self.uniform() + self.uniform() - 1.5


def make_customers(profiles, count, rng):
    customers = []
    for i in range(count):
        profile = profiles[i % len(profiles)]
        age = profile.age + 12 * rng.noise()
        spend = profile.spend + 14 * rng.noise()
        customers.append(Customer(age, spend))
    return customers


def distance2(a, b):
    return (a.age - b.age) ** 2 + (a.spend - b.spend) ** 2


def nearest(centres, customer):
    return min(range(len(centres)), key=lambda k: distance2(centres[k], customer))


def mean(customers):
    n = len(customers)
    # Plain left-to-right sums, so the rounding does not depend on sum().
    age = spend = 0.0
    for c in customers:
        age += c.age
        spend += c.spend
    return Customer(age / n, spend / n)


def cluster(centres, customers):
    rounds = 1
    while True:
        groups = [[] for _ in centres]
        for c in customers:
            groups[nearest(centres, c)].append(c)
        updated = [mean(g) for g in groups]
        moved = sum(math.sqrt(distance2(a, b)) for a, b in zip(centres, updated))
        if moved < 0.000001:
            return list(zip(updated, groups)), rounds
        centres = updated
        rounds += 1


def spread(centre, members):
    return math.sqrt(sum(distance2(centre, c) for c in members) / len(members))


def main():
    profiles = [
        Customer(24.0, 20.0),
        Customer(35.0, 55.0),
        Customer(52.0, 38.0),
        Customer(66.0, 70.0),
    ]
    customers = make_customers(profiles, 60000, Random(2024))
    # Start from four arbitrary guesses close together in the middle.
    guesses = [
        Customer(40.0, 40.0),
        Customer(41.0, 45.0),
        Customer(45.0, 41.0),
        Customer(46.0, 46.0),
    ]
    segments, rounds = cluster(guesses, customers)
    print(f"Customer segments ({len(customers)} customers, {rounds} rounds)")
    for centre, members in sorted(segments, key=lambda s: s[0].age):
        print(
            f"{len(members):5d} customers  age {centre.age:6.2f}"
            f"  spend {centre.spend:6.2f}  spread {spread(centre, members):.3f}"
        )


if __name__ == "__main__":
    main()
