from collections import namedtuple
Invoice = namedtuple("Invoice", "number customer pence due")
Payment = namedtuple("Payment", "id reference pence day")
CUSTOMERS = ["Ashby Ltd", "Birch & Co", "Corbel", "Dunmore", "Elder Farm", "Foxglove", "Garnet", "Holloway"]
seed = 90210


def draw(lo, hi):
    global seed
    seed = seed * 48271 % 2147483647
    return lo + seed % (hi - lo + 1)


def make_invoice(i):
    who, pounds, cents, due = draw(0, 7), draw(10, 2500), draw(0, 3), draw(1, 365)
    return Invoice(f"INV-{i:06d}", CUSTOMERS[who], pounds * 100 + cents * 25, due)


def write_reference(inv, style):
    return [f"payment {inv.number} thanks", inv.number, f"{inv.customer} {inv.number.replace('INV-', 'inv-')}",
            inv.customer, "bank transfer"][style]


def make_payment(inv):
    fate, style, delay = draw(1, 100), draw(0, 4), draw(-10, 12)
    if fate <= 6:
        return None
    return Payment(seed % 1000000, write_reference(inv, style), inv.pence - 500 if fate > 92 else inv.pence, inv.due + delay)


def quoted_number(reference):
    return next((w for w in reference.upper().split() if w.startswith("INV-")), None)


def money(p):
    return f"{p // 100}.{p % 100:02d}"


def by_day(p):
    return (p.day, p.id)


invoices = [make_invoice(i) for i in range(120000)]
payments = [p for p in [make_payment(i) for i in invoices] if p]
open_ = {i.number: i for i in invoices}
matched, left = [], []
for p in sorted(payments, key=by_day):
    inv = open_.get(quoted_number(p.reference))
    if inv and inv.pence == p.pence:
        del open_[inv.number]
        matched.append((p, inv, "reference"))
    else:
        left.append(p)
by_amount = {}
for n in sorted(open_):
    by_amount.setdefault(open_[n].pence, []).append(open_[n])
unmatched = []
# the first pass leaves its payments newest first; the sort is stable
for p in sorted(left[::-1], key=by_day):
    cands = [i for i in by_amount.get(p.pence, []) if i.number in open_ and abs(i.due - p.day) <= 10]
    if cands:
        inv = min(cands, key=lambda i: abs(i.due - p.day))
        del open_[inv.number]
        matched.append((p, inv, "amount"))
    else:
        unmatched.append(p)
unmatched.reverse()
unpaid = [open_[n] for n in sorted(open_)]
quoted = sum(1 for m in matched if m[2] == "reference")
print(f"invoices {len(invoices)}, payments {len(payments)}")
print(f"matched by reference {quoted}, by amount and date {len(matched) - quoted}, days off {sum(abs(p.day - i.due) for p, i, _ in matched)}")
print(f"unpaid invoices {len(unpaid)} worth {money(sum(i.pence for i in unpaid))}")
print(f"unmatched payments {len(unmatched)} worth {money(sum(p.pence for p in unmatched))}")
owed = {}
for i in unpaid:
    owed[i.customer] = owed.get(i.customer, 0) + i.pence
for c in sorted(owed):
    print(f"  {c} owes {money(owed[c])}")
for p in unmatched[:5]:
    print(f"  left over: day {p.day} {money(p.pence)} '{p.reference}'")
