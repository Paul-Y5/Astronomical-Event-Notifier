"""The JSON that Lynceus reads. Its shape is fixed by the schemas in contract/."""

from datetime import UTC, datetime

from nightsky.clouds import Clouds
from nightsky.iss import ISSUnavailable, Pass
from nightsky.night import Interval, Location, compute_night, night_bounds
from nightsky.planets import PlanetYear, planet_year
from nightsky.verdict import judge

SCHEMA_VERSION = 1


def night_report(
    location: Location,
    now: datetime,
    clouds: Clouds,
    iss: list[Pass] | ISSUnavailable,
    since: datetime | None = None,
) -> dict:
    """The night at now. With since, the verdict ignores what came before it."""
    bounds, night = night_bounds(location, now), compute_night(location, now)
    verdict = judge(night, clouds, since)
    missing = isinstance(iss, ISSUnavailable)
    return {
        "schema_version": SCHEMA_VERSION,
        "generated_at": _time(now.astimezone(UTC)),
        "night_of": bounds.start.date().isoformat(),
        "night": _interval(bounds),
        "location": _location(location),
        "sun": {"sets": _time(night.sunset), "rises": _time(night.sunrise)},
        "darkness": [_interval(i) for i in night.darkness],
        "moon": {
            "phase": night.moon.phase,
            "illumination": night.moon.illumination,
            "rises": _time(night.moon.rises),
            "sets": _time(night.moon.sets),
        },
        "moonless": [_interval(i) for i in night.moonless],
        "clouds": {
            "status": "ok" if clouds.available else "unavailable",
            "reason": clouds.reason,
            "hourly": [{"at": _time(h.at), "percent": h.percent} for h in clouds.hourly],
        },
        "verdict": {
            "value": verdict.value,
            "best_period": _interval(verdict.best_period) if verdict.best_period else None,
            "reasons": verdict.reasons,
        },
        "iss": {
            "status": "unavailable" if missing else "ok",
            "reason": str(iss) if missing else None,
            "passes": [] if missing else [_pass(p) for p in iss],
        },
        "showers": [
            {
                "name": s.name,
                "peak": _time(s.peak),
                "zhr": s.zhr,
                "best_time": _time(s.best_time),
                "altitude": s.highest_altitude,
            }
            for s in night.showers
        ],
    }


def planets_report(location: Location, year: int, now: datetime) -> dict:
    return {
        "schema_version": SCHEMA_VERSION,
        "generated_at": _time(now.astimezone(UTC)),
        "year": year,
        "location": _location(location),
        "planets": [_planet(p) for p in planet_year(location, year)],
    }


def _time(moment: datetime | None) -> str | None:
    return moment.isoformat(timespec="seconds") if moment else None


def _interval(interval: Interval) -> dict:
    return {"start": _time(interval.start), "end": _time(interval.end)}


def _location(location: Location) -> dict:
    return {
        "latitude": location.latitude,
        "longitude": location.longitude,
        "timezone": location.timezone,
        "name": location.name,
        "approximate": location.approximate,
    }


def _pass(p: Pass) -> dict:
    return {
        "start": _time(p.start),
        "highest": _time(p.highest),
        "end": _time(p.end),
        "altitude": p.altitude,
        "from": p.from_direction,
        "to": p.to_direction,
    }


def _planet(planet: PlanetYear) -> dict:
    best = planet.best
    return {
        "name": planet.name,
        "opposition": _time(planet.opposition),
        "best": {
            "at": _time(best.at),
            "altitude": best.altitude,
            "direction": best.direction,
            "magnitude": best.magnitude,
        }
        if best
        else None,
        "instrument": planet.instrument,
    }
