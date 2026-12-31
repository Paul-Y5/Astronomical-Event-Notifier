"""How high the hills rise in each direction, from public elevation maps.

Hills do not change, so each place is downloaded once and then read from the cache. The maps have
bare ground only: no buildings and no trees.
"""

import io
import json
import os
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from pathlib import Path
from urllib.request import urlopen

import numpy as np
from PIL import Image

from nightsky.fetch import read_bytes
from nightsky.night import Location

SERVICE = "https://s3.amazonaws.com/elevation-tiles-prod/terrarium"
COMPASS = ("N", "NE", "E", "SE", "S", "SW", "W", "NW")
# Zoom of the map and the distances it covers, in metres. The steps are close to a pixel, so that
# no ridge falls between two samples.
RINGS = ((12, 100, 4_000, 30), (10, 4_000, 20_000, 120), (9, 20_000, 80_000, 250))
TILE = 256  # pixels
MAX_LATITUDE = 84  # the maps end at 85 degrees
EYES = 2  # metres above the ground
EARTH_RADIUS = 6_371_000
# Air bends light downwards, as if the Earth were slightly larger.
SEEN_RADIUS = EARTH_RADIUS * 7 / 6
LOWEST_LAND = -450  # metres, at the Dead Sea; anything deeper is the sea floor


class HorizonUnavailable(Exception):
    """The height of the hills is not known."""


@dataclass(frozen=True)
class Horizon:
    altitudes: np.ndarray  # degrees, one for each degree of azimuth from north through east

    def at(self, azimuth):
        return np.interp(azimuth, np.arange(360), self.altitudes, period=360)

    def by_direction(self) -> dict[str, int]:
        """The highest point within 22.5 degrees of each compass direction."""
        sector = np.round(np.arange(360) / 45).astype(int) % 8
        return {
            name: round(float(self.altitudes[sector == i].max())) for i, name in enumerate(COMPASS)
        }


FLAT = Horizon(np.zeros(360))


def load_horizon(
    location: Location, cache: Path, open_url=urlopen, offline: bool = False
) -> Horizon:
    if location.approximate:
        raise HorizonUnavailable("the location is only estimated; give coordinates")
    if abs(location.latitude) > MAX_LATITUDE:
        raise HorizonUnavailable("there is no terrain map near the poles")
    path = cache / f"horizon_{location.latitude:.4f}_{location.longitude:.4f}.json"
    if horizon := _read(path):
        return horizon
    if offline:
        raise HorizonUnavailable("no terrain has been downloaded for this place yet")
    try:
        horizon = _survey(location, open_url)
    except (OSError, ValueError) as error:
        raise HorizonUnavailable("terrain data could not be downloaded") from error
    _write(path, horizon)
    return horizon


def _survey(location: Location, open_url) -> Horizon:
    azimuths = np.radians(np.arange(360))[:, None]
    here = np.array([location.latitude]), np.array([location.longitude])
    points = [here] + [
        _travel(location, azimuths, np.arange(start, end, step)) for _, start, end, step in RINGS
    ]
    zooms = [RINGS[0][0]] + [ring[0] for ring in RINGS]
    ground, *rings = _elevations(zooms, points, open_url)

    eyes = (ground[0] if ground[0] > LOWEST_LAND else 0) + EYES
    highest = np.zeros(360)
    for (_, start, end, step), elevations in zip(RINGS, rings, strict=True):
        distances = np.arange(start, end, step)
        rise = elevations - eyes - distances**2 / (2 * SEEN_RADIUS)
        highest = np.maximum(highest, np.degrees(np.arctan2(rise, distances)).max(axis=1))
    return Horizon(highest)


def _travel(location: Location, azimuths, distances):
    """The latitudes and longitudes reached from the location, in degrees."""
    latitude, angle = np.radians(location.latitude), distances / EARTH_RADIUS
    reached = np.arcsin(
        np.sin(latitude) * np.cos(angle) + np.cos(latitude) * np.sin(angle) * np.cos(azimuths)
    )
    turned = np.arctan2(
        np.sin(azimuths) * np.sin(angle) * np.cos(latitude),
        np.cos(angle) - np.sin(latitude) * np.sin(reached),
    )
    return np.degrees(reached), location.longitude + np.degrees(turned)


def _elevations(zooms, points, open_url) -> list[np.ndarray]:
    """Metres above the sea at each point. Every map tile is downloaded once."""
    pixels = [_pixels(zoom, *point) for zoom, point in zip(zooms, points, strict=True)]
    wanted = {
        (zoom, *tile)
        for zoom, (columns, rows) in zip(zooms, pixels, strict=True)
        for tile in set(zip((columns // TILE).flat, (rows // TILE).flat, strict=True))
    }
    pool = ThreadPoolExecutor(4)
    try:
        tiles = dict(zip(wanted, pool.map(lambda key: _tile(key, open_url), wanted), strict=True))
    finally:
        pool.shutdown(cancel_futures=True)  # after one failure the rest is useless

    found = []
    for zoom, (columns, rows) in zip(zooms, pixels, strict=True):
        metres = np.empty(columns.shape)
        for (z, x, y), tile in tiles.items():
            inside = (z == zoom) & (columns // TILE == x) & (rows // TILE == y)
            metres[inside] = tile[rows[inside] % TILE, columns[inside] % TILE]
        found.append(metres)
    return found


def _pixels(zoom: int, latitudes, longitudes):
    """Columns and rows in the Web Mercator map of the whole world."""
    size = TILE * 2**zoom
    columns = np.floor((longitudes + 180) / 360 * size).astype(int) % size
    north = np.arcsinh(np.tan(np.radians(latitudes))) / np.pi
    return columns, np.clip(np.floor((1 - north) / 2 * size).astype(int), 0, size - 1)


def _tile(key, open_url) -> np.ndarray:
    zoom, column, row = key
    data = read_bytes(f"{SERVICE}/{zoom}/{column}/{row}.png", open_url)
    with Image.open(io.BytesIO(data)) as image:
        pixels = np.asarray(image.convert("RGB")).astype(float)
    if pixels.shape != (TILE, TILE, 3):
        raise ValueError("unexpected tile size")
    return pixels @ (256, 1, 1 / 256) - 32768


def _read(path: Path) -> Horizon | None:
    try:
        altitudes = np.array(json.loads(path.read_text()), dtype=float)
    except (OSError, ValueError, TypeError):
        return None
    return Horizon(altitudes) if altitudes.shape == (360,) else None


def _write(path: Path, horizon: Horizon) -> None:
    temporary = path.with_suffix(f".{os.getpid()}.tmp")
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        temporary.write_text(json.dumps([round(float(a), 2) for a in horizon.altitudes]))
        temporary.replace(path)
    except OSError:
        pass  # the cache only saves requests
