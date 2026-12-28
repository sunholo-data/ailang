from math import sqrt

seed = 4711


def rnd():
    global seed
    seed = seed * 48271 % 2147483647
    return seed


def distance(a, b):
    dx = float(a[1] - b[1])
    dy = float(a[2] - b[2])
    return sqrt(dx * dx + dy * dy)


def route_length(route):
    total = 0.0
    for a, b in zip(route, route[1:] + route[:1]):
        total += distance(a, b)
    return total


def nearest_neighbour(stops):
    route, remaining = [stops[0]], stops[1:]
    while remaining:
        best = min(remaining, key=lambda s: distance(route[-1], s))
        remaining = [s for s in remaining if s is not best]
        route.append(best)
    return route


def find_improvement(route, i):
    n = len(route)
    for j in range(i + 1, n):
        before, first, last, after = route[i - 1], route[i], route[j], route[(j + 1) % n]
        if distance(before, first) + distance(last, after) - distance(before, last) - distance(first, after) > 0.000001:
            return j
    return None


def improve(route):
    total = 0
    while True:
        changes, i = 0, 1
        while i < len(route) - 1:
            j = find_improvement(route, i)
            if j is None:
                i += 1
            else:
                route = route[:i] + route[i:j + 1][::-1] + route[j + 1:]
                changes += 1
        if changes == 0:
            return route, total
        total += changes


stops = [(i, rnd() % 10000, rnd() % 10000) for i in range(900)]
simple = nearest_neighbour(stops)
route, reversals = improve(simple)
h = 7
for s in route:
    h = (h * 31 + s[0]) % 1000003
print("nearest neighbour %.3f" % route_length(simple))
print("after %d reversals %.3f" % (reversals, route_length(route)))
print("first stops " + " ".join(str(s[0]) for s in route[:15]))
print(f"checksum {h}")
