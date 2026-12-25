"""Yearly energy falling on a south-facing solar panel, for a range of tilts.

Clear-sky model: the sun's position every five minutes of the year, the beam
weakened by the air it passes through, plus a share of diffuse sky light.
"""
from dataclasses import dataclass
from math import cos, exp, pi, sin


@dataclass
class Site:
    latitude: float
    albedo: float


def radians(degrees):
    return degrees * pi / 180.0


def declination(day):
    """Angle of the sun above the equator on a day of the year (Cooper)."""
    return radians(23.45) * sin(2.0 * pi * (284 + day) / 365.0)


def beam(cos_zenith):
    """Direct beam in W/m2 for a given cosine of the zenith angle."""
    air_mass = 1.0 / (cos_zenith + 0.05 * exp(-8.0 * cos_zenith))
    return 1353.0 * 0.7 ** (air_mass ** 0.678)


def power(site, tilt, decl, hour_angle):
    """Watts per square metre on the panel at one moment."""
    lat = site.latitude
    cos_hour = cos(hour_angle)
    cos_zenith = sin(lat) * sin(decl) + cos(lat) * cos(decl) * cos_hour
    if cos_zenith <= 0.0:
        return 0.0
    cos_panel = sin(lat - tilt) * sin(decl) + cos(lat - tilt) * cos(decl) * cos_hour
    direct = beam(cos_zenith)
    on_panel = direct * cos_panel if cos_panel > 0.0 else 0.0
    sky = 0.1 * direct * (1.0 + cos(tilt)) / 2.0
    ground = site.albedo * direct * cos_zenith * (1.0 - cos(tilt)) / 2.0
    return on_panel + sky + ground


def day_energy(site, tilt, decl):
    """Add up one day in five-minute steps; the result is in watt-hours."""
    total = 0.0
    for step in range(288):
        hour_angle = radians(step * 1.25 - 180.0)
        total += power(site, tilt, decl, hour_angle)
    return total / 12.0


def year_energy(site, tilt_degrees):
    tilt = radians(tilt_degrees)
    watt_hours = 0.0
    for day in range(1, 366):
        watt_hours += day_energy(site, tilt, declination(day))
    return watt_hours / 1000.0


def main():
    site = Site(latitude=radians(55.7), albedo=0.2)
    yields = [(tilt, year_energy(site, tilt)) for tilt in range(0, 95, 5)]
    best_tilt, best_kwh = max(yields, key=lambda y: y[1])
    total = sum(kwh for _, kwh in yields)
    print(f"best tilt {best_tilt} degrees: {best_kwh:.3f} kWh/m2")
    print(f"mean over tilts: {total / len(yields):.3f} kWh/m2")


if __name__ == "__main__":
    main()
