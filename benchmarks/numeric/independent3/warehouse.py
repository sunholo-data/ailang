seed = 555


def draw(lo, hi):
    global seed
    seed = seed * 48271 % 2147483647
    return lo + seed % (hi - lo + 1)


NOUNS = ["kettle", "lamp", "rug", "chair", "mug", "clock"]


class Stock:
    def __init__(self, i):
        kind, self.unit_cost, self.lead_days, self.popularity = draw(0, 5), draw(50, 4000), draw(2, 12), draw(2, 40)
        self.name = f"{NOUNS[kind]}-{i:03d}"
        self.on_hand = self.popularity * 10
        self.incoming = []
        self.recent = [self.popularity]
        self.empty_days = self.lost = self.orders = self.goods = self.ordering = self.storage = 0

    def run_day(self, day, wanted):
        self.on_hand += sum(q for a, q in self.incoming if a <= day)
        self.incoming = [(a, q) for a, q in self.incoming if a > day]
        sold = min(wanted, self.on_hand)
        self.on_hand -= sold
        self.recent = ([wanted] + self.recent)[:14]
        if wanted > sold:
            self.empty_days += 1
            self.lost += wanted - sold
        expected = self.on_hand + sum(q for _, q in self.incoming)
        recent, days = sum(self.recent), len(self.recent)
        point = recent * (self.lead_days + 2) // days
        if expected <= point:
            quantity = max(point + recent * 14 // days - expected, 10)
            self.incoming.insert(0, (day + self.lead_days, quantity))
            self.orders += 1
            self.goods += quantity * self.unit_cost
            self.ordering += 2500
        self.storage += self.on_hand * 2


def money(p):
    return f"{p // 100}.{p % 100:02d}"


stocks = [Stock(i) for i in range(900)]
sales = []
for day in range(365):
    weekend = 150 if day % 7 >= 5 else 100
    season = 160 if day >= 334 else 100
    sales.append([s.popularity * draw(20, 180) * weekend * season // 1000000 for s in stocks])
for day, demand in enumerate(sales):
    for s, wanted in zip(stocks, demand):
        s.run_day(day, wanted)


def total(f):
    return sum(f(s) for s in stocks)


print(f"products {len(stocks)}, orders {total(lambda s: s.orders)}, never empty {sum(s.empty_days == 0 for s in stocks)}")
print(f"stock-out days {total(lambda s: s.empty_days)}, sales lost {total(lambda s: s.lost)}")
print(f"goods {money(total(lambda s: s.goods))}, ordering {money(total(lambda s: s.ordering))}, storage {money(total(lambda s: s.storage))}")
print(f"left on the shelves {total(lambda s: s.on_hand)}, still to arrive {total(lambda s: sum(q for _, q in s.incoming))}")
for s in sorted(stocks, key=lambda s: -s.lost)[:8]:
    print(f"  {s.name:<11} empty {s.empty_days} days, lost {s.lost}")
