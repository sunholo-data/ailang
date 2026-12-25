"""Run a bank's loan book to maturity, month by month, in whole cents.

Borrowers pay a level instalment; some pay extra, some skip a payment now
and then and are charged a fee. What is left at the end of the term is paid
off in full. The book is summarised per risk grade.
"""
from dataclasses import dataclass
from math import floor

BASE_RATE = {"A": 350, "B": 600, "C": 950}


@dataclass
class Loan:
    id: int
    grade: str
    principal: int
    rate_bps: int
    months: int
    extra: int
    skip_every: int


@dataclass
class Account:
    balance: int
    month: int = 0
    interest: int = 0
    fees: int = 0
    skipped: int = 0


def next_random(seed):
    return (seed * 1103515245 + 12345) % 2147483648


def pick(seed, n):
    """A number from 0 to n - 1 taken from the high bits of the seed."""
    return seed // 65536 % n


def make_loan(seed, loan_id):
    s1 = next_random(seed)
    s2 = next_random(s1)
    s3 = next_random(s2)
    s4 = next_random(s3)
    s5 = next_random(s4)
    grade = "ABC"[pick(s1, 3)]
    loan = Loan(
        id=loan_id,
        grade=grade,
        principal=(1000 + pick(s2, 24000)) * 100,
        rate_bps=BASE_RATE[grade] + pick(s3, 200),
        months=12 * (5 + pick(s4, 21)),
        extra=2500 if pick(s5, 4) == 0 else 0,
        skip_every=9 + pick(s5, 12) if grade == "C" else 0,
    )
    return loan, s5


def instalment(loan):
    """The level monthly payment that clears the loan at its term, in cents."""
    rate = loan.rate_bps / 120000.0
    growth = (1.0 + rate) ** loan.months
    return floor(loan.principal * rate * growth / (growth - 1.0) + 0.5)


def skips(loan, month):
    return (
        loan.skip_every > 0
        and month < loan.months
        and month % loan.skip_every == 0
    )


def pay_month(loan, payment, acc):
    acc.month += 1
    interest = (acc.balance * loan.rate_bps + 60000) // 120000
    owed = acc.balance + interest
    acc.interest += interest
    if skips(loan, acc.month):
        acc.balance = owed + 1500
        acc.fees += 1500
        acc.skipped += 1
    elif acc.month >= loan.months:
        acc.balance = 0
    else:
        acc.balance = owed - min(owed, payment)


def settle(loan):
    payment = instalment(loan) + loan.extra
    acc = Account(balance=loan.principal)
    while acc.balance != 0:
        pay_month(loan, payment, acc)
    return acc


def report(name, results):
    lent = sum(loan.principal for loan, _ in results)
    interest = sum(acc.interest for _, acc in results)
    fees = sum(acc.fees for _, acc in results)
    months = sum(acc.month for _, acc in results)
    skipped = sum(acc.skipped for _, acc in results)
    print(
        f"{name}: {len(results)} loans, lent {lent}, interest {interest}, "
        f"fees {fees}, months {months}, skipped {skipped}"
    )


def main():
    seed = 7
    loans = []
    for loan_id in range(16000):
        loan, seed = make_loan(seed, loan_id)
        loans.append(loan)
    results = [(loan, settle(loan)) for loan in loans]
    for grade in "ABC":
        report(grade, [r for r in results if r[0].grade == grade])


if __name__ == "__main__":
    main()
