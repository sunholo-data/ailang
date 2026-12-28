from collections import namedtuple
Meeting = namedtuple("Meeting", "id start finish priority")


class Rng:
    def __init__(self, seed):
        self.s = seed

    def draw(self, lo, hi):
        self.s = self.s * 48271 % 2147483647
        return lo + self.s % (hi - lo + 1)


def make_meeting(rng, i):
    start = rng.draw(0, 959) * 5
    finish = start + rng.draw(1, 10) * 15
    return Meeting(i, start, finish, rng.draw(1, 100))


def count_finished_by(ms, time, hi):
    lo = 0
    while lo < hi:
        mid = (lo + hi) // 2
        if ms[mid].finish <= time:
            lo = mid + 1
        else:
            hi = mid
    return lo


def best_plan(meetings):
    ms = sorted(meetings, key=lambda m: (m.finish, m.id))
    plans = {0: (0, None)}  # total, linked list of chosen meetings
    for i, m in enumerate(ms):
        before = plans[count_finished_by(ms, m.start, i)]
        without = plans[i]
        total = before[0] + m.priority
        plans[i + 1] = (total, (m, before[1])) if total > without[0] else without
    total, node = plans[len(ms)]
    chosen = []
    while node:
        chosen.append(node[0])
        node = node[1]
    return total, chosen[::-1]


rng = Rng(2024)
departments, each = 800, 400
calendars = [[make_meeting(rng, i) for i in range(each)] for _ in range(departments)]
plans = [best_plan(c) for c in calendars]
kept = sum(len(c) for _, c in plans)
clashes = sum(any(a.finish > b.start for a, b in zip(c, c[1:])) for _, c in plans)
h = 7
for _, c in plans:
    for m in c:
        h = (h * 31 + m.id) % 1000003
print(f"departments {departments}, meetings kept {kept}, priority {sum(t for t, _ in plans)}, clashes {clashes}")
print(f"checksum {h}")
total, chosen = plans[0]
print(f"first department: {total}: " + ", ".join(f"#{m.id} {m.start}-{m.finish} ({m.priority})" for m in chosen[:5]))
