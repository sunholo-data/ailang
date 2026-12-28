seed = 1918


def draw(lo, hi):
    global seed
    seed = seed * 48271 % 2147483647
    return lo + seed % (hi - lo + 1)


def make_household(h, workplaces):
    size = draw(1, 5)
    return [(h * 10 + m, h, draw(0, workplaces - 1), ("S", 0)) for m in range(size)]


def count_by(field, people):
    out = {}
    for p in people:
        out[p[field]] = out.get(p[field], 0) + 1
    return out


def live_one_day(p, homes, works, town, population):
    pid, home, work, (state, days) = p
    if state == "S":
        roll, incubation = draw(0, 9999), draw(2, 5)
        risk = min(900 * homes.get(home, 0) + 120 * works.get(work, 0) + 400 * town // population, 9000)
        return (pid, home, work, ("E", incubation)) if roll < risk else p
    if state == "E":
        return (pid, home, work, ("I", draw(4, 9)) if days == 1 else ("E", days - 1))
    if state == "I":
        return (pid, home, work, ("R", 0) if days == 1 else ("I", days - 1))
    return p


def count_day(day, people):
    c = {"S": 0, "E": 0, "I": 0, "R": 0}
    for p in people:
        c[p[3][0]] += 1
    return day, c["S"], c["E"], c["I"], c["R"]


def describe(c):
    return f"day {c[0]:3d}: {c[1]} well, {c[2]} exposed, {c[3]} ill, {c[4]} recovered"


households = [make_household(h, 640) for h in range(4000)]
people = [p for h in households for p in h]
population = len(people)
people = [(p[0], p[1], p[2], ("I", 6)) if p[0] % 5000 == 0 else p for p in people]
history = []
for day in range(201):
    today = count_day(day, people)
    history.append(today)
    if today[2] + today[3] == 0:
        break
    sick = [p for p in people if p[3][0] == "I"]
    homes, works = count_by(1, sick), count_by(2, sick)
    if day < 200:
        people = [live_one_day(p, homes, works, len(sick), population) for p in people]
peak = max(history, key=lambda c: c[3])
print(f"population {population} in {len(households)} households")
print("peak " + describe(peak))
print("end  " + describe(history[-1]))
print(f"ill person-days {sum(c[3] for c in history)}")
for c in history:
    if c[0] % 10 == 0:
        print(f"{c[0]:3d} " + "#" * (c[3] * 60 // peak[3]))
