"""External references, not values copied from the program itself.

Sun, Moon and astronomical twilight: U.S. Naval Observatory (aa.usno.navy.mil).
Meteor showers: 2027 calendar of the International Meteor Organization.
"""

from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

import pytest

from nightsky.night import Location, compute_night, describe, night_bounds

AVEIRO = Location(40.64, -8.65, "Europe/Lisbon")
SYDNEY = Location(-33.87, 151.21, "Australia/Sydney")
TROMSO = Location(69.65, 18.96, "Europe/Oslo")


def at(location, *parts):
    return datetime(*parts, tzinfo=ZoneInfo(location.timezone))


def close_to(actual, expected, minutes=2):
    assert actual is not None
    assert abs(actual - expected) <= timedelta(minutes=minutes), f"{actual} != {expected}"


def test_there_is_no_default_location():
    with pytest.raises(TypeError):
        Location()


@pytest.mark.parametrize(
    "lat, lon, timezone",
    [(91, 0, "UTC"), (0, 181, "UTC"), (float("nan"), 0, "UTC"), (0, 0, "Moon/Sea")],
)
def test_rejects_invalid_location(lat, lon, timezone):
    with pytest.raises(ValueError):
        Location(lat, lon, timezone)


def test_rejects_time_without_timezone():
    with pytest.raises(ValueError):
        compute_night(AVEIRO, datetime(2026, 12, 24, 18))


def test_sunset_and_sunrise_in_aveiro():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 24, 13))
    close_to(night.sunset, at(AVEIRO, 2026, 12, 24, 17, 12))
    close_to(night.sunrise, at(AVEIRO, 2026, 12, 25, 7, 57))


def test_result_follows_the_location():
    night = compute_night(SYDNEY, at(SYDNEY, 2026, 8, 12, 15))
    close_to(night.sunset, at(SYDNEY, 2026, 8, 12, 17, 23))
    close_to(night.sunrise, at(SYDNEY, 2026, 8, 13, 6, 37))
    [dark] = night.darkness
    close_to(dark.start, at(SYDNEY, 2026, 8, 12, 18, 48))
    close_to(dark.end, at(SYDNEY, 2026, 8, 13, 5, 12))


def test_bounds_contain_the_whole_night():
    now = at(AVEIRO, 2026, 12, 31, 15)
    bounds, night = night_bounds(AVEIRO, now), compute_night(AVEIRO, now)
    assert bounds.start < night.sunset < night.sunrise < bounds.end
    assert bounds.start.date().isoformat() == "2026-12-31"


def test_astronomical_darkness_in_aveiro():
    [dark] = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 24, 13)).darkness
    close_to(dark.start, at(AVEIRO, 2026, 12, 24, 18, 51))
    close_to(dark.end, at(AVEIRO, 2026, 12, 25, 6, 18))


def test_before_dawn_it_is_still_last_evenings_night():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 25, 3))
    close_to(night.sunset, at(AVEIRO, 2026, 12, 24, 17, 12))


def test_after_sunrise_it_is_the_coming_night():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 24, 9))
    close_to(night.sunset, at(AVEIRO, 2026, 12, 24, 17, 12))


def test_midnight_sun_has_no_sunset_and_no_darkness():
    night = compute_night(TROMSO, at(TROMSO, 2026, 6, 21, 15))
    assert night.sunset is None
    assert night.sunrise is None
    assert night.darkness == []


def test_polar_night_is_dark_without_a_sunset():
    night = compute_night(TROMSO, at(TROMSO, 2026, 12, 21, 15))
    assert night.sunset is None
    assert len(night.darkness) == 1


def test_full_moon_covers_the_whole_night():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 24, 13))
    assert night.moon.phase == "full moon"
    assert night.moon.illumination >= 99
    close_to(night.moon.rises, at(AVEIRO, 2026, 12, 24, 17, 39))
    close_to(night.moon.sets, at(AVEIRO, 2026, 12, 25, 9, 27))
    assert night.moonless == []


def test_new_moon_leaves_all_the_darkness_free():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 8, 12, 13))
    assert night.moon.phase == "new moon"
    [free] = night.moonless
    [dark] = night.darkness
    close_to(free.start, dark.start, 1)
    close_to(free.end, dark.end, 1)
    close_to(free.start, at(AVEIRO, 2026, 8, 12, 22, 21))
    close_to(free.end, at(AVEIRO, 2026, 8, 13, 4, 59))


def shower(night, name):
    return next((s for s in night.showers if s.name == name), None)


@pytest.mark.parametrize(
    "name, evening, peak_utc",
    [
        ("Lyrids", (2027, 4, 22, 20), (2027, 4, 23, 1, 40)),
        ("Ursids", (2027, 12, 22, 20), (2027, 12, 23, 4, 0)),
        ("Geminids", (2027, 12, 14, 20), (2027, 12, 14, 20, 0)),
    ],
)
def test_shower_peak_follows_the_suns_position(name, evening, peak_utc):
    found = shower(compute_night(AVEIRO, at(AVEIRO, *evening)), name)
    close_to(found.peak, datetime(*peak_utc, tzinfo=ZoneInfo("UTC")), 45)


@pytest.mark.parametrize(
    "day, active",
    [
        ((2026, 12, 27), False),
        ((2026, 12, 28), True),
        ((2027, 1, 10), True),
        ((2027, 1, 14), False),
    ],
)
def test_quadrantids_span_the_new_year(day, active):
    night = compute_night(AVEIRO, at(AVEIRO, *day, 20))
    assert (shower(night, "Quadrantids") is not None) == active


def test_quadrantids_seen_in_december_peak_next_year():
    night = compute_night(AVEIRO, at(AVEIRO, 2026, 12, 30, 20))
    assert shower(night, "Quadrantids").peak.date().isoformat() in {"2027-01-03", "2027-01-04"}


def test_shower_whose_radiant_never_rises_is_left_out():
    assert shower(compute_night(SYDNEY, at(SYDNEY, 2026, 12, 22, 20)), "Ursids") is None
    assert shower(compute_night(AVEIRO, at(AVEIRO, 2026, 12, 22, 20)), "Ursids") is not None


def test_description_admits_it_knows_nothing_about_clouds():
    text = describe(compute_night(AVEIRO, at(AVEIRO, 2026, 12, 24, 13)))
    assert "Sunset: 24 Dec 17:12" in text
    assert "full moon" in text
    assert "No dark hours without the Moon" in text
    assert "Clouds are not checked" in text


def test_description_of_the_midnight_sun():
    text = describe(compute_night(TROMSO, at(TROMSO, 2026, 6, 21, 15)))
    assert "It never gets fully dark" in text
