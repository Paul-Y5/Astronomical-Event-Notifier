import gzip
import io
import json
from datetime import datetime, timedelta
from http.client import IncompleteRead
from urllib.error import URLError
from zoneinfo import ZoneInfo

import numpy as np
from PIL import Image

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


def terrain(elevation):
    """A tile service for an invented land: elevation(latitudes, longitudes) gives the metres."""

    def open_url(url, timeout):
        z, x, y = (int(part) for part in url.removesuffix(".png").split("/")[-3:])
        size = 256 * 2**z
        column, row = np.meshgrid(x * 256 + np.arange(256) + 0.5, y * 256 + np.arange(256) + 0.5)
        latitudes = np.degrees(np.arctan(np.sinh(np.pi * (1 - 2 * row / size))))
        metres = np.broadcast_to(elevation(latitudes, column / size * 360 - 180), (256, 256))
        value = np.round((metres + 32768) * 256).astype(int)
        pixels = np.stack([value >> 16, value >> 8 & 255, value & 255], axis=-1).astype(np.uint8)
        image = io.BytesIO()
        Image.fromarray(pixels).save(image, "PNG")
        image.seek(0)
        return image

    return open_url


def hill(location, east_km=0, north_km=0, height=1000, radius_km=2, ground=100):
    """Flat land with one round, flat-topped hill, placed relative to the location."""
    shrink = np.cos(np.radians(location.latitude))
    latitude = location.latitude + north_km / 111.2
    longitude = location.longitude + east_km / 111.2 / shrink

    def elevation(latitudes, longitudes):
        east = ((longitudes - longitude + 180) % 360 - 180) * 111.2 * shrink
        north = (latitudes - latitude) * 111.2
        return np.where(np.hypot(east, north) < radius_km, height, ground)

    return elevation


def light_map(steps):
    """A tile of the light pollution atlas: steps(rows, columns) gives its compressed values."""
    rows, columns = np.meshgrid(np.arange(600), np.arange(600), indexing="ij")
    values = np.broadcast_to(steps(rows, columns), (600, 600)).astype(int)
    changes = np.diff(values, axis=1, prepend=np.concatenate([[0], values[:-1, 0]])[:, None])
    data = bytes([values[0, 0] // 128, values[0, 0] % 128])
    data += changes.astype(np.int8).tobytes()[1:]
    return lambda url, timeout: io.BytesIO(gzip.compress(data))
