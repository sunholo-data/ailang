W, H = 512, 384


def clamp(v, lo, hi):
    return lo if v < lo else hi if v > hi else v


def at(img, w, h, x, y):
    return img[clamp(y, 0, h - 1) * w + clamp(x, 0, w - 1)]


def smooth(img, w, h, x, y):
    return (at(img, w, h, x - 1, y - 1) + 2 * at(img, w, h, x, y - 1) + at(img, w, h, x + 1, y - 1)
            + 2 * at(img, w, h, x - 1, y) + 4 * at(img, w, h, x, y) + 2 * at(img, w, h, x + 1, y)
            + at(img, w, h, x - 1, y + 1) + 2 * at(img, w, h, x, y + 1) + at(img, w, h, x + 1, y + 1)) // 16


def edge(img, w, h, x, y):
    gx = (at(img, w, h, x + 1, y - 1) + 2 * at(img, w, h, x + 1, y) + at(img, w, h, x + 1, y + 1)
          - at(img, w, h, x - 1, y - 1) - 2 * at(img, w, h, x - 1, y) - at(img, w, h, x - 1, y + 1))
    gy = (at(img, w, h, x - 1, y + 1) + 2 * at(img, w, h, x, y + 1) + at(img, w, h, x + 1, y + 1)
          - at(img, w, h, x - 1, y - 1) - 2 * at(img, w, h, x, y - 1) - at(img, w, h, x + 1, y - 1))
    return min(255, abs(gx) + abs(gy))


def main():
    img = [((x * x + y * y * 3 + (x ^ y) * 7) % 256) for y in range(H) for x in range(W)]
    for _ in range(4):
        img = [smooth(img, W, H, x, y) for y in range(H) for x in range(W)]
    acc = 7
    for p in [edge(img, W, H, x, y) for y in range(H) for x in range(W)]:
        acc = (acc * 31 + p) % 1000000007
    print(acc)


main()
