"""Factor a batch of 31-bit integers into primes: trial division by a few small
primes, then the Miller-Rabin primality test and Pollard's rho method."""

SMALL_PRIMES = [2, 3, 5, 7, 11, 13, 17, 19, 23, 29]


def next_random(seed):
    return (seed * 1103515245 + 12345) % 2147483648


def gcd(a, b):
    while b != 0:
        a, b = b, a % b
    return a


def pow_mod(base, exponent, modulus):
    acc = 1
    while exponent > 0:
        if exponent % 2 == 1:
            acc = acc * base % modulus
        base = base * base % modulus
        exponent //= 2
    return acc


def passes_witness(n, odd, twos, witness):
    x = pow_mod(witness, odd, n)
    if x == 1 or x == n - 1:
        return True
    for _ in range(twos - 1):
        x = x * x % n
        if x == n - 1:
            return True
    return False


def is_prime(n):
    """Exact below 3,215,031,751. Expects n to have no small factor."""
    if n < 961:
        return True
    odd, twos = n - 1, 0
    while odd % 2 == 0:
        odd //= 2
        twos += 1
    return all(passes_witness(n, odd, twos, w) for w in (2, 3, 5, 7))


def step(x, c, n):
    return (x * x + c) % n


def rho(n):
    """Pollard's rho: a slow and a fast walker meet modulo a hidden factor."""
    c = 1
    slow = fast = 2
    while True:
        slow = step(slow, c, n)
        fast = step(step(fast, c, n), c, n)
        d = gcd(abs(slow - fast), n)
        if d == n:
            c += 1
            slow = fast = 2
        elif d != 1:
            return d


def split_large(n, found):
    if n == 1:
        return
    if is_prime(n):
        found.append(n)
        return
    d = rho(n)
    split_large(n // d, found)
    split_large(d, found)


def factorize(n):
    found = []
    for p in SMALL_PRIMES:
        while n % p == 0:
            found.append(p)
            n //= p
    split_large(n, found)
    return found


def main():
    seed = 2024
    numbers = primes = total = largest = checksum = 0
    for _ in range(20000):
        seed = next_random(seed)
        factors = factorize(seed + 2)
        numbers += 1
        if len(factors) == 1:
            primes += 1
        total += len(factors)
        largest = max(largest, *factors)
        # Newest factor first, the order in which the AILANG list holds them.
        for p in reversed(factors):
            checksum = (checksum * 31 + p % 9973) % 1000003
    print(f"{numbers} numbers, {primes} prime, {total} factors")
    print(f"largest factor {largest}, checksum {checksum}")


if __name__ == "__main__":
    main()
