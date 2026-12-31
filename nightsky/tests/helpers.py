import io
import json
from datetime import datetime, timedelta
from http.client import IncompleteRead
from urllib.error import URLError
from zoneinfo import ZoneInfo

from nightsky.night import Location

AVEIRO = Location(40.64, -8.65, "Europe/Lisbon")
PORTO = Location(41.15, -8.63, "Europe/Lisbon")
SYDNEY = Location(-33.87, 151.21, "Australia/Sydney")
TROMSO = Location(69.65, 18.96, "Europe/Oslo")


def at(location, *parts):
    return datetime(*parts, tzinfo=ZoneInfo(location.timezone))


def replies(body):
    text = body if isinstance(body, str) else json.dumps(body)
    return lambda url, timeout: io.BytesIO(text.encode())


def fails(url, timeout):
    raise URLError("no network")


def cut_short(url, timeout):
    """A reply whose connection drops before the end."""

    class Reply(io.BytesIO):
        def read(self, *_):
            raise IncompleteRead(b"{")

    return Reply()


def forecast(values, first="2026-12-31T00:00"):
    start = datetime.fromisoformat(first)
    values = list(values)
    times = [f"{start + timedelta(hours=i):%Y-%m-%dT%H:%M}" for i in range(len(values))]
    return replies({"hourly": {"time": times, "cloud_cover": values}})
