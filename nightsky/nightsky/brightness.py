"""How much artificial light brightens the sky, from David Lorenz's light pollution atlas.

The atlas is a model of the brightness straight up. Its author asks not to present it as the Bortle
scale, which is judged by eye and over the whole sky, so the result is in magnitudes per square
arcsecond, the unit of sky quality meters. Higher is darker.
"""

import gzip
import json
import math
import os
import zlib
from pathlib import Path
from urllib.request import urlopen

import numpy as np

from nightsky.fetch import read_bytes
from nightsky.night import Location

YEAR = 2025  # the newest in the atlas
SERVICE = f"https://djlorenz.github.io/astronomy/binary_tiles/{YEAR}"
SOUTH, NORTH = -65, 75  # degrees covered
TILE_DEGREES = 5
SQUARES = 600  # on each side of a tile
NATURAL = 22.0  # a sky with no artificial light
# From this magnitude on. The words are ours, not part of the atlas.
DESCRIPTIONS = (
    (21.7, "very dark sky"),
    (21.3, "dark rural sky"),
    (20.4, "rural sky"),
    (19.0, "suburban sky"),
    (18.0, "bright suburban sky"),
)


class BrightnessUnavailable(Exception):
    """The brightness of the sky is not known."""


def describe(magnitude: float) -> str:
    return next((words for least, words in DESCRIPTIONS if magnitude >= least), "city sky")


def load_brightness(
    location: Location, cache: Path, open_url=urlopen, offline: bool = False
) -> float:
    """Magnitudes per square arcsecond, straight up."""
    if location.approximate:
        raise BrightnessUnavailable("the location is only estimated; give coordinates")
    if not SOUTH <= location.latitude < NORTH:
        raise BrightnessUnavailable("the atlas does not reach this latitude")
    path = cache / f"brightness_{YEAR}_{location.latitude:.4f}_{location.longitude:.4f}.json"
    if (saved := _read(path)) is not None:
        return saved
    if offline:
        raise BrightnessUnavailable("the atlas has not been downloaded for this place yet")
    column, east = divmod((location.longitude + 180) % 360, TILE_DEGREES)
    row, north = divmod(location.latitude - SOUTH, TILE_DEGREES)
    url = f"{SERVICE}/binary_tile_{int(column) + 1}_{int(row) + 1}.dat.gz"
    try:
        data = gzip.decompress(read_bytes(url, open_url))
        magnitude = _magnitude(data, _square(north), _square(east))
    except (OSError, EOFError, ValueError, zlib.error) as error:
        raise BrightnessUnavailable("the atlas could not be downloaded") from error
    _write(path, magnitude)
    return magnitude


def _square(degrees: float) -> int:
    return min(int(degrees * SQUARES / TILE_DEGREES), SQUARES - 1)


def _magnitude(data: bytes, row: int, column: int) -> float:
    """Only the first value, two bytes long, is complete. The others are changes: from the row
    below in the first column, and from the previous column in the rest."""
    if len(data) != SQUARES**2 + 1:
        raise ValueError("unexpected tile size")
    changes = np.frombuffer(data, np.int8)
    first = 128 * int(changes[0]) + int(changes[1])
    grid = changes[1:].reshape(SQUARES, SQUARES).astype(int)
    value = first + grid[1 : row + 1, 0].sum() + grid[row, 1 : column + 1].sum()
    artificial = 5 / 195 * (math.exp(0.0195 * value) - 1)  # times the natural brightness
    return round(NATURAL - 2.5 * math.log10(1 + artificial), 2)


def _read(path: Path) -> float | None:
    try:
        magnitude = json.loads(path.read_text())
    except (OSError, ValueError):
        return None
    return magnitude if isinstance(magnitude, float) and 10 < magnitude < 23 else None


def _write(path: Path, magnitude: float) -> None:
    temporary = path.with_suffix(f".{os.getpid()}.tmp")
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        temporary.write_text(json.dumps(magnitude))
        temporary.replace(path)
    except OSError:
        pass  # the cache only saves requests
