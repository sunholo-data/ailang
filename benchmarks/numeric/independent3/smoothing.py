from math import sin, sqrt, floor, pi

seed = 1234


def rnd():
    global seed
    seed = seed * 48271 % 2147483647
    return seed


def make_reading(hour):
    s1, s2 = rnd(), rnd()
    h = float(hour)
    daily = 4.0 * sin(2.0 * pi * h / 24.0)
    yearly = 9.0 * sin(2.0 * pi * h / 8760.0)
    noise = float(s1 % 2001 - 1000) / 1000.0
    fault = {0: 15.0, 1: -12.0}.get(s2 % 500, 0.0)
    return floor((11.0 + daily + yearly + noise + fault) * 10.0 + 0.5) / 10.0


def average(xs):
    total = 0.0
    for x in xs:
        total += x
    return total / len(xs)


def spread(xs, mean):
    return sqrt(average([(x - mean) * (x - mean) for x in xs]))


readings = [make_reading(h) for h in range(200000)]
unusual, window = [], []
for hour, celsius in enumerate(readings):
    if len(window) == 24:
        expected = average(window)
        score = abs(celsius - expected) / spread(window, expected)
        if score > 3.0:
            unusual.append((score, hour, celsius, expected))
    window = ([celsius] + window)[:24]
total, h = 0.0, 7
for u in unusual:
    total += u[0]
    h = (h * 31 + u[1]) % 1000003
print("readings %d, average %.4f" % (len(readings), average(readings)))
print("unusual %d, total score %.4f" % (len(unusual), total))
print(f"hours checksum {h}")
for score, hour, celsius, expected in sorted(unusual, key=lambda u: (-u[0], u[1]))[:10]:
    print("hour %d: %.1f instead of %.2f (score %.3f)" % (hour, celsius, expected, score))
