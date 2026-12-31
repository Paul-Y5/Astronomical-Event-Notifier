"""Oppositions and the best night of the year for each planet, computed offline."""

import warnings
from dataclasses import dataclass
from datetime import datetime
from zoneinfo import ZoneInfo

import numpy as np
from skyfield import almanac
from skyfield.magnitudelib import planetary_magnitude

from nightsky.horizon import FLAT, Horizon
from nightsky.iss import compass
from nightsky.night import DARK_DEGREES, Location, _altitude, _observer, _sky

HIGH_ENOUGH = 30  # degrees: above this the air hardly spoils the view
TWILIGHT_DEGREES = -6.0
SAMPLE_DAYS = 10 / 1440
BLOCK = 2000  # moments


@dataclass(frozen=True)
class Best:
    at: datetime
    altitude: int
    direction: str
    magnitude: float


@dataclass(frozen=True)
class PlanetYear:
    name: str
    opposition: datetime | None
    best: Best | None
    instrument: str


# Name, name in the ephemeris, instrument, and whether it orbits inside the Earth's orbit.
PLANETS = (
    ("Mercury", "MERCURY", "naked eye", True),
    ("Venus", "VENUS", "naked eye", True),
    ("Mars", "MARS", "naked eye", False),
    ("Jupiter", "JUPITER BARYCENTER", "naked eye", False),
    ("Saturn", "SATURN BARYCENTER", "naked eye", False),
    ("Uranus", "URANUS BARYCENTER", "binoculars", False),
    ("Neptune", "NEPTUNE BARYCENTER", "telescope", False),
)


def planet_year(location: Location, year: int, horizon: Horizon = FLAT) -> list[PlanetYear]:
    timescale, ephemeris = _sky()
    timezone = ZoneInfo(location.timezone)
    first = timescale.from_datetime(datetime(year, 1, 1, tzinfo=timezone))
    last = timescale.from_datetime(datetime(year + 1, 1, 1, tzinfo=timezone))
    observer = _observer(location)
    moments = np.arange(first.tt, last.tt, SAMPLE_DAYS)
    sun = np.concatenate(
        [_altitude(observer, ephemeris["Sun"], timescale.tt_jd(m)) for m in _blocks(moments)]
    )
    # Daylight is dropped here, which halves the work for every planet.
    moments, sun = moments[sun < TWILIGHT_DEGREES], sun[sun < TWILIGHT_DEGREES]
    grid = timescale.tt_jd(moments)
    here = [observer.at(timescale.tt_jd(m)) for m in _blocks(moments)]
    # Julian days change at noon in Greenwich; with the longitude, at the local noon.
    days = np.floor(grid.tt + location.longitude / 360).astype(int)

    def horizontal(body):
        parts = [place.observe(body).apparent().altaz() for place in here]
        return (
            np.concatenate([altitude.degrees for altitude, _, _ in parts]),
            np.concatenate([azimuth.degrees for _, azimuth, _ in parts]),
            np.concatenate([distance.au for _, _, distance in parts]),
        )

    def best(body, inner: bool) -> Best | None:
        altitude, azimuth, distance = horizontal(body)
        hidden = altitude <= horizon.at(azimuth)
        if not inner:
            hidden |= sun >= DARK_DEGREES
        seen = np.where(hidden, -90.0, altitude)
        index = int(np.argmax(seen))
        if seen[index] <= 0:
            return None
        if not inner and seen[index] >= HIGH_ENOUGH:
            index = _closest_night(seen, distance, days)
        return Best(
            at=grid[index].astimezone(timezone),
            altitude=round(float(seen[index])),
            direction=compass(azimuth[index]),
            magnitude=_magnitude(ephemeris["Earth"], body, grid[index]),
        )

    def opposition(body) -> datetime | None:
        search = almanac.oppositions_conjunctions(ephemeris, body)
        times, kinds = almanac.find_discrete(first, last, search)
        return next(
            (t.astimezone(timezone) for t, k in zip(times, kinds, strict=True) if k == 1), None
        )

    return [
        PlanetYear(
            name,
            None if inner else opposition(ephemeris[key]),
            best(ephemeris[key], inner),
            instrument,
        )
        for name, key, instrument, inner in PLANETS
    ]


def _blocks(moments):
    """Skyfield needs about 40 kB for each moment it calculates at once, over 1 GB for a year."""
    return [moments[i : i + BLOCK] for i in range(0, len(moments), BLOCK)]


def _closest_night(seen, distance, days) -> int:
    """The highest moment of the night when the planet is closest, among nights it gets high."""
    starts = np.flatnonzero(np.diff(days, prepend=days[0] - 1))
    ends = np.append(starts[1:], len(days))
    tops = [s + int(np.argmax(seen[s:e])) for s, e in zip(starts, ends, strict=True)]
    return min((i for i in tops if seen[i] >= HIGH_ENOUGH), key=lambda i: distance[i])


def _magnitude(earth, body, t) -> float:
    with warnings.catch_warnings():
        # Skyfield warns when a formula is used slightly outside its range; fine at 0.1 precision.
        warnings.simplefilter("ignore")
        return round(float(planetary_magnitude(earth.at(t).observe(body))), 1)
