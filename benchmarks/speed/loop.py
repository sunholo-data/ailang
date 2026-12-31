def go(i, acc):
    while i: i -= 1; acc = acc * 0.999 + 1.5
    return acc
print(go(1000000, 0.0))
