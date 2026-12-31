"""Expected values for real places come from the atlas's own page, running its own code."""

from dataclasses import replace

import pytest
from helpers import AVEIRO, SYDNEY, TROMSO, cut_short, fails, light_map, replies

from nightsky.brightness import BrightnessUnavailable, describe, load_brightness
from nightsky.night import Location


def test_sky_without_artificial_light(tmp_path):
    assert load_brightness(AVEIRO, tmp_path, light_map(lambda r, c: 0)) == 22.0


def test_compressed_values_become_magnitudes(tmp_path):
    # 200 means 1.241 times the natural brightness: 22 - 2.5 log10(2.241).
    assert load_brightness(AVEIRO, tmp_path, light_map(lambda r, c: 200)) == 21.12


@pytest.mark.parametrize(
    "location, tile, row, column",
    [
        # 105.64 degrees from 65 S and 171.352 from the date line
        (Location(40.64, -8.648, "Europe/Lisbon"), "35_22", 76, 162),
        (SYDNEY, "67_7", 135, 145),
        (Location(-65, -180, "UTC"), "1_1", 0, 0),
        (Location(74.9999, 179.9999, "UTC"), "72_28", 599, 599),
    ],
)
def test_the_right_square_of_the_right_tile_is_read(tmp_path, location, tile, row, column):
    urls = []

    def bright_square(rows, columns):
        return 100 * ((rows == row) & (columns == column))

    def open_url(url, timeout):
        urls.append(url)
        return light_map(bright_square)(url, timeout)

    assert load_brightness(location, tmp_path, open_url) == 21.84
    [url] = urls
    assert url.endswith(f"/binary_tile_{tile}.dat.gz")


def test_each_place_is_downloaded_once(tmp_path):
    first = load_brightness(AVEIRO, tmp_path, light_map(lambda r, c: 200))
    assert load_brightness(AVEIRO, tmp_path, fails, offline=True) == first
    with pytest.raises(BrightnessUnavailable):
        load_brightness(SYDNEY, tmp_path, fails)


@pytest.mark.parametrize("text", ["{broken", "null", '"dark"', "[21]", "NaN", "99"])
def test_corrupt_cache_is_downloaded_again(tmp_path, text):
    load_brightness(AVEIRO, tmp_path, light_map(lambda r, c: 0))
    [cached] = tmp_path.iterdir()
    cached.write_text(text)
    assert load_brightness(AVEIRO, tmp_path, light_map(lambda r, c: 200)) == 21.12


@pytest.mark.parametrize("open_url", [fails, cut_short, replies("not compressed")])
def test_without_the_atlas_it_says_so_and_caches_nothing(tmp_path, open_url):
    with pytest.raises(BrightnessUnavailable):
        load_brightness(AVEIRO, tmp_path, open_url)
    assert list(tmp_path.iterdir()) == []


@pytest.mark.parametrize(
    "location, offline, reason",
    [
        (AVEIRO, True, "downloaded"),
        (replace(AVEIRO, approximate=True), False, "estimated"),
        (replace(TROMSO, latitude=75.1), False, "atlas"),
        (Location(-66, 0, "UTC"), False, "atlas"),
    ],
)
def test_cases_that_make_no_request(tmp_path, location, offline, reason):
    def forbidden(url, timeout):
        raise AssertionError(url)

    with pytest.raises(BrightnessUnavailable, match=reason):
        load_brightness(location, tmp_path, forbidden, offline)


@pytest.mark.parametrize(
    "magnitude, words",
    [
        (22.0, "very dark sky"),
        (21.7, "very dark sky"),
        (21.5, "dark rural sky"),
        (20.8, "rural sky"),
        (19.5, "suburban sky"),
        (18.2, "bright suburban sky"),
        (17.0, "city sky"),
    ],
)
def test_descriptions(magnitude, words):
    assert describe(magnitude) == words
