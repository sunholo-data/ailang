"""Physics: how far does a golf ball fly?

Integrates the flight of a ball under gravity, quadratic air drag and the lift
caused by backspin (fourth-order Runge-Kutta), then sweeps launch angle for
several clubs and reports the angle that gives the longest carry.
"""
import math
from dataclasses import dataclass

MASS = 0.04593
RADIUS = 0.02135
AREA = math.pi * RADIUS * RADIUS


@dataclass
class Club:
    name: str
    speed: float
    spin: float


@dataclass
class Flight:
    angle: float
    carry: float
    apex: float
    time: float


def derivative(spin, state):
    """state is (x, y, vx, vy); returns its time derivative."""
    _, _, vx, vy = state
    speed = math.sqrt(vx * vx + vy * vy)
    k = 0.5 * 1.225 * AREA * speed / MASS
    lift = k * 0.54 * math.sqrt(spin * RADIUS / speed)
    drag = k * 0.25
    return (vx, vy, -drag * vx - lift * vy, -9.81 - drag * vy + lift * vx)


def advance(state, d, dt):
    return tuple(s + dt * ds for s, ds in zip(state, d))


def rk4(spin, dt, state):
    k1 = derivative(spin, state)
    k2 = derivative(spin, advance(state, k1, dt / 2))
    k3 = derivative(spin, advance(state, k2, dt / 2))
    k4 = derivative(spin, advance(state, k3, dt))
    return tuple(
        s + dt / 6 * (a + 2 * b + 2 * c + d)
        for s, a, b, c, d in zip(state, k1, k2, k3, k4)
    )


def launch(club, degrees, dt=0.01):
    a = math.radians(degrees)
    state = (0.0, 0.0, club.speed * math.cos(a), club.speed * math.sin(a))
    apex = 0.0
    time = 0.0
    while True:
        nxt = rk4(club.spin, dt, state)
        if nxt[1] < 0:
            part = state[1] / (state[1] - nxt[1])
            carry = state[0] + part * (nxt[0] - state[0])
            return Flight(degrees, carry, apex, time + part * dt)
        apex = max(apex, nxt[1])
        time += dt
        state = nxt


def best_flight(club):
    return max((launch(club, float(a)) for a in range(4, 36)), key=lambda f: f.carry)


def main():
    clubs = [
        Club("driver", 72.0, 280.0),
        Club("3-wood", 68.0, 380.0),
        Club("5-iron", 58.0, 560.0),
        Club("7-iron", 53.0, 740.0),
        Club("wedge", 45.0, 970.0),
    ]
    print("Best launch angle per club")
    for club in clubs:
        f = best_flight(club)
        print(
            f"{club.name:<8} angle {f.angle:.1f} deg  carry {f.carry:.2f} m"
            f"  apex {f.apex:.2f} m  time {f.time:.2f} s"
        )


if __name__ == "__main__":
    main()
