"""Expected passes come from PyEphem 4, an independent library, with the same orbital elements.

In all of them the station leaves the Earth's shadow mid-pass, so they also test sunlight.
"""

import json
import os
from datetime import UTC, datetime, timedelta
from pathlib import Path

import numpy as np
import pytest
from helpers import AVEIRO, at, cut_short, fails, replies

from nightsky.horizon import Horizon
from nightsky.iss import ISSUnavailable, compass, load_elements, visible_passes
from nightsky.night import Location, night_bounds

REPLY = json.loads((Path(__file__).parent / "data" / "iss.json").read_text())
[ELEMENTS] = REPLY
NOW = datetime(2026, 12, 31, 15, tzinfo=UTC)
TOKYO = Location(35.7, 139.7, "Asia/Tokyo")
OLDER = {**ELEMENTS, "ELEMENT_SET_NO": 1}


def night(*day):
    return night_bounds(AVEIRO, at(AVEIRO, *day, 15))


def test_pass_agrees_with_pyephem():
    [found] = visible_passes(AVEIRO, night(2026, 12, 31), ELEMENTS)
    assert abs(found.start - datetime(2027, 1, 1, 5, 42, 0, tzinfo=UTC)) <= timedelta(seconds=20)
    assert abs(found.end - datetime(2027, 1, 1, 5, 43, 40, tzinfo=UTC)) <= timedelta(seconds=20)
    assert abs(found.altitude - 29) <= 1
    assert found.start <= found.highest <= found.end


def behind(altitudes):
    """The passes of a night when the station crosses from north to east, seen behind hills."""
    dark = night_bounds(TOKYO, at(TOKYO, 2026, 12, 29, 15))
    return visible_passes(TOKYO, dark, ELEMENTS, Horizon(altitudes))


def test_hills_hide_the_low_part_of_a_pass():
    [whole], [cut] = behind(np.zeros(360)), behind(np.full(360, 20.0))
    # It appears already high, coming out of the Earth's shadow, and sets behind the hills.
    assert whole.start == cut.start < cut.end < whole.end
    assert (cut.highest, cut.altitude) == (whole.highest, whole.altitude)
    assert behind(np.full(360, 45.0)) == []


def test_a_hill_in_the_middle_does_not_split_a_pass():
    [whole] = behind(np.zeros(360))
    tower = np.zeros(360)
    tower[25:71] = 80  # where the station is highest
    [found] = behind(tower)
    assert (found.start, found.end) == (whole.start, whole.end)
    assert found.highest != whole.highest
    assert found.altitude < whole.altitude


@pytest.mark.parametrize("day", [1, 2])  # PyEphem: visible, but only to 17.5 and 12.3 degrees
def test_low_passes_are_left_out(day):
    assert visible_passes(AVEIRO, night(2027, 1, day), ELEMENTS) == []


def test_epoch_without_a_fraction_of_a_second_is_accepted():
    elements = {**ELEMENTS, "EPOCH": "2026-12-30T20:38:54"}
    assert len(visible_passes(AVEIRO, night(2026, 12, 31), elements)) == 1


@pytest.mark.parametrize("day", [(2027, 1, 10), (2026, 12, 20)])
def test_elements_far_from_the_night_are_refused(day):
    with pytest.raises(ISSUnavailable):
        visible_passes(AVEIRO, night(*day), ELEMENTS)


def test_unreadable_elements_are_refused():
    with pytest.raises(ISSUnavailable):
        visible_passes(AVEIRO, night(2026, 12, 31), {"EPOCH": ELEMENTS["EPOCH"]})


@pytest.mark.parametrize(
    "degrees, name", [(0, "N"), (22, "N"), (23, "NE"), (180, "S"), (315, "NW"), (359, "N")]
)
def test_compass(degrees, name):
    assert compass(degrees) == name


class Service:
    def __init__(self, open_url):
        self.urls, self.open_url = [], open_url

    def __call__(self, url, timeout):
        self.urls.append(url)
        return self.open_url(url, timeout)


@pytest.fixture
def cache(tmp_path):
    return tmp_path / "lynceus" / "iss.json"


def cached(cache, hours, text=None):
    cache.parent.mkdir(parents=True)
    cache.write_text(text or json.dumps(OLDER))
    modified = (NOW - timedelta(hours=hours)).timestamp()
    os.utime(cache, (modified, modified))


def test_first_use_downloads_and_caches(cache):
    service = Service(replies(REPLY))
    assert load_elements(NOW, cache, service) == ELEMENTS
    [url] = service.urls
    assert url.startswith("https://celestrak.org/")
    assert json.loads(cache.read_text()) == ELEMENTS


def test_recent_cache_makes_no_request(cache):
    cached(cache, hours=23)
    service = Service(fails)
    assert load_elements(NOW, cache, service) == OLDER
    assert service.urls == []


def test_day_old_cache_is_replaced(cache):
    cached(cache, hours=25)
    assert load_elements(NOW, cache, Service(replies(REPLY))) == ELEMENTS
    assert json.loads(cache.read_text()) == ELEMENTS


def test_old_cache_is_better_than_nothing(cache):
    cached(cache, hours=25)
    assert load_elements(NOW, cache, Service(fails)) == OLDER


@pytest.mark.parametrize("open_url", [fails, cut_short, replies("No GP data found"), replies([])])
def test_without_elements_it_says_so_and_caches_nothing(cache, open_url):
    with pytest.raises(ISSUnavailable):
        load_elements(NOW, cache, open_url)
    assert not cache.exists()


def test_corrupt_cache_is_downloaded_again(cache):
    cached(cache, hours=1, text="{broken")
    assert load_elements(NOW, cache, Service(replies(REPLY))) == ELEMENTS


def test_offline_makes_no_request(cache):
    service = Service(replies(REPLY))
    with pytest.raises(ISSUnavailable):
        load_elements(NOW, cache, service, offline=True)
    assert service.urls == []


def test_offline_uses_an_old_cache(cache):
    cached(cache, hours=25)
    assert load_elements(NOW, cache, Service(fails), offline=True) == OLDER


def test_unwritable_cache_does_not_lose_the_answer(tmp_path):
    (tmp_path / "file").write_text("")
    cache = tmp_path / "file" / "iss.json"
    assert load_elements(NOW, cache, Service(replies(REPLY))) == ELEMENTS
