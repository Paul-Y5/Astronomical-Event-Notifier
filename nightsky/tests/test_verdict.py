from datetime import UTC, datetime, timedelta

import pytest
from helpers import AVEIRO, at

from nightsky.clouds import CloudHour, Clouds
from nightsky.night import Interval, Moon, Night
from nightsky.verdict import judge

START = at(AVEIRO, 2026, 12, 31, 20)
NO_FORECAST = Clouds([], "no network")


def make_night(dark_hours, moonless_hours, illumination):
    def period(hours):
        return [Interval(START, START + timedelta(hours=hours))] if hours else []

    moon = Moon("waning crescent", illumination, None, None)
    return Night(AVEIRO, None, None, period(dark_hours), moon, period(moonless_hours), [])


def make_clouds(*percents):
    return Clouds([CloudHour(START + timedelta(hours=i), p) for i, p in enumerate(percents)])


@pytest.mark.parametrize(
    "dark, moonless, lit, clouds, value",
    [
        (6, 6, 80, [30] * 8, "good"),
        (6, 6, 80, [31] * 8, "fair"),
        (6, 6, 80, [60] * 8, "fair"),
        (6, 6, 80, [61] * 8, "poor"),
        (6, 2, 80, [0] * 8, "good"),
        (6, 1, 80, [0] * 8, "fair"),
        (6, 0.5, 80, [0] * 8, "poor"),
        (6, 0, 25, [0] * 8, "good"),
        (6, 0, 26, [0] * 8, "poor"),
    ],
)
def test_thresholds(dark, moonless, lit, clouds, value):
    assert judge(make_night(dark, moonless, lit), make_clouds(*clouds)).value == value


def test_only_continuous_time_counts():
    clouds = make_clouds(0, 100, 0, 100, 0, 100, 0, 100)
    assert judge(make_night(6, 6, 0), clouds).value != "good"


def test_without_a_forecast_it_does_not_guess():
    verdict = judge(make_night(6, 6, 0), NO_FORECAST)
    assert (verdict.value, verdict.best_period) == ("unknown", None)
    assert "no network" in " ".join(verdict.reasons)


def test_no_darkness_is_poor_even_without_a_forecast():
    assert judge(make_night(0, 0, 0), NO_FORECAST).value == "poor"


def test_best_period_is_the_longest():
    verdict = judge(make_night(6, 3, 80), make_clouds(*[0] * 8))
    assert verdict.best_period == Interval(START, START + timedelta(hours=3))


def test_fair_through_thicker_clouds_reports_that_longer_period():
    # 90 clear minutes, then haze for the rest of the night
    verdict = judge(make_night(6, 6, 0), make_clouds(0, 0, 50, 50, 50, 50, 50, 50))
    assert verdict.value == "fair"
    assert verdict.best_period == Interval(START, START + timedelta(hours=6))


def test_a_bright_moon_is_given_as_the_reason():
    assert "Moon" in " ".join(judge(make_night(6, 0, 90), make_clouds(*[0] * 8)).reasons)


def test_the_hour_repeated_when_clocks_change_counts():
    # 25 October 2026 in Portugal: 00:30 summer time to 01:30 winter time is two hours
    dark = Interval(
        at(AVEIRO, 2026, 10, 25, 0, 30), at(AVEIRO, 2026, 10, 25, 1, 30).replace(fold=1)
    )
    night = Night(AVEIRO, None, None, [dark], Moon("new moon", 0, None, None), [dark], [])
    hours = [CloudHour(datetime(2026, 10, 24, 22 + i, tzinfo=UTC), 0) for i in range(2)]
    hours += [CloudHour(datetime(2026, 10, 25, i, tzinfo=UTC), 0) for i in range(3)]
    verdict = judge(night, Clouds(hours))
    assert verdict.value == "good"
    assert verdict.reasons[0].startswith("2h00")


def test_only_what_is_left_of_the_night_counts():
    # clear until about 00:30, overcast afterwards; at 23:00 there are 90 minutes left
    night, clouds = make_night(9, 9, 0), make_clouds(0, 0, 0, 0, 0, 100, 100, 100, 100, 100)
    since = START + timedelta(hours=3)
    verdict = judge(night, clouds, since)
    assert verdict.value == "fair"
    assert verdict.best_period.start == since
    assert "left" in verdict.reasons[0]
    assert judge(night, clouds, START + timedelta(hours=6)).value == "poor"
    assert judge(night, clouds, START - timedelta(hours=1)) == judge(night, clouds)


def test_after_the_last_darkness_it_is_too_late():
    for clouds in (make_clouds(*[0] * 8), NO_FORECAST):
        verdict = judge(make_night(6, 6, 0), clouds, START + timedelta(hours=7))
        assert (verdict.value, verdict.best_period) == ("poor", None)
