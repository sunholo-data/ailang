"""Finance: price American and European options on a binomial tree.

The share price moves up or down at each step. Working back from expiry, an
option is worth its discounted expected value, or, for an American option, what
it pays when exercised now if that is more.
"""
import math
from dataclasses import dataclass, replace


@dataclass(frozen=True)
class Contract:
    kind: str  # "call" or "put"
    american: bool
    strike: float
    years: float


@dataclass(frozen=True)
class Market:
    spot: float
    rate: float
    volatility: float


def payoff(contract, price):
    if contract.kind == "call":
        return max(price - contract.strike, 0.0)
    return max(contract.strike - price, 0.0)


def price(contract, market, steps):
    dt = contract.years / steps
    up = math.exp(market.volatility * math.sqrt(dt))
    down = 1 / up
    growth = math.exp(market.rate * dt)
    prob_up = (growth - down) / (up - down)
    discount = 1 / growth

    def price_at(level, ups):
        """Share price after `level` steps of which `ups` went up."""
        return market.spot * up ** (2 * ups - level)

    values = [payoff(contract, price_at(steps, ups)) for ups in range(steps + 1)]
    for level in range(steps - 1, -1, -1):
        earlier = []
        for ups in range(level + 1):
            value = discount * (prob_up * values[ups + 1] + (1 - prob_up) * values[ups])
            if contract.american:
                value = max(value, payoff(contract, price_at(level, ups)))
            earlier.append(value)
        values = earlier
    return values[0]


def delta(contract, market, steps):
    """Change in option value for a change of one in the share price."""
    higher = price(contract, replace(market, spot=market.spot + 0.5), steps)
    lower = price(contract, replace(market, spot=market.spot - 0.5), steps)
    return higher - lower


def main():
    market = Market(spot=100.0, rate=0.05, volatility=0.25)
    steps = 400
    print("One-year options, share price 100")
    print("   strike     call      put  am. put  premium    delta")
    for strike in (80.0, 90.0, 100.0, 110.0, 120.0):
        american = Contract("put", True, strike, 1.0)
        european = replace(american, american=False)
        call = replace(european, kind="call")
        a = price(american, market, steps)
        e = price(european, market, steps)
        c = price(call, market, steps)
        d = delta(american, market, steps)
        print("".join(f"{x:9.4f}" for x in (strike, c, e, a, a - e, d)))


if __name__ == "__main__":
    main()
