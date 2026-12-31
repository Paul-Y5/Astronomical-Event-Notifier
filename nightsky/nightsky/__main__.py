import argparse
import json
import os
import sys
from datetime import UTC, date, datetime, time
from pathlib import Path
from urllib.request import urlopen
from zoneinfo import ZoneInfo

from nightsky.brightness import BrightnessUnavailable, load_brightness
from nightsky.clouds import Clouds, fetch_clouds
from nightsky.horizon import FLAT, HorizonUnavailable, load_horizon
from nightsky.iss import ISSUnavailable, load_elements, visible_passes
from nightsky.location import LocationUnavailable, location_from_ip
from nightsky.night import Location, compute_night, describe, night_bounds
from nightsky.report import night_report, planets_report

YEARS = range(1900, 2051)  # covered by the DE421 ephemeris


def main(arguments=None, open_url=urlopen) -> int:
    parser = argparse.ArgumentParser(
        prog="nightsky", description="Tonight's sky at your current location."
    )
    parser.add_argument("--lat", type=float, help="latitude in degrees")
    parser.add_argument("--lon", type=float, help="longitude in degrees")
    parser.add_argument("--timezone", help="for example Europe/Lisbon")
    parser.add_argument("--date", type=date.fromisoformat, help="night starting on YYYY-MM-DD")
    parser.add_argument(
        "--json", action="store_true", help="full report, with clouds, ISS passes and a verdict"
    )
    parser.add_argument("--planets", type=int, metavar="YEAR", help="planets report, needs --json")
    parser.add_argument("--offline", action="store_true", help="no network use, needs --json")
    options = parser.parse_args(arguments)
    coordinates = (options.lat, options.lon, options.timezone)

    if not options.json and (options.offline or options.planets is not None):
        parser.error("--offline and --planets need --json")
    if options.planets is not None and options.date:
        parser.error("--planets and --date cannot be used together")
    year = options.planets if options.planets is not None else options.date and options.date.year
    if year is not None and year not in YEARS:
        parser.error(f"the year must be between {YEARS[0]} and {YEARS[-1]}")

    if all(v is None for v in coordinates):
        if options.offline:
            parser.error("--offline needs --lat, --lon and --timezone")
        try:
            location = location_from_ip(open_url)
        except LocationUnavailable as error:
            print(f"Error: {error}. Pass --lat, --lon and --timezone.", file=sys.stderr)
            return 1
    elif any(v is None for v in coordinates):
        parser.error("--lat, --lon and --timezone must be given together")
    else:
        try:
            location = Location(*coordinates)
        except ValueError as error:
            parser.error(str(error))

    timezone = ZoneInfo(location.timezone)
    now = datetime.now(timezone)
    moment = datetime.combine(options.date, time(18), timezone) if options.date else now
    if options.planets is not None:
        horizon = _horizon(location, open_url, options.offline)
        print(json.dumps(planets_report(location, options.planets, now, horizon)))
    elif options.json:
        print(json.dumps(_full_report(location, moment, now, open_url, options.offline)))
    else:
        print(describe(compute_night(location, moment)))
    return 0


def _cache() -> Path:
    return Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache") / "lynceus"


def _horizon(location: Location, open_url, offline):
    try:
        return load_horizon(location, _cache(), open_url, offline)
    except HorizonUnavailable as error:
        return error


def _full_report(location: Location, moment: datetime, now: datetime, open_url, offline) -> dict:
    bounds = night_bounds(location, moment)
    clouds = Clouds([], "working offline") if offline else fetch_clouds(location, bounds, open_url)
    horizon = _horizon(location, open_url, offline)
    known = FLAT if isinstance(horizon, HorizonUnavailable) else horizon
    try:
        elements = load_elements(now, _cache() / "iss.json", open_url, offline)
        iss = visible_passes(location, bounds, elements, known)
    except ISSUnavailable as error:
        iss = error
    try:
        brightness = load_brightness(location, _cache(), open_url, offline)
    except BrightnessUnavailable as error:
        brightness = error
    since = now if moment == now else None  # with --date, judge the whole night
    report = night_report(location, moment, clouds, iss, horizon, brightness, since)
    return {**report, "generated_at": now.astimezone(UTC).isoformat(timespec="seconds")}


if __name__ == "__main__":
    sys.exit(main())
