"""Graph problem: the quickest walk across hilly terrain.

The map is a square grid of heights. Walking to a neighbouring cell costs time,
more when climbing. Dijkstra's algorithm finds the quickest route from one
corner to the other.
"""
import heapq


def height(cell):
    """Overlapping ridges plus some rough ground; always the same map."""
    row, col = cell
    ridge = 40 - abs(row - col // 2 - 20)
    hill = 60 - abs(row - 45) - abs(col - 30)
    wall = 45 if col % 25 == 12 and row % 20 != 7 else 0
    rough = (row * 7919 + col * 104729 + row * col * 31) % 11
    return max(0, ridge) + max(0, hill) + wall + rough


def walk_time(a, b):
    """Seconds to walk from one cell to the next.

    Climbing is slow, descending a little slower than level ground.
    """
    climb = height(b) - height(a)
    return 30 + 6 * climb if climb > 0 else 30 - climb


def neighbours(size, cell):
    row, col = cell
    for r, c in ((row - 1, col), (row + 1, col), (row, col - 1), (row, col + 1)):
        if 0 <= r < size and 0 <= c < size:
            yield (r, c)


def explore(size, start):
    """Quickest time to every cell, the cell before it, and cells settled."""
    queue = [(0, start)]
    times = {start: 0}
    came_from = {}
    settled = 0
    while queue:
        time, cell = heapq.heappop(queue)
        if time > times[cell]:
            continue
        settled += 1
        for nxt in neighbours(size, cell):
            t = time + walk_time(cell, nxt)
            if nxt not in times or t < times[nxt]:
                times[nxt] = t
                came_from[nxt] = cell
                heapq.heappush(queue, (t, nxt))
    return times, came_from, settled


def route_length(came_from, cell):
    steps = 0
    while cell in came_from:
        cell = came_from[cell]
        steps += 1
    return steps


def main():
    size = 250
    goal = (size - 1, size - 1)
    times, came_from, settled = explore(size, (0, 0))
    print(f"Hiking a {size} x {size} map")
    print(f"cells reached: {settled}")
    print(f"seconds to the far corner: {times[goal]}")
    print(
        f"route has at least {2 * (size - 1)} steps,"
        f" taken: {route_length(came_from, goal)}"
    )
    print(f"hardest cell to reach: {max(times.values())} seconds")
    print(f"average time: {sum(times.values()) // len(times)} seconds")


if __name__ == "__main__":
    main()
