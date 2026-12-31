"""Opposition dates checked against the National Astronomical Observatory of Japan's list for 2027:
https://eco.mtk.nao.ac.jp/cgi-bin/koyomi/cande/phenomena_en.cgi?lst=0&year=2027
"""

import tracemalloc
from datetime import UTC, datetime, timedelta

import numpy as np
import pytest
from helpers import PORTO, SYDNEY, TROMSO

from nightsky.horizon import Horizon
from nightsky.planets import planet_year


def by_name(location, year):
    return {planet.name: planet for planet in planet_year(location, year)}


@pytest.fixture(scope="module")
def porto_2027():
    return by_name(PORTO, 2027)


@pytest.fixture(scope="module")
def porto_2028():
    return by_name(PORTO, 2028)


@pytest.fixture(scope="module")
def sydney_2027():
    return by_name(SYDNEY, 2027)


@pytest.fixture(scope="module")
def tromso_2027():
    return by_name(TROMSO, 2027)


def test_planets_go_from_mercury_to_neptune(porto_2027):
    assert list(porto_2027) == [
        "Mercury", "Venus", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune"
    ]  # fmt: skip


@pytest.mark.parametrize(
    "name, day",
    [
        ("Mars", (2, 19)),
        ("Jupiter", (2, 11)),
        ("Saturn", (10, 18)),
        ("Uranus", (11, 30)),
        ("Neptune", (9, 28)),
    ],
)
def test_oppositions_of_2027(porto_2027, name, day):
    found = porto_2027[name].opposition
    assert abs(found - datetime(2027, *day, 12, tzinfo=UTC)) <= timedelta(days=1)


def test_mercury_and_venus_have_no_opposition(porto_2027):
    for name in ("Mercury", "Venus"):
        assert porto_2027[name].opposition is None
        assert porto_2027[name].best is not None


def test_mars_has_no_opposition_in_2028(porto_2028):
    assert porto_2028["Mars"].opposition is None
    assert porto_2028["Mars"].best is not None


def test_best_night_follows_the_location(porto_2027, sydney_2027):
    assert abs(porto_2027["Jupiter"].best.altitude - 64) <= 1
    assert porto_2027["Jupiter"].best.direction == "S"
    assert abs(sydney_2027["Jupiter"].best.altitude - 41) <= 1
    assert sydney_2027["Jupiter"].best.direction == "N"


def test_best_night_is_near_the_opposition(porto_2027):
    for name in ("Mars", "Jupiter", "Saturn", "Uranus", "Neptune"):
        planet = porto_2027[name]
        assert abs(planet.best.at - planet.opposition) <= timedelta(days=2)


def test_planet_that_never_gets_high_uses_its_highest_night(tromso_2027):
    best = tromso_2027["Saturn"].best
    assert abs(best.altitude - 28) <= 1
    assert best.at.month == 9


def test_hills_move_the_best_night(porto_2027):
    south = np.zeros(360)
    south[120:241] = 70  # higher than Jupiter gets in the south
    west = np.zeros(360)
    west[180:] = 40  # hides Venus and Mercury in the evening
    behind = {p.name: p for p in planet_year(PORTO, 2027, Horizon(south))}
    assert behind["Jupiter"].best.direction in ("E", "SE", "SW", "W")
    assert behind["Jupiter"].opposition == porto_2027["Jupiter"].opposition
    evening = {p.name: p for p in planet_year(PORTO, 2027, Horizon(west))}
    assert porto_2027["Mercury"].best.direction == "NW"
    assert evening["Mercury"].best.direction in ("NE", "E", "SE")


def test_a_planet_behind_hills_all_year_has_no_best_night():
    planets = planet_year(PORTO, 2027, Horizon(np.full(360, 80.0)))
    assert [p.best for p in planets] == [None] * 7


def test_instruments(porto_2027):
    assert [porto_2027[n].instrument for n in ("Saturn", "Uranus", "Neptune")] == [
        "naked eye", "binoculars", "telescope"
    ]  # fmt: skip


def test_jupiter_is_brighter_than_neptune(porto_2027):
    assert porto_2027["Jupiter"].best.magnitude < -2
    assert porto_2027["Neptune"].best.magnitude > 7


def test_a_year_fits_in_little_memory():
    tracemalloc.start()
    try:
        planet_year(PORTO, 2029)
        _, peak = tracemalloc.get_traced_memory()
    finally:
        tracemalloc.stop()
    assert peak < 200e6
