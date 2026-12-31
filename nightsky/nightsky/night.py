"""Conditions of one night for astrophotography, computed offline.

The caller always supplies the location; there is no default.
"""

from dataclasses import dataclass
from datetime import datetime, timedelta
from functools import cache
from importlib.resources import files
from zoneinfo import ZoneInfo

import numpy as np
from skyfield import almanac
from skyfield.api import Star, load, load_file, wgs84

from nightsky.showers import SHOWERS

DARK_DEGREES = -18.0  # astronomical twilight
HORIZON_DEGREES = -0.8333  # refraction and disc radius, as the USNO does
SUN_DEGREES_PER_DAY = 360 / 365.2422
STEP_DAYS = 0.01  # about 14 minutes: shorter events can be missed
PHASES = (
    "new moon",
    "waxing crescent",
    "first quarter",
    "waxing gibbous",
    "full moon",
    "waning gibbous",
    "last quarter",
    "waning crescent",
)


@dataclass(frozen=True)
class Location:
    latitude: float
    longitude: float
    timezone: str  # IANA name, such as Europe/Lisbon
    name: str | None = None
    approximate: bool = False

    def __post_init__(self):
        # Written this way so that NaN is rejected too.
        if not (-90 <= self.latitude <= 90 and -180 <= self.longitude <= 180):
            raise ValueError("coordinates out of range")
        try:
            ZoneInfo(self.timezone)
        except (KeyError, ValueError, OSError) as error:
            raise ValueError(f"unknown time zone: {self.timezone}") from error


@dataclass(frozen=True)
class Interval:
    start: datetime
    end: datetime


@dataclass(frozen=True)
class Moon:
    phase: str
    illumination: int  # percent
    rises: datetime | None
    sets: datetime | None


@dataclass(frozen=True)
class VisibleShower:
    name: str
    peak: datetime
    zhr: int
    highest_altitude: int  # degrees, while the sky is dark
    best_time: datetime


@dataclass(frozen=True)
class Night:
    location: Location
    sunset: datetime | None
    sunrise: datetime | None
    darkness: list[Interval]
    moon: Moon
    moonless: list[Interval]
    showers: list[VisibleShower]


@cache
def _sky():
    # Direct path: the package's own helper warns about other files, which are not used here.
    ephemeris = load_file(str(files("skyfield_data") / "data" / "de421.bsp"))
    return load.timescale(builtin=True), ephemeris


def _observer(location: Location):
    return _sky()[1]["Earth"] + wgs84.latlon(location.latitude, location.longitude)


def _altitude(observer, body, t):
    return observer.at(t).observe(body).apparent().altaz()[0].degrees


def _crossings(observer, body, t0, t1):
    """First rising and first setting; None when the body does not cross the horizon."""

    def above(t):
        return np.int8(_altitude(observer, body, t) > HORIZON_DEGREES)

    # By altitude, not almanac.find_risings, which divides by zero during the polar night.
    above.step_days = STEP_DAYS
    times, values = almanac.find_discrete(t0, t1, above)
    rises = next((t for t, v in zip(times, values, strict=True) if v), None)
    sets = next((t for t, v in zip(times, values, strict=True) if not v), None)
    return rises, sets


def _noons(location: Location, now: datetime):
    if now.tzinfo is None:
        raise ValueError("the time must include its time zone")
    timescale, ephemeris = _sky()
    observer, sun = _observer(location), ephemeris["Sun"]
    # A night runs from one solar noon to the next: no need for a time zone or a sunset.
    t_now = timescale.from_datetime(now)
    noons = list(almanac.find_transits(observer, sun, t_now - 1.2, t_now + 2.2))
    following = next(i for i, t in enumerate(noons) if t.tt > t_now.tt)
    sunrise, _ = _crossings(observer, sun, noons[following - 1], noons[following])
    if sunrise is not None and sunrise.tt <= t_now.tt:
        following += 1
    return noons[following - 1], noons[following]


def night_bounds(location: Location, now: datetime) -> Interval:
    """The night compute_night describes, from solar noon to solar noon."""
    timezone = ZoneInfo(location.timezone)
    start, end = _noons(location, now)
    return Interval(start.astimezone(timezone), end.astimezone(timezone))


