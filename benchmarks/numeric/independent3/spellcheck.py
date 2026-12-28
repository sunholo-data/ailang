seed = 77


def rnd():
    global seed
    seed = seed * 48271 % 2147483647
    return seed


def pick(options):
    return options[rnd() % len(options)]


ONSETS = ["b", "br", "c", "ch", "d", "f", "g", "gr", "h", "l", "m", "n", "p", "pl", "r", "s", "st", "t", "tr", "w"]
VOWELS = ["a", "e", "i", "o", "u", "ea", "ou"]
ENDINGS = ["", "n", "r", "s", "t", "ck", "ng"]


def make_word():
    return "".join([pick(ONSETS) + pick(VOWELS) + pick(ENDINGS) for _ in range(2 + rnd() % 2)])


def misspell_once(word):
    at = rnd() % (len(word) - 1)
    kind = rnd() % 4
    before, letter, after = word[:at], word[at], word[at + 1:]
    if kind == 0:
        return before + after
    if kind == 1:
        return before + letter + letter + after
    if kind == 2:
        return before + "e" + after
    return before + after[:1] + letter + after[1:]


def edit_distance(a, b):
    row = list(range(len(b) + 1))
    for i, letter in enumerate(a, 1):
        new = [i]
        for j, t in enumerate(b):
            change = row[j] if t == letter else row[j] + 1
            new.append(min(change, min(row[j + 1], new[-1]) + 1))
        row = new
    return row[-1]


def suggest(dictionary, typed):
    scored = [(edit_distance(typed, w), w) for w in dictionary if abs(len(w) - len(typed)) <= 2]
    return sorted(s for s in scored if s[0] <= 3)[:3]


words = [make_word() for _ in range(1500)]
dictionary = sorted(set(words))
typos = []
for _ in range(45):
    meant = pick(dictionary)
    once = misspell_once(meant)
    twice = misspell_once(once)
    typos.append((meant, twice if seed % 3 == 0 else once))
reports = [(typed, meant, suggest(dictionary, typed)) for meant, typed in typos]
top = sum(1 for _, m, s in reports if s and s[0][1] == m)
listed = sum(1 for _, m, s in reports if any(w == m for _, w in s))
print(f"dictionary {len(dictionary)}, misspelt {len(reports)}")
print(f"first suggestion right {top}, in the list {listed}, total distance {sum(d for _, _, s in reports for d, _ in s)}")
for typed, _, s in reports[:12]:
    print(f"{typed} -> " + " ".join(f"{w}/{d}" for d, w in s))
