"""Signal processing: which notes are in a sound?

Builds a short recording of a tune of eight chords with background noise,
takes the fast Fourier transform of each chord, and prints the strongest
frequencies of every chord.
"""
import cmath
import math

RATE = 8192
COUNT = 8192


def fft(xs):
    """Recursive radix-2 transform; the length must be a power of two."""
    n = len(xs)
    if n <= 1:
        return xs
    evens = fft(xs[0::2])
    odds = fft(xs[1::2])
    twiddled = [cmath.exp(-2j * math.pi * k / n) * z for k, z in enumerate(odds)]
    return [a + b for a, b in zip(evens, twiddled)] + [
        a - b for a, b in zip(evens, twiddled)
    ]


def record(chord, seed):
    """Samples of a chord plus noise from a small generator, and the new seed."""
    samples = []
    for i in range(COUNT):
        t = i / RATE
        tone = sum(math.sin(2 * math.pi * f * t) for f in chord)
        seed = (seed * 1103515245 + 12345) % 2147483648
        samples.append(tone + seed / 2147483648 - 0.5)
    return samples, seed


def window(samples):
    """Fade the recording in and out so its edges do not blur the spectrum."""
    n = len(samples)
    return [
        (0.5 - 0.5 * math.cos(2 * math.pi * i / n)) * x for i, x in enumerate(samples)
    ]


def spectrum(samples):
    n = len(samples)
    return [4 * abs(z) / n for z in fft(window(samples))[: n // 2]]


def peaks(sizes):
    """Local maxima of the spectrum as (frequency, size)."""
    return [
        (k * RATE / COUNT, sizes[k])
        for k in range(1, len(sizes) - 1)
        if sizes[k] > sizes[k - 1] and sizes[k] >= sizes[k + 1]
    ]


def main():
    chords = [
        ("C major", [261.6, 329.6, 392.0]),
        ("A minor", [220.0, 261.6, 329.6]),
        ("G seven", [196.0, 246.9, 293.7, 349.2]),
        ("F major", [174.6, 220.0, 261.6]),
        ("D minor", [293.7, 349.2, 440.0]),
        ("E minor", [164.8, 196.0, 246.9]),
        ("E seven", [164.8, 207.7, 246.9, 293.7]),
        ("C close", [130.8, 196.0, 261.6, 329.6]),
    ]
    print("Strongest frequencies per chord")
    seed = 7
    for name, chord in chords:
        samples, seed = record(chord, seed)
        found = peaks(spectrum(samples))
        loudest = sorted(found, key=lambda p: -p[1])[: len(chord)]
        notes = "  ".join(f"{f:6.1f} Hz ({size:.3f})" for f, size in sorted(loudest))
        print(f"{name}: {notes}")


if __name__ == "__main__":
    main()