def compute_night(location: Location, now: datetime) -> Night:
    """The current night or, once the Sun has risen, the coming one."""
    t0, t1 = _noons(location, now)
    timescale, ephemeris = _sky()
    timezone = ZoneInfo(location.timezone)
    sun, moon, earth = ephemeris["Sun"], ephemeris["Moon"], ephemeris["Earth"]
    observer = _observer(location)

    def local(t):
        return t.astimezone(timezone)

    def altitude(body, t):
        return _altitude(observer, body, t)

    def intervals(condition, t0, t1):
        condition.step_days = STEP_DAYS
        times, values = almanac.find_discrete(t0, t1, condition)
        bounds = [t0, *times, t1]
        states = [bool(condition(t0)), *(bool(v) for v in values)]
        return [
            Interval(local(bounds[i]), local(bounds[i + 1]))
            for i, holds in enumerate(states)
            if holds
        ]

    sunrise, sunset = _crossings(observer, sun, t0, t1)

    def dark(t):
        # Integers: Skyfield alters boolean arrays in a way that NumPy 2.5 deprecates.
        return np.int8(altitude(sun, t) < DARK_DEGREES)

    def dark_and_moonless(t):
        return dark(t) & np.int8(altitude(moon, t) < HORIZON_DEGREES)

    darkness = intervals(dark, t0, t1)
    middle = timescale.tt_jd((t0.tt + t1.tt) / 2)
    moonrise, moonset = _crossings(observer, moon, t0, t1)
    phase_angle = almanac.moon_phase(ephemeris, middle).degrees
    illumination = earth.at(middle).observe(moon).apparent().fraction_illuminated(sun)

    def peak(solar_longitude):
        t = middle
        for _ in range(5):
            _, current, _ = earth.at(t).observe(sun).apparent().ecliptic_latlon()
            missing = (solar_longitude - current.degrees + 180) % 360 - 180
            t = t + missing / SUN_DEGREES_PER_DAY
        return local(t)

    def best_moment(shower):
        """Highest altitude of the radiant while the sky is dark."""
        radiant = Star(ra_hours=shower.right_ascension / 15, dec_degrees=shower.declination)
        moments = [
            i.start + timedelta(minutes=m)
            for i in darkness
            for m in range(0, int((i.end - i.start) / timedelta(minutes=1)) + 1, 10)
        ]
        if not moments:
            return None
        altitudes = altitude(radiant, timescale.from_datetimes(moments))
        best = int(np.argmax(altitudes))
        return (round(float(altitudes[best])), moments[best]) if altitudes[best] > 0 else None

    showers = []
    for shower in SHOWERS:
        if shower.active_on(local(t0)) and (best := best_moment(shower)):
            showers.append(
                VisibleShower(shower.name, peak(shower.solar_longitude), shower.zhr, *best)
            )

    return Night(
        location=location,
        sunset=local(sunset) if sunset is not None else None,
        sunrise=local(sunrise) if sunrise is not None else None,
        darkness=darkness,
        moon=Moon(
            phase=PHASES[round(phase_angle / 45) % 8],
            illumination=round(100 * float(illumination)),
            rises=local(moonrise) if moonrise is not None else None,
            sets=local(moonset) if moonset is not None else None,
        ),
        moonless=intervals(dark_and_moonless, t0, t1),
        showers=showers,
    )


def _to_minute(t: datetime) -> datetime:
    return (t + timedelta(seconds=30)).replace(second=0, microsecond=0)


def _hours(intervals: list[Interval]) -> str:
    return ", ".join(f"{_to_minute(i.start):%H:%M}–{_to_minute(i.end):%H:%M}" for i in intervals)


def describe(night: Night) -> str:
    location, moon = night.location, night.moon
    place = location.name or f"{location.latitude:.2f}, {location.longitude:.2f}"
    lines = [f"Night sky in {place}" + (" (approximate location)" if location.approximate else "")]
    if night.sunset:
        lines.append(f"Sunset: {_to_minute(night.sunset):%d %b %H:%M}")
    if night.sunrise:
        lines.append(f"Sunrise: {_to_minute(night.sunrise):%d %b %H:%M}")
    if night.darkness:
        lines.append(f"Full darkness: {_hours(night.darkness)}")
    else:
        lines.append("It never gets fully dark.")
    events = [
        f"{verb} at {_to_minute(when):%H:%M}"
        for verb, when in (("rises", moon.rises), ("sets", moon.sets))
        if when
    ]
    lines.append(", ".join([f"Moon: {moon.phase}, {moon.illumination}% lit", *events]))
    if night.moonless:
        lines.append(f"Dark and moonless: {_hours(night.moonless)}")
    elif night.darkness:
        lines.append("No dark hours without the Moon.")
    for s in night.showers:
        lines.append(
            f"{s.name}: peak on {_to_minute(s.peak):%d %b at %H:%M}, up to {s.zhr}/hour in ideal "
            f"conditions; radiant highest at {_to_minute(s.best_time):%H:%M} "
            f"({s.highest_altitude}°)"
        )
    lines.append("Clouds are not checked: this only covers darkness, the Moon and meteors.")
    return "\n".join(lines)
