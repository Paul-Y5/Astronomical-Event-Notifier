from dataclasses import replace

import numpy as np
import pytest
from helpers import AVEIRO, SYDNEY, cut_short, fails, hill, replies, terrain

from nightsky.horizon import FLAT, Horizon, HorizonUnavailable, load_horizon
from nightsky.night import Location

FIJI = Location(-16.8, 179.99, "Pacific/Fiji")  # the map wraps around just to the east


def flat(metres):
    return terrain(lambda latitudes, longitudes: metres)


@pytest.mark.parametrize("location", [AVEIRO, SYDNEY, FIJI])
@pytest.mark.parametrize(
    "azimuth, place", [(0, {"north_km": 10}), (90, {"east_km": 10}), (270, {"east_km": -10})]
)
def test_a_hill_hides_its_own_direction_only(tmp_path, location, azimuth, place):
    horizon = load_horizon(location, tmp_path, terrain(hill(location, **place)))
    # Its near edge is 900 m higher and 8 km away: 6.4 degrees.
    assert abs(horizon.at(azimuth) - 6.4) < 0.3
    for other in (azimuth + 30, azimuth + 180, azimuth - 30):
        assert horizon.at(other) == 0


def test_a_near_hill_hides_more_than_a_far_one(tmp_path):
    near = load_horizon(AVEIRO, tmp_path / "a", terrain(hill(AVEIRO, east_km=3, radius_km=1)))
    assert abs(near.at(90) - 24.2) < 0.7  # 900 m higher, 2 km away


def test_the_curve_of_the_earth_lowers_far_hills(tmp_path):
    horizon = load_horizon(AVEIRO, tmp_path, terrain(hill(AVEIRO, east_km=52, height=2100)))
    # 2000 m at 50 km would be 2.3 degrees on a flat Earth.
    assert abs(horizon.at(90) - 2.1) < 0.1


@pytest.mark.parametrize("metres", [0, 2500, -400])
def test_flat_land_hides_nothing(tmp_path, metres):
    assert np.all(load_horizon(AVEIRO, tmp_path, flat(metres)).altitudes == 0)


def test_the_sea_floor_is_not_a_hill(tmp_path):
    sea = terrain(hill(AVEIRO, east_km=10, height=-1000, ground=-4000))
    assert np.all(load_horizon(AVEIRO, tmp_path, sea).altitudes == 0)


def test_altitudes_between_degrees_and_around_north():
    horizon = Horizon(np.array([10.0] + [0.0] * 358 + [20.0]))
    assert horizon.at(0) == 10
    assert horizon.at(359.5) == 15
    assert np.allclose(horizon.at(np.array([360.0, 0.5, 180.0])), [10, 5, 0])


def test_each_compass_direction_reports_its_highest_hill():
    altitudes = np.zeros(360)
    altitudes[[350, 92, 200]] = [12.4, 7.6, 3]
    assert Horizon(altitudes).by_direction() == {
        "N": 12, "NE": 0, "E": 8, "SE": 0, "S": 3, "SW": 0, "W": 0, "NW": 0
    }  # fmt: skip


def test_terrain_is_downloaded_once_for_each_place(tmp_path):
    first = load_horizon(AVEIRO, tmp_path, terrain(hill(AVEIRO, east_km=10)))
    again = load_horizon(AVEIRO, tmp_path, fails, offline=True)
    assert np.allclose(again.altitudes, first.altitudes, atol=0.05)
    with pytest.raises(HorizonUnavailable):
        load_horizon(SYDNEY, tmp_path, fails)


@pytest.mark.parametrize("text", ["{broken", "[1, 2]", "null", '["a"]'])
def test_corrupt_cache_is_downloaded_again(tmp_path, text):
    load_horizon(AVEIRO, tmp_path, flat(0))
    [cached] = tmp_path.iterdir()
    cached.write_text(text)
    assert load_horizon(AVEIRO, tmp_path, terrain(hill(AVEIRO, east_km=10))).at(90) > 5


@pytest.mark.parametrize("open_url", [fails, cut_short, replies("not an image")])
def test_without_terrain_it_says_so_and_caches_nothing(tmp_path, open_url):
    with pytest.raises(HorizonUnavailable):
        load_horizon(AVEIRO, tmp_path, open_url)
    assert list(tmp_path.iterdir()) == []


@pytest.mark.parametrize(
    "location, offline, reason",
    [
        (AVEIRO, True, "downloaded"),
        (replace(AVEIRO, approximate=True), False, "estimated"),
        (Location(86, 0, "UTC"), False, "poles"),
    ],
)
def test_cases_that_make_no_request(tmp_path, location, offline, reason):
    def forbidden(url, timeout):
        raise AssertionError(url)

    with pytest.raises(HorizonUnavailable, match=reason):
        load_horizon(location, tmp_path, forbidden, offline)


def test_flat_is_the_same_as_no_hills():
    assert FLAT.at(123.4) == 0
