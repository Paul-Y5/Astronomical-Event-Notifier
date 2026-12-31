"""Passes of the International Space Station that can be seen with the naked eye.

Orbital elements come from CelesTrak and lose accuracy within days, so passes far from their epoch
are refused instead of guessed.
"""

import json
import os
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from pathlib import Path
from urllib.request import urlopen
from zoneinfo import ZoneInfo

import numpy as np
from skyfield.api import EarthSatellite, wgs84

from nightsky.fetch import read_json
from nightsky.horizon import COMPASS, FLAT, Horizon
from nightsky.night import Interval, Location, _altitude, _observer, _sky

SERVICE = "https://celestrak.org/NORAD/elements/gp.php?CATNR=25544&FORMAT=JSON"
MIN_ALTITUDE = 10
LISTED_ALTITUDE = 20
SUN_BELOW = -6
REFRESH = timedelta(hours=24)
MAX_AGE = timedelta(days=7)
STEP = timedelta(seconds=10)


class ISSUnavailable(Exception):
    """Passes cannot be predicted for this night."""


@dataclass(frozen=True)
class Pass:
    start: datetime
    highest: datetime
    end: datetime
    altitude: int  # degrees, at the highest visible point
    from_direction: str
    to_direction: str


def compass(degrees: float) -> str:
    return COMPASS[round(degrees / 45) % 8]


def load_elements(now: datetime, cache: Path, open_url=urlopen, offline: bool = False) -> dict:
    cached = _read(cache)
    if cached and (offline or _age(cache, now) < REFRESH):
        return cached
    if offline:
        raise ISSUnavailable("no ISS orbital data has been downloaded yet")
    try:
        elements = read_json(SERVICE, open_url)[0]
        _epoch(elements)
    except (OSError, ValueError, KeyError, IndexError, TypeError) as error:
        if cached:
            return cached
        raise ISSUnavailable("ISS orbital data could not be downloaded") from error
    _write(cache, elements)
    return elements


def _read(cache: Path) -> dict | None:
    try:
        elements = json.loads(cache.read_text())
        _epoch(elements)
    except (OSError, ValueError, KeyError, TypeError):
        return None
    return elements


def _age(cache: Path, now: datetime) -> timedelta:
    return now - datetime.fromtimestamp(cache.stat().st_mtime, UTC)


def _write(cache: Path, elements: dict) -> None:
    temporary = cache.with_suffix(f".{os.getpid()}.tmp")
    try:
        cache.parent.mkdir(parents=True, exist_ok=True)
        temporary.write_text(json.dumps(elements))
        temporary.replace(cache)
    except OSError:
        pass  # the cache only saves requests


def _epoch(elements: dict) -> datetime:
    return datetime.fromisoformat(elements["EPOCH"]).replace(tzinfo=UTC)


def visible_passes(
    location: Location, night: Interval, elements: dict, horizon: Horizon = FLAT
) -> list[Pass]:
    middle = night.start + (night.end - night.start) / 2
    if abs(middle - _epoch(elements)) > MAX_AGE:
        raise ISSUnavailable("ISS orbital data is only valid within 7 days of this night")
    timescale, ephemeris = _sky()
    try:
        fields = {k: str(v) for k, v in elements.items()}
        # sgp4 insists on the fraction of a second, which is absent when it is zero.
        fields["EPOCH"] = _epoch(elements).strftime("%Y-%m-%dT%H:%M:%S.%f")
        station = EarthSatellite.from_omm(timescale, fields)
    except (ValueError, KeyError) as error:
        raise ISSUnavailable("ISS orbital data could not be read") from error

    # In UTC: adding to a local time goes wrong on the nights when clocks change.
    start, end = night.start.astimezone(UTC), night.end.astimezone(UTC)
    moments = [start + i * STEP for i in range(int((end - start) / STEP) + 1)]
    t = timescale.from_datetimes(moments)
    place = wgs84.latlon(location.latitude, location.longitude)
    altitudes, azimuths, _ = (station - place).at(t).altaz()
    visible = (
        (altitudes.degrees > MIN_ALTITUDE)
        & station.at(t).is_sunlit(ephemeris)
        & (_altitude(_observer(location), ephemeris["Sun"], t) < SUN_BELOW)
    )

    clear = altitudes.degrees > horizon.at(azimuths.degrees)

    timezone = ZoneInfo(location.timezone)
    changes = np.flatnonzero(np.diff(np.concatenate(([0], visible.astype(np.int8), [0]))))
    passes = []
    for first, after in zip(changes[::2], changes[1::2], strict=True):
        # A hill in the middle does not make it two passes.
        seen = first + np.flatnonzero(clear[first:after])
        if not len(seen):
            continue
        first, last = seen[0], seen[-1]
        top = seen[np.argmax(altitudes.degrees[seen])]
        if altitudes.degrees[top] >= LISTED_ALTITUDE:
            passes.append(
                Pass(
                    start=moments[first].astimezone(timezone),
                    highest=moments[top].astimezone(timezone),
                    end=moments[last].astimezone(timezone),
                    altitude=round(float(altitudes.degrees[top])),
                    from_direction=compass(azimuths.degrees[first]),
                    to_direction=compass(azimuths.degrees[last]),
                )
            )
    return passes
