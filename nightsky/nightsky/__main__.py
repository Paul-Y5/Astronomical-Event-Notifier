import argparse
import sys
from datetime import date, datetime, time
from urllib.request import urlopen
from zoneinfo import ZoneInfo

from nightsky.location import LocationUnavailable, location_from_ip
from nightsky.night import Location, compute_night, describe


def main(arguments=None, open_url=urlopen) -> int:
    parser = argparse.ArgumentParser(
        prog="nightsky", description="Tonight's sky at your current location."
    )
    parser.add_argument("--lat", type=float, help="latitude in degrees")
    parser.add_argument("--lon", type=float, help="longitude in degrees")
    parser.add_argument("--timezone", help="for example Europe/Lisbon")
    parser.add_argument("--date", type=date.fromisoformat, help="night starting on YYYY-MM-DD")
    options = parser.parse_args(arguments)
    coordinates = (options.lat, options.lon, options.timezone)

    if all(v is None for v in coordinates):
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
    now = datetime.combine(options.date, time(18), timezone) if options.date else None
    print(describe(compute_night(location, now or datetime.now(timezone))))
    return 0


if __name__ == "__main__":
    sys.exit(main())
