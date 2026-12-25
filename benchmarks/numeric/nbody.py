from math import sqrt, floor
B = [
    (0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 39.47841760435743),
    (4.84143144246472090, -1.16032004402742839, -0.103622044471123109, 0.606326392995832, 2.81198684491626, -0.02521836165988763, 0.03769367487038949),
    (8.34336671824457987, 4.12479856412430479, -0.403523417114321381, -1.0107743461787924, 1.8256623712304119, 0.008415761376584154, 0.011286326131968767),
    (12.8943695621391310, -15.1111514016986312, -0.223307578892655734, 1.0827910064415354, 0.8687130181696082, -0.010832637401363636, 0.0017237240570597112),
    (15.3796971148509165, -25.9193146099879641, 0.179258772950371181, 0.979090732243898, 0.5946989986476762, -0.034755955504078104, 0.0020336868699246304),
]


class Body:
    __slots__ = ("x", "y", "z", "vx", "vy", "vz", "mass")

    def __init__(self, *a):
        self.x, self.y, self.z, self.vx, self.vy, self.vz, self.mass = a


def advance(all, dt, b):
    ax = ay = az = 0.0
    for o in all:
        dx, dy, dz = o.x - b.x, o.y - b.y, o.z - b.z
        d2 = dx * dx + dy * dy + dz * dz
        if d2 != 0.0:
            k = o.mass / (d2 * sqrt(d2))
            ax += dx * k
            ay += dy * k
            az += dz * k
    vx, vy, vz = b.vx + ax * dt, b.vy + ay * dt, b.vz + az * dt
    return Body(b.x + vx * dt, b.y + vy * dt, b.z + vz * dt, vx, vy, vz, b.mass)


def energy(all):
    e = 0.0
    for i, b in enumerate(all):
        e += 0.5 * b.mass * (b.vx * b.vx + b.vy * b.vy + b.vz * b.vz)
        for o in all[i + 1:]:
            dx, dy, dz = b.x - o.x, b.y - o.y, b.z - o.z
            e -= b.mass * o.mass / sqrt(dx * dx + dy * dy + dz * dz)
    return e


def main():
    all = [Body(*b) for b in B]
    for _ in range(50000):
        all = [advance(all, 0.01, b) for b in all]
    print(floor(energy(all) * 1e9 + 0.5))


main()
